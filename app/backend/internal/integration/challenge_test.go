package integration

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	identity "cardwise/backend/internal/identity/service"
)

func TestFailedAttemptsPersist(t *testing.T) {
	f := setup(t)
	c := f.request(testEmail)
	for i := 0; i < f.cfg.MaxAttempts; i++ {
		_, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, wrongCode(f.mail.code))
		requireError(t, err, identity.ErrInvalidChallenge)
	}
	if f.challenge(c.ChallengeID).FailedAttempts != f.cfg.MaxAttempts {
		t.Fatal("failed attempts lost")
	}
	_, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code)
	requireError(t, err, identity.ErrInvalidChallenge)
}

func TestResendExpiryAndDeliveryFailure(t *testing.T) {
	f := setup(t)
	c := f.request(testEmail)
	oldCode := f.mail.code
	f.http(http.MethodPost, "/v1/auth/challenge", map[string]string{"email": testEmail}, "", 429)
	var err error
	f.allowResend(testEmail)
	next := f.request(testEmail)
	_, err = f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, oldCode)
	requireError(t, err, identity.ErrInvalidChallenge)
	// Keep the database expiry constraint valid while aging the challenge.
	f.exec(
		"UPDATE auth_challenges SET created_at=now()-interval '12 minutes', expires_at=now()-interval '1 minute' WHERE id=$1",
		next.ChallengeID,
	)
	_, err = f.svc.VerifyAuthChallenge(f.ctx, next.ChallengeID, f.mail.code)
	requireError(t, err, identity.ErrInvalidChallenge)
	f.allowResend(testEmail)
	f.mail.fail = true
	f.http(http.MethodPost, "/v1/auth/challenge", map[string]string{"email": testEmail}, "", 503)
	if f.count("SELECT count(*) FROM auth_challenges WHERE invalidated_at IS NULL") != 0 {
		t.Fatal("failed send left an active challenge")
	}
}

func TestLimitsAcrossChallenges(t *testing.T) {
	f := setup(t)
	for i := 0; i < 3; i++ {
		c := f.request(testEmail)
		for j := 0; j < f.cfg.MaxAttempts; j++ {
			_, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, wrongCode(f.mail.code))
			requireError(t, err, identity.ErrInvalidChallenge)
		}
		f.allowResend(testEmail)
	}
	c := f.request(testEmail)
	_, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code)
	requireError(t, err, identity.ErrRateLimited)
	f.allowResend(testEmail)
	f.request(testEmail)
	f.allowResend(testEmail)
	_, err = f.svc.RequestAuthChallenge(f.ctx, testEmail)
	requireError(t, err, identity.ErrRateLimited)
}

func TestGlobalChallengeBudget(t *testing.T) {
	f := setup(t)
	// Populate historical issuance records without sending mail. One slot remains.
	f.exec(`INSERT INTO auth_challenges (email,purpose,code_mac,expires_at,invalidated_at)
        SELECT 'budget-' || n || '@example.com','sign_in',decode(repeat('00',32),'hex'),now()+interval '10 minutes',now()
        FROM generate_series(1,$1::integer) n`, f.cfg.MaxRequestsGlobal-1)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			_, err := f.svc.RequestAuthChallenge(f.ctx, fmt.Sprintf("last-%d@example.com", i))
			results <- err
		}(i)
	}
	successes, limited := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, identity.ErrRateLimited) {
			limited++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 ||
		limited != 1 ||
		int64(f.count("SELECT count(*) FROM auth_challenges")) != f.cfg.MaxRequestsGlobal {
		t.Fatal("global budget not enforced atomically")
	}
	f.http(
		http.MethodPost,
		"/v1/auth/challenge",
		map[string]string{"email": "blocked@example.com"},
		"",
		429,
	)
	f.exec(
		"UPDATE auth_challenges SET created_at=now()-interval '2 hours' WHERE email LIKE 'budget-%'",
	)
	f.request("after-window@example.com")
}
