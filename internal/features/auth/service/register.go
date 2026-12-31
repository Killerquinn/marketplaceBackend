package service

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	genfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/gen-funcs"
	hashfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/hash-funcs"
)

const maxUsernameTries = 3

// Register emails a signup code. A taken email gets nothing, and the caller can't tell.
// In demo mode the code is returned instead of emailed.
func (a *Auth) Register(ctx context.Context, email string) (*dto.DemoReveal, error) {
	const op = "auth.Register"

	exists, err := a.users.EmailExists(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	if exists {
		return a.demoReveal(""), nil
	}

	code, err := genfuncs.GenerateCode()
	if err != nil {
		return nil, fmt.Errorf("%s: generate code: %w", op, err)
	}

	if err := a.tokens.SaveSignupCode(ctx, email, hashfuncs.HashCode(a.cfg.OTPSecret, email, code), tokenTTL); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	if a.cfg.DemoMode {
		return a.demoReveal(code), nil
	}
	a.sendInBackground(ctx, func(ctx context.Context) error {
		return a.mailer.SendSignupCode(ctx, email, code)
	})
	return nil, nil
}

// VerifyRegistration creates the account and logs the new user in.
func (a *Auth) VerifyRegistration(ctx context.Context, email, code string, client dto.ClientInfo) (dto.NewSession, error) {
	const op = "auth.VerifyRegistration"

	codeID, codeHash, err := a.tokens.UseCodeAttempt(ctx, email, maxCodeAttempts)
	if errors.Is(err, shared.ErrNotFound) {
		return dto.NewSession{}, shared.ErrInvalidCode
	}
	if err != nil {
		return dto.NewSession{}, fmt.Errorf("%s: %w", op, err)
	}

	if !hmac.Equal([]byte(codeHash), []byte(hashfuncs.HashCode(a.cfg.OTPSecret, email, code))) {
		return dto.NewSession{}, shared.ErrInvalidCode
	}

	session := dto.NewSession{
		Token:     genfuncs.GenerateToken(),
		ExpiresAt: time.Now().Add(a.cfg.SessionTTL),
	}
	for range maxUsernameTries {
		err = a.users.CreateFromCode(ctx, codeID, email, genfuncs.GenerateUsername(), hashfuncs.HashToken(session.Token), client, session.ExpiresAt)
		if !errors.Is(err, shared.ErrUsernameTaken) {
			break
		}
	}
	if errors.Is(err, shared.ErrNotFound) || errors.Is(err, shared.ErrEmailTaken) {
		return dto.NewSession{}, shared.ErrInvalidCode
	}
	if err != nil {
		return dto.NewSession{}, fmt.Errorf("%s: %w", op, err)
	}
	return session, nil
}
