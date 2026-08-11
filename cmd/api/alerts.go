package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/ntrehan/url-monitor/internal/models"
)

func isValidAlertType(t string) bool {
	return t == models.AlertTypeLatencyAboveMS || t == models.AlertTypeConsecutiveFailures
}

func createAlertRule(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		monitorID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid monitor id", http.StatusBadRequest)
			return
		}

		var req struct {
			Type      string `json:"type"`
			Threshold int    `json:"threshold"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if !isValidAlertType(req.Type) {
			http.Error(w, "type must be 'latency_above_ms' or 'consecutive_failures'", http.StatusBadRequest)
			return
		}
		if req.Threshold <= 0 {
			http.Error(w, "threshold must be > 0", http.StatusBadRequest)
			return
		}

		var a models.AlertRule
		err = db.QueryRowContext(r.Context(),
			`INSERT INTO alert_rules (monitor_id, type, threshold)
			 VALUES ($1, $2, $3)
			 RETURNING id, monitor_id, type, threshold, is_firing, last_value, triggered_at, last_checked_at, created_at`,
			monitorID, req.Type, req.Threshold,
		).Scan(&a.ID, &a.MonitorID, &a.Type, &a.Threshold, &a.IsFiring, &a.LastValue, &a.TriggeredAt, &a.LastCheckedAt, &a.CreatedAt)
		if err != nil {
			log.Printf("insert alert rule: %v", err)
			http.Error(w, "internal server error (monitor may not exist)", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(a)
	}
}

func listAlertRulesForMonitor(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		monitorID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid monitor id", http.StatusBadRequest)
			return
		}

		rows, err := db.QueryContext(r.Context(),
			`SELECT id, monitor_id, type, threshold, is_firing, last_value, triggered_at, last_checked_at, created_at
			 FROM alert_rules
			 WHERE monitor_id = $1
			 ORDER BY id ASC`,
			monitorID,
		)
		if err != nil {
			log.Printf("list alert rules: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		rules := []models.AlertRule{}
		for rows.Next() {
			var a models.AlertRule
			if err := rows.Scan(&a.ID, &a.MonitorID, &a.Type, &a.Threshold, &a.IsFiring, &a.LastValue, &a.TriggeredAt, &a.LastCheckedAt, &a.CreatedAt); err != nil {
				log.Printf("scan alert rule: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			rules = append(rules, a)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rules)
	}
}

// listAllAlertRules returns every alert rule across all monitors, joined with
// the monitor's URL, for a dashboard-wide alerts overview.
func listAllAlertRules(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.QueryContext(r.Context(),
			`SELECT ar.id, ar.monitor_id, m.url, ar.type, ar.threshold, ar.is_firing, ar.last_value, ar.triggered_at, ar.last_checked_at, ar.created_at
			 FROM alert_rules ar
			 JOIN monitors m ON m.id = ar.monitor_id
			 ORDER BY ar.is_firing DESC, ar.id ASC`,
		)
		if err != nil {
			log.Printf("list all alert rules: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		rules := []models.AlertRule{}
		for rows.Next() {
			var a models.AlertRule
			if err := rows.Scan(&a.ID, &a.MonitorID, &a.MonitorURL, &a.Type, &a.Threshold, &a.IsFiring, &a.LastValue, &a.TriggeredAt, &a.LastCheckedAt, &a.CreatedAt); err != nil {
				log.Printf("scan alert rule: %v", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			rules = append(rules, a)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rules)
	}
}

func deleteAlertRule(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "invalid alert id", http.StatusBadRequest)
			return
		}

		res, err := db.ExecContext(r.Context(), `DELETE FROM alert_rules WHERE id = $1`, id)
		if err != nil {
			log.Printf("delete alert rule: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			http.Error(w, "alert rule not found", http.StatusNotFound)
			return
		}

		w.WriteHeader(http.StatusNoContent)
	}
}
