package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type Tokens struct {
	pool *pgxpool.Pool
}

func NewTokens(pool *pgxpool.Pool) *Tokens {
	return &Tokens{pool: pool}
}

func (r *Tokens) SaveSignupCode(ctx context.Context, email, codeHash string, ttl time.Duration) error {
	_, err := r.pool.Exec(ctx, saveSignupCodeQuery, email, codeHash, ttl)
	if err != nil {
		return fmt.Errorf("tokens.SaveSignupCode: %w", err)
	}
	return nil
}

func (r *Tokens) SaveLoginLink(ctx context.Context, email, tokenHash string, ttl time.Duration) error {
	_, err := r.pool.Exec(ctx, saveLoginLinkQuery, email, tokenHash, ttl)
	if err != nil {
		return fmt.Errorf("tokens.SaveLoginLink: %w", err)
	}
	return nil
}

// UseCodeAttempt counts the attempt before the code is compared, so parallel guesses can't pass the limit.
func (r *Tokens) UseCodeAttempt(ctx context.Context, email string, maxAttempts int) (codeID, codeHash string, err error) {
	err = r.pool.QueryRow(ctx, useCodeAttemptQuery, email, maxAttempts).Scan(&codeID, &codeHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", shared.ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("tokens.UseCodeAttempt: %w", err)
	}
	return codeID, codeHash, nil
}
