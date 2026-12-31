package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/http/middlewares"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

type fakeService struct {
	demo      *dto.DemoReveal
	err       error
	authErr   error
	email     string
	code      string
	token     string
	client    dto.ClientInfo
	sessionID string
	userID    string
}

func (f *fakeService) Register(_ context.Context, email string) (*dto.DemoReveal, error) {
	f.email = email
	return f.demo, f.err
}

func (f *fakeService) VerifyRegistration(_ context.Context, email, code string, client dto.ClientInfo) (dto.NewSession, error) {
	f.email, f.code, f.client = email, code, client
	return dto.NewSession{Token: "session-token", ExpiresAt: time.Now().Add(time.Hour)}, f.err
}

func (f *fakeService) Login(_ context.Context, email string) (*dto.DemoReveal, error) {
	f.email = email
	return f.demo, f.err
}

func (f *fakeService) VerifyLogin(_ context.Context, token string, client dto.ClientInfo) (dto.NewSession, error) {
	f.token, f.client = token, client
	return dto.NewSession{Token: "session-token", ExpiresAt: time.Now().Add(time.Hour)}, f.err
}

func (f *fakeService) Logout(_ context.Context, sessionID string) error {
	f.sessionID = sessionID
	return f.err
}

func (f *fakeService) LogoutAll(_ context.Context, userID string) error {
	f.userID = userID
	return f.err
}

func (f *fakeService) Authenticate(context.Context, string) (dto.CurrentUser, error) {
	return dto.CurrentUser{ID: "user-1", SessionID: "session-1"}, f.authErr
}

type fakeIPLimiter struct{ blocked bool }

func (f *fakeIPLimiter) LimitByIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.blocked {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type fakeEmailLimiter struct {
	blocked bool
	key     string
}

func (f *fakeEmailLimiter) Allow(key string) bool {
	f.key = key
	return !f.blocked
}

type fixture struct {
	router  *chi.Mux
	service *fakeService
	ip      *fakeIPLimiter
	email   *fakeEmailLimiter
}

func newFixture() *fixture {
	f := &fixture{
		router:  chi.NewRouter(),
		service: &fakeService{},
		ip:      &fakeIPLimiter{},
		email:   &fakeEmailLimiter{},
	}
	h := Register(f.router, f.service, f.ip, f.email)
	f.router.Group(func(r chi.Router) {
		r.Use(middlewares.RequireSession(f.service))
		r.Post("/auth/logout", h.Logout)
		r.Post("/auth/logout-all", h.LogoutAll)
	})
	return f
}

func (f *fixture) post(path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "test-agent")
	req.RemoteAddr = "1.2.3.4:5555"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, want, rec.Body)
	}
}

func TestStatusCodes(t *testing.T) {
	const email = `{"email":"john@test.com"}`
	dbErr := errors.New("secret db details")

	tests := []struct {
		name, path, body string
		err              error
		want             int
	}{
		{"register", "/auth/register", email, nil, 202},
		{"register bad email", "/auth/register", `{"email":"nope"}`, nil, 400},
		{"register bad json", "/auth/register", `nope`, nil, 400},
		{"register db error", "/auth/register", email, dbErr, 500},
		{"verify", "/auth/register/verify", `{"email":"john@test.com","code":"123456"}`, nil, 201},
		{"verify bad email", "/auth/register/verify", `{"email":"nope","code":"123456"}`, nil, 400},
		{"verify bad code", "/auth/register/verify", `{"email":"john@test.com","code":"1"}`, shared.ErrInvalidCode, 400},
		{"verify db error", "/auth/register/verify", `{"email":"john@test.com","code":"1"}`, dbErr, 500},
		{"login", "/auth/login", email, nil, 202},
		{"login bad email", "/auth/login", `{"email":"nope"}`, nil, 400},
		{"login db error", "/auth/login", email, dbErr, 500},
		{"magic", "/auth/magic", `{"token":"abc"}`, nil, 200},
		{"magic bad link", "/auth/magic", `{"token":"abc"}`, shared.ErrInvalidLink, 400},
		{"magic db error", "/auth/magic", `{"token":"abc"}`, dbErr, 500},
		{"body too large", "/auth/magic", `{"token":"` + strings.Repeat("a", maxBodyBytes) + `"}`, nil, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.service.err = tt.err

			rec := f.post(tt.path, tt.body)
			assertStatus(t, rec, tt.want)
			if strings.Contains(rec.Body.String(), "secret db details") {
				t.Error("internal error leaked to the client")
			}
			if rec.Code >= 400 && len(rec.Result().Cookies()) > 0 {
				t.Error("a failed request set a cookie")
			}
		})
	}
}

