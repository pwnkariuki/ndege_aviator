package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port         string
	Env          string
	JWTSecret    string
	JWTExpiry    string
	ClientURL    string
	CookieSecure bool
	BettingMS    int
	RestartMS    int
	DBHost       string
	DBPort       int
	DBUser       string
	DBPassword   string
	DBName       string
}

func Load() Config {
	_ = godotenv.Load("../.env")
	_ = godotenv.Load(".env")

	cfg := Config{
		Port:       env("PORT", "4000"),
		Env:        env("NODE_ENV", "development"),
		JWTSecret:  env("JWT_SECRET", "ndege-dev-secret-change-me-in-production"),
		JWTExpiry:  env("JWT_EXPIRES_IN", "7d"),
		ClientURL:  env("CLIENT_URL", "http://localhost:5173"),
		BettingMS:  envInt("BETTING_MS", 5000),
		RestartMS:  envInt("RESTART_MS", 4000),
		DBHost:     env("DB_HOST", "127.0.0.1"),
		DBPort:     envInt("DB_PORT", 5433),
		DBUser:     env("DB_USER", "ndege"),
		DBPassword: env("DB_PASSWORD", "ndege_secret"),
		DBName:     env("DB_NAME", "ndege"),
	}
	if v := os.Getenv("COOKIE_SECURE"); v != "" {
		cfg.CookieSecure = v == "true" || v == "1"
	} else {
		cfg.CookieSecure = cfg.Env == "production"
	}
	return cfg
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
