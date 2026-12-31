package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	hashfuncs "github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared/hash-funcs"
	"go.uber.org/zap"
)

const testEmail = "john@test.com"

var errDB = errors.New("db is down")

type fakeUsers struct {
	exists     bool
	user       dto.User
	err        error
	createErrs []error
	usernames  []string
	sessions   []string
}

func (f *fakeUsers) EmailExists(context.Context, string) (bool, error) { return f.exists, f.err }

func (f *fakeUsers) FindByEmail(context.Context, string) (dto.User, error) { return f.user, f.err }

func (f *fakeUsers) CreateFromCode(_ context.Context, _, _, username, sessionHash string, _ dto.ClientInfo, _ time.Time) error {
	f.sessions = append(f.sessions, sessionHash)
	f.usernames = append(f.usernames, username)
	if len(f.createErrs) == 0 {
		return nil
	}
	err := f.createErrs[0]
	f.createErrs = f.createErrs[1:]
	return err
}

type fakeTokens struct {
	savedHash string
	savedTTL  time.Duration
	codeHash  string
	err       error
}

func (f *fakeTokens) SaveSignupCode(_ context.Context, _, hash string, ttl time.Duration) error {
	f.savedHash, f.savedTTL = hash, ttl
	return f.err
}

func (f *fakeTokens) SaveLoginLink(_ context.Context, _, hash string, ttl time.Duration) error {
	f.savedHash, f.savedTTL = hash, ttl
	return f.err
}

func (f *fakeTokens) UseCodeAttempt(context.Context, string, int) (string, string, error) {
	return "code-id", f.codeHash, f.err
}

type fakeSessions struct {
	linkHash    string
	sessionHash string
	deletedID   string
	deletedUser string
	user        dto.CurrentUser
	err         error
}

func (f *fakeSessions) CreateFromLink(_ context.Context, linkHash, sessionHash string, _ dto.ClientInfo, _ time.Time) error {
	f.linkHash, f.sessionHash = linkHash, sessionHash
	return f.err
}

func (f *fakeSessions) FindUser(_ context.Context, sessionHash string) (dto.CurrentUser, error) {
	f.sessionHash = sessionHash
	return f.user, f.err
}

func (f *fakeSessions) Delete(_ context.Context, id string) error {
	f.deletedID = id
	return f.err
}

func (f *fakeSessions) DeleteAll(_ context.Context, userID string) error {
	f.deletedUser = userID
	return f.err
}

type fakeMailer struct {
	sent chan string
}

func (f *fakeMailer) SendSignupCode(_ context.Context, _, code string) error {
	f.sent <- code
	return nil
}

func (f *fakeMailer) SendLoginLink(_ context.Context, _, link string) error {
	f.sent <- link
	return nil
}

type fixture struct {
	auth     *Auth
	users    *fakeUsers
	tokens   *fakeTokens
	sessions *fakeSessions
	mailer   *fakeMailer
}

func newFixture() *fixture {
	f := &fixture{
		users:    &fakeUsers{},
		tokens:   &fakeTokens{},
		sessions: &fakeSessions{},
		mailer:   &fakeMailer{sent: make(chan string, 1)},
	}
	f.auth = New(zap.NewNop(), f.users, f.tokens, f.sessions, f.mailer, Config{
		OTPSecret:   "secret",
		SessionTTL:  time.Hour,
		FrontendURL: "https://shop.test",
	})
	return f
}

func (f *fixture) waitForMail(t *testing.T) string {
	t.Helper()
	select {
	case mail := <-f.mailer.sent:
		return mail
	case <-time.After(2 * time.Second):
		t.Fatal("no email was sent")
		return ""
	}
}

func (f *fixture) assertNothingSent(t *testing.T) {
	t.Helper()
	if f.tokens.savedHash != "" {
		t.Error("a token was saved")
	}
	select {
	case <-f.mailer.sent:
		t.Error("an email was sent")
	case <-time.After(50 * time.Millisecond):
	}
}

func TestRegisterSendsCodeAndStoresOnlyItsHash(t *testing.T) {
	f := newFixture()

	if demo, err := f.auth.Register(context.Background(), testEmail); err != nil || demo != nil {
		t.Fatalf("demo = %v, err = %v", demo, err)
	}

	code := f.waitForMail(t)
	if !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		t.Errorf("code %q is not 6 digits", code)
	}
	if f.tokens.savedHash != hashfuncs.HashCode("secret", testEmail, code) {
		t.Error("saved hash doesn't match the emailed code")
	}
	if f.tokens.savedTTL != 15*time.Minute {
		t.Errorf("ttl = %v, want 15m", f.tokens.savedTTL)
	}
}

