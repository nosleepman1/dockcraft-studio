package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var validImageNameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,255}$`)

// PortCheckResult describes availability of a host TCP port
type PortCheckResult struct {
	Port          int    `json:"port"`
	InUse         bool   `json:"inUse"`
	SuggestedPort int    `json:"suggestedPort,omitempty"`
	Status        string `json:"status"`
}

// ImageVulnerability represents a CVE finding from a container scanner
type ImageVulnerability struct {
	ID               string `json:"id"`
	Package          string `json:"package"`
	InstalledVersion string `json:"installedVersion"`
	FixedVersion     string `json:"fixedVersion,omitempty"`
	Severity         string `json:"severity"`
	Title            string `json:"title,omitempty"`
}

// ImageScanResult contains vulnerability counts, findings, and hygiene warnings for a Docker image
type ImageScanResult struct {
	Image           string               `json:"image"`
	Scanner         string               `json:"scanner"`
	Available       bool                 `json:"available"`
	Summary         map[string]int       `json:"summary"`
	Vulnerabilities []ImageVulnerability `json:"vulnerabilities"`
	Warnings        []string             `json:"warnings"`
	Recommendation  string               `json:"recommendation,omitempty"`
	ScannedAt       time.Time            `json:"scannedAt"`
}

// DockerContext represents a configured Docker CLI context
type DockerContext struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	DockerEndpoint string `json:"dockerEndpoint"`
	Current        bool   `json:"current"`
}

// DiskUsageItem represents an entry from `docker system df`
type DiskUsageItem struct {
	Type        string `json:"type"`
	TotalCount  string `json:"totalCount"`
	Active      string `json:"active"`
	Size        string `json:"size"`
	Reclaimable string `json:"reclaimable"`
}

func isPortInUse(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func findNearestFreePort(start int) int {
	maxPort := start + 100
	if maxPort > 65535 {
		maxPort = 65535
	}
	for candidate := start + 1; candidate <= maxPort; candidate++ {
		if !isPortInUse(candidate) {
			return candidate
		}
	}
	return 0
}

// CheckHostPorts probes local TCP ports and suggests free alternatives when a port is occupied.
func CheckHostPorts(ports []int) []PortCheckResult {
	results := make([]PortCheckResult, 0, len(ports))
	seen := make(map[int]bool)

	for _, port := range ports {
		if port < 1 || port > 65535 || seen[port] {
			continue
		}
		seen[port] = true

		inUse := isPortInUse(port)
		item := PortCheckResult{
			Port:   port,
			InUse:  inUse,
			Status: "available",
		}
		if inUse {
			item.Status = "in_use"
			item.SuggestedPort = findNearestFreePort(port)
		}
		results = append(results, item)
	}

	return results
}

// ValidateImageName validates a Docker image reference against strict allowed characters.
func ValidateImageName(image string) error {
	clean := strings.TrimSpace(image)
	if clean == "" {
		return fmt.Errorf("image name cannot be empty")
	}
	if strings.Contains(clean, "..") {
		return fmt.Errorf("invalid image name '%s': contains path traversal", clean)
	}
	if !validImageNameRegex.MatchString(clean) {
		return fmt.Errorf("invalid image name '%s': contains illegal characters", clean)
	}
	return nil
}

func evaluateImageHygiene(image string) []string {
	warnings := []string{}
	lower := strings.ToLower(strings.TrimSpace(image))

	// Split off digest if present, then inspect tag
	nameWithoutDigest := strings.Split(lower, "@")[0]
	lastSlash := strings.LastIndex(nameWithoutDigest, "/")
	afterSlash := nameWithoutDigest
	if lastSlash >= 0 {
		afterSlash = nameWithoutDigest[lastSlash+1:]
	}

	tag := ""
	if colonIdx := strings.Index(afterSlash, ":"); colonIdx >= 0 {
		tag = afterSlash[colonIdx+1:]
	}

	if tag == "" || tag == "latest" {
		warnings = append(warnings, "Image uses an unpinned or ':latest' tag — pin a specific version (e.g. ':16-alpine') for reproducible builds.")
	}

	eolPrefixes := []string{
		"node:14", "node:16",
		"python:3.7", "python:3.8",
		"ubuntu:18.04", "ubuntu:20.04",
		"alpine:3.14", "alpine:3.15",
		"postgres:11", "postgres:12",
		"mysql:5.7",
	}
	for _, eol := range eolPrefixes {
		if strings.Contains(lower, eol) {
			warnings = append(warnings, fmt.Sprintf("Image tag matches an End-Of-Life or legacy base (%s) — upgrade to a supported LTS release.", eol))
			break
		}
	}

	if tag != "" && !strings.Contains(tag, "alpine") && !strings.Contains(tag, "slim") && !strings.Contains(tag, "distroless") && !strings.Contains(tag, "scratch") {
		warnings = append(warnings, "Consider an '-alpine', '-slim', or distroless variant to shrink attack surface and CVE count.")
	}

	return warnings
}

// ScanImageVulnerabilities runs Trivy (when installed) plus static image hygiene checks.
func ScanImageVulnerabilities(image string) (*ImageScanResult, error) {
	cleanImage := strings.TrimSpace(image)
	if err := ValidateImageName(cleanImage); err != nil {
		return nil, err
	}

	result := &ImageScanResult{
		Image:   cleanImage,
		Scanner: "heuristic",
		Summary: map[string]int{
			"CRITICAL": 0,
			"HIGH":     0,
			"MEDIUM":   0,
			"LOW":      0,
		},
		Vulnerabilities: []ImageVulnerability{},
		Warnings:        evaluateImageHygiene(cleanImage),
		ScannedAt:       time.Now(),
	}

	if trivyPath, err := exec.LookPath("trivy"); err == nil && trivyPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, trivyPath, "image", "--format", "json", "--quiet", "--severity", "CRITICAL,HIGH,MEDIUM,LOW", cleanImage)
		out, runErr := cmd.Output()
		if runErr == nil && len(out) > 0 {
			var trivyReport struct {
				Results []struct {
					Vulnerabilities []struct {
						VulnerabilityID  string `json:"VulnerabilityID"`
						PkgName          string `json:"PkgName"`
						InstalledVersion string `json:"InstalledVersion"`
						FixedVersion     string `json:"FixedVersion"`
						Severity         string `json:"Severity"`
						Title            string `json:"Title"`
					} `json:"Vulnerabilities"`
				} `json:"Results"`
			}
			if jsonErr := json.Unmarshal(out, &trivyReport); jsonErr == nil {
				result.Scanner = "trivy"
				result.Available = true
				for _, r := range trivyReport.Results {
					for _, v := range r.Vulnerabilities {
						sev := strings.ToUpper(v.Severity)
						if _, ok := result.Summary[sev]; ok {
							result.Summary[sev]++
						}
						if len(result.Vulnerabilities) < 50 {
							result.Vulnerabilities = append(result.Vulnerabilities, ImageVulnerability{
								ID:               v.VulnerabilityID,
								Package:          v.PkgName,
								InstalledVersion: v.InstalledVersion,
								FixedVersion:     v.FixedVersion,
								Severity:         sev,
								Title:            v.Title,
							})
						}
					}
				}
				return result, nil
			}
		}
	}

	result.Recommendation = "Install Trivy (https://trivy.dev) for full OS & package CVE scanning."
	return result, nil
}

// ListDockerContexts returns configured Docker CLI contexts.
func ListDockerContexts() ([]DockerContext, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "context", "ls", "--format", "{{json .}}")
	out, err := cmd.Output()
	if err != nil {
		return []DockerContext{}, nil
	}

	contexts := []DockerContext{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var item DockerContext
		if err := json.Unmarshal([]byte(line), &item); err == nil {
			contexts = append(contexts, item)
		}
	}
	return contexts, nil
}

// GetDockerDiskUsage returns Docker disk usage breakdown from `docker system df`.
func GetDockerDiskUsage() ([]DiskUsageItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "system", "df", "--format", "{{json .}}")
	out, err := cmd.Output()
	if err != nil {
		return []DiskUsageItem{}, nil
	}

	items := []DiskUsageItem{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var raw struct {
			Type        string `json:"Type"`
			TotalCount  string `json:"TotalCount"`
			Active      string `json:"Active"`
			Size        string `json:"Size"`
			Reclaimable string `json:"Reclaimable"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err == nil {
			items = append(items, DiskUsageItem{
				Type:        raw.Type,
				TotalCount:  raw.TotalCount,
				Active:      raw.Active,
				Size:        raw.Size,
				Reclaimable: raw.Reclaimable,
			})
		}
	}
	return items, nil
}
