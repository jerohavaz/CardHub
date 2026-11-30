package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	identityv1 "cardhub/backend/protocol/gen/identity/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type passwordlessClient struct {
	identityv1.IdentityServiceClient
	t   *testing.T
	err error
}

func (c *passwordlessClient) check(ctx context.Context, protected, email bool) {
	c.t.Helper()
	md, _ := metadata.FromOutgoingContext(ctx)
	ids := md.Get("x-user-id")
	if protected && (len(ids) != 1 || ids[0] != testUserID) {
		c.t.Errorf("unexpected verified identity %v", ids)
	}
	if !protected && len(ids) != 0 {
		c.t.Errorf("unexpected public identity %v", ids)
	}
	d, ok := ctx.Deadline()
	if !ok {
		c.t.Error("missing deadline")
		return
	}
	remaining := time.Until(d)
	if email && remaining < 15*time.Second {
		c.t.Errorf("email deadline %v", remaining)
	}
	if !email && remaining > 5*time.Second {
		c.t.Errorf("ordinary deadline %v", remaining)
	}
}
func (c *passwordlessClient) RequestAuthChallenge(ctx context.Context, in *identityv1.RequestAuthChallengeRequest, _ ...grpc.CallOption) (*identityv1.RequestAuthChallengeResponse, error) {
	c.check(ctx, false, true)
	if in.GetEmail() != "test@example.com" {
		c.t.Error("wrong email")
	}
	return &identityv1.RequestAuthChallengeResponse{ChallengeId: testUserID, ExpiresIn: 600, ResendAfter: 60}, c.err
}
func (c *passwordlessClient) VerifyAuthChallenge(ctx context.Context, in *identityv1.VerifyAuthChallengeRequest, _ ...grpc.CallOption) (*identityv1.VerifyAuthChallengeResponse, error) {
	c.check(ctx, false, false)
	if in.GetChallengeId() != testUserID || in.GetCode() != "004281" {
		c.t.Error("incorrect challenge mapping")
	}
	return &identityv1.VerifyAuthChallengeResponse{AccessToken: "access", RefreshToken: "refresh", OnboardingRequired: true}, c.err
}
func (c *passwordlessClient) RefreshToken(ctx context.Context, in *identityv1.RefreshTokenRequest, _ ...grpc.CallOption) (*identityv1.RefreshTokenResponse, error) {
	c.check(ctx, false, false)
	if in.GetRefreshToken() != "refresh" {
		c.t.Error("wrong token")
	}
	return &identityv1.RefreshTokenResponse{AccessToken: "new-access", RefreshToken: "new-refresh"}, c.err
}
func (c *passwordlessClient) Logout(ctx context.Context, in *identityv1.LogoutRequest, _ ...grpc.CallOption) (*identityv1.LogoutResponse, error) {
	c.check(ctx, false, false)
	if in.GetRefreshToken() != "refresh" {
		c.t.Error("wrong token")
	}
	return &identityv1.LogoutResponse{}, c.err
}
func (c *passwordlessClient) LogoutAll(ctx context.Context, _ *identityv1.LogoutAllRequest, _ ...grpc.CallOption) (*identityv1.LogoutAllResponse, error) {
	c.check(ctx, true, false)
	return &identityv1.LogoutAllResponse{}, c.err
}
func (c *passwordlessClient) GetMe(ctx context.Context, _ *identityv1.GetMeRequest, _ ...grpc.CallOption) (*identityv1.GetMeResponse, error) {
	c.check(ctx, true, false)
	return &identityv1.GetMeResponse{UserId: testUserID, Email: "test@example.com", OnboardingRequired: true}, c.err
}
func (c *passwordlessClient) ClaimUsername(ctx context.Context, in *identityv1.ClaimUsernameRequest, _ ...grpc.CallOption) (*identityv1.ClaimUsernameResponse, error) {
	c.check(ctx, true, false)
	if in.GetUsername() != "pikachu" {
		c.t.Error("wrong username")
	}
	return &identityv1.ClaimUsernameResponse{Username: "pikachu"}, c.err
}
func (c *passwordlessClient) RequestEmailChange(ctx context.Context, in *identityv1.RequestEmailChangeRequest, _ ...grpc.CallOption) (*identityv1.RequestEmailChangeResponse, error) {
	c.check(ctx, true, true)
	if in.GetNewEmail() != "new@example.com" {
		c.t.Error("wrong new email")
	}
	return &identityv1.RequestEmailChangeResponse{EmailChangeRequestId: testUserID, ChallengeId: testUserID, ExpiresIn: 600, ResendAfter: 60}, c.err
}
func (c *passwordlessClient) AuthorizeEmailChange(ctx context.Context, in *identityv1.AuthorizeEmailChangeRequest, _ ...grpc.CallOption) (*identityv1.AuthorizeEmailChangeResponse, error) {
	c.check(ctx, true, true)
	if in.GetEmailChangeRequestId() != testUserID || in.GetChallengeId() != testUserID || in.GetCode() != "004281" {
		c.t.Error("wrong email change authorization")
	}
	return &identityv1.AuthorizeEmailChangeResponse{ChallengeId: testUserID, ExpiresIn: 600, ResendAfter: 60}, c.err
}
func (c *passwordlessClient) ConfirmEmailChange(ctx context.Context, in *identityv1.ConfirmEmailChangeRequest, _ ...grpc.CallOption) (*identityv1.ConfirmEmailChangeResponse, error) {
	c.check(ctx, true, true)
	if in.GetEmailChangeRequestId() != testUserID || in.GetChallengeId() != testUserID || in.GetCode() != "004281" {
		c.t.Error("wrong email change confirmation")
	}
	return &identityv1.ConfirmEmailChangeResponse{}, c.err
}

