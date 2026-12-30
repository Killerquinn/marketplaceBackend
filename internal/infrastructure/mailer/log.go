// Package mailer sends emails. Log is the local version: it writes them to the log.
package mailer

import (
	"context"

	"go.uber.org/zap"
)

type Log struct {
	log *zap.Logger
}

func NewLog(log *zap.Logger) *Log {
	return &Log{log: log}
}

func (m *Log) SendSignupCode(_ context.Context, email, code string) error {
	m.log.Info("signup code email", zap.String("to", email), zap.String("code", code))
	return nil
}

func (m *Log) SendLoginLink(_ context.Context, email, link string) error {
	m.log.Info("login link email", zap.String("to", email), zap.String("link", link))
	return nil
}