func TestRegisterTakenEmailSendsNothing(t *testing.T) {
	f := newFixture()
	f.users.exists = true

	if demo, err := f.auth.Register(context.Background(), testEmail); err != nil || demo != nil {
		t.Fatalf("a taken email must look like success, got %v", err)
	}
	f.assertNothingSent(t)
}

func TestVerifyRegistration(t *testing.T) {
	validHash := hashfuncs.HashCode("secret", testEmail, "123456")

	tests := []struct {
		name       string
		code       string
		codeHash   string
		tokenErr   error
		createErrs []error
		want       error
		wantTries  int
	}{
		{"right code", "123456", validHash, nil, nil, nil, 1},
		{"wrong code", "000000", validHash, nil, nil, shared.ErrInvalidCode, 0},
		{"code of another email", "123456", hashfuncs.HashCode("secret", "other@test.com", "123456"), nil, nil, shared.ErrInvalidCode, 0},
		{"no usable code", "123456", "", shared.ErrNotFound, nil, shared.ErrInvalidCode, 0},
		{"db error", "123456", "", errDB, nil, errDB, 0},
		{"username taken once", "123456", validHash, nil, []error{shared.ErrUsernameTaken}, nil, 2},
		{"username always taken", "123456", validHash, nil, []error{shared.ErrUsernameTaken, shared.ErrUsernameTaken, shared.ErrUsernameTaken}, shared.ErrUsernameTaken, 3},
		{"email taken meanwhile", "123456", validHash, nil, []error{shared.ErrEmailTaken}, shared.ErrInvalidCode, 1},
		{"code spent meanwhile", "123456", validHash, nil, []error{shared.ErrNotFound}, shared.ErrInvalidCode, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.tokens.codeHash, f.tokens.err = tt.codeHash, tt.tokenErr
			f.users.createErrs = tt.createErrs

			session, err := f.auth.VerifyRegistration(context.Background(), testEmail, tt.code, dto.ClientInfo{})
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if err != nil && session.Token != "" {
				t.Error("a failed registration returned a session")
			}
			if err == nil && f.users.sessions[len(f.users.sessions)-1] != hashfuncs.HashToken(session.Token) {
				t.Error("saved session hash doesn't match the returned token")
			}
			if len(f.users.usernames) != tt.wantTries {
				t.Errorf("create tries = %d, want %d", len(f.users.usernames), tt.wantTries)
			}
			if len(f.users.usernames) > 1 && f.users.usernames[0] == f.users.usernames[1] {
				t.Error("retry used the same username")
			}
		})
	}
}

func TestLoginSendsLinkAndStoresOnlyItsHash(t *testing.T) {
	f := newFixture()
	f.users.user = dto.User{ID: "1", Email: testEmail}

	if demo, err := f.auth.Login(context.Background(), testEmail); err != nil || demo != nil {
		t.Fatalf("demo = %v, err = %v", demo, err)
	}

	token, ok := strings.CutPrefix(f.waitForMail(t), "https://shop.test/auth/magic?token=")
	if !ok || len(token) != 43 {
		t.Fatalf("unexpected link, token = %q", token)
	}
	if f.tokens.savedHash != hashfuncs.HashToken(token) {
		t.Error("saved hash doesn't match the emailed token")
	}
	if f.tokens.savedTTL != 15*time.Minute {
		t.Errorf("ttl = %v, want 15m", f.tokens.savedTTL)
	}
}

func TestLoginUnknownOrBlockedSendsNothing(t *testing.T) {
	t.Run("unknown", func(t *testing.T) {
		f := newFixture()
		f.users.err = shared.ErrNotFound
		if demo, err := f.auth.Login(context.Background(), testEmail); err != nil || demo != nil {
			t.Fatalf("an unknown email must look like success, got %v", err)
		}
		f.assertNothingSent(t)
	})
	t.Run("blocked", func(t *testing.T) {
		f := newFixture()
		f.users.user = dto.User{ID: "1", Email: testEmail, IsBlocked: true}
		if demo, err := f.auth.Login(context.Background(), testEmail); err != nil || demo != nil {
			t.Fatalf("a blocked user must look like success, got %v", err)
		}
		f.assertNothingSent(t)
	})
}