func TestPasswordlessRoutes(t *testing.T) {
	verifier, token := testAuth(t)
	fake := &passwordlessClient{t: t}
	router := Router(fakeClient{}, fake, verifier, zap.NewNop())
	codeBody := `{"challenge_id":"` + testUserID + `","code":"004281"}`
	changeBody := `{"email_change_request_id":"` + testUserID + `","challenge_id":"` + testUserID + `","code":"004281"}`
	cases := []struct {
		method, path, body, contains string
		protected                    bool
		want                         int
	}{
		{"POST", "/v1/auth/challenge", `{"email":"test@example.com"}`, `"expires_in":600`, false, 202},
		{"POST", "/v1/auth/verify", codeBody, `"onboarding_required":true`, false, 200},
		{"POST", "/v1/auth/refresh", `{"refresh_token":"refresh"}`, `"access_token":"new-access"`, false, 200},
		{"POST", "/v1/auth/logout", `{"refresh_token":"refresh"}`, "", false, 204},
		{"POST", "/v1/auth/logout-all", "", "", true, 204},
		{"GET", "/v1/users/me", "", `"username":null`, true, 200},
		{"POST", "/v1/users/me/username", `{"username":"pikachu"}`, `"username":"pikachu"`, true, 200},
		{"POST", "/v1/users/me/email-change", `{"new_email":"new@example.com"}`, `"email_change_request_id"`, true, 202},
		{"POST", "/v1/users/me/email-change/authorize", changeBody, `"challenge_id"`, true, 200},
		{"POST", "/v1/users/me/email-change/confirm", changeBody, "", true, 204},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-User-Id", "forged")
			if tc.protected {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.contains) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Error("missing cache control")
			}
			if tc.want == 204 && rec.Body.Len() != 0 {
				t.Error("unexpected response body")
			}
			if tc.protected {
				req = httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				rec = httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != 401 {
					t.Fatalf("unauthenticated got %d", rec.Code)
				}
			}
		})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/openapi.json", nil))
	var spec struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if _, ok := spec.Paths[tc.path]; !ok {
			t.Errorf("missing path %s", tc.path)
		}
	}
	for _, p := range []string{"/v1/auth/login", "/v1/auth/register"} {
		if _, ok := spec.Paths[p]; ok {
			t.Errorf("old path %s", p)
		}
	}
}
func TestPasswordlessErrorMapping(t *testing.T) {
	verifier, _ := testAuth(t)
	fake := &passwordlessClient{t: t}
	router := Router(fakeClient{}, fake, verifier, zap.NewNop())
	for _, tc := range []struct {
		code codes.Code
		want int
	}{{codes.ResourceExhausted, 429}, {codes.Unavailable, 503}, {codes.Unauthenticated, 401}, {codes.FailedPrecondition, 409}, {codes.Aborted, 409}, {codes.DeadlineExceeded, 504}, {codes.Internal, 502}} {
		fake.err = status.Error(tc.code, "backend failure")
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/challenge", strings.NewReader(`{"email":"test@example.com"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s", tc.code, rec.Code, rec.Body.String())
		}
	}
}
