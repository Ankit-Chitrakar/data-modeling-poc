package config

import (
	"fmt"
	"os"
)

// Config holds all runtime configuration, populated from environment variables.
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	CSV      CSVConfig
	BigQuery BigQueryConfig
}

type ServerConfig struct {
	Host string
	Port string
}

// DatabaseConfig is the control-plane Postgres (stores connections, models, mappings).
type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

// CSVConfig is the base directory CSV source connections are restricted to.
type CSVConfig struct {
	BaseDir string
}

// BigQueryConfig holds Google OAuth app credentials for the BigQuery connector.
// Set these via environment variables — never hard-code client secrets.
type BigQueryConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string // must match the URI registered in Google Cloud Console
	FrontendURL  string // where to redirect the browser after OAuth
}

// GetDSN builds a pgx-compatible connection string for the control-plane DB.
func (d DatabaseConfig) GetDSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s",
		d.User, d.Password, d.Host, d.Port, d.DBName, d.SSLMode,
	)
}

// LoadConfig reads configuration from the environment, applying sane defaults.
func LoadConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Host: getEnv("SERVER_HOST", "0.0.0.0"),
			Port: getEnv("SERVER_PORT", "8080"),
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "cdp"),
			Password: getEnv("DB_PASSWORD", "cdp"),
			DBName:   getEnv("DB_NAME", "cdp"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		CSV: CSVConfig{
			BaseDir: getEnv("CSV_BASE_DIR", "/data/csv"),
		},
		BigQuery: BigQueryConfig{
			ClientID:     getEnv("BQ_CLIENT_ID", ""),
			ClientSecret: getEnv("BQ_CLIENT_SECRET", ""),
			RedirectURI:  getEnv("BQ_REDIRECT_URI", "http://localhost:8081/api/v1/oauth/bigquery/callback"),
			FrontendURL:  getEnv("FRONTEND_URL", "http://localhost:3000"),
		},
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
