package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	loadDotEnv()
	cfg := LoadConfig()
	if err := os.MkdirAll(cfg.FifoDir, 0o755); err != nil {
		log.Fatalf("failed to create fifo dir: %v", err)
	}
	if err := os.MkdirAll(cfg.RunDir, 0o755); err != nil {
		log.Fatalf("failed to create run dir: %v", err)
	}

	hub := NewHub()
	mgr := NewManager(cfg, hub)
	server := NewServer(cfg, mgr, hub)

	httpServer := &http.Server{
		Addr:    cfg.ApiAddr,
		Handler: server.Routes(),
	}

	go func() {
		log.Printf("API listening on %s", cfg.ApiAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	mgr.StopAll()
	_ = httpServer.Close()
}
