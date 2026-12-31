// Package config loads application settings from APP_* environment variables (and .env locally).
package config

import (
	"fmt"
	"log"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/crypto"
)

const (
	EnvLocal       = "local"
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

type Config struct {
	Server   ServerConfig   `envPrefix:"SERVER_"`
	Postgres PostgresConfig `envPrefix:"POSTGRES_"`
	Auth     AuthConfig     `envPrefix:"AUTH_"`
	Keys     KeysConfig     `envPrefix:"KEYS_"`
	Mailer   MailerConfig   `envPrefix:"MAILER_"`
	Options  Options        `envPrefix:"OPTIONS_"`
}

type ServerConfig struct {
	Port              int           `env:"PORT" envDefault:"8080"`
	Env               string        `env:"ENV" envDefault:"local"`
	Name              string        `env:"NAME" envDefault:"eneba-marketplace"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT" envDefault:"5s"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" envDefault:"5s"`
	WriteTimeout      time.Duration `env:"WRITE_TIMEOUT" envDefault:"10s"`
	IdleTimeout       time.Duration `env:"IDLE_TIMEOUT" envDefault:"60s"`
	CORSOrigins       []string      `env:"CORS_ORIGINS" envSeparator:","`
	TrustedProxies    []string      `env:"TRUSTED_PROXIES" envSeparator:","`
}

type PostgresConfig struct {
	DSN                   string        `env:"DSN"`
	MaxConnections        int32         `env:"MAX_CONNECTIONS" envDefault:"10"`
	MinConnections        int32         `env:"MIN_CONNECTIONS" envDefault:"2"`
	MaxConnectionLifetime time.Duration `env:"MAX_CONNECTION_LIFETIME" envDefault:"1h"`
	MaxConnectionIdleTime time.Duration `env:"MAX_CONNECTION_IDLE_TIME" envDefault:"30m"`
	HealthCheckPeriod     time.Duration `env:"HEALTH_CHECK_PERIOD" envDefault:"1m"`
}

type AuthConfig struct {
	OTPSecret  string        `env:"OTP_SECRET"`
	SessionTTL time.Duration `env:"SESSION_TTL" envDefault:"720h"`
}

type KeysConfig struct {
	EncryptionKey string `env:"ENCRYPTION_KEY"`
}

type MailerConfig struct {
	APIKey string `env:"API_KEY"`
	From   string `env:"FROM"`
	Secret string `env:"SECRET"`
}

type Options struct {
	BaseURL     string `env:"BASE_URL" envDefault:"http://localhost:8080"`
	FrontendURL string `env:"FRONTEND_URL" envDefault:"http://localhost:5173"`
}

func MustLoad() *Config {
	_ = godotenv.Load()

	var cfg Config
	if err := env.ParseWithOptions(&cfg, env.Options{Prefix: "APP_"}); err != nil {
		log.Fatalf("config: parse env: %v", err)
	}

	cfg.Options.BaseURL = strings.TrimRight(cfg.Options.BaseURL, "/")
	cfg.Options.FrontendURL = strings.TrimRight(cfg.Options.FrontendURL, "/")
	if !slices.Contains(cfg.Server.CORSOrigins, cfg.Options.FrontendURL) {
		cfg.Server.CORSOrigins = append(cfg.Server.CORSOrigins, cfg.Options.FrontendURL)
	}

	if err := validate(&cfg); err != nil {
		log.Fatalf("config: %v", err)
	}
	return &cfg
}

func validate(cfg *Config) error {
	switch cfg.Server.Env {
	case EnvLocal, EnvDevelopment, EnvProduction:
	default:
		return fmt.Errorf("APP_SERVER_ENV must be local, development or production, got %q", cfg.Server.Env)
	}

	if cfg.Postgres.DSN == "" {
		return fmt.Errorf("APP_POSTGRES_DSN is required")
	}

	if _, err := crypto.New(cfg.Keys.EncryptionKey); err != nil {
		return fmt.Errorf("APP_KEYS_ENCRYPTION_KEY: %w", err)
	}

	for _, cidr := range cfg.Server.TrustedProxies {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return fmt.Errorf("APP_SERVER_TRUSTED_PROXIES: %q is not a CIDR", cidr)
		}
	}

	if cfg.Server.Env != EnvProduction {
		return nil
	}

	secrets := map[string]string{
		"APP_AUTH_OTP_SECRET": cfg.Auth.OTPSecret,
		"APP_MAILER_SECRET":   cfg.Mailer.Secret,
	}
	for name, value := range secrets {
		if len(value) < 32 {
			return fmt.Errorf("%s must be at least 32 chars in production (openssl rand -hex 32)", name)
		}
	}

	if strings.Contains(cfg.Options.FrontendURL, "localhost") {
		return fmt.Errorf("APP_OPTIONS_FRONTEND_URL must be the public frontend URL in production, got %q", cfg.Options.FrontendURL)
	}

	if cfg.Mailer.APIKey == "" || cfg.Mailer.From == "" {
		return fmt.Errorf("APP_MAILER_API_KEY and APP_MAILER_FROM are required in production")
	}

	return nil
}
