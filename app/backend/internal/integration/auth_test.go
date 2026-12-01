package integration

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"cardwise/backend/internal/identity/otp"
	identity "cardwise/backend/internal/identity/service"

	"github.com/google/uuid"
)

type challengeResponse struct {
	ID string `json:"challenge_id"`
}

type authResponse struct {
	Access     string `json:"access_token"`
	Refresh    string `json:"refresh_token"`
	Onboarding bool   `json:"onboarding_required"`
}

func TestSignInAndOnboarding(t *testing.T) {
	f := setup(t)
	c := f.request(" User@Example.com ")
	if f.count("SELECT count(*) FROM users") != 0 || f.mail.email != "user@example.com" {
		t.Fatal("account created before proof or email not normalized")
	}
	r, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code)
	if err != nil || !r.OnboardingRequired ||
		f.count("SELECT count(*) FROM refresh_sessions") != 1 {
		t.Fatalf("verification failed: %v", err)
	}
	u, err := f.store.Repositories().Users.GetByEmail(f.ctx, "user@example.com")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code)
	requireError(t, err, identity.ErrInvalidChallenge)
	u, err = f.svc.ClaimUsername(f.ctx, u.ID, "collector")
	if err != nil || u.RequiresOnboarding() {
		t.Fatalf("username claim failed: %v", err)
	}
	_, err = f.svc.ClaimUsername(f.ctx, u.ID, "different")
	requireError(t, err, identity.ErrUsernameAlreadyClaimed)
	f.allowResend(u.Email)
	_, r = f.signIn(u.Email)
	if r.OnboardingRequired || f.count("SELECT count(*) FROM users") != 1 {
		t.Fatal("returning account not reused")
	}
}

func TestRollbackOnSessionFailure(t *testing.T) {
	f := setup(t)
	c := f.request(testEmail)
	// Reject session insertion at the real database boundary, after user creation
	// and OTP consumption have already happened inside the transaction.
	f.exec("ALTER TABLE refresh_sessions ADD CONSTRAINT test_reject_session CHECK (false)")
	rec := f.http(
		http.MethodPost,
		"/v1/auth/verify",
		map[string]string{"challenge_id": c.ChallengeID.String(), "code": f.mail.code},
		"",
		500,
	)
	if strings.Contains(rec.Body.String(), "test_reject_session") {
		t.Fatal("database details leaked")
	}
	if f.count("SELECT count(*) FROM users") != 0 || f.challenge(c.ChallengeID).ConsumedAt != nil {
		t.Fatal("partial authentication committed")
	}
	f.exec("ALTER TABLE refresh_sessions DROP CONSTRAINT test_reject_session")
	if _, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code); err != nil {
		t.Fatal(err)
	}
}

func TestDisabledAccount(t *testing.T) {
	f := setup(t)
	f.exec(
		"INSERT INTO users (email,is_active,email_verified_at) VALUES ($1,false,now())",
		testEmail,
	)
	c := f.request(testEmail)
	_, err := f.svc.VerifyAuthChallenge(f.ctx, c.ChallengeID, f.mail.code)
	requireError(t, err, identity.ErrAccountDisabled)
	if f.count("SELECT count(*) FROM refresh_sessions") != 0 ||
		f.challenge(c.ChallengeID).ConsumedAt == nil {
		t.Fatal("disabled account authenticated or code not consumed")
	}
}

func TestConcurrentOTPConsumption(t *testing.T) {
	f := setup(t)
	c := f.request(testEmail)
	code := f.mail.code
	type outcome struct {
		result identity.AuthResult
		err    error
	}
	results := make(chan outcome, 2)
	for i := 0; i < 2; i++ {
		go func() {
			r, err := f.svc.VerifyAuthChallenge(
				f.ctx,
				c.ChallengeID,
				code,
			)
			results <- outcome{
				r,
				err,
			}
		}()
	}
	successes := 0
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err == nil {
			successes++
			if !r.result.OnboardingRequired {
				t.Error("expected onboarding")
			}
		} else if !errors.Is(r.err, identity.ErrInvalidChallenge) {
			t.Errorf("unexpected verification error: %v", r.err)
		}
	}
	if successes != 1 || f.count("SELECT count(*) FROM refresh_sessions") != 1 {
		t.Fatal("expected exactly one session")
	}
}

func TestPasswordlessHTTP(t *testing.T) {
	f := setup(t)
	c := decode[challengeResponse](
		t,
		f.http(
			http.MethodPost,
			"/v1/auth/challenge",
			map[string]string{"email": testEmail},
			"",
			202,
		),
	)
	if c.ID == "" || len(f.mail.code) != 6 {
		t.Fatal("invalid challenge")
	}
	body := map[string]string{"challenge_id": c.ID, "code": wrongCode(f.mail.code)}
	f.http(http.MethodPost, "/v1/auth/verify", body, "", 401)
	if f.challenge(uuid.MustParse(c.ID)).FailedAttempts != 1 {
		t.Fatal("attempt not persisted")
	}
	const leadingZeroCode = "004281"
	f.exec(
		"UPDATE auth_challenges SET code_mac=$1 WHERE id::text=$2",
		otp.MAC(f.cfg.OTPSecret, c.ID, string(identity.PurposeSignIn), leadingZeroCode),
		c.ID,
	)
	body["code"] = leadingZeroCode
	a := decode[authResponse](t, f.http(http.MethodPost, "/v1/auth/verify", body, "", 200))
	if a.Access == "" || a.Refresh == "" || !a.Onboarding {
		t.Fatal("missing authentication result")
	}
	f.http(http.MethodPost, "/v1/auth/verify", body, "", 401)
	f.http(http.MethodGet, "/v1/users/me", nil, a.Access, 200)
}
