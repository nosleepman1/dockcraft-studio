package services

import (
	"fmt"
	"strings"
)

// AuditServices runs a comprehensive security and architecture audit on services
func AuditServices(services []DockerService) []SecurityIssue {
	var issues []SecurityIssue

	// 1. Port Collisions
	portMap := make(map[string][]string)
	for _, s := range services {
		for _, p := range s.Ports {
			if p.HostPort != nil && fmt.Sprintf("%v", p.HostPort) != "0" && fmt.Sprintf("%v", p.HostPort) != "" {
				portStr := fmt.Sprintf("%v", p.HostPort)
				portMap[portStr] = append(portMap[portStr], s.DisplayName)
			}
		}
	}

	for port, svcs := range portMap {
		if len(svcs) > 1 {
			issues = append(issues, SecurityIssue{
				ID:            fmt.Sprintf("port_collision_%s", port),
				Level:         "critical",
				Category:      "network",
				Title:         fmt.Sprintf("Port Conflict on Host Port %s", port),
				Message:       fmt.Sprintf("Services [%s] are competing for host port %s.", strings.Join(svcs, ", "), port),
				FixSuggestion: "Change the host port of one container to avoid binding conflict.",
			})
		}
	}

	// 2. Dangerous Host Bind Mounts
	dangerousPaths := []string{"/var/run/docker.sock", "/", "/etc", "/root", "/proc"}
	for _, s := range services {
		for idx, v := range s.Volumes {
			if v.Type != "bind" {
				continue
			}
			cleanHost := strings.TrimSpace(v.HostPath)
			for _, danger := range dangerousPaths {
				if cleanHost == danger || (danger != "/" && strings.HasPrefix(cleanHost, danger+"/")) {
					issues = append(issues, SecurityIssue{
						ID:            fmt.Sprintf("dangerous_mount_%s_%d", s.ID, idx),
						ServiceID:     s.ID,
						Level:         "critical",
						Category:      "security",
						Title:         fmt.Sprintf("Dangerous Host Mount in %s", s.DisplayName),
						Message:       fmt.Sprintf("%s mounts sensitive host path '%s' into '%s', creating a container escape risk.", s.DisplayName, cleanHost, v.ContainerPath),
						FixSuggestion: "Avoid mounting the Docker socket or sensitive host root directories; use scoped volumes instead.",
					})
					break
				}
			}
		}
	}

	// 3. Missing Volumes on Databases
	for _, s := range services {
		if s.Category == CategoryDatabase && s.Name != "redis" {
			hasVolume := false
			for _, v := range s.Volumes {
				if v.Type == "volume" || strings.Contains(v.ContainerPath, "data") || strings.Contains(v.ContainerPath, "db") {
					hasVolume = true
					break
				}
			}
			if !hasVolume {
				issues = append(issues, SecurityIssue{
					ID:            fmt.Sprintf("missing_db_volume_%s", s.ID),
					ServiceID:     s.ID,
					Level:         "warning",
					Category:      "reliability",
					Title:         fmt.Sprintf("Missing Persistent Volume for %s", s.DisplayName),
					Message:       fmt.Sprintf("%s has no persistent volume mounted. Data will be lost when recreated.", s.DisplayName),
					FixSuggestion: fmt.Sprintf("Add a named volume like '%s_data:/var/lib/%s/data'.", s.Name, s.Name),
					AutoFixable:   true,
				})
			}
		}
	}

	// 4. Unpinned or :latest Image Tags
	for _, s := range services {
		if !s.IsCustomBuild && strings.TrimSpace(s.Image) != "" {
			tag := strings.ToLower(strings.TrimSpace(s.Tag))
			if tag == "" || tag == "latest" {
				issues = append(issues, SecurityIssue{
					ID:            fmt.Sprintf("unpinned_tag_%s", s.ID),
					ServiceID:     s.ID,
					Level:         "warning",
					Category:      "supply-chain",
					Title:         fmt.Sprintf("Unpinned ':latest' Image Tag on %s", s.DisplayName),
					Message:       fmt.Sprintf("%s uses '%s:%s', which can break deployments or pull unverified upstream changes.", s.DisplayName, s.Image, func() string { if tag == "" { return "latest" }; return tag }()),
					FixSuggestion: "Pin an explicit immutable version tag (e.g. '16-alpine').",
				})
			}
		}
	}

	// 5. Database Ports Exposed Directly to Host
	for _, s := range services {
		if s.Category == CategoryDatabase && len(s.Ports) > 0 {
			issues = append(issues, SecurityIssue{
				ID:            fmt.Sprintf("exposed_db_port_%s", s.ID),
				ServiceID:     s.ID,
				Level:         "warning",
				Category:      "network",
				Title:         fmt.Sprintf("Database Port Exposed to Host on %s", s.DisplayName),
				Message:       fmt.Sprintf("%s publishes database port(s) to the host network. Keep databases isolated on internal Docker networks in production.", s.DisplayName),
				FixSuggestion: "Switch to internal 'expose' instead of host 'ports' so only backend containers can reach the database.",
				AutoFixable:   true,
			})
		}
	}

	// 6. Weak or Short Passwords & Secrets
	weakPasswords := map[string]bool{
		"admin": true, "root": true, "password": true, "123456": true,
		"postgres": true, "secret": true, "pass": true, "changeme": true,
		"test": true, "dev": true, "default": true, "qwerty": true,
		"example": true, "mysql": true, "mongo": true, "redis": true,
	}
	for _, s := range services {
		for _, e := range s.Env {
			lowerKey := strings.ToLower(e.Key)
			if e.IsSecret || strings.Contains(lowerKey, "password") || strings.Contains(lowerKey, "secret") || strings.Contains(lowerKey, "token") {
				val := strings.TrimSpace(e.Value)
				if strings.HasPrefix(val, "${") && strings.HasSuffix(val, "}") {
					continue
				}
				if weakPasswords[strings.ToLower(val)] || (val != "" && len(val) < 8) {
					issues = append(issues, SecurityIssue{
						ID:            fmt.Sprintf("weak_pass_%s_%s", s.ID, e.Key),
						ServiceID:     s.ID,
						Level:         "warning",
						Category:      "security",
						Title:         fmt.Sprintf("Weak or Short Secret (%s) in %s", e.Key, s.DisplayName),
						Message:       fmt.Sprintf("The environment variable '%s' uses a weak or overly short credential.", e.Key),
						FixSuggestion: "Generate a strong randomized high-entropy token.",
						AutoFixable:   true,
					})
				}
			}
		}
	}

	// 7. Missing Healthcheck on depends_on target
	for _, s := range services {
		for _, dep := range s.DependsOn {
			if dep.Condition == "service_healthy" {
				for _, target := range services {
					if target.ID == dep.ServiceID {
						if target.HealthCheck == nil || !target.HealthCheck.Enabled {
							issues = append(issues, SecurityIssue{
								ID:            fmt.Sprintf("missing_health_%s_%s", s.ID, target.ID),
								ServiceID:     target.ID,
								Level:         "warning",
								Category:      "reliability",
								Title:         fmt.Sprintf("Missing Healthcheck on Dependency %s", target.DisplayName),
								Message:       fmt.Sprintf("%s depends on %s with condition 'service_healthy', but no healthcheck is active.", s.DisplayName, target.DisplayName),
								FixSuggestion: fmt.Sprintf("Enable healthcheck on %s.", target.DisplayName),
								AutoFixable:   true,
							})
						}
						break
					}
				}
			}
		}
	}

	// 8. Missing Resource Limits, Missing Restart Policy & Root User on Custom Builds (Best Practices)
	for _, s := range services {
		if s.Resources == nil || (strings.TrimSpace(s.Resources.CPUs) == "" && strings.TrimSpace(s.Resources.Memory) == "") {
			issues = append(issues, SecurityIssue{
				ID:            fmt.Sprintf("missing_resources_%s", s.ID),
				ServiceID:     s.ID,
				Level:         "info",
				Category:      "reliability",
				Title:         fmt.Sprintf("No CPU/Memory Limits on %s", s.DisplayName),
				Message:       fmt.Sprintf("%s has no resource caps configured, risking noisy-neighbor or OOM host instability.", s.DisplayName),
				FixSuggestion: "Set CPU and memory limits (e.g. 0.50 CPU / 512M).",
				AutoFixable:   true,
			})
		}

		if strings.TrimSpace(s.Restart) == "" || s.Restart == "no" {
			issues = append(issues, SecurityIssue{
				ID:            fmt.Sprintf("missing_restart_%s", s.ID),
				ServiceID:     s.ID,
				Level:         "info",
				Category:      "reliability",
				Title:         fmt.Sprintf("No Restart Policy on %s", s.DisplayName),
				Message:       fmt.Sprintf("%s will not automatically recover after a crash or host reboot.", s.DisplayName),
				FixSuggestion: "Set restart policy to 'unless-stopped' or 'always'.",
				AutoFixable:   true,
			})
		}

		if s.IsCustomBuild {
			u := strings.ToLower(strings.TrimSpace(s.User))
			if u == "" || u == "root" || u == "0" {
				issues = append(issues, SecurityIssue{
					ID:            fmt.Sprintf("root_user_%s", s.ID),
					ServiceID:     s.ID,
					Level:         "info",
					Category:      "security",
					Title:         fmt.Sprintf("Container Runs as Root (%s)", s.DisplayName),
					Message:       fmt.Sprintf("%s does not specify a non-root user. Running processes as non-root limits container breakout impact.", s.DisplayName),
					FixSuggestion: "Set a non-root UID/user (e.g. '1001:1001' or 'node').",
				})
			}
		}
	}

	hasActionableProblems := false
	for _, issue := range issues {
		if issue.Level == "critical" || issue.Level == "warning" {
			hasActionableProblems = true
			break
		}
	}

	if !hasActionableProblems && len(services) > 0 {
		issues = append(issues, SecurityIssue{
			ID:       "stack_healthy",
			Level:    "success",
			Category: "security",
			Title:    "Stack Verified & Secure",
			Message:  fmt.Sprintf("All %d services pass security and network integrity checks.", len(services)),
		})
	}

	return issues
}
