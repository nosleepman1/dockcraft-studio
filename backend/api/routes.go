package api

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"runtime/debug"
	"strings"
)

// IsAllowedOrigin verifies that a browser Origin header is from localhost/127.0.0.1
// or explicitly configured via DOCKCRAFT_ALLOWED_ORIGINS. Empty origins (CLI/tests) are allowed.
func IsAllowedOrigin(origin string) bool {
	trimmed := strings.TrimSpace(origin)
	if trimmed == "" {
		return true
	}

	if extra := os.Getenv("DOCKCRAFT_ALLOWED_ORIGINS"); extra != "" {
		for _, allowed := range strings.Split(extra, ",") {
			if strings.EqualFold(strings.TrimSpace(allowed), trimmed) {
				return true
			}
		}
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1"
}

// SetupRouter registers all HTTP routes with security and CORS support
func SetupRouter() http.Handler {
	mux := http.NewServeMux()

	// Base & System
	mux.HandleFunc("/api/health", HealthHandler)
	mux.HandleFunc("/api/system/status", SystemStatusHandler)

	// Projects
	mux.HandleFunc("/api/projects", ProjectsHandler)
	mux.HandleFunc("/api/projects/", ProjectDetailHandler)

	// Local File System Browser, Disk Injection & Auto-Discovery Scanner
	mux.HandleFunc("/api/fs/roots", GetFSRootsHandler)
	mux.HandleFunc("/api/fs/browse", BrowseFSHandler)
	mux.HandleFunc("/api/fs/create-dir", CreateFSDirHandler)
	mux.HandleFunc("/api/fs/write-stack", WriteStackToDiskHandler)
	mux.HandleFunc("/api/fs/scan-project", ScanProjectHandler)

	// Generation & Audit
	mux.HandleFunc("/api/generate/compose", GenerateComposeHandler)
	mux.HandleFunc("/api/audit", AuditHandler)

	// DevOps & Security Diagnostics
	mux.HandleFunc("/api/devops/check-ports", CheckPortsHandler)
	mux.HandleFunc("/api/devops/scan-image", ScanImageHandler)
	mux.HandleFunc("/api/devops/contexts", DockerContextsHandler)
	mux.HandleFunc("/api/devops/disk-usage", DockerDiskUsageHandler)

	// Docker Hub Search
	mux.HandleFunc("/api/hub/search", DockerHubSearchHandler)

	// Live Docker Bridge & Container Performance Stats
	mux.HandleFunc("/api/docker/deploy", DeployHandler)
	mux.HandleFunc("/api/docker/deploy-at-path", DeployAtPathHandler)
	mux.HandleFunc("/api/docker/stop", StopHandler)
	mux.HandleFunc("/api/docker/ps", DockerPSHandler)
	mux.HandleFunc("/api/docker/stats", DockerStatsHandler)
	mux.HandleFunc("/api/docker/containers", ListContainersHandler)
	mux.HandleFunc("/api/docker/container/restart", RestartContainerHandler)
	mux.HandleFunc("/api/docker/container/stop", StopContainerHandler)
	mux.HandleFunc("/api/docker/container/start", StartContainerHandler)
	mux.HandleFunc("/api/docker/container/logs", ContainerLogsHandler)

	// WebSocket Log Stream
	mux.HandleFunc("/ws/logs", HandleLogsWebSocket)

	// Wrap with Security & CORS Middleware
	return securityMiddleware(corsMiddleware(mux))
}

func securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Panic recovery
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[CRITICAL PANIC RECOVERED] %v\nStack: %s", rec, string(debug.Stack()))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"Internal server error recovered"}`))
			}
		}()

		// Security Headers
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")

		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := IsAllowedOrigin(origin)

		if origin != "" && allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")

		if r.Method == http.MethodOptions {
			if origin != "" && !allowed {
				writeError(w, http.StatusForbidden, "Origin not allowed")
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}
