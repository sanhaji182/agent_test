// Package config memuat konfigurasi aplikasi dari environment variables
package config

import (
	"os"
	"strings"
)

// Config menyimpan semua konfigurasi yang dibutuhkan aplikasi
type Config struct {
	Mode             string // "lite" atau "full" (default: lite jika DATABASE_URL kosong)
	AppPort          string // Port HTTP server (default: 8080)
	APIKey           string // API key untuk autentikasi (kosong = tanpa auth)
	DatabaseURL      string // URL koneksi PostgreSQL (opsional di mode lite)
	RedisURL         string // Alamat Redis untuk job queue
	AnthropicAPIKey  string // API key Anthropic untuk LLM
	LLMModel         string // Model LLM yang digunakan (default: claude-sonnet-4-5)
	SteelAPIURL      string // URL Steel Browser API
	SteelAPIKey      string // API key Steel Browser (opsional)
	SteelMaxSessions int    // Maksimal sesi browser bersamaan
	LangGraphURL     string // URL LangGraph sidecar
	MaxFixAttempts   int    // Maksimal percobaan fix test gagal
	TimeoutSeconds   int    // Timeout eksekusi test (detik)
	ScreenshotsPath  string // Direktori penyimpanan screenshot
	ReportsPath      string // Direktori penyimpanan laporan HTML
	SpecsDir         string // Direktori spec YAML/JSON (default: ./specs)
	ArtifactsDir     string // Direktori artifact/run history lite (default: ./data/runs)
	ChromePath       string // Path eksplisit Google Chrome lokal (opsional)
	Headless         bool   // Headless browser default (default: true)
}

// Load membaca konfigurasi dari environment variables dengan nilai default
func Load() *Config {
	dbURL := os.Getenv("DATABASE_URL")
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("GOTEST_MODE")))
	if mode == "" {
		if dbURL == "" {
			mode = "lite"
		} else {
			mode = "full"
		}
	}
	headless := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("GOTEST_HEADLESS"))); v == "false" || v == "0" {
		headless = false
	}

	return &Config{
		Mode:             mode,
		AppPort:          getEnv("APP_PORT", "8080"),
		APIKey:           getEnv("API_KEY", ""),
		DatabaseURL:      dbURL,
		RedisURL:         getEnv("REDIS_URL", "localhost:6379"),
		AnthropicAPIKey:  getEnv("ANTHROPIC_API_KEY", ""),
		LLMModel:         getEnv("LLM_MODEL", "claude-sonnet-4-5"),
		SteelAPIURL:      getEnv("STEEL_API_URL", "http://localhost:3000"),
		SteelAPIKey:      getEnv("STEEL_API_KEY", ""),
		SteelMaxSessions: 10,
		LangGraphURL:     getEnv("LANGGRAPH_URL", "http://localhost:8000"),
		MaxFixAttempts:   3,
		TimeoutSeconds:   300,
		ScreenshotsPath:  getEnv("SCREENSHOTS_PATH", "./data/screenshots"),
		ReportsPath:      getEnv("REPORTS_PATH", "./data/reports"),
		SpecsDir:         getEnv("SPECS_DIR", "./specs"),
		ArtifactsDir:     getEnv("ARTIFACTS_PATH", "./data/runs"),
		ChromePath:       getEnv("GOTEST_CHROME_PATH", ""),
		Headless:         headless,
	}
}

// getEnv membaca env var, gunakan fallback jika kosong
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
