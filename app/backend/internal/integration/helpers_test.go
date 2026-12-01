package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	identity "cardwise/backend/internal/identity/service"

	"github.com/google/uuid"
)

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) request(email string) identity.Challenge {
	f.t.Helper()
	c, err := f.svc.RequestAuthChallenge(f.ctx, email)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fixture) challenge(id uuid.UUID) identity.AuthChallenge {
	f.t.Helper()
	c, err := f.store.Repositories().Challenges.GetByID(f.ctx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

// Age only the request timestamp, not the process clock. No sleeps are needed,
// and SQL time-based guards continue to use real PostgreSQL time.
func (f *fixture) allowResend(email string) {
	f.t.Helper()
	f.exec(
		"UPDATE auth_challenges SET created_at = LEAST(created_at, now() - interval '2 minutes') WHERE email = $1",
		email,
	)
}

func (f *fixture) signIn(email string) (identity.User, identity.AuthResult) {
	f.t.Helper()
	c := f.request(email)
	r, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code)
	if err != nil {
		f.t.Fatal(err)
	}
	u, err := f.store.Repositories().Users.GetByEmail(f.ctx, email)
	if err != nil {
		f.t.Fatal(err)
	}
	return u, r
}

func (f *fixture) http(
	method, path string,
	body any,
	access string,
	want int,
) *httptest.ResponseRecorder {
	f.t.Helper()
	var payload string
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		payload = string(b)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(payload)).WithContext(f.ctx)
	req.Header.Set("Content-Type", "application/json")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	if rec.Code != want {
		f.t.Fatalf("%s %s: got %d, want %d", method, path, rec.Code, want)
	}
	if strings.HasPrefix(path, "/v1/auth/") || strings.HasPrefix(path, "/v1/users/me") {
		if rec.Header().Get("Cache-Control") != "no-store" {
			f.t.Fatal("missing no-store")
		}
	}
	if want == http.StatusNoContent && rec.Body.Len() != 0 {
		f.t.Fatal("unexpected response body")
	}
	return rec
}

func decode[T any](t *testing.T, r *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func requireError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func wrongCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

// Captures mail rather than delivering it to external SMTP. Failure injection
// is limited to the external boundary, not the database.
type captureMailer struct {
	code, email, changed string
	purpose              identity.ChallengePurpose
	fail, failNotify     bool
}

func (m *captureMailer) send(email, code string, purpose identity.ChallengePurpose) error {
	m.email, m.code, m.purpose = email, code, purpose
	if m.fail {
		return errInjected
	}
	return nil
}

func (m *captureMailer) SendSignInCode(_ context.Context, email, code string, _ int) error {
	return m.send(email, code, identity.PurposeSignIn)
}

func (m *captureMailer) SendEmailChangeAuthorizationCode(
	_ context.Context,
	email, code string,
	_ int,
) error {
	return m.send(email, code, identity.PurposeAuthorizeEmailChange)
}

func (m *captureMailer) SendNewEmailVerificationCode(
	_ context.Context,
	email, code string,
	_ int,
) error {
	return m.send(email, code, identity.PurposeVerifyNewEmail)
}

func (m *captureMailer) SendEmailChanged(_ context.Context, email string) error {
	m.changed = email
	if m.failNotify {
		return errInjected
	}
	return nil
}
