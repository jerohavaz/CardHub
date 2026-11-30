package api

import (
	identityv1 "cardhub/backend/protocol/gen/identity/v1"
	"context"
	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
	"net/http"
	"time"
)

const (
	identityTimeout = 5 * time.Second
	emailTimeout    = 20 * time.Second
)

type challengeInput struct {
	Body struct {
		Email string `json:"email" format:"email" maxLength:"254"`
	}
}
type challengeBody struct {
	ChallengeID string `json:"challenge_id"`
	ExpiresIn   int32  `json:"expires_in" doc:"Lifetime in seconds"`
	ResendAfter int32  `json:"resend_after" doc:"Resend cooldown in seconds"`
}
type challengeOutput struct{ Body challengeBody }
type verifyInput struct {
	Body struct {
		ChallengeID string `json:"challenge_id" format:"uuid"`
		Code        string `json:"code" pattern:"^[0-9]{6}$"`
	}
}
type tokensBody struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}
type tokensOutput struct{ Body tokensBody }
type verifyOutput struct {
	Body struct {
		AccessToken        string `json:"access_token"`
		RefreshToken       string `json:"refresh_token"`
		OnboardingRequired bool   `json:"onboarding_required"`
	}
}
type refreshInput struct {
	Body struct {
		RefreshToken string `json:"refresh_token" minLength:"1" maxLength:"512"`
	}
}
type emptyInput struct{}
type getMeOutput struct {
	Body struct {
		UserID             string  `json:"user_id"`
		Email              string  `json:"email"`
		Username           *string `json:"username" nullable:"true"`
		OnboardingRequired bool    `json:"onboarding_required"`
	}
}
type claimUsernameInput struct {
	Body struct {
		Username string `json:"username" pattern:"^[a-zA-Z0-9_]{3,30}$"`
	}
}
type claimUsernameOutput struct {
	Body struct {
		Username string `json:"username"`
	}
}
type emailChangeInput struct {
	Body struct {
		NewEmail string `json:"new_email" format:"email" maxLength:"254"`
	}
}
type emailChangeOutput struct {
	Body struct {
		EmailChangeRequestID string `json:"email_change_request_id"`
		ChallengeID          string `json:"challenge_id"`
		ExpiresIn            int32  `json:"expires_in"`
		ResendAfter          int32  `json:"resend_after"`
	}
}
type emailChangeCodeInput struct {
	Body struct {
		EmailChangeRequestID string `json:"email_change_request_id" format:"uuid"`
		ChallengeID          string `json:"challenge_id" format:"uuid"`
		Code                 string `json:"code" pattern:"^[0-9]{6}$"`
	}
}

