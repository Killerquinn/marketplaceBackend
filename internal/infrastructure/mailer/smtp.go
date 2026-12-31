package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const implicitTLSPort = 465

type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// SMTP sends the emails through a mail server.
type SMTP struct {
	cfg  SMTPConfig
	from *mail.Address
}

func NewSMTP(cfg SMTPConfig) (*SMTP, error) {
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("mailer.NewSMTP: from address: %w", err)
	}
	return &SMTP{cfg: cfg, from: from}, nil
}

func (m *SMTP) SendSignupCode(ctx context.Context, email, code string) error {
	return m.send(ctx, email, "Your Abene code: "+code,
		"Your code is "+code+"\r\n\r\nIt works for 15 minutes. If you didn't ask for it, ignore this email.\r\n")
}

func (m *SMTP) SendLoginLink(ctx context.Context, email, link string) error {
	return m.send(ctx, email, "Log in to Abene",
		"Open this link to log in:\r\n\r\n"+link+"\r\n\r\nIt works once, for 15 minutes. If you didn't ask for it, ignore this email.\r\n")
}

func (m *SMTP) send(ctx context.Context, to, subject, body string) error {
	const op = "mailer.SMTP"

	conn, err := m.dial(ctx)
	if err != nil {
		return fmt.Errorf("%s: connect: %w", op, err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return fmt.Errorf("%s: %w", op, err)
		}
	}

	client, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		return fmt.Errorf("%s: greeting: %w", op, err)
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: m.cfg.Host}); err != nil {
			return fmt.Errorf("%s: starttls: %w", op, err)
		}
	}
	if m.cfg.Username != "" {
		// PlainAuth refuses to send the password without TLS.
		if err := client.Auth(smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)); err != nil {
			return fmt.Errorf("%s: auth: %w", op, err)
		}
	}
	if err := client.Mail(m.from.Address); err != nil {
		return fmt.Errorf("%s: from: %w", op, err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("%s: to: %w", op, err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("%s: data: %w", op, err)
	}
	if _, err := w.Write(m.message(to, subject, body)); err != nil {
		return fmt.Errorf("%s: write: %w", op, err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("%s: send: %w", op, err)
	}
	// The email is accepted already, so a failed goodbye doesn't matter.
	_ = client.Quit()
	return nil
}

func (m *SMTP) dial(ctx context.Context) (net.Conn, error) {
	address := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	if m.cfg.Port == implicitTLSPort {
		return (&tls.Dialer{Config: &tls.Config{ServerName: m.cfg.Host}}).DialContext(ctx, "tcp", address)
	}
	return (&net.Dialer{}).DialContext(ctx, "tcp", address)
}

func (m *SMTP) message(to, subject, body string) []byte {
	headers := []string{
		"From: " + m.from.String(),
		"To: " + (&mail.Address{Address: to}).String(),
		"Subject: " + subject,
		"Date: " + time.Now().Format(time.RFC1123Z),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)
}
