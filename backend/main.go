package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"dockcraft-backend/api"
	"dockcraft-backend/services"
)

func main() {
	host := os.Getenv("HOST")
	if host == "" {
		host = "127.0.0.1"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Initialize local storage directory
	userHome, _ := os.UserHomeDir()
	dataDir := filepath.Join(userHome, ".dockcraft")
	if _, err := services.InitStorage(dataDir); err != nil {
		log.Fatalf("Failed to initialize storage: %v", err)
	}

	// Initialize Docker workspace directory
	workspaceDir := filepath.Join(dataDir, "workspace")
	if _, err := services.InitDockerEngine(workspaceDir); err != nil {
		log.Fatalf("Failed to initialize Docker engine: %v", err)
	}

	router := api.SetupRouter()
	addr := host + ":" + port

	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	fmt.Println("==================================================")
	fmt.Println("  🚀 DockCraft Go Backend Engine running on " + addr)
	fmt.Println("  📍 REST API:     http://" + addr + "/api/health")
	fmt.Println("  📍 WebSocket WS: ws://" + addr + "/ws/logs")
	fmt.Println("==================================================")

	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server stopped: %v", err)
	}
}
