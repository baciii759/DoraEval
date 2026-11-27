package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	Port          string
	StorageMode   string // "local" (SQLite + in-mem worker) or "enterprise" (PG + ClickHouse + Redis)
	SQLitePath    string
	PostgresDSN   string
	ClickHouseDSN string
	RedisAddr     string
	JudgeBaseURL  string
	JudgeAPIKey   string
	JudgeModel    string
}

func Load() *Config {
	dataDir := getEnv("DATA_DIR", "./data")
	_ = os.MkdirAll(dataDir, 0o755)
	return &Config{
		Port:          getEnv("PORT", "8080"),
		StorageMode:   getEnv("STORAGE_MODE", "local"),
		SQLitePath:    getEnv("SQLITE_PATH", filepath.Join(dataDir, "doraeval.db")),
		PostgresDSN:   getEnv("POSTGRES_DSN", "postgres://agenteval:agenteval@localhost:5432/agenteval?sslmode=disable"),
		ClickHouseDSN: getEnv("CLICKHOUSE_DSN", "clickhouse://default:@localhost:9000/agenteval"),
		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		JudgeBaseURL:  getEnv("JUDGE_BASE_URL", "https://api.openai.com/v1"),
		JudgeAPIKey:   getEnv("JUDGE_API_KEY", ""),
		JudgeModel:    getEnv("JUDGE_MODEL", "gpt-4o-mini"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
