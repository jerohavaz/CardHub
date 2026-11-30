package api

import (
	"net/http"

	mw "cardhub/backend/internal/api/middleware"
	examplehttp "cardhub/backend/internal/example/http"
	exampleservice "cardhub/backend/internal/example/service"
	identityhttp "cardhub/backend/internal/identity/http"
	identityservice "cardhub/backend/internal/identity/service"
	"cardhub/backend/internal/token"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func Router(
	exampleService *exampleservice.Service,
	identityService *identityservice.Service,
	verifier *token.Verifier,
	logger *zap.Logger,
) http.Handler {
	r := chi.NewRouter()

	r.Use(mw.RequestLogger(logger))
	r.Use(mw.Recover(logger))

	// Protect all routes except the explicit public allowlist.
	r.Use(mw.Authenticate(verifier))

	r.Get("/healthz", health)

	cfg := huma.DefaultConfig("CardHub API", "0.1.0")
	cfg.Info.Description = "CardHub authenticated REST API"

	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"BearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "JWT",
			Description:  "Enter your access token obtained from /v1/auth/verify",
		},
	}

	h := humachi.New(r, cfg)

	examplehttp.Register(h, exampleService, logger)
	identityhttp.Register(h, identityService, logger)

	return r
}
