package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	ServerHost     string
	ServerPort     string
	Prefork        bool
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	CORSOrigins    []string
	DBHost         string
	DBPort         string
	DBUser         string
	DBPassword     string
	DBName         string
	DBSSLMode      string
	JWTSecret      string
	JWTExpireHours int
}

// Load reads configuration from environment variables with safe defaults.
func Load() *Config {
	return &Config{
		ServerHost:     getEnv("SERVER_HOST", "0.0.0.0"),
		ServerPort:     getEnv("SERVER_PORT", "8080"),
		Prefork:        getBoolEnv("PREFORK", false),
		ReadTimeout:    time.Duration(getIntEnv("READ_TIMEOUT", 15)) * time.Second,
		WriteTimeout:   time.Duration(getIntEnv("WRITE_TIMEOUT", 15)) * time.Second,
		CORSOrigins:    getCORSOrigins(),
		DBHost:         getEnv("DB_HOST", "localhost"),
		DBPort:         getEnv("DB_PORT", "5432"),
		DBUser:         getEnv("DB_USER", ""),
		DBPassword:     getEnv("DB_PASS", ""),
		DBName:         getEnv("DB_NAME", "maternalcare"),
		DBSSLMode:      getEnv("DB_SSLMODE", "disable"),
		JWTSecret:      getEnv("JWT_SECRET", "maternalcare-secret-change-in-production"),
		JWTExpireHours: getIntEnv("JWT_EXPIRE_HOURS", 24),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		if n, err := strconv.Atoi(value); err == nil {
			return n
		}
	}
	return fallback
}

func getBoolEnv(key string, fallback bool) bool {
	if value := os.Getenv(key); value != "" {
		b, err := strconv.ParseBool(value)
		if err == nil {
			return b
		}
	}
	return fallback
}

func getCORSOrigins() []string {
	var origins []string
	list := os.Getenv("CORS_ORIGINS")
	if list != "" {
		for _, o := range splitCSV(list) {
			o = trimSpace(o)
			if o != "" {
				origins = append(origins, o)
			}
		}
	}
	if len(origins) == 0 {
		origins = append(origins, "*")
	}
	return origins
}

func splitCSV(s string) []string {
	var parts []string
	start := 0
	for i, c := range s {
		if c == ',' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

func trimSpace(s string) string {
	result := make([]byte, 0, len(s))
	for _, c := range s {
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			result = append(result, byte(c))
		}
	}
	return string(result)
}
