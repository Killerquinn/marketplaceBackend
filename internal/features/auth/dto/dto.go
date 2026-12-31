// Package dto holds the data passed between the auth layers.
package dto

import (
	"net/mail"
	"strings"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

const maxEmailLength = 255

type RegisterRequest struct {
	Email string `json:"email"`
}

type VerifyRegistrationRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type LoginRequest struct {
	Email string `json:"email"`
}

type MagicLinkRequest struct {
	Token string `json:"token"`
}

type User struct {
	ID        string
	Email     string
	IsBlocked bool
}

type CurrentUser struct {
	ID        string
	SessionID string
	Email     string
	Username  string
}

// DemoReveal is what demo mode shows instead of sending an email. Value is empty if there was nothing to send.
type DemoReveal struct {
	Value string
}

type ClientInfo struct {
	IP        string
	UserAgent string
}

type NewSession struct {
	Token     string
	ExpiresAt time.Time
}

func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))

	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > maxEmailLength {
		return "", shared.ErrInvalidEmail
	}
	return email, nil
}
