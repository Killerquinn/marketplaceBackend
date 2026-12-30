package service

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"

	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	genfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/gen-funcs"
	hashfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/hash-funcs"
)

const maxUsernameTries = 3

// Register emails a signup code. A taken email gets nothing, and the caller can't tell.
func (a *Auth) Register(ctx context.Context, email string) error {
	const op = "auth.Register"

	exists, err := a.users.EmailExists(ctx, email)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if exists {
		return nil
	}

	code, err := genfuncs.GenerateCode()
	if err != nil {
		return fmt.Errorf("%s: generate code: %w", op, err)
	}

	if err := a.tokens.SaveSignupCode(ctx, email, hashfuncs.HashCode(a.cfg.OTPSecret, email, code), tokenTTL); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	a.sendInBackground(ctx, func(ctx context.Context) error {
		return a.mailer.SendSignupCode(ctx, email, code)
	})
	return nil
}

func (a *Auth) VerifyRegistration(ctx context.Context, email, code string) error {
	const op = "auth.VerifyRegistration"

	codeID, codeHash, err := a.tokens.UseCodeAttempt(ctx, email, maxCodeAttempts)
	if errors.Is(err, shared.ErrNotFound) {
		return shared.ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	if !hmac.Equal([]byte(codeHash), []byte(hashfuncs.HashCode(a.cfg.OTPSecret, email, code))) {
		return shared.ErrInvalidCode
	}

	for range maxUsernameTries {
		err = a.users.CreateFromCode(ctx, codeID, email, genfuncs.GenerateUsername())
		if !errors.Is(err, shared.ErrUsernameTaken) {
			break
		}
	}
	if errors.Is(err, shared.ErrNotFound) || errors.Is(err, shared.ErrEmailTaken) {
		return shared.ErrInvalidCode
	}
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}
