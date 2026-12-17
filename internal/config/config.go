package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	Port             string
	DBHost           string
	DBPort           string
	DBUser           string
	DBPassword       string
	DBName           string
	JWTSecret        string
	JWTRefreshSecret string
	JWTExpiresHours  int
	JWTRefreshHours  int
	CORSOrigin       string
}

// Load reads .env (if present) and returns populated Config with safe defaults.
func Load() *Config {
	_ = godotenv.Load()

	return &Config{
		Port:             getEnv("PORT", "8080"),
		DBHost:           getEnv("DB_HOST", "127.0.0.1"),
		DBPort:           getEnv("DB_PORT", "3306"),
		DBUser:           getEnv("DB_USER", "root"),
		DBPassword:       getEnv("DB_PASSWORD", ""),
		DBName:           getEnv("DB_NAME", "lms_arya"),
		JWTSecret:        getEnv("JWT_SECRET", "dev-lms-jwt-secret-key-2026"),
		JWTRefreshSecret: getEnv("JWT_REFRESH_SECRET", "dev-lms-refresh-secret-key-2026"),
		JWTExpiresHours:  getEnvInt("JWT_EXPIRES_HOURS", 24),
		JWTRefreshHours:  getEnvInt("JWT_REFRESH_HOURS", 168),
		CORSOrigin:       getEnv("CORS_ORIGIN", "http://localhost:3000"),
	}
}

// ServerDSN returns the MySQL DSN without a database selected (used for CREATE DATABASE IF NOT EXISTS).
func (c *Config) ServerDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/?charset=utf8mb4&parseTime=True&loc=Local",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort)
}

// DatabaseDSN returns the MySQL DSN targeting the configured database.
func (c *Config) DatabaseDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		c.DBUser, c.DBPassword, c.DBHost, c.DBPort, c.DBName)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}
