package models

import "time"

type Monitor struct {
	ID              int64     `json:"id"`
	URL             string    `json:"url"`
	IntervalSeconds int       `json:"interval_seconds"`
	CreatedAt       time.Time `json:"created_at"`
}

type CheckResult struct {
	ID           int64     `json:"id"`
	MonitorID    int64     `json:"monitor_id"`
	CheckedAt    time.Time `json:"checked_at"`
	StatusCode   *int      `json:"status_code"` // null when no response (timeout, DNS failure, etc.)
	LatencyMS    int       `json:"latency_ms"`
	Success      bool      `json:"success"`
	ErrorMessage string    `json:"error_message"`
}

// AlertRule types.
const (
	AlertTypeLatencyAboveMS      = "latency_above_ms"
	AlertTypeConsecutiveFailures = "consecutive_failures"
)

type AlertRule struct {
	ID            int64      `json:"id"`
	MonitorID     int64      `json:"monitor_id"`
	MonitorURL    string     `json:"monitor_url,omitempty"`
	Type          string     `json:"type"`
	Threshold     int        `json:"threshold"`
	IsFiring      bool       `json:"is_firing"`
	LastValue     *int       `json:"last_value"` // latency (ms) or consecutive-failure count at last evaluation
	TriggeredAt   *time.Time `json:"triggered_at"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	CreatedAt     time.Time  `json:"created_at"`
}
