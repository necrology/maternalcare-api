package config

import (
	"os"
	"time"
)

// Config holds application configuration loaded from environment variables or .env file
type Config struct {
	ServerHost    string
	ServerPort    string
	ReadTimeout   time.Duration
	WriteTimeout  time.Duration
	Prefork       bool
	CORSOrigins   []string
	DBHost        string
	DBPort        string
	DBUser        string
	DBPassword    string
	DBName        string
	DBSSLMode     string
	JWTSecret     string
	JWTExpiryHours int
}

// Load reads configuration from environment variables and returns a Config instance.
func Load() Config {
	return Config{
		ServerHost:     envOr("SERVER_HOST", "0.0.0.0"),
		ServerPort:     envOr("SERVER_PORT", "8080"),
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   15 * time.Second,
		Prefork:        false,
		CORSOrigins:    []string{"*"},
		DBHost:         envOr("DB_HOST", "localhost"),
		DBPort:         envOr("DB_PORT", "5432"),
		DBUser:         envOr("DB_USER", "postgres"),
		DBPassword:     envOr("DB_PASSWORD", ""),
		DBName:         envOr("DB_NAME", "maternalcare"),
		DBSSLMode:      envOr("DB_SSLMODE", "disable"),
		JWTSecret:      envOr("JWT_SECRET", "change-me-in-production-use-random-32-chars"),
		JWTExpiryHours: 24,
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
