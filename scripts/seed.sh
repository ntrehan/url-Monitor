#!/bin/bash
set -e

API="${API_URL:-http://localhost:8080}"

echo "Seeding monitors against $API ..."

# Fast, always succeeds
curl -sf -X POST "$API/monitors" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://example.com","interval_seconds":30}'
echo

# Slow response (~1s) — useful for latency panels
curl -sf -X POST "$API/monitors" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://httpstat.us/200?sleep=1000","interval_seconds":30}'
echo

# Always returns 503 — shows up as a failure in worker metrics
curl -sf -X POST "$API/monitors" \
  -H "Content-Type: application/json" \
  -d '{"url":"https://httpstat.us/503","interval_seconds":30}'
echo

echo "Done. Run: curl -s http://localhost:8080/monitors | jq"
