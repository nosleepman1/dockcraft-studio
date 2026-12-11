package tests

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dockcraft-backend/api"
	"dockcraft-backend/services"
)

func TestCORSAndSecurityHeaders(t *testing.T) {
	handler := api.SetupRouter()

	t.Run("Allows localhost origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
			t.Errorf("expected Access-Control-Allow-Origin http://localhost:5173, got %q", got)
		}
		if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("expected X-Content-Type-Options nosniff, got %q", got)
		}
		if got := w.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
			t.Errorf("expected X-Frame-Options SAMEORIGIN, got %q", got)
		}
		if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'self'") {
			t.Errorf("expected Content-Security-Policy header, got %q", got)
		}
		if got := w.Header().Get("Permissions-Policy"); got == "" {
			t.Errorf("expected Permissions-Policy header")
		}
	})

	t.Run("Allows 127.0.0.1 origin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		req.Header.Set("Origin", "http://127.0.0.1:3000")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:3000" {
			t.Errorf("expected 127.0.0.1 origin allowed, got %q", got)
		}
	})

	t.Run("Blocks untrusted origin on preflight and omits ACAO on GET", func(t *testing.T) {
		reqOpt := httptest.NewRequest(http.MethodOptions, "/api/health", nil)
		reqOpt.Header.Set("Origin", "https://evil.example")
		wOpt := httptest.NewRecorder()
		handler.ServeHTTP(wOpt, reqOpt)
		if wOpt.Code != http.StatusForbidden {
			t.Errorf("expected 403 for disallowed preflight origin, got %d", wOpt.Code)
		}

		reqGet := httptest.NewRequest(http.MethodGet, "/api/health", nil)
		reqGet.Header.Set("Origin", "https://evil.example")
		wGet := httptest.NewRecorder()
		handler.ServeHTTP(wGet, reqGet)
		if got := wGet.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("expected empty ACAO header for untrusted origin, got %q", got)
		}
	})
}

func TestPathTraversalProtection(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "dockcraft-sec-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	targetDir := filepath.Join(tmpDir, "project")
	_ = os.MkdirAll(targetDir, 0755)

	maliciousPaths := []string{
		"../escape.txt",
		"sub/../../escape.txt",
		"..\\escape.txt",
		"/etc/passwd",
		"C:\\Windows\\System32\\evil.txt",
	}

	for _, relPath := range maliciousPaths {
		payload := api.WriteStackRequest{
			TargetPath: targetDir,
			Files: []api.DiskFilePayload{
				{RelativePath: relPath, Content: "malicious"},
			},
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/fs/write-stack", bytes.NewReader(body))
		w := httptest.NewRecorder()
		api.WriteStackToDiskHandler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 Bad Request for path %q, got %d (%s)", relPath, w.Code, w.Body.String())
		}
	}

	if _, err := os.Stat(filepath.Join(tmpDir, "escape.txt")); err == nil {
		t.Errorf("escape.txt should never have been created outside targetDir")
	}

	t.Run("CreateFSDirHandler rejects traversal and GET method", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"parentPath": targetDir,
			"dirName":    "../escape-dir",
		})
		req := httptest.NewRequest(http.MethodPost, "/api/fs/create-dir", bytes.NewReader(body))
		w := httptest.NewRecorder()
		api.CreateFSDirHandler(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("expected 400 for dir traversal, got %d", w.Code)
		}

		reqGet := httptest.NewRequest(http.MethodGet, "/api/fs/write-stack", nil)
		wGet := httptest.NewRecorder()
		api.WriteStackToDiskHandler(wGet, reqGet)
		if wGet.Code != http.StatusMethodNotAllowed {
			t.Errorf("expected 405 for GET on write-stack, got %d", wGet.Code)
		}
	})
}

func TestCheckHostPorts(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to open test listener: %v", err)
	}
	occupiedPort := ln.Addr().(*net.TCPAddr).Port

	results := services.CheckHostPorts([]int{occupiedPort})
	if len(results) != 1 {
		_ = ln.Close()
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if !results[0].InUse {
		_ = ln.Close()
		t.Errorf("expected port %d to be reported in use", occupiedPort)
	}
	if results[0].SuggestedPort == 0 || results[0].SuggestedPort == occupiedPort {
		_ = ln.Close()
		t.Errorf("expected valid suggestedPort != %d, got %d", occupiedPort, results[0].SuggestedPort)
	}

	_ = ln.Close()

	afterClose := services.CheckHostPorts([]int{occupiedPort})
	if len(afterClose) != 1 || afterClose[0].InUse {
		t.Errorf("expected port %d to be available after closing listener", occupiedPort)
	}
}

func TestValidateAndScanImage(t *testing.T) {
	invalidImages := []string{
		"",
		"nginx; whoami",
		"postgres | cat /etc/passwd",
		"--privileged",
		"repo/../secret:1.0",
	}
	for _, img := range invalidImages {
		if err := services.ValidateImageName(img); err == nil {
			t.Errorf("expected ValidateImageName to reject %q", img)
		}
	}

	resLatest, err := services.ScanImageVulnerabilities("nginx:latest")
	if err != nil {
		t.Fatalf("ScanImageVulnerabilities failed for nginx:latest: %v", err)
	}
	if len(resLatest.Warnings) == 0 {
		t.Errorf("expected hygiene warnings for nginx:latest")
	}

	resLegacy, err := services.ScanImageVulnerabilities("node:14")
	if err != nil {
		t.Fatalf("ScanImageVulnerabilities failed for node:14: %v", err)
	}
	foundEOL := false
	for _, w := range resLegacy.Warnings {
		if strings.Contains(w, "End-Of-Life") {
			foundEOL = true
			break
		}
	}
	if !foundEOL {
		t.Errorf("expected EOL warning for node:14, got %v", resLegacy.Warnings)
	}
}
