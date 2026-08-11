package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/ntrehan/url-monitor/internal/models"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	workerChecksTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "url_monitor_worker_checks_total",
		Help: "Total number of URL checks performed",
	})

	workerChecksFailed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "url_monitor_worker_checks_failed_total",
		Help: "Total number of URL checks that failed",
	})

	workerCheckDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "url_monitor_worker_check_duration_seconds",
		Help:    "Duration of individual URL checks in seconds",
		Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	})
)

func runChecks(db *sql.DB, client *http.Client) {
	rows, err := db.QueryContext(context.Background(),
		`SELECT id, url FROM monitors ORDER BY id ASC`,
	)
	if err != nil {
		log.Printf("load monitors: %v", err)
		return
	}
	defer rows.Close()

	var monitors []models.Monitor
	for rows.Next() {
		var m models.Monitor
		if err := rows.Scan(&m.ID, &m.URL); err != nil {
			log.Printf("scan monitor: %v", err)
			return
		}
		monitors = append(monitors, m)
	}
	if err := rows.Err(); err != nil {
		log.Printf("rows error: %v", err)
		return
	}

	log.Printf("checking %d monitors", len(monitors))
	for _, m := range monitors {
		checkURL(db, client, m)
	}
}

func checkURL(db *sql.DB, client *http.Client, m models.Monitor) {
	start := time.Now()
	resp, err := client.Get(m.URL)
	elapsed := time.Since(start)
	latencyMS := int(elapsed.Milliseconds())

	var statusCode *int
	var success bool
	var errMsg string

	if err != nil {
		success = false
		errMsg = err.Error()
	} else {
		resp.Body.Close()
		code := resp.StatusCode
		statusCode = &code
		success = code >= 200 && code < 400
	}

	workerChecksTotal.Inc()
	workerCheckDuration.Observe(elapsed.Seconds())
	if !success {
		workerChecksFailed.Inc()
	}

	_, dbErr := db.ExecContext(context.Background(),
		`INSERT INTO check_results (monitor_id, status_code, latency_ms, success, error_message)
		 VALUES ($1, $2, $3, $4, $5)`,
		m.ID, statusCode, latencyMS, success, errMsg,
	)
	if dbErr != nil {
		log.Printf("insert check_result monitor_id=%d: %v", m.ID, dbErr)
		return
	}

	evaluateAlerts(db, m.ID, latencyMS)

	statusStr := "null"
	if statusCode != nil {
		statusStr = fmt.Sprintf("%d", *statusCode)
	}
	log.Printf("checked id=%d url=%s status=%s latency=%dms success=%v err=%q",
		m.ID, m.URL, statusStr, latencyMS, success, errMsg)
}
