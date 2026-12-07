package cataloghttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"cardwise/backend/internal/api/middleware"
	"cardwise/backend/internal/api/response"
	"cardwise/backend/internal/catalog/service"
	"cardwise/backend/internal/catalog/store"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

type SearchInput struct {
	Q      string `query:"q" maxLength:"120"`
	Locale string `query:"locale" default:"de" maxLength:"20"`
	Limit  int    `query:"limit" default:"30" minimum:"1" maximum:"100"`
	Offset int    `query:"offset" default:"0" minimum:"0" maximum:"2147483647"`
}

type GetInput struct {
	ID string `path:"id"`
}

type SearchOutput struct {
	Body []store.Card
}

type GetOutput struct {
	Body store.Card
}

type PriceHistoryInput struct {
	ID       string `path:"id"`
	Provider string `query:"provider" default:"cardmarket" maxLength:"40"`
	Limit    int    `query:"limit" default:"100" minimum:"1" maximum:"365"`
	Offset   int    `query:"offset" default:"0" minimum:"0" maximum:"2147483647"`
}

type PriceHistoryOutput struct {
	Body []map[string]any
}

func links(c store.Card) store.Card {
	if c.ImageLow != nil {
		v := "/v1/catalog/cards/" + c.ID + "/image/low"
		c.ImageLow = &v
	}
	if c.ImageHigh != nil {
		v := "/v1/catalog/cards/" + c.ID + "/image/high"
		c.ImageHigh = &v
	}
	return c
}

func Register(h huma.API, r chi.Router, s *service.Service, logger *zap.Logger) {
	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID: "search-catalog", Method: http.MethodGet,
		Path: "/v1/catalog/cards", Summary: "Search the local card catalog",
	}), func(ctx context.Context, in *SearchInput) (*SearchOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cards, err := s.Store.Search(ctx, in.Locale, strings.TrimSpace(in.Q), in.Limit, in.Offset)
		if err != nil {
			return nil, response.Error(err, logger)
		}
		for i := range cards {
			cards[i] = links(cards[i])
		}
		return &SearchOutput{Body: cards}, nil
	})

	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID: "get-catalog-card", Method: http.MethodGet,
		Path: "/v1/catalog/cards/{id}", Summary: "Get a card by UUID",
	}), func(ctx context.Context, in *GetInput) (*GetOutput, error) {
		if _, err := uuid.Parse(in.ID); err != nil {
			return nil, huma.Error400BadRequest("invalid card UUID")
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		card, err := s.Store.Get(ctx, in.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, huma.Error404NotFound("card not found")
		}
		if err != nil {
			return nil, response.Error(err, logger)
		}
		return &GetOutput{Body: links(card)}, nil
	})

	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID: "get-catalog-price-history", Method: http.MethodGet,
		Path: "/v1/catalog/cards/{id}/prices", Summary: "Get stored marketplace price history",
	}), func(ctx context.Context, in *PriceHistoryInput) (*PriceHistoryOutput, error) {
		if _, err := uuid.Parse(in.ID); err != nil {
			return nil, huma.Error400BadRequest("invalid card UUID")
		}
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if _, err := s.Store.Get(ctx, in.ID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, huma.Error404NotFound("card not found")
			}
			return nil, response.Error(err, logger)
		}
		prices, err := s.Store.PriceHistory(ctx, in.ID, in.Provider, in.Limit, in.Offset)
		if err != nil {
			return nil, response.Error(err, logger)
		}
		return &PriceHistoryOutput{Body: prices}, nil
	})

	r.Get("/v1/catalog/cards/{id}/image/{quality}", func(w http.ResponseWriter, r *http.Request) {
		serveImage(w, r, s, logger)
	})
}

func serveImage(w http.ResponseWriter, r *http.Request, s *service.Service, logger *zap.Logger) {
	id := chi.URLParam(r, "id")
	quality := chi.URLParam(r, "quality")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "invalid card UUID", http.StatusBadRequest)
		return
	}
	if quality != "low" && quality != "high" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	card, err := s.Store.Get(ctx, id)
	cancel()
	if errors.Is(err, pgx.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		logger.Error("catalog image lookup failed", zap.Error(err))
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	key := card.ImageLow
	if quality == "high" {
		key = card.ImageHigh
	}
	if key == nil || s.Assets == nil {
		http.NotFound(w, r)
		return
	}
	res, err := s.Assets.Get(r.Context(), *key)
	if err != nil {
		http.Error(w, "storage unavailable", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		http.NotFound(w, r)
		return
	}
	if res.StatusCode != http.StatusOK {
		http.Error(w, "storage unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if _, err := io.Copy(w, res.Body); err != nil {
		logger.Debug("catalog image stream interrupted", zap.Error(err))
	}
}
