package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var validContainerNameRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

// ContainerStat represents real-time CPU, RAM, Network and I/O metrics for a container
type ContainerStat struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CPUPerc   string    `json:"cpuPerc"`
	MemUsage  string    `json:"memUsage"`
	MemPerc   string    `json:"memPerc"`
	NetIO     string    `json:"netIO"`
	BlockIO   string    `json:"blockIO"`
	PIDs      string    `json:"pids"`
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
}

// ContainerSummary represents a container returned by `docker ps -a`
type ContainerSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Image      string `json:"image"`
	State      string `json:"state"`
	Status     string `json:"status"`
	Ports      string `json:"ports"`
	RunningFor string `json:"runningFor"`
}

// ValidateContainerName verifies that a container name or ID adheres to strict character rules
func ValidateContainerName(name string) error {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return fmt.Errorf("container name cannot be empty")
	}
	if !validContainerNameRegex.MatchString(clean) {
		return fmt.Errorf("invalid container name '%s': contains illegal characters", clean)
	}
	return nil
}

// GetContainerMetrics queries the Docker daemon for live performance stats
func GetContainerMetrics() ([]ContainerStat, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format", "{{json .}}")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		// Return empty list if docker is not running or has no active containers
		return []ContainerStat{}, nil
	}

	stats := []ContainerStat{}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var raw struct {
			ID       string `json:"ID"`
			Name     string `json:"Name"`
			CPUPerc  string `json:"CPUPerc"`
			MemUsage string `json:"MemUsage"`
			MemPerc  string `json:"MemPerc"`
			NetIO    string `json:"NetIO"`
			BlockIO  string `json:"BlockIO"`
			PIDs     string `json:"PIDs"`
		}

		if err := json.Unmarshal([]byte(line), &raw); err == nil {
			stats = append(stats, ContainerStat{
				ID:        raw.ID,
				Name:      raw.Name,
				CPUPerc:   raw.CPUPerc,
				MemUsage:  raw.MemUsage,
				MemPerc:   raw.MemPerc,
				NetIO:     raw.NetIO,
				BlockIO:   raw.BlockIO,
				PIDs:      raw.PIDs,
				Status:    "running",
				Timestamp: time.Now(),
			})
		}
	}

	return stats, nil
}

// ListAllContainers lists both running and stopped containers using `docker ps -a`
func ListAllContainers() ([]ContainerSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "ps", "-a", "--format", "{{json .}}")
	out, err := cmd.Output()
	if err != nil {
		return []ContainerSummary{}, nil
	}

	containers := []ContainerSummary{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var raw struct {
			ID         string `json:"ID"`
			Names      string `json:"Names"`
			Image      string `json:"Image"`
			State      string `json:"State"`
			Status     string `json:"Status"`
			Ports      string `json:"Ports"`
			RunningFor string `json:"RunningFor"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err == nil {
			containers = append(containers, ContainerSummary{
				ID:         raw.ID,
				Name:       raw.Names,
				Image:      raw.Image,
				State:      raw.State,
				Status:     raw.Status,
				Ports:      raw.Ports,
				RunningFor: raw.RunningFor,
			})
		}
	}

	return containers, nil
}

// RestartContainer executes docker restart on the specified container safely
func RestartContainer(containerNameOrID string) error {
	cleanName := strings.TrimSpace(containerNameOrID)
	if err := ValidateContainerName(cleanName); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "restart", cleanName)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to restart container %s: %s (%v)", cleanName, string(out), err)
	}

	if engine := GetDockerEngine(); engine != nil {
		engine.BroadcastLog(fmt.Sprintf("[DockCraft Daemon] 🔄 Restarted container: %s", cleanName))
	}

	return nil
}

// StopContainer executes docker stop on the specified container safely
func StopContainer(containerNameOrID string) error {
	cleanName := strings.TrimSpace(containerNameOrID)
	if err := ValidateContainerName(cleanName); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "stop", cleanName)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to stop container %s: %s (%v)", cleanName, string(out), err)
	}

	if engine := GetDockerEngine(); engine != nil {
		engine.BroadcastLog(fmt.Sprintf("[DockCraft Daemon] 🛑 Stopped container: %s", cleanName))
	}

	return nil
}

// StartContainer executes docker start on the specified container safely
func StartContainer(containerNameOrID string) error {
	cleanName := strings.TrimSpace(containerNameOrID)
	if err := ValidateContainerName(cleanName); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "start", cleanName)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to start container %s: %s (%v)", cleanName, string(out), err)
	}

	if engine := GetDockerEngine(); engine != nil {
		engine.BroadcastLog(fmt.Sprintf("[DockCraft Daemon] ▶️ Started container: %s", cleanName))
	}

	return nil
}

// GetContainerSpecificLogs fetches trailing logs from a single container safely
func GetContainerSpecificLogs(containerNameOrID string, tail int) (string, error) {
	cleanName := strings.TrimSpace(containerNameOrID)
	if err := ValidateContainerName(cleanName); err != nil {
		return "", err
	}
	if tail <= 0 {
		tail = 100
	}
	if tail > 2000 {
		tail = 2000
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "docker", "logs", "--tail", fmt.Sprintf("%d", tail), cleanName)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("error reading logs: %v", err)
	}

	return string(out), nil
}
