package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"dockcraft-backend/services"
)

// DirEntry represents a folder on the local machine
type DirEntry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	IsDir    bool      `json:"isDir"`
	ModTime  time.Time `json:"modTime"`
	IsParent bool      `json:"isParent,omitempty"`
}

// WriteStackRequest represents the payload to write files to the target disk path
type WriteStackRequest struct {
	TargetPath string            `json:"targetPath"`
	Files      []DiskFilePayload `json:"files"`
}

// DiskFilePayload represents a file to be written on the local file system
type DiskFilePayload struct {
	RelativePath string `json:"relativePath"`
	Content      string `json:"content"`
}

// DeployAtPathRequest represents a request to run docker compose up at a specific folder
type DeployAtPathRequest struct {
	TargetPath string `json:"targetPath"`
}

// safeJoinWithinBase validates a relative path and ensures it resolves strictly inside baseDir.
func safeJoinWithinBase(baseDir, relPath string) (string, error) {
	if strings.ContainsRune(relPath, '\x00') {
		return "", fmt.Errorf("invalid path: contains null byte")
	}
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" {
		return "", fmt.Errorf("relative path cannot be empty")
	}
	// Reject both POSIX and Windows style absolute paths or drive prefixes
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", fmt.Errorf("absolute paths are not allowed: %s", relPath)
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' {
		return "", fmt.Errorf("drive-qualified paths are not allowed: %s", relPath)
	}

	absBase, err := filepath.Abs(filepath.Clean(baseDir))
	if err != nil {
		return "", fmt.Errorf("invalid base path: %w", err)
	}

	normalizedRel := filepath.FromSlash(strings.ReplaceAll(trimmed, "\\", "/"))
	absDest, err := filepath.Abs(filepath.Join(absBase, filepath.Clean(normalizedRel)))
	if err != nil {
		return "", fmt.Errorf("invalid target path: %w", err)
	}

	rel, err := filepath.Rel(absBase, absDest)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path traversal detected: %s escapes base directory", relPath)
	}

	return absDest, nil
}

// GetFSRootsHandler returns root drives / home paths
func GetFSRootsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	var roots []DirEntry

	home, err := os.UserHomeDir()
	if err == nil {
		roots = append(roots, DirEntry{
			Name:  "Home (" + filepath.Base(home) + ")",
			Path:  home,
			IsDir: true,
		})

		desktop := filepath.Join(home, "Desktop")
		if _, err := os.Stat(desktop); err == nil {
			roots = append(roots, DirEntry{Name: "Desktop (Bureau)", Path: desktop, IsDir: true})
		}

		documents := filepath.Join(home, "Documents")
		if _, err := os.Stat(documents); err == nil {
			roots = append(roots, DirEntry{Name: "Documents", Path: documents, IsDir: true})
		}
	}

	if runtime.GOOS == "windows" {
		for _, drive := range []string{"C", "D", "E", "F"} {
			drivePath := drive + `:\`
			if _, err := os.Stat(drivePath); err == nil {
				roots = append(roots, DirEntry{
					Name:  "Local Disk (" + drive + ":)",
					Path:  drivePath,
					IsDir: true,
				})
			}
		}
	} else {
		roots = append(roots, DirEntry{
			Name:  "Root (/)",
			Path:  "/",
			IsDir: true,
		})
	}

	writeJSON(w, http.StatusOK, roots)
}

// BrowseFSHandler lists subdirectories in the specified path
func BrowseFSHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	targetPath := r.URL.Query().Get("path")
	if targetPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			targetPath = "."
		} else {
			targetPath = home
		}
	}

	targetPath = filepath.Clean(targetPath)

	info, err := os.Stat(targetPath)
	if err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Directory does not exist or is inaccessible: %s", targetPath))
		return
	}

	entries, err := os.ReadDir(targetPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to read directory: %v", err))
		return
	}

	var results []DirEntry

	// Add parent directory link
	parent := filepath.Dir(targetPath)
	if parent != targetPath && parent != "" {
		results = append(results, DirEntry{
			Name:     ".. (Parent Directory)",
			Path:     parent,
			IsDir:    true,
			IsParent: true,
		})
	}

	for _, e := range entries {
		name := e.Name()
		if e.IsDir() && !strings.HasPrefix(name, ".") && name != "node_modules" {
			info, _ := e.Info()
			modTime := time.Now()
			if info != nil {
				modTime = info.ModTime()
			}
			results = append(results, DirEntry{
				Name:    name,
				Path:    filepath.Join(targetPath, name),
				IsDir:   true,
				ModTime: modTime,
			})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].IsParent {
			return true
		}
		if results[j].IsParent {
			return false
		}
		return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"currentPath": targetPath,
		"entries":     results,
	})
}

// CreateFSDirHandler creates a new directory in the parent path
func CreateFSDirHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		ParentPath string `json:"parentPath"`
		DirName    string `json:"dirName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payload")
		return
	}

	if strings.TrimSpace(req.ParentPath) == "" {
		writeError(w, http.StatusBadRequest, "Parent path cannot be empty")
		return
	}

	fullPath, err := safeJoinWithinBase(req.ParentPath, req.DirName)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := os.MkdirAll(fullPath, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to create directory: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"path":    fullPath,
	})
}

