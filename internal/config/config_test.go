package config

import (
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

func production() Config {
	var cfg Config
	cfg.Server.Env = EnvProduction
	cfg.Postgres.DSN = "postgres://db"
	cfg.Auth.OTPSecret = strings.Repeat("s", 32)
	cfg.Keys.EncryptionKey = strings.Repeat("a", 64)
	cfg.Mailer.SMTPHost, cfg.Mailer.From = "smtp.test", "shop@abene.test"
	cfg.Options.FrontendURL = "https://abene.test"
	return cfg
}

func TestValidateProduction(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Config)
		want   string
	}{
		{"complete", func(*Config) {}, ""},
		{"no smtp", func(c *Config) { c.Mailer.SMTPHost = "" }, "APP_MAILER_SMTP_HOST"},
		{"no from", func(c *Config) { c.Mailer.From = "" }, "APP_MAILER_FROM"},
		{"short secret", func(c *Config) { c.Auth.OTPSecret = "short" }, "APP_AUTH_OTP_SECRET"},
		{"example secret", func(c *Config) { c.Auth.OTPSecret = exampleOTPSecret }, ".env.example"},
		{"example key", func(c *Config) { c.Keys.EncryptionKey = exampleEncryptionKey }, ".env.example"},
		{"demo mode", func(c *Config) { c.DemoMode = true }, "APP_DEMO_MODE_ALLOWED"},
		{"demo mode allowed", func(c *Config) { c.DemoMode, c.DemoModeAllowed = true, true }, ""},
		{"allowed demo mode needs no smtp", func(c *Config) {
			c.DemoMode, c.DemoModeAllowed, c.Mailer = true, true, MailerConfig{}
		}, ""},
		{"allowed alone doesn't replace smtp", func(c *Config) { c.DemoModeAllowed, c.Mailer = true, MailerConfig{} }, "APP_MAILER_SMTP_HOST"},
		{"local demo mode", func(c *Config) { c.Server.Env, c.DemoMode = EnvLocal, true }, ""},
		{"local needs no smtp", func(c *Config) { c.Server.Env, c.Mailer = EnvLocal, MailerConfig{} }, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := production()
			tt.change(&cfg)
			err := validate(&cfg)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestExampleFileMatches(t *testing.T) {
	values, err := godotenv.Read("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	if values["APP_AUTH_OTP_SECRET"] != exampleOTPSecret || values["APP_KEYS_ENCRYPTION_KEY"] != exampleEncryptionKey {
		t.Error("the example secrets in config.go differ from .env.example")
	}
}
