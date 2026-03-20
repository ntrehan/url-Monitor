package main

import (
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ntrehan/url-monitor/internal/config"
	"github.com/ntrehan/url-monitor/internal/db"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer database.Close()
	log.Println("connected to database")

	client := &http.Client{
		Timeout: time.Duration(cfg.HTTPTimeout) * time.Second,
	}

	interval := time.Duration(cfg.WorkerInterval) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	// Expose /metrics on a dedicated port (separate from the main API).
	go func() {
		mux := http.NewServeMux()
		mux.Handle("/metrics", promhttp.Handler())
		log.Printf("worker metrics listening on :%s", cfg.WorkerMetricsPort)
		if err := http.ListenAndServe(":"+cfg.WorkerMetricsPort, mux); err != nil {
			log.Fatalf("worker metrics server: %v", err)
		}
	}()

	log.Printf("worker started, interval=%s timeout=%ds", interval, cfg.HTTPTimeout)

	for {
		select {
		case <-ticker.C:
			runChecks(database, client)
		case <-quit:
			log.Println("worker shutting down")
			return
		}
	}
}
