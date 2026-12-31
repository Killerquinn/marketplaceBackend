// Package service holds the auth use cases: register, login, logout and session checks.
package service

import (
	"context"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"go.uber.org/zap"
)

const (
	tokenTTL        = 15 * time.Minute
	maxCodeAttempts = 5
	mailTimeout     = 15 * time.Second
)

type UserRepo interface {
	EmailExists(ctx context.Context, email string) (bool, error)
	FindByEmail(ctx context.Context, email string) (dto.User, error)
	CreateFromCode(ctx context.Context, codeID, email, username, sessionHash string, client dto.ClientInfo, expiresAt time.Time) error
}

type TokenRepo interface {
	SaveSignupCode(ctx context.Context, email, codeHash string, ttl time.Duration) error
	SaveLoginLink(ctx context.Context, email, tokenHash string, ttl time.Duration) error
	UseCodeAttempt(ctx context.Context, email string, maxAttempts int) (codeID, codeHash string, err error)
}

type SessionRepo interface {
	CreateFromLink(ctx context.Context, linkHash, sessionHash string, client dto.ClientInfo, expiresAt time.Time) error
	FindUser(ctx context.Context, sessionHash string) (dto.CurrentUser, error)
	Delete(ctx context.Context, sessionID string) error
	DeleteAll(ctx context.Context, userID string) error
}

type Mailer interface {
	SendSignupCode(ctx context.Context, email, code string) error
	SendLoginLink(ctx context.Context, email, link string) error
}

type Config struct {
	OTPSecret   string
	SessionTTL  time.Duration
	FrontendURL string
	DemoMode    bool
}

type Auth struct {
	log      *zap.Logger
	users    UserRepo
	tokens   TokenRepo
	sessions SessionRepo
	mailer   Mailer
	cfg      Config
}

func New(log *zap.Logger, users UserRepo, tokens TokenRepo, sessions SessionRepo, mailer Mailer, cfg Config) *Auth {
	return &Auth{
		log:      log,
		users:    users,
		tokens:   tokens,
		sessions: sessions,
		mailer:   mailer,
		cfg:      cfg,
	}
}

// demoReveal returns nil unless demo mode is on, so a code or link can't reach a normal response.
func (a *Auth) demoReveal(value string) *dto.DemoReveal {
	if !a.cfg.DemoMode {
		return nil
	}
	return &dto.DemoReveal{Value: value}
}

// sendInBackground keeps response time the same whether or not an email is sent.
func (a *Auth) sendInBackground(ctx context.Context, send func(ctx context.Context) error) {
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailTimeout)
		defer cancel()

		if err := send(ctx); err != nil {
			a.log.Error("failed to send auth email", zap.Error(err))
		}
	}()
}
