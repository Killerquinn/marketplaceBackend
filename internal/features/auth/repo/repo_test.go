package repo

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/killerquinn/marketplaceBackend/internal/features/auth/dto"
	"github.com/killerquinn/marketplaceBackend/internal/infrastructure/shared"
)

const migration = "../../../../migrations/000001_create_first_schema.up.sql"

var (
	testPool *pgxpool.Pool
	client   = dto.ClientInfo{IP: "1.2.3.4", UserAgent: "test"}
)

// Runs only with APP_TEST_POSTGRES_DSN set. Everything happens in a temporary schema that is dropped at the end.
func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dsn := os.Getenv("APP_TEST_POSTGRES_DSN")
	if dsn == "" {
		return m.Run()
	}
	ctx := context.Background()

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Print(err)
		return 1
	}
	schema := fmt.Sprintf("auth_test_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"

	testPool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Print(err)
		return 1
	}
	defer testPool.Close()

	if _, err := testPool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public"); err != nil {
		log.Print(err)
		return 1
	}
	if _, err := testPool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		log.Print(err)
		return 1
	}
	defer func() {
		if _, err := testPool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			log.Print(err)
		}
	}()

	sql, err := os.ReadFile(migration)
	if err != nil {
		log.Print(err)
		return 1
	}
	if _, err := testPool.Exec(ctx, string(sql), pgx.QueryExecModeSimpleProtocol); err != nil {
		log.Print(err)
		return 1
	}
	return m.Run()
}

func needDB(t *testing.T) context.Context {
	t.Helper()
	if testPool == nil {
		t.Skip("APP_TEST_POSTGRES_DSN is not set")
	}
	exec(t, `TRUNCATE users, sessions, auth_tokens CASCADE`)
	return context.Background()
}

func exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func createUser(t *testing.T, name string) string {
	t.Helper()
	email := name + "@test.com"
	exec(t, `INSERT INTO users (username, email) VALUES ($1, $2)`, name, email)
	return email
}

