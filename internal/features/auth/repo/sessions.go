package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type Sessions struct {
	pool *pgxpool.Pool
}

func NewSessions(pool *pgxpool.Pool) *Sessions {
	return &Sessions{pool: pool}
}

// CreateFromLink spends the magic link and creates the session in one transaction.
func (r *Sessions) CreateFromLink(ctx context.Context, linkHash, sessionHash string, client dto.ClientInfo, expiresAt time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var email string
		err := tx.QueryRow(ctx, spendLoginLinkQuery, linkHash).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return shared.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("sessions.CreateFromLink: spend link: %w", err)
		}

		var userID string
		err = tx.QueryRow(ctx, updateLastLoginQuery, email).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return shared.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("sessions.CreateFromLink: find user: %w", err)
		}

		_, err = tx.Exec(ctx, createSessionQuery,
			userID, sessionHash, client.IP, client.UserAgent, expiresAt)
		if err != nil {
			return fmt.Errorf("sessions.CreateFromLink: insert session: %w", err)
		}
		return nil
	})
}

func (r *Sessions) FindUser(ctx context.Context, sessionHash string) (dto.CurrentUser, error) {
	var user dto.CurrentUser
	err := r.pool.QueryRow(ctx, findSessionUserQuery, sessionHash).Scan(&user.ID, &user.SessionID, &user.Email, &user.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.CurrentUser{}, shared.ErrNotFound
	}
	if err != nil {
		return dto.CurrentUser{}, fmt.Errorf("sessions.FindUser: %w", err)
	}
	return user, nil
}

func (r *Sessions) Delete(ctx context.Context, sessionID string) error {
	if _, err := r.pool.Exec(ctx, deleteSessionQuery, sessionID); err != nil {
		return fmt.Errorf("sessions.Delete: %w", err)
	}
	return nil
}

func (r *Sessions) DeleteAll(ctx context.Context, userID string) error {
	if _, err := r.pool.Exec(ctx, deleteUserSessionsQuery, userID); err != nil {
		return fmt.Errorf("sessions.DeleteAll: %w", err)
	}
	return nil
}
