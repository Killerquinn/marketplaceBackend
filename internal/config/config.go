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

// The values of .env.example.
const (
	exampleOTPSecret     = "local-only-not-a-secret-local-only-not-a-secret"
	exampleEncryptionKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
)

type Config struct {
	Server   ServerConfig   `envPrefix:"SERVER_"`
	Postgres PostgresConfig `envPrefix:"POSTGRES_"`
	Auth     AuthConfig     `envPrefix:"AUTH_"`
	Keys     KeysConfig     `envPrefix:"KEYS_"`
	Mailer   MailerConfig   `envPrefix:"MAILER_"`
	Options  Options        `envPrefix:"OPTIONS_"`

	// DemoMode returns signup codes and login links in the API response instead of emailing them,
	// so anyone can log in as any user. Production also needs DemoModeAllowed.
	DemoMode        bool `env:"DEMO_MODE" envDefault:"false"`
	DemoModeAllowed bool `env:"DEMO_MODE_ALLOWED" envDefault:"false"`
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
	MigrateOnStart        bool          `env:"MIGRATE_ON_START" envDefault:"false"`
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
	SMTPHost     string `env:"SMTP_HOST"` // empty: emails are written to the log
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"587"`
	SMTPUsername string `env:"SMTP_USERNAME"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	From         string `env:"FROM"`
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

	if cfg.Mailer.SMTPHost != "" && cfg.Mailer.From == "" {
		return fmt.Errorf("APP_MAILER_FROM is required with APP_MAILER_SMTP_HOST")
	}

	if cfg.Server.Env != EnvProduction {
		return nil
	}

	if cfg.DemoMode && !cfg.DemoModeAllowed {
		return fmt.Errorf("APP_DEMO_MODE lets anyone log in as any user, production refuses it without APP_DEMO_MODE_ALLOWED=true")
	}

	if len(cfg.Auth.OTPSecret) < 32 {
		return fmt.Errorf("APP_AUTH_OTP_SECRET must be at least 32 chars in production (openssl rand -hex 32)")
	}
	if cfg.Auth.OTPSecret == exampleOTPSecret || cfg.Keys.EncryptionKey == exampleEncryptionKey {
		return fmt.Errorf("the secrets from .env.example are public, create new ones for production (openssl rand -hex 32)")
	}

	if strings.Contains(cfg.Options.FrontendURL, "localhost") {
		return fmt.Errorf("APP_OPTIONS_FRONTEND_URL must be the public frontend URL in production, got %q", cfg.Options.FrontendURL)
	}

	// Demo mode sends no emails.
	if cfg.Mailer.SMTPHost == "" && !cfg.DemoMode {
		return fmt.Errorf("APP_MAILER_SMTP_HOST is required in production, login links must not end up in the logs")
	}

	return nil
}
