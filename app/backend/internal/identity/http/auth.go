package identityhttp

import (
	"context"
	"net/http"

	identity "cardwise/backend/internal/identity/service"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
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

type (
	challengeOutput struct{ Body challengeBody }
	verifyInput     struct {
		Body struct {
			ChallengeID string `json:"challenge_id" format:"uuid"`
			Code        string `json:"code" pattern:"^[0-9]{6}$"`
		}
	}
)

type verifyOutput struct {
	Body struct {
		AccessToken        string `json:"access_token"`
		RefreshToken       string `json:"refresh_token"`
		OnboardingRequired bool   `json:"onboarding_required"`
	}
}

func registerAuth(h huma.API, svc *identity.Service, logger *zap.Logger) {
	huma.Register(h, huma.Operation{
		OperationID:   "request-auth-challenge",
		Method:        http.MethodPost,
		Path:          "/v1/auth/challenge",
		Summary:       "Request a sign-in code",
		Tags:          []string{"Authentication"},
		DefaultStatus: 202,
		Errors:        []int{400, 401, 403, 408, 409, 429, 500, 503, 504},
	}, func(ctx context.Context, in *challengeInput) (*challengeOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, emailTimeout)
		defer cancel()
		result, err := svc.RequestAuthChallenge(ctx, in.Body.Email)
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &challengeOutput{Body: challengeBody{
			ChallengeID: result.ChallengeID.String(),
			ExpiresIn:   result.ExpiresIn,
			ResendAfter: result.ResendAfter,
		}}, nil
	})

	huma.Register(h, huma.Operation{
		OperationID:   "verify-auth-challenge",
		Method:        http.MethodPost,
		Path:          "/v1/auth/verify",
		Summary:       "Verify a sign-in code",
		Tags:          []string{"Authentication"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 408, 409, 429, 500, 503, 504},
	}, func(ctx context.Context, in *verifyInput) (*verifyOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		id, err := parseChallengeID(in.Body.ChallengeID)
		if err != nil {
			return nil, publicError(err, logger)
		}
		result, err := svc.VerifyAuthChallenge(ctx, id, in.Body.Code)
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &verifyOutput{}
		out.Body.AccessToken = result.AccessToken
		out.Body.RefreshToken = result.RefreshToken
		out.Body.OnboardingRequired = result.OnboardingRequired
		return out, nil
	})
}
