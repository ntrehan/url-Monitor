package config

import (
	"os"
	"strconv"
)

type Config struct {
	APIPort           string
	APIKey            string // if empty, auth is disabled
	DatabaseDSN       string
	WorkerInterval    int // seconds
	HTTPTimeout       int // seconds
	WorkerMetricsPort string
}

func Load() Config {
	return Config{
		APIPort:           getEnv("API_PORT", "8080"),
		APIKey:            getEnv("API_KEY", ""),
		DatabaseDSN:       getEnv("DATABASE_DSN", "postgres://postgres:postgres@localhost:5432/urlmonitor?sslmode=disable"),
		WorkerInterval:    getEnvInt("WORKER_INTERVAL_SECONDS", 30),
		HTTPTimeout:       getEnvInt("HTTP_TIMEOUT_SECONDS", 10),
		WorkerMetricsPort: getEnv("WORKER_METRICS_PORT", "9091"),
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
