// Package repo holds the auth SQL queries.
package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type Users struct {
	pool *pgxpool.Pool
}

func NewUsers(pool *pgxpool.Pool) *Users {
	return &Users{pool: pool}
}

func (r *Users) EmailExists(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, emailExistsQuery, email).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("users.EmailExists: %w", err)
	}
	return exists, nil
}

func (r *Users) FindByEmail(ctx context.Context, email string) (dto.User, error) {
	var user dto.User
	err := r.pool.QueryRow(ctx, findUserByEmailQuery, email).Scan(&user.ID, &user.Email, &user.IsBlocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return dto.User{}, shared.ErrNotFound
	}
	if err != nil {
		return dto.User{}, fmt.Errorf("users.FindByEmail: %w", err)
	}
	return user, nil
}

// CreateFromCode spends the signup code and creates the user with a session in one transaction.
func (r *Users) CreateFromCode(ctx context.Context, codeID, email, username, sessionHash string, client dto.ClientInfo, expiresAt time.Time) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, spendSignupCodeQuery, codeID)
		if err != nil {
			return fmt.Errorf("users.CreateFromCode: spend code: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return shared.ErrNotFound
		}

		_, err = tx.Exec(ctx, createUserQuery, username, email)

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.ConstraintName {
			case "users_username_key":
				return shared.ErrUsernameTaken
			case "users_email_key":
				return shared.ErrEmailTaken
			}
		}
		if err != nil {
			return fmt.Errorf("users.CreateFromCode: insert user: %w", err)
		}

		var userID string
		if err := tx.QueryRow(ctx, updateLastLoginQuery, email).Scan(&userID); err != nil {
			return fmt.Errorf("users.CreateFromCode: find user: %w", err)
		}
		_, err = tx.Exec(ctx, createSessionQuery, userID, sessionHash, client.IP, client.UserAgent, expiresAt)
		if err != nil {
			return fmt.Errorf("users.CreateFromCode: insert session: %w", err)
		}
		return nil
	})
}
