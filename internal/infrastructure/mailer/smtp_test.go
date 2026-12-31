package mailer

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// startServer accepts one email and returns everything the client sent.
func startServer(t *testing.T, rcptReply string) (port int, received <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	out := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		var log strings.Builder
		defer func() { out <- log.String() }()

		fmt.Fprint(conn, "220 test\r\n")
		scanner, inData := bufio.NewScanner(conn), false
		for scanner.Scan() {
			line := scanner.Text()
			log.WriteString(line + "\n")
			switch {
			case inData:
				if line == "." {
					inData = false
					fmt.Fprint(conn, "250 ok\r\n")
				}
			case strings.HasPrefix(line, "RCPT"):
				fmt.Fprint(conn, rcptReply+"\r\n")
			case line == "DATA":
				inData = true
				fmt.Fprint(conn, "354 go\r\n")
			case line == "QUIT":
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 ok\r\n")
			}
		}
	}()
	return listener.Addr().(*net.TCPAddr).Port, out
}

func newSMTP(t *testing.T, cfg SMTPConfig) *SMTP {
	t.Helper()
	cfg.Host, cfg.From = "127.0.0.1", "Abene <shop@abene.test>"
	m, err := NewSMTP(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSMTPSends(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	port, received := startServer(t, "250 ok")

	link := "https://abene.test/auth/magic?token=abc"
	if err := newSMTP(t, SMTPConfig{Port: port}).SendLoginLink(ctx, "john@test.com", link); err != nil {
		t.Fatal(err)
	}
	got := <-received
	for _, want := range []string{
		"MAIL FROM:<shop@abene.test>", "RCPT TO:<john@test.com>",
		`From: "Abene" <shop@abene.test>`, "To: <john@test.com>", "Subject: Log in to Abene", "\n" + link + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestSMTPReportsErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	port, _ := startServer(t, "550 no such user")
	if err := newSMTP(t, SMTPConfig{Port: port}).SendSignupCode(ctx, "john@test.com", "123456"); err == nil {
		t.Error("a refused recipient must be an error")
	}
	if _, err := NewSMTP(SMTPConfig{From: "nope"}); err == nil {
		t.Error("a broken from address must be an error")
	}
}

func TestSMTPGivesUpOnASilentServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	port := listener.Addr().(*net.TCPAddr).Port
	if err := newSMTP(t, SMTPConfig{Port: port}).SendSignupCode(ctx, "john@test.com", "123456"); err == nil {
		t.Error("expected a timeout")
	}
}
