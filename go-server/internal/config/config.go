package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                        string
	Env                         string
	JWTSecret                   string
	JWTExpiry                   string
	ClientURL                   string
	CookieSecure                bool
	BettingMS                   int
	RestartMS                   int
	DBHost                      string
	DBPort                      int
	DBUser                      string
	DBPassword                  string
	DBName                      string
	DarajaEnv                   string
	DarajaConsumerKey           string
	DarajaConsumerSecret        string
	DarajaShortcode             string
	DarajaPasskey               string
	DarajaCallbackURL           string
	DarajaCallbackSecret        string
	DarajaB2CShortcode          string
	DarajaB2CInitiator          string
	DarajaB2CSecurityCredential string
	DarajaB2CResultURL          string
	DarajaB2CTimeoutURL         string
	TwilioAccountSID            string
	TwilioAuthToken             string
	TwilioFromNumber            string
}

func Load() Config {
	_ = godotenv.Load("../.env")
	_ = godotenv.Load(".env")

	cfg := Config{
		Port:                        env("PORT", "4000"),
		Env:                         env("NODE_ENV", "development"),
		JWTSecret:                   env("JWT_SECRET", "ndege-dev-secret-change-me-in-production"),
		JWTExpiry:                   env("JWT_EXPIRES_IN", "7d"),
		ClientURL:                   env("CLIENT_URL", "http://localhost:5173"),
		BettingMS:                   envInt("BETTING_MS", 5000),
		RestartMS:                   envInt("RESTART_MS", 4000),
		DBHost:                      env("DB_HOST", "127.0.0.1"),
		DBPort:                      envInt("DB_PORT", 5433),
		DBUser:                      env("DB_USER", "ndege"),
		DBPassword:                  env("DB_PASSWORD", "ndege_secret"),
		DBName:                      env("DB_NAME", "ndege"),
		DarajaEnv:                   env("DARAJA_ENV", "sandbox"),
		DarajaConsumerKey:           env("DARAJA_CONSUMER_KEY", ""),
		DarajaConsumerSecret:        env("DARAJA_CONSUMER_SECRET", ""),
		DarajaShortcode:             env("DARAJA_SHORTCODE", "174379"),
		DarajaPasskey:               env("DARAJA_PASSKEY", ""),
		DarajaCallbackURL:           env("DARAJA_CALLBACK_URL", ""),
		DarajaCallbackSecret:        env("DARAJA_CALLBACK_SECRET", ""),
		DarajaB2CShortcode:          env("DARAJA_B2C_SHORTCODE", ""),
		DarajaB2CInitiator:          env("DARAJA_B2C_INITIATOR", ""),
		DarajaB2CSecurityCredential: env("DARAJA_B2C_SECURITY_CREDENTIAL", ""),
		DarajaB2CResultURL:          env("DARAJA_B2C_RESULT_URL", ""),
		DarajaB2CTimeoutURL:         env("DARAJA_B2C_TIMEOUT_URL", ""),
		TwilioAccountSID:            env("TWILIO_ACCOUNT_SID", ""),
		TwilioAuthToken:             env("TWILIO_AUTH_TOKEN", ""),
		TwilioFromNumber:            env("TWILIO_FROM_NUMBER", ""),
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