// WriteStackToDiskHandler physically writes generated files to disk
func WriteStackToDiskHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)

	var req WriteStackRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payload")
		return
	}

	if strings.TrimSpace(req.TargetPath) == "" {
		writeError(w, http.StatusBadRequest, "Target path cannot be empty")
		return
	}

	targetBase := filepath.Clean(req.TargetPath)
	absTargetBase, err := filepath.Abs(targetBase)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid target path: %v", err))
		return
	}

	// Validate every relative path before creating directories or writing any file
	type resolvedFile struct {
		rel      string
		destPath string
		content  string
	}
	resolved := make([]resolvedFile, 0, len(req.Files))
	for _, file := range req.Files {
		destPath, err := safeJoinWithinBase(absTargetBase, file.RelativePath)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		rel, _ := filepath.Rel(absTargetBase, destPath)
		resolved = append(resolved, resolvedFile{
			rel:      rel,
			destPath: destPath,
			content:  file.Content,
		})
	}

	if err := os.MkdirAll(absTargetBase, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to ensure target directory: %v", err))
		return
	}

	var writtenFiles []string
	for _, rf := range resolved {
		dir := filepath.Dir(rf.destPath)
		if err := os.MkdirAll(dir, 0755); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to create directory %s: %v", dir, err))
			return
		}

		if err := os.WriteFile(rf.destPath, []byte(rf.content), 0644); err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to write file %s: %v", rf.destPath, err))
			return
		}

		writtenFiles = append(writtenFiles, rf.rel)
	}

	engine := services.GetDockerEngine()
	if engine != nil {
		engine.BroadcastLog(fmt.Sprintf("[DockCraft Engine] ⚡ Successfully injected %d files into: %s", len(writtenFiles), absTargetBase))
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":      true,
		"targetPath":   absTargetBase,
		"writtenFiles": writtenFiles,
		"count":        len(writtenFiles),
	})
}

// DeployAtPathHandler starts docker compose in target path
func DeployAtPathHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req DeployAtPathRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payload")
		return
	}

	targetPath := filepath.Clean(req.TargetPath)
	composePath := filepath.Join(targetPath, "docker-compose.yml")
	if _, err := os.Stat(composePath); err != nil {
		writeError(w, http.StatusBadRequest, "docker-compose.yml not found in target path. Please inject stack first.")
		return
	}

	engine := services.GetDockerEngine()
	if engine == nil {
		writeError(w, http.StatusInternalServerError, "Docker engine not initialized")
		return
	}

	if err := engine.DeployAtPath(targetPath); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to deploy: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":     "deploying",
		"targetPath": targetPath,
	})
}

// ScanProjectHandler scans a repository folder and returns auto-discovered architecture
func ScanProjectHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payload")
		return
	}

	targetPath := strings.TrimSpace(req.Path)
	if targetPath == "" {
		home, _ := os.UserHomeDir()
		targetPath = home
	}

	result, err := services.ScanProjectDirectory(targetPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Failed to scan directory: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// DockerStatsHandler returns real-time CPU and RAM statistics for active containers
func DockerStatsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	stats, err := services.GetContainerMetrics()
	if err != nil {
		writeJSON(w, http.StatusOK, []services.ContainerStat{})
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// RestartContainerHandler restarts a specific container
func RestartContainerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid payload")
		return
	}

	if err := services.RestartContainer(req.Name); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to restart container: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"name":    req.Name,
		"message": fmt.Sprintf("Container %s restarted successfully", req.Name),
	})
}

// ContainerLogsHandler fetches isolated logs for a container
func ContainerLogsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	containerName := r.URL.Query().Get("name")
	if containerName == "" {
		writeError(w, http.StatusBadRequest, "Container name required")
		return
	}

	logs, err := services.GetContainerSpecificLogs(containerName, 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to fetch logs: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"container": containerName,
		"logs":      logs,
	})
}