func TestDemoFields(t *testing.T) {
	for path, field := range map[string]string{"/auth/register": "demo_code", "/auth/login": "demo_link"} {
		for name, tt := range map[string]struct {
			demo *dto.DemoReveal
			want string // empty: the field must not exist
		}{
			"off":             {nil, ""},
			"on":              {&dto.DemoReveal{Value: "abc"}, `"abc"`},
			"nothing to send": {&dto.DemoReveal{}, "null"},
		} {
			t.Run(path+" "+name, func(t *testing.T) {
				f := newFixture()
				f.service.demo = tt.demo
				rec := f.post(path, `{"email":"john@test.com"}`)
				assertStatus(t, rec, http.StatusAccepted)
				var body map[string]json.RawMessage
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if got := string(body[field]); got != tt.want {
					t.Errorf("%s = %q, want %q", field, got, tt.want)
				}
				if tt.demo == nil && len(body) != 1 {
					t.Errorf("a normal response has extra fields: %s", rec.Body)
				}
			})
		}
	}
}

func TestOnlyJSONIsAccepted(t *testing.T) {
	f := newFixture()
	req := httptest.NewRequest(http.MethodPost, "/auth/magic", strings.NewReader(`{"token":"abc"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	assertStatus(t, rec, http.StatusUnsupportedMediaType)
}

func TestEmailIsNormalizedBeforeLimiterAndService(t *testing.T) {
	for _, path := range []string{"/auth/register", "/auth/login"} {
		f := newFixture()
		assertStatus(t, f.post(path, `{"email":" John@Test.com "}`), 202)
		if f.email.key != "john@test.com" || f.service.email != "john@test.com" {
			t.Errorf("%s: limiter got %q, service got %q", path, f.email.key, f.service.email)
		}
	}
}

func TestEmailLimiter(t *testing.T) {
	for _, path := range []string{"/auth/register", "/auth/login"} {
		f := newFixture()
		f.email.blocked = true
		assertStatus(t, f.post(path, `{"email":"john@test.com"}`), http.StatusTooManyRequests)
		if f.service.email != "" {
			t.Errorf("%s: service was called for a limited email", path)
		}
	}
}

func TestIPLimiterCoversEverythingButMagic(t *testing.T) {
	f := newFixture()
	f.ip.blocked = true

	for _, path := range []string{"/auth/register", "/auth/register/verify", "/auth/login"} {
		assertStatus(t, f.post(path, `{"email":"john@test.com"}`), http.StatusTooManyRequests)
	}
	assertStatus(t, f.post("/auth/magic", `{"token":"abc"}`), http.StatusOK)
}

func TestLoginSetsSessionCookie(t *testing.T) {
	tests := []struct {
		path, body string
		status     int
	}{
		{"/auth/magic", `{"token":"abc"}`, http.StatusOK},
		{"/auth/register/verify", `{"email":"john@test.com","code":"123456"}`, http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			f := newFixture()
			rec := f.post(tt.path, tt.body)
			assertStatus(t, rec, tt.status)

			cookies := rec.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("got %d cookies, want 1", len(cookies))
			}
			c := cookies[0]
			if c.Name != middlewares.SessionCookie || c.Value != "session-token" || c.Path != "/" {
				t.Errorf("unexpected cookie %v", c)
			}
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				t.Errorf("cookie is missing security flags: %v", c)
			}
			if f.service.client.UserAgent != "test-agent" || f.service.client.IP != "1.2.3.4" {
				t.Errorf("client = %+v", f.service.client)
			}
		})
	}
	f := newFixture()
	f.post("/auth/magic", `{"token":"abc"}`)
	if f.service.token != "abc" {
		t.Errorf("service got token %q", f.service.token)
	}
}

func TestLogout(t *testing.T) {
	session := &http.Cookie{Name: middlewares.SessionCookie, Value: "x"}

	for _, path := range []string{"/auth/logout", "/auth/logout-all"} {
		t.Run(path, func(t *testing.T) {
			f := newFixture()
			assertStatus(t, f.post(path, ""), http.StatusUnauthorized)
			if f.service.sessionID != "" || f.service.userID != "" {
				t.Fatal("service was called without a session")
			}

			rec := f.post(path, "", session)
			assertStatus(t, rec, http.StatusNoContent)
			cookies := rec.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != middlewares.SessionCookie || cookies[0].MaxAge >= 0 {
				t.Errorf("session cookie was not cleared: %v", cookies)
			}

			if path == "/auth/logout" && (f.service.sessionID != "session-1" || f.service.userID != "") {
				t.Errorf("logout must delete only this session, got %+v", f.service)
			}
			if path == "/auth/logout-all" && f.service.userID != "user-1" {
				t.Errorf("logout-all got user %q", f.service.userID)
			}
		})
	}
}
