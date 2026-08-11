package main

import (
	"context"
	"database/sql"
	"log"

	"github.com/ntrehan/url-monitor/internal/models"
)

// consecutiveFailureStreakCap bounds how far back we look when counting a
// consecutive-failure streak, so a monitor that's been down for a very long
// time doesn't turn this into an unbounded scan.
const consecutiveFailureStreakCap = 500

// evaluateAlerts checks every alert rule for a monitor against the check
// that was just recorded and updates each rule's firing state and value.
func evaluateAlerts(db *sql.DB, monitorID int64, latencyMS int) {
	rows, err := db.QueryContext(context.Background(),
		`SELECT id, type, threshold FROM alert_rules WHERE monitor_id = $1`,
		monitorID,
	)
	if err != nil {
		log.Printf("load alert rules monitor_id=%d: %v", monitorID, err)
		return
	}

	type rule struct {
		id        int64
		ruleType  string
		threshold int
	}
	var rules []rule
	for rows.Next() {
		var r rule
		if err := rows.Scan(&r.id, &r.ruleType, &r.threshold); err != nil {
			log.Printf("scan alert rule: %v", err)
			rows.Close()
			return
		}
		rules = append(rules, r)
	}
	rows.Close()

	for _, r := range rules {
		var firing bool
		var value int
		switch r.ruleType {
		case models.AlertTypeLatencyAboveMS:
			value = latencyMS
			firing = value > r.threshold
		case models.AlertTypeConsecutiveFailures:
			value = consecutiveFailureStreak(db, monitorID)
			firing = value >= r.threshold
		}
		updateAlertState(db, r.id, firing, value)
	}
}

// consecutiveFailureStreak counts how many of the most recent checks for a
// monitor failed in a row, most recent first, stopping at the first success.
func consecutiveFailureStreak(db *sql.DB, monitorID int64) int {
	rows, err := db.QueryContext(context.Background(),
		`SELECT success FROM check_results WHERE monitor_id = $1 ORDER BY checked_at DESC LIMIT $2`,
		monitorID, consecutiveFailureStreakCap,
	)
	if err != nil {
		log.Printf("load recent results monitor_id=%d: %v", monitorID, err)
		return 0
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var success bool
		if err := rows.Scan(&success); err != nil {
			log.Printf("scan check result: %v", err)
			return count
		}
		if success {
			break
		}
		count++
	}
	return count
}

func updateAlertState(db *sql.DB, ruleID int64, firing bool, value int) {
	var wasFiring bool
	if err := db.QueryRowContext(context.Background(),
		`SELECT is_firing FROM alert_rules WHERE id = $1`, ruleID,
	).Scan(&wasFiring); err != nil {
		log.Printf("load alert rule state id=%d: %v", ruleID, err)
		return
	}

	var err error
	switch {
	case firing && !wasFiring:
		_, err = db.ExecContext(context.Background(),
			`UPDATE alert_rules SET is_firing = true, last_value = $2, triggered_at = now(), last_checked_at = now() WHERE id = $1`,
			ruleID, value)
	case !firing:
		_, err = db.ExecContext(context.Background(),
			`UPDATE alert_rules SET is_firing = false, last_value = $2, triggered_at = NULL, last_checked_at = now() WHERE id = $1`,
			ruleID, value)
	default:
		_, err = db.ExecContext(context.Background(),
			`UPDATE alert_rules SET last_value = $2, last_checked_at = now() WHERE id = $1`,
			ruleID, value)
	}
	if err != nil {
		log.Printf("update alert rule state id=%d: %v", ruleID, err)
	}
}
