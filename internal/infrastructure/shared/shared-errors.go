// Package shared holds the errors used across features and layers.
package shared

import "errors"

var (
	ErrInvalidEmail  = errors.New("invalid email")
	ErrInvalidCode   = errors.New("invalid or expired code")
	ErrInvalidLink   = errors.New("invalid or expired link")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrNotFound      = errors.New("not found")
	ErrEmailTaken    = errors.New("email already taken")
	ErrUsernameTaken = errors.New("username already taken")
	ErrNoMailer      = errors.New("no real mailer yet, and the log mailer would write login links to production logs")
)
