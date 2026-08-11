package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/ntrehan/url-monitor/internal/models"
)

func createMonitor(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL             string `json:"url"`
			IntervalSeconds int    `json:"interval_seconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if req.URL == "" {
			http.Error(w, "url is required", http.StatusBadRequest)
			return
		}
		u, err := url.ParseRequestURI(req.URL)
		if err != nil || u.Host == "" {
			http.Error(w, "url must be a valid absolute URL", http.StatusBadRequest)
			return
		}
		if req.IntervalSeconds <= 0 {
			http.Error(w, "interval_seconds must be > 0", http.StatusBadRequest)
			return
		}

		var m models.Monitor
		err = db.QueryRowContext(r.Context(),
			`INSERT INTO monitors (url, interval_seconds)
			 VALUES ($1, $2)
			 RETURNING id, url, interval_seconds, created_at`,
			req.URL, req.IntervalSeconds,
		).Scan(&m.ID, &m.URL, &m.IntervalSeconds, &m.CreatedAt)
		if err != nil {
			log.Printf("insert monitor: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(m)
	}
}

func listMonitors(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(),
			`SELECT id, url, interval_seconds, created_at
			 FROM monitors
			 ORDER BY id ASC`,
		)
		if err != nil {
			log.Printf("list monitors: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		monitors := []models.Monitor{}
		for rows.Next() {
			var m models.Monitor
			if err := rows.Scan(&m.ID, &m.URL, &m.IntervalSeconds, &m.CreatedAt); err != nil {
				log.Printf("scan monitor: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			monitors = append(monitors, m)
		}
		if err := rows.Err(); err != nil {
			log.Printf("rows error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(monitors)
	}
}

func getCheckResults(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		monitorID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid monitor id", http.StatusBadRequest)
			return
		}

		limit := 20
		if l := r.URL.Query().Get("limit"); l != "" {
			n, err := strconv.Atoi(l)
			if err != nil || n <= 0 {
				http.Error(w, "limit must be a positive integer", http.StatusBadRequest)
				return
			}
			if n > 2000 {
				n = 2000
			}
			limit = n
		}

		// since selects a time window (e.g. "15m", "1h", "24h") instead of a
		// fixed count. limit still applies as a safety cap within that window.
		query := `SELECT id, monitor_id, checked_at, status_code, latency_ms, success, error_message
			 FROM check_results
			 WHERE monitor_id = $1`
		args := []any{monitorID}

		if s := r.URL.Query().Get("since"); s != "" {
			d, err := time.ParseDuration(s)
			if err != nil || d <= 0 {
				http.Error(w, "since must be a valid positive duration (e.g. 15m, 1h, 24h)", http.StatusBadRequest)
				return
			}
			query += ` AND checked_at >= $2 ORDER BY checked_at DESC LIMIT $3`
			args = append(args, time.Now().Add(-d), limit)
		} else {
			query += ` ORDER BY checked_at DESC LIMIT $2`
			args = append(args, limit)
		}

		rows, err := db.QueryContext(r.Context(), query, args...)
		if err != nil {
			log.Printf("list check results: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		results := []models.CheckResult{}
		for rows.Next() {
			var cr models.CheckResult
			if err := rows.Scan(&cr.ID, &cr.MonitorID, &cr.CheckedAt, &cr.StatusCode, &cr.LatencyMS, &cr.Success, &cr.ErrorMessage); err != nil {
				log.Printf("scan check result: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			results = append(results, cr)
		}
		if err := rows.Err(); err != nil {
			log.Printf("rows error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(results)
	}
}
