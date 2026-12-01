package examplehttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	"cardwise/backend/internal/api/middleware"
	"cardwise/backend/internal/api/response"
	example "cardwise/backend/internal/example/service"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type exampleBody struct {
	ID   string `json:"id" doc:"Generated example UUID"`
	Name string `json:"name" doc:"Display name"`
}

type exampleOutput struct{ Body exampleBody }

type createInput struct {
	Body struct {
		Name string `json:"name" minLength:"1" maxLength:"120"`
	}
}

type getInput struct {
	ID string `path:"id" doc:"Example UUID"`
}

func Register(h huma.API, svc *example.Service, logger *zap.Logger) {
	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID:   "create-example",
		Method:        http.MethodPost,
		Path:          "/v1/examples",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create an example",
	}), func(ctx context.Context, in *createInput) (*exampleOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		out, err := svc.Create(ctx, in.Body.Name)
		if err != nil {
			return nil, publicError(err, logger)
		}

		return &exampleOutput{Body: exampleBody{ID: out.ID.String(), Name: out.Name}}, nil
	})

	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID: "get-example",
		Method:      http.MethodGet,
		Path:        "/v1/examples/{id}",
		Summary:     "Get an example by UUID",
	}), func(ctx context.Context, in *getInput) (*exampleOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()

		id, err := uuid.Parse(in.ID)
		if err != nil || len(in.ID) != 36 || id == uuid.Nil {
			return nil, publicError(example.ErrInvalidID, logger)
		}
		out, err := svc.Get(ctx, id)
		if err != nil {
			return nil, publicError(err, logger)
		}

		return &exampleOutput{Body: exampleBody{ID: out.ID.String(), Name: out.Name}}, nil
	})
}

func publicError(err error, logger *zap.Logger) error {
	switch {
	case errors.Is(err, example.ErrInvalidID):
		return huma.Error400BadRequest("invalid ID")
	case errors.Is(err, example.ErrInvalidName):
		return huma.Error400BadRequest("name must be 1-120 characters")
	case errors.Is(err, example.ErrNotFound):
		return huma.Error404NotFound("resource not found")
	default:
		return response.Error(err, logger)
	}
}