func createSession(t *testing.T, email, hash string) {
	t.Helper()
	ctx := context.Background()
	if err := NewTokens(testPool).SaveLoginLink(ctx, email, "link-"+hash, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := NewSessions(testPool).CreateFromLink(ctx, "link-"+hash, hash, client, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("err = %v, want %v", got, want)
	}
}

func TestFindUserByEmail(t *testing.T) {
	ctx := needDB(t)
	users := NewUsers(testPool)
	email := createUser(t, "find")

	user, err := users.FindByEmail(ctx, email)
	wantErr(t, err, nil)
	if user.Email != email || user.ID == "" || user.IsBlocked {
		t.Errorf("user = %+v", user)
	}
	_, err = users.FindByEmail(ctx, "missing@test.com")
	wantErr(t, err, shared.ErrNotFound)

	for e, want := range map[string]bool{email: true, "missing@test.com": false} {
		if got, err := users.EmailExists(ctx, e); err != nil || got != want {
			t.Errorf("EmailExists(%s) = %v, %v", e, got, err)
		}
	}
}

func TestOnlyNewestCodeWorks(t *testing.T) {
	ctx := needDB(t)
	tokens := NewTokens(testPool)
	const email = "newest@test.com"

	wantErr(t, tokens.SaveSignupCode(ctx, email, "old", time.Minute), nil)
	wantErr(t, tokens.SaveSignupCode(ctx, email, "new", time.Minute), nil)

	_, hash, err := tokens.UseCodeAttempt(ctx, email, 5)
	wantErr(t, err, nil)
	if hash != "new" {
		t.Errorf("hash = %q, want the newest", hash)
	}
}

func TestExpiredCodeAndLink(t *testing.T) {
	ctx := needDB(t)
	tokens := NewTokens(testPool)
	email := createUser(t, "expired")

	wantErr(t, tokens.SaveSignupCode(ctx, email, "code", -time.Second), nil)
	_, _, err := tokens.UseCodeAttempt(ctx, email, 5)
	wantErr(t, err, shared.ErrNotFound)

	wantErr(t, tokens.SaveLoginLink(ctx, email, "expired-link", -time.Second), nil)
	err = NewSessions(testPool).CreateFromLink(ctx, "expired-link", "s", client, time.Now().Add(time.Hour))
	wantErr(t, err, shared.ErrNotFound)
}

func TestParallelGuessesCannotPassTheLimit(t *testing.T) {
	ctx := needDB(t)
	tokens := NewTokens(testPool)
	const email = "guess@test.com"
	wantErr(t, tokens.SaveSignupCode(ctx, email, "code", time.Minute), nil)

	if got := successes(20, func(int) error {
		_, _, err := tokens.UseCodeAttempt(ctx, email, 5)
		return err
	}); got != 5 {
		t.Errorf("%d attempts allowed, want 5", got)
	}
}

func TestCreateFromCode(t *testing.T) {
	ctx := needDB(t)
	users, tokens := NewUsers(testPool), NewTokens(testPool)
	createUser(t, "taken")
	const email = "create@test.com"

	wantErr(t, tokens.SaveSignupCode(ctx, email, "code", time.Minute), nil)
	codeID, _, err := tokens.UseCodeAttempt(ctx, email, 5)
	wantErr(t, err, nil)

	// Both failures roll back, so the code must still be usable afterwards.
	wantErr(t, users.CreateFromCode(ctx, codeID, email, "taken"), shared.ErrUsernameTaken)
	wantErr(t, users.CreateFromCode(ctx, codeID, "taken@test.com", "free"), shared.ErrEmailTaken)

	wantErr(t, users.CreateFromCode(ctx, codeID, email, "create"), nil)
	if count(t, `SELECT count(*) FROM users WHERE email = $1 AND email_verified_at IS NOT NULL`, email) != 1 {
		t.Error("user was not created as verified")
	}

	wantErr(t, users.CreateFromCode(ctx, codeID, "again@test.com", "again"), shared.ErrNotFound)
	_, _, err = tokens.UseCodeAttempt(ctx, email, 5)
	wantErr(t, err, shared.ErrNotFound)
}

func TestLinkWorksOnlyOnce(t *testing.T) {
	ctx := needDB(t)
	email := createUser(t, "once")
	wantErr(t, NewTokens(testPool).SaveLoginLink(ctx, email, "once-link", time.Minute), nil)

	sessions := NewSessions(testPool)
	if got := successes(10, func(i int) error {
		return sessions.CreateFromLink(ctx, "once-link", fmt.Sprintf("once-%d", i), client, time.Now().Add(time.Hour))
	}); got != 1 {
		t.Errorf("link worked %d times, want 1", got)
	}
	if n := count(t, `SELECT count(*) FROM sessions WHERE token_hash LIKE 'once-%'`); n != 1 {
		t.Errorf("%d sessions created, want 1", n)
	}
	if count(t, `SELECT count(*) FROM users WHERE email = $1 AND last_login_at IS NOT NULL`, email) != 1 {
		t.Error("last_login_at was not updated")
	}
}

func TestSignupCodeIsNotALoginLink(t *testing.T) {
	ctx := needDB(t)
	email := createUser(t, "purpose")
	wantErr(t, NewTokens(testPool).SaveSignupCode(ctx, email, "purpose-hash", time.Minute), nil)

	err := NewSessions(testPool).CreateFromLink(ctx, "purpose-hash", "s", client, time.Now().Add(time.Hour))
	wantErr(t, err, shared.ErrNotFound)
}

func TestFailedSessionDoesNotSpendTheLink(t *testing.T) {
	ctx := needDB(t)
	email := createUser(t, "rollback")
	wantErr(t, NewTokens(testPool).SaveLoginLink(ctx, email, "rollback-link", time.Minute), nil)

	sessions := NewSessions(testPool)
	badClient := dto.ClientInfo{IP: "not-an-ip"}
	if err := sessions.CreateFromLink(ctx, "rollback-link", "rollback", badClient, time.Now().Add(time.Hour)); err == nil {
		t.Fatal("expected an insert error")
	}
	wantErr(t, sessions.CreateFromLink(ctx, "rollback-link", "rollback", client, time.Now().Add(time.Hour)), nil)
}

func TestFindSessionUser(t *testing.T) {
	ctx := needDB(t)
	sessions := NewSessions(testPool)
	email := createUser(t, "session")
	createSession(t, email, "session-hash")

	user, err := sessions.FindUser(ctx, "session-hash")
	wantErr(t, err, nil)
	if user.Email != email || user.Username != "session" || user.ID == "" || user.SessionID == "" || user.ID == user.SessionID {
		t.Errorf("user = %+v", user)
	}
	_, err = sessions.FindUser(ctx, "unknown")
	wantErr(t, err, shared.ErrNotFound)

	exec(t, `UPDATE sessions SET expires_at = now() - interval '1s' WHERE token_hash = 'session-hash'`)
	_, err = sessions.FindUser(ctx, "session-hash")
	wantErr(t, err, shared.ErrNotFound)
}

func TestBlockedUser(t *testing.T) {
	ctx := needDB(t)
	sessions := NewSessions(testPool)
	email := createUser(t, "blocked")
	createSession(t, email, "blocked-hash")
	wantErr(t, NewTokens(testPool).SaveLoginLink(ctx, email, "blocked-link", time.Minute), nil)
	exec(t, `UPDATE users SET is_blocked = true WHERE email = $1`, email)

	_, err := sessions.FindUser(ctx, "blocked-hash")
	wantErr(t, err, shared.ErrNotFound)
	err = sessions.CreateFromLink(ctx, "blocked-link", "blocked-2", client, time.Now().Add(time.Hour))
	wantErr(t, err, shared.ErrNotFound)
}

func TestDeleteSessions(t *testing.T) {
	ctx := needDB(t)
	sessions := NewSessions(testPool)
	email, other := createUser(t, "delete"), createUser(t, "other")
	for _, hash := range []string{"d1", "d2", "d3"} {
		createSession(t, email, hash)
	}
	createSession(t, other, "other-hash")

	user, err := sessions.FindUser(ctx, "d1")
	wantErr(t, err, nil)

	wantErr(t, sessions.Delete(ctx, user.SessionID), nil)
	if n := count(t, `SELECT count(*) FROM sessions WHERE user_id = $1`, user.ID); n != 2 {
		t.Errorf("after Delete: %d sessions, want 2", n)
	}

	wantErr(t, sessions.DeleteAll(ctx, user.ID), nil)
	if n := count(t, `SELECT count(*) FROM sessions WHERE user_id = $1`, user.ID); n != 0 {
		t.Errorf("after DeleteAll: %d sessions, want 0", n)
	}
	_, err = sessions.FindUser(ctx, "other-hash")
	wantErr(t, err, nil)
}

func successes(n int, fn func(i int) error) int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := range n {
		wg.Go(func() {
			if fn(i) == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return ok
}
