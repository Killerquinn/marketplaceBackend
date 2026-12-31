package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	genfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/gen-funcs"
	hashfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/hash-funcs"
)

// Login emails a magic link. Unknown and blocked users get nothing, and the caller can't tell.
// In demo mode the link is returned instead of emailed.
func (a *Auth) Login(ctx context.Context, email string) (*dto.DemoReveal, error) {
	const op = "auth.Login"

	user, err := a.users.FindByEmail(ctx, email)
	if errors.Is(err, shared.ErrNotFound) {
		return a.demoReveal(""), nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	if user.IsBlocked {
		return a.demoReveal(""), nil
	}

	token := genfuncs.GenerateToken()
	if err := a.tokens.SaveLoginLink(ctx, email, hashfuncs.HashToken(token), tokenTTL); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	link := a.cfg.FrontendURL + "/auth/magic?token=" + token
	if a.cfg.DemoMode {
		return a.demoReveal(link), nil
	}
	a.sendInBackground(ctx, func(ctx context.Context) error {
		return a.mailer.SendLoginLink(ctx, email, link)
	})
	return nil, nil
}

func (a *Auth) VerifyLogin(ctx context.Context, token string, client dto.ClientInfo) (dto.NewSession, error) {
	const op = "auth.VerifyLogin"

	session := dto.NewSession{
		Token:     genfuncs.GenerateToken(),
		ExpiresAt: time.Now().Add(a.cfg.SessionTTL),
	}

	err := a.sessions.CreateFromLink(ctx, hashfuncs.HashToken(token), hashfuncs.HashToken(session.Token), client, session.ExpiresAt)
	if errors.Is(err, shared.ErrNotFound) {
		return dto.NewSession{}, shared.ErrInvalidLink
	}
	if err != nil {
		return dto.NewSession{}, fmt.Errorf("%s: %w", op, err)
	}
	return session, nil
}
