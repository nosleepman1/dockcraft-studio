package tests

import (
	"testing"

	"dockcraft-backend/services"
)

func TestAuditServices_PortCollision(t *testing.T) {
	servicesWithCollision := []services.DockerService{
		{
			ID:          "s1",
			Name:        "web_app",
			DisplayName: "Web App 1",
			Ports:       []services.PortMapping{{HostPort: 8080, ContainerPort: 80}},
		},
		{
			ID:          "s2",
			Name:        "api_service",
			DisplayName: "API Service 2",
			Ports:       []services.PortMapping{{HostPort: 8080, ContainerPort: 4000}},
		},
	}

	issues := services.AuditServices(servicesWithCollision)

	hasCollision := false
	for _, issue := range issues {
		if issue.Level == "critical" && issue.ID == "port_collision_8080" {
			hasCollision = true
			break
		}
	}

	if !hasCollision {
		t.Errorf("Expected critical port collision on port 8080")
	}
}

func TestAuditServices_MissingDBVolume(t *testing.T) {
	dbWithoutVolume := []services.DockerService{
		{
			ID:          "s_db",
			Name:        "postgres_db",
			DisplayName: "Postgres",
			Category:    services.CategoryDatabase,
			Volumes:     []services.VolumeMapping{}, // Missing!
		},
	}

	issues := services.AuditServices(dbWithoutVolume)

	hasVolumeWarning := false
	for _, issue := range issues {
		if issue.Level == "warning" && issue.AutoFixable {
			hasVolumeWarning = true
			break
		}
	}

	if !hasVolumeWarning {
		t.Errorf("Expected warning for database without volume")
	}
}

func TestAuditServices_ExpandedDevSecOpsRules(t *testing.T) {
	servicesInput := []services.DockerService{
		{
			ID:          "s_api",
			Name:        "api",
			DisplayName: "Backend API",
			Category:    services.CategoryBackend,
			IsCustomBuild: true,
			Restart:     "no",
			Volumes: []services.VolumeMapping{
				{ID: "v1", HostPath: "/var/run/docker.sock", ContainerPath: "/var/run/docker.sock", Type: "bind"},
			},
			Env: []services.EnvVariable{
				{ID: "e1", Key: "JWT_SECRET", Value: "short", IsSecret: true},
			},
		},
		{
			ID:          "s_cache",
			Name:        "redis_cache",
			DisplayName: "Redis",
			Category:    services.CategoryDatabase,
			Image:       "redis",
			Tag:         "latest",
			Ports:       []services.PortMapping{{ID: "p1", HostPort: 6379, ContainerPort: 6379}},
		},
	}

	issues := services.AuditServices(servicesInput)
	foundIDs := map[string]string{}
	for _, issue := range issues {
		foundIDs[issue.ID] = issue.Level
	}

	if foundIDs["dangerous_mount_s_api_0"] != "critical" {
		t.Errorf("expected critical dangerous_mount_s_api_0 issue, got %v", foundIDs)
	}
	if foundIDs["unpinned_tag_s_cache"] != "warning" {
		t.Errorf("expected warning unpinned_tag_s_cache issue, got %v", foundIDs)
	}
	if foundIDs["exposed_db_port_s_cache"] != "warning" {
		t.Errorf("expected warning exposed_db_port_s_cache issue, got %v", foundIDs)
	}
	if foundIDs["weak_pass_s_api_JWT_SECRET"] != "warning" {
		t.Errorf("expected warning weak_pass_s_api_JWT_SECRET issue, got %v", foundIDs)
	}
	if foundIDs["missing_resources_s_api"] != "info" {
		t.Errorf("expected info missing_resources_s_api issue, got %v", foundIDs)
	}
	if foundIDs["missing_restart_s_api"] != "info" {
		t.Errorf("expected info missing_restart_s_api issue, got %v", foundIDs)
	}
	if foundIDs["root_user_s_api"] != "info" {
		t.Errorf("expected info root_user_s_api issue, got %v", foundIDs)
	}
}
