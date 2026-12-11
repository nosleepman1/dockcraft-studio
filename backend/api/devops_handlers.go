package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"dockcraft-backend/services"
)

// CheckPortsHandler checks whether requested TCP ports are already bound on localhost
func CheckPortsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Ports []int `json:"ports"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	results := services.CheckHostPorts(req.Ports)
	conflicts := 0
	for _, res := range results {
		if res.InUse {
			conflicts++
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"results":   results,
		"conflicts": conflicts,
	})
}

// ScanImageHandler scans a Docker image reference for CVEs and tag hygiene issues
func ScanImageHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Image string `json:"image"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	result, err := services.ScanImageVulnerabilities(req.Image)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// DockerContextsHandler returns configured Docker contexts
func DockerContextsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	contexts, err := services.ListDockerContexts()
	if err != nil {
		writeJSON(w, http.StatusOK, []services.DockerContext{})
		return
	}
	writeJSON(w, http.StatusOK, contexts)
}

// DockerDiskUsageHandler returns Docker disk usage metrics
func DockerDiskUsageHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	items, err := services.GetDockerDiskUsage()
	if err != nil {
		writeJSON(w, http.StatusOK, []services.DiskUsageItem{})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// ListContainersHandler returns all containers (running and stopped)
func ListContainersHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	containers, err := services.ListAllContainers()
	if err != nil {
		writeJSON(w, http.StatusOK, []services.ContainerSummary{})
		return
	}
	writeJSON(w, http.StatusOK, containers)
}

// StopContainerHandler stops a running container safely
func StopContainerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	if err := services.StopContainer(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to stop container: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"name":    req.Name,
		"message": fmt.Sprintf("Container %s stopped successfully", req.Name),
	})
}

// StartContainerHandler starts a stopped container safely
func StartContainerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	if err := services.StartContainer(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to start container: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"name":    req.Name,
		"message": fmt.Sprintf("Container %s started successfully", req.Name),
	})
}
