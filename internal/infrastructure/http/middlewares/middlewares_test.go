package middlewares

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
	"golang.org/x/time/rate"
)

func TestClientIP(t *testing.T) {
	proxies := []string{"10.0.0.0/8"}

	tests := []struct {
		name    string
		trusted []string
		peer    string
		xff     string
		want    string
	}{
		{"no proxies ignores the header", nil, "9.9.9.9:1", "1.1.1.1", "9.9.9.9"},
		{"untrusted peer ignores the header", proxies, "9.9.9.9:1", "1.1.1.1", "9.9.9.9"},
		{"trusted peer uses the header", proxies, "10.0.0.1:1", "1.1.1.1", "1.1.1.1"},
		{"trusted hops are skipped", proxies, "10.0.0.1:1", "1.1.1.1, 10.0.0.2", "1.1.1.1"},
		{"spoofed left entry is ignored", proxies, "10.0.0.1:1", "6.6.6.6, 1.1.1.1", "1.1.1.1"},
		{"garbage falls back to the peer", proxies, "10.0.0.1:1", "1.1.1.1, garbage", "10.0.0.1"},
		{"missing header falls back to the peer", proxies, "10.0.0.1:1", "", "10.0.0.1"},
		{"ipv6 peer", nil, "[2001:db8::1]:1", "", "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			handler := ClientIPResolver(tt.trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got = ClientIP(r)
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.peer
			if tt.xff != "" {
				req.Header.Set("X-Forwarded-For", tt.xff)
			}
			handler.ServeHTTP(httptest.NewRecorder(), req)

			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRateLimiterAllow(t *testing.T) {
	rl := NewRateLimiter(rate.Every(time.Hour), 2, 3*time.Hour)

	if !rl.Allow("a") || !rl.Allow("a") {
		t.Fatal("requests inside the burst were blocked")
	}
	if rl.Allow("a") {
		t.Error("request over the burst was allowed")
	}
	if !rl.Allow("b") {
		t.Error("keys must not share a limit")
	}
}

func TestRateLimiterLimitByIP(t *testing.T) {
	rl := NewRateLimiter(rate.Every(time.Hour), 1, 2*time.Hour)
	handler := rl.LimitByIP(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	status := func(addr string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := status("1.1.1.1:1000"); got != 200 {
		t.Errorf("first request = %d, want 200", got)
	}
	if got := status("1.1.1.1:2000"); got != 429 {
		t.Errorf("same IP, new port = %d, want 429", got)
	}
	if got := status("2.2.2.2:1000"); got != 200 {
		t.Errorf("another IP = %d, want 200", got)
	}
}

func TestRateLimiterRemoveStale(t *testing.T) {
	rl := NewRateLimiter(rate.Every(time.Hour), 1, 2*time.Hour)
	rl.Allow("old")
	rl.Allow("fresh")

	rl.mu.Lock()
	rl.clients["old"].lastSeen = time.Now().Add(-3 * time.Hour)
	rl.mu.Unlock()
	rl.removeStale()

	if !rl.Allow("old") {
		t.Error("stale client was not removed")
	}
	if rl.Allow("fresh") {
		t.Error("fresh client was removed, which resets its limit")
	}
}

type fakeAuthenticator struct {
	token string
	err   error
}

func (f *fakeAuthenticator) Authenticate(_ context.Context, token string) (dto.CurrentUser, error) {
	f.token = token
	return dto.CurrentUser{ID: "user-1"}, f.err
}

func TestRequireSession(t *testing.T) {
	tests := []struct {
		name       string
		cookie     string
		err        error
		wantStatus int
	}{
		{"valid session", "token", nil, 200},
		{"no cookie", "", nil, 401},
		{"invalid session", "token", shared.ErrUnauthorized, 401},
		{"db error", "token", errors.New("db is down"), 500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			auth := &fakeAuthenticator{err: tt.err}
			var user dto.CurrentUser
			var called bool
			handler := RequireSession(auth)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				called = true
				user, _ = UserFromContext(r.Context())
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: SessionCookie, Value: tt.cookie})
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if called != (tt.wantStatus == 200) {
				t.Errorf("next handler called = %v", called)
			}
			if called && (user.ID != "user-1" || auth.token != "token") {
				t.Errorf("user = %+v, token = %q", user, auth.token)
			}
		})
	}
}

func TestUserFromContextWithoutUser(t *testing.T) {
	if _, ok := UserFromContext(context.Background()); ok {
		t.Error("got a user from an empty context")
	}
}
