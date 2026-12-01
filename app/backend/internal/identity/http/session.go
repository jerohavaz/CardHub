package identityhttp

import (
	"context"
	"net/http"

	"cardwise/backend/internal/api/middleware"
	identity "cardwise/backend/internal/identity/service"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
)

type tokensBody struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type (
	tokensOutput struct{ Body tokensBody }
	refreshInput struct {
		Body struct {
			RefreshToken string `json:"refresh_token" minLength:"1" maxLength:"512"`
		}
	}
)

type emptyInput struct{}

func registerSession(h huma.API, svc *identity.Service, logger *zap.Logger) {
	huma.Register(h, huma.Operation{
		OperationID:   "refresh-token",
		Method:        http.MethodPost,
		Path:          "/v1/auth/refresh",
		Summary:       "Rotate refresh token",
		Tags:          []string{"Sessions"},
		DefaultStatus: 200,
		Errors:        []int{400, 401, 403, 408, 409, 429, 500, 503, 504},
	}, func(ctx context.Context, in *refreshInput) (*tokensOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		result, err := svc.RefreshToken(ctx, in.Body.RefreshToken)
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &tokensOutput{Body: tokensBody{
			AccessToken:  result.AccessToken,
			RefreshToken: result.RefreshToken,
		}}, nil
	})

	huma.Register(h, huma.Operation{
		OperationID:   "logout",
		Method:        http.MethodPost,
		Path:          "/v1/auth/logout",
		Summary:       "Revoke refresh session",
		Tags:          []string{"Sessions"},
		DefaultStatus: 204,
		Errors:        []int{400, 401, 403, 408, 409, 429, 500, 503, 504},
	}, func(ctx context.Context, in *refreshInput) (*struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		err := svc.Logout(ctx, in.Body.RefreshToken)
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &struct{}{}, nil
	})

	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID:   "logout-all",
		Method:        http.MethodPost,
		Path:          "/v1/auth/logout-all",
		Summary:       "Revoke all refresh sessions",
		Tags:          []string{"Sessions"},
		DefaultStatus: 204,
		Errors:        []int{400, 401, 403, 404, 408, 409, 429, 500, 503, 504},
	}), func(ctx context.Context, in *emptyInput) (*struct{}, error) {
		userID, err := middleware.AuthenticatedUserID(ctx)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		err = svc.LogoutAll(ctx, userID)
		if err != nil {
			return nil, publicError(err, logger)
		}
		return &struct{}{}, nil
	})
}
