package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

// requireAPIKey returns middleware that checks the X-API-Key header against
// the configured key. If apiKey is empty, auth is disabled (local dev default).
func requireAPIKey(apiKey string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if apiKey == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := r.Header.Get("X-API-Key")
			if subtle.ConstantTimeCompare([]byte(got), []byte(apiKey)) != 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"error": "missing or invalid API key"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
