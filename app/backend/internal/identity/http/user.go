package identityhttp

import (
	"context"
	"net/http"

	"cardwise/backend/internal/api/middleware"
	identity "cardwise/backend/internal/identity/service"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
)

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

func registerUser(h huma.API, svc *identity.Service, logger *zap.Logger) {
	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID:   "get-me",
		Method:        http.MethodGet,
		Path:          "/v1/users/me",
		Summary:       "Get current user",
		Tags:          []string{"Users"},
		DefaultStatus: 200,
		Errors:        []int{401, 403, 404, 408, 500, 503, 504},
	}), func(ctx context.Context, in *emptyInput) (*getMeOutput, error) {
		userID, err := middleware.AuthenticatedUserID(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		result, err := svc.GetMe(ctx, userID)
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &getMeOutput{}
		out.Body.UserID = result.ID.String()
		out.Body.Email = result.Email
		out.Body.Username = result.Username
		out.Body.OnboardingRequired = result.RequiresOnboarding()
		return out, nil
	})

	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID:   "claim-username",
		Method:        http.MethodPost,
		Path:          "/v1/users/me/username",
		Summary:       "Claim username",
		Tags:          []string{"Users"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 404, 408, 409, 429, 500, 503, 504},
	}), func(ctx context.Context, in *claimUsernameInput) (*claimUsernameOutput, error) {
		userID, err := middleware.AuthenticatedUserID(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		result, err := svc.ClaimUsername(ctx, userID, in.Body.Username)
		if err != nil {
			return nil, publicError(err, logger)
		}
		out := &claimUsernameOutput{}
		if result.Username == nil {
			return nil, huma.NewError(http.StatusInternalServerError, "internal server error")
		}
		out.Body.Username = *result.Username
		return out, nil
	})
}
