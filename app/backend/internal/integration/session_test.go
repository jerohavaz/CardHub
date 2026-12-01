package integration

import (
	"net/http"
	"testing"

	identity "cardwise/backend/internal/identity/service"
)

func TestRefreshRollback(t *testing.T) {
	f := setup(t)
	_, r := f.signIn(testEmail)
	f.signer.fail = true
	_, err := f.svc.RefreshToken(f.ctx, r.RefreshToken)
	requireError(t, err, errInjected)
	f.signer.fail = false
	next, err := f.svc.RefreshToken(f.ctx, r.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.RefreshToken(f.ctx, r.RefreshToken)
	requireError(t, err, identity.ErrInvalidSession)
	if err = f.svc.Logout(f.ctx, next.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if f.count("SELECT count(*) FROM refresh_sessions WHERE revoked_at IS NULL") != 0 {
		t.Fatal("logout failed")
	}
}

func TestSessionHTTP(t *testing.T) {
	f := setup(t)
	_, r := f.signIn(testEmail)
	body := map[string]string{"refresh_token": r.RefreshToken}
	next := decode[authResponse](t, f.http(http.MethodPost, "/v1/auth/refresh", body, "", 200))
	if next.Refresh == "" || next.Refresh == r.RefreshToken || next.Access == "" {
		t.Fatal("invalid rotation")
	}
	f.http(http.MethodPost, "/v1/auth/refresh", body, "", 401)
	f.http(
		http.MethodPost,
		"/v1/auth/logout",
		map[string]string{"refresh_token": next.Refresh},
		"",
		204,
	)
	f.http(
		http.MethodPost,
		"/v1/auth/refresh",
		map[string]string{"refresh_token": next.Refresh},
		"",
		401,
	)
	f.allowResend(testEmail)
	_, r = f.signIn(testEmail)
	f.http(http.MethodPost, "/v1/auth/logout-all", nil, r.AccessToken, 204)
	f.http(
		http.MethodPost,
		"/v1/auth/refresh",
		map[string]string{"refresh_token": r.RefreshToken},
		"",
		401,
	)
}
