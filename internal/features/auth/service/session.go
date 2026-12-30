package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	hashfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/hash-funcs"
)

func (a *Auth) Authenticate(ctx context.Context, sessionToken string) (dto.CurrentUser, error) {
	const op = "auth.Authenticate"

	user, err := a.sessions.FindUser(ctx, hashfuncs.HashToken(sessionToken))
	if errors.Is(err, shared.ErrNotFound) {
		return dto.CurrentUser{}, shared.ErrUnauthorized
	}
	if err != nil {
		return dto.CurrentUser{}, fmt.Errorf("%s: %w", op, err)
	}
	return user, nil
}

func (a *Auth) Logout(ctx context.Context, sessionID string) error {
	if err := a.sessions.Delete(ctx, sessionID); err != nil {
		return fmt.Errorf("auth.Logout: %w", err)
	}
	return nil
}

func (a *Auth) LogoutAll(ctx context.Context, userID string) error {
	if err := a.sessions.DeleteAll(ctx, userID); err != nil {
		return fmt.Errorf("auth.LogoutAll: %w", err)
	}
	return nil
}
