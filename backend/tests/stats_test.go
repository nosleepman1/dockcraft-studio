package tests

import (
	"testing"

	"dockcraft-backend/services"
)

func TestDockerStats_Functionality(t *testing.T) {
	// Should not crash even if docker daemon is idle/mocked
	stats, err := services.GetContainerMetrics()
	if err != nil {
		t.Fatalf("GetContainerMetrics failed: %v", err)
	}

	if stats == nil {
		t.Errorf("Expected stats slice (even if empty), got nil")
	}
}

func TestValidateContainerName(t *testing.T) {
	valid := []string{"web_app", "prod-postgres.1", "abc123"}
	for _, name := range valid {
		if err := services.ValidateContainerName(name); err != nil {
			t.Errorf("expected valid container name %q, got error: %v", name, err)
		}
	}

	invalid := []string{"", "   ", "../evil", "web;rm -rf /", "-leadingdash", "bad name"}
	for _, name := range invalid {
		if err := services.ValidateContainerName(name); err == nil {
			t.Errorf("expected error for invalid container name %q", name)
		}
	}
}