func registerIdentity(h huma.API, client identityv1.IdentityServiceClient, logger *zap.Logger) {

	huma.Register(h, huma.Operation{
		OperationID:   "request-auth-challenge",
		Method:        http.MethodPost,
		Path:          "/v1/auth/challenge",
		Summary:       "Request a sign-in code",
		Tags:          []string{"Authentication"},
		DefaultStatus: 202,
		Errors:        []int{400, 401, 403, 409, 429, 503, 504, 502},
	}, func(ctx context.Context, in *challengeInput) (*challengeOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, emailTimeout)
		defer cancel()
		result, err := client.RequestAuthChallenge(ctx, &identityv1.RequestAuthChallengeRequest{Email: in.Body.Email})
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &challengeOutput{Body: challengeBody{ChallengeID: result.GetChallengeId(), ExpiresIn: result.GetExpiresIn(), ResendAfter: result.GetResendAfter()}}, nil
	})

	huma.Register(h, huma.Operation{
		OperationID:   "verify-auth-challenge",
		Method:        http.MethodPost,
		Path:          "/v1/auth/verify",
		Summary:       "Verify a sign-in code",
		Tags:          []string{"Authentication"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 409, 429, 503, 504, 502},
	}, func(ctx context.Context, in *verifyInput) (*verifyOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, identityTimeout)
		defer cancel()
		result, err := client.VerifyAuthChallenge(ctx, &identityv1.VerifyAuthChallengeRequest{ChallengeId: in.Body.ChallengeID, Code: in.Body.Code})
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &verifyOutput{}
		out.Body.AccessToken = result.GetAccessToken()
		out.Body.RefreshToken = result.GetRefreshToken()
		out.Body.OnboardingRequired = result.GetOnboardingRequired()
		return out, nil
	})

	huma.Register(h, huma.Operation{
		OperationID:   "refresh-token",
		Method:        http.MethodPost,
		Path:          "/v1/auth/refresh",
		Summary:       "Rotate refresh token",
		Tags:          []string{"Sessions"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 409, 429, 503, 504, 502},
	}, func(ctx context.Context, in *refreshInput) (*tokensOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, identityTimeout)
		defer cancel()
		result, err := client.RefreshToken(ctx, &identityv1.RefreshTokenRequest{RefreshToken: in.Body.RefreshToken})
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &tokensOutput{Body: tokensBody{AccessToken: result.GetAccessToken(), RefreshToken: result.GetRefreshToken()}}, nil
	})

	huma.Register(h, huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          "/v1/auth/logout",
		Summary:       "Revoke refresh session",
		Tags:          []string{"Sessions"},
		DefaultStatus: 204,
		Errors:        []int{400, 401, 403, 409, 429, 503, 504, 502},
	}, func(ctx context.Context, in *refreshInput) (*struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, identityTimeout)
		defer cancel()
		_, err := client.Logout(ctx, &identityv1.LogoutRequest{RefreshToken: in.Body.RefreshToken})
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &struct{}{}, nil
	})

	huma.Register(h, requireAuth(huma.Operation{
		OperationID:   "logout-all",
		Method:        http.MethodPost,
		Path:          "/v1/auth/logout-all",
		Summary:       "Revoke all refresh sessions",
		Tags:          []string{"Sessions"},
		DefaultStatus: 204,
		Errors:        []int{400, 401, 403, 404, 409, 429, 503, 504, 502},
	}), func(ctx context.Context, in *emptyInput) (*struct{}, error) {
		ctx, err := authenticatedContext(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, identityTimeout)
		defer cancel()
		_, err = client.LogoutAll(ctx, &identityv1.LogoutAllRequest{})
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &struct{}{}, nil
	})

	huma.Register(h, requireAuth(huma.Operation{
		OperationID:   "get-me",
		Method:        http.MethodGet,
		Path:          "/v1/users/me",
		Summary:       "Get current user",
		Tags:          []string{"Users"},
		DefaultStatus: 200,
		Errors:        []int{401, 403, 404, 503, 504, 502},
	}), func(ctx context.Context, in *emptyInput) (*getMeOutput, error) {
		ctx, err := authenticatedContext(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, identityTimeout)
		defer cancel()
		result, err := client.GetMe(ctx, &identityv1.GetMeRequest{})
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &getMeOutput{}
		out.Body.UserID = result.GetUserId()
		out.Body.Email = result.GetEmail()
		out.Body.Username = result.Username
		out.Body.OnboardingRequired = result.GetOnboardingRequired()
		return out, nil
	})

	huma.Register(h, requireAuth(huma.Operation{
		OperationID:   "claim-username",
		Method:        http.MethodPost,
		Path:          "/v1/users/me/username",
		Summary:       "Claim username",
		Tags:          []string{"Users"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 404, 409, 429, 503, 504, 502},
	}), func(ctx context.Context, in *claimUsernameInput) (*claimUsernameOutput, error) {
		ctx, err := authenticatedContext(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, identityTimeout)
		defer cancel()
		result, err := client.ClaimUsername(ctx, &identityv1.ClaimUsernameRequest{Username: in.Body.Username})
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &claimUsernameOutput{}
		out.Body.Username = result.GetUsername()
		return out, nil
	})

	huma.Register(h, requireAuth(huma.Operation{
		OperationID:   "request-email-change",
		Method:        http.MethodPost,
		Path:          "/v1/users/me/email-change",
		Summary:       "Request email address change",
		Tags:          []string{"Account Security"},
		DefaultStatus: 202,
		Errors:        []int{400, 401, 403, 404, 409, 429, 503, 504, 502},
	}), func(ctx context.Context, in *emailChangeInput) (*emailChangeOutput, error) {
		ctx, err := authenticatedContext(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, emailTimeout)
		defer cancel()
		result, err := client.RequestEmailChange(ctx, &identityv1.RequestEmailChangeRequest{NewEmail: in.Body.NewEmail})
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &emailChangeOutput{}
		out.Body.EmailChangeRequestID = result.GetEmailChangeRequestId()
		out.Body.ChallengeID = result.GetChallengeId()
		out.Body.ExpiresIn = result.GetExpiresIn()
		out.Body.ResendAfter = result.GetResendAfter()
		return out, nil
	})

	huma.Register(h, requireAuth(huma.Operation{
		OperationID:   "authorize-email-change",
		Method:        http.MethodPost,
		Path:          "/v1/users/me/email-change/authorize",
		Summary:       "Verify current email and send new code",
		Tags:          []string{"Account Security"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 404, 409, 429, 503, 504, 502},
	}), func(ctx context.Context, in *emailChangeCodeInput) (*challengeOutput, error) {
		ctx, err := authenticatedContext(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, emailTimeout)
		defer cancel()
		result, err := client.AuthorizeEmailChange(ctx, &identityv1.AuthorizeEmailChangeRequest{EmailChangeRequestId: in.Body.EmailChangeRequestID, ChallengeId: in.Body.ChallengeID, Code: in.Body.Code})
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &challengeOutput{Body: challengeBody{ChallengeID: result.GetChallengeId(), ExpiresIn: result.GetExpiresIn(), ResendAfter: result.GetResendAfter()}}, nil
	})

	huma.Register(h, requireAuth(huma.Operation{
		OperationID:   "confirm-email-change",
		Method:        http.MethodPost,
		Path:          "/v1/users/me/email-change/confirm",
		Summary:       "Verify new email and complete change",
		Tags:          []string{"Account Security"},
		DefaultStatus: 204,
		Errors:        []int{400, 401, 403, 404, 409, 429, 503, 504, 502},
	}), func(ctx context.Context, in *emailChangeCodeInput) (*struct{}, error) {
		ctx, err := authenticatedContext(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, emailTimeout)
		defer cancel()
		_, err = client.ConfirmEmailChange(ctx, &identityv1.ConfirmEmailChangeRequest{EmailChangeRequestId: in.Body.EmailChangeRequestID, ChallengeId: in.Body.ChallengeID, Code: in.Body.Code})
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &struct{}{}, nil
	})
}