func TestVerifyLogin(t *testing.T) {
	f := newFixture()

	session, err := f.auth.VerifyLogin(context.Background(), "link-token", dto.ClientInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if f.sessions.linkHash != hashfuncs.HashToken("link-token") {
		t.Error("the link was not looked up by its hash")
	}
	if f.sessions.sessionHash != hashfuncs.HashToken(session.Token) {
		t.Error("the stored session hash doesn't match the cookie token")
	}
	if left := time.Until(session.ExpiresAt); left < 59*time.Minute || left > time.Hour {
		t.Errorf("session expires in %v, want about 1h", left)
	}

	f.sessions.err = shared.ErrNotFound
	if _, err := f.auth.VerifyLogin(context.Background(), "bad", dto.ClientInfo{}); !errors.Is(err, shared.ErrInvalidLink) {
		t.Errorf("err = %v, want ErrInvalidLink", err)
	}
}

func TestAuthenticate(t *testing.T) {
	f := newFixture()
	f.sessions.user = dto.CurrentUser{ID: "1"}

	user, err := f.auth.Authenticate(context.Background(), "cookie")
	if err != nil || user.ID != "1" {
		t.Fatalf("got (%v, %v)", user, err)
	}
	if f.sessions.sessionHash != hashfuncs.HashToken("cookie") {
		t.Error("the session was not looked up by its hash")
	}

	f.sessions.err = shared.ErrNotFound
	if _, err := f.auth.Authenticate(context.Background(), "cookie"); !errors.Is(err, shared.ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}

	f.sessions.err = errDB
	if _, err := f.auth.Authenticate(context.Background(), "cookie"); !errors.Is(err, errDB) || errors.Is(err, shared.ErrUnauthorized) {
		t.Errorf("a db error must not look like a bad session, got %v", err)
	}
}

func TestLogout(t *testing.T) {
	f := newFixture()

	if err := f.auth.Logout(context.Background(), "session-1"); err != nil || f.sessions.deletedID != "session-1" {
		t.Errorf("Logout: err = %v, deleted = %q", err, f.sessions.deletedID)
	}
	if err := f.auth.LogoutAll(context.Background(), "user-1"); err != nil || f.sessions.deletedUser != "user-1" {
		t.Errorf("LogoutAll: err = %v, deleted = %q", err, f.sessions.deletedUser)
	}
}

func TestDemoModeReturnsInsteadOfSending(t *testing.T) {
	newDemo := func() *fixture {
		f := newFixture()
		f.auth.cfg.DemoMode = true
		return f
	}
	assertNoMail := func(t *testing.T, f *fixture) {
		t.Helper()
		select {
		case <-f.mailer.sent:
			t.Error("an email was sent")
		case <-time.After(50 * time.Millisecond):
		}
	}
	assertEmpty := func(t *testing.T, f *fixture, demo *dto.DemoReveal, err error) {
		t.Helper()
		if err != nil || demo == nil || demo.Value != "" {
			t.Errorf("demo = %v, err = %v", demo, err)
		}
		f.assertNothingSent(t)
	}

	t.Run("code", func(t *testing.T) {
		f := newDemo()
		demo, err := f.auth.Register(context.Background(), testEmail)
		if err != nil || demo == nil {
			t.Fatalf("demo = %v, err = %v", demo, err)
		}
		if f.tokens.savedHash != hashfuncs.HashCode("secret", testEmail, demo.Value) {
			t.Error("saved hash doesn't match the returned code")
		}
		assertNoMail(t, f)
	})
	t.Run("link", func(t *testing.T) {
		f := newDemo()
		f.users.user = dto.User{ID: "1", Email: testEmail}
		demo, err := f.auth.Login(context.Background(), testEmail)
		if err != nil || demo == nil {
			t.Fatalf("demo = %v, err = %v", demo, err)
		}
		token, ok := strings.CutPrefix(demo.Value, "https://shop.test/auth/magic?token=")
		if !ok || f.tokens.savedHash != hashfuncs.HashToken(token) {
			t.Error("saved hash doesn't match the returned link")
		}
		assertNoMail(t, f)
	})
	t.Run("taken email", func(t *testing.T) {
		f := newDemo()
		f.users.exists = true
		demo, err := f.auth.Register(context.Background(), testEmail)
		assertEmpty(t, f, demo, err)
	})
	t.Run("unknown email", func(t *testing.T) {
		f := newDemo()
		f.users.err = shared.ErrNotFound
		demo, err := f.auth.Login(context.Background(), testEmail)
		assertEmpty(t, f, demo, err)
	})
	t.Run("blocked user", func(t *testing.T) {
		f := newDemo()
		f.users.user = dto.User{ID: "1", Email: testEmail, IsBlocked: true}
		demo, err := f.auth.Login(context.Background(), testEmail)
		assertEmpty(t, f, demo, err)
	})
}
