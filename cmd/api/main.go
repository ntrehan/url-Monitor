package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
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

// webdist holds the built React app (see web/, built via `npm run build`,
// output configured to land here so it can be embedded into the binary).
//
//go:embed all:webdist
var webDistFS embed.FS

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer database.Close()
	log.Println("connected to database")

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"service": "url-monitor-api", "status": "running"})
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	webAssets, err := fs.Sub(webDistFS, "webdist")
	if err != nil {
		log.Fatalf("mount web assets: %v", err)
	}
	mux.HandleFunc("GET /ui", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ui/", http.StatusFound)
	})
	mux.Handle("GET /ui/", http.StripPrefix("/ui/", http.FileServer(http.FS(webAssets))))

	mux.Handle("GET /metrics", promhttp.Handler())

	auth := requireAPIKey(cfg.APIKey)
	mux.Handle("POST /monitors", instrument("/monitors", auth(createMonitor(database))))
	mux.Handle("GET /monitors", instrument("/monitors", auth(listMonitors(database))))
	mux.Handle("GET /monitors/{id}/results", instrument("/monitors/{id}/results", auth(getCheckResults(database))))
	mux.Handle("POST /monitors/{id}/alerts", instrument("/monitors/{id}/alerts", auth(createAlertRule(database))))
	mux.Handle("GET /monitors/{id}/alerts", instrument("/monitors/{id}/alerts", auth(listAlertRulesForMonitor(database))))
	mux.Handle("GET /alerts", instrument("/alerts", auth(listAllAlertRules(database))))
	mux.Handle("DELETE /alerts/{id}", instrument("/alerts/{id}", auth(deleteAlertRule(database))))

	srv := &http.Server{
		Addr:    ":" + cfg.APIPort,
		Handler: mux,
	}

	go func() {
		log.Printf("api listening on :%s", cfg.APIPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown failed: %v", err)
	}
	log.Println("stopped")
}
