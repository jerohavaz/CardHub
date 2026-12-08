package cataloghttp

import (
	"context"
	"net/http"

	"cardwise/backend/internal/api/middleware"
	"cardwise/backend/internal/catalog/service"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
)

type filtersInput struct {
	Locale string `query:"locale" default:"de" maxLength:"20"`
}

type filtersOutput struct{ Body service.Filters }

func setOutput(set service.CatalogSet) service.CatalogSet {
	if set.Logo != nil && *set.Logo != "" && set.UUID != "" {
		url := "/v1/catalog/sets/" + set.UUID + "/logo"
		set.Logo = &url
	} else {
		set.Logo = nil
	}
	return set
}

func registerFilters(h huma.API, svc *service.Service, logger *zap.Logger) {
	huma.Register(h, middleware.RequireAuth(huma.Operation{
		OperationID: "get-catalog-filters",
		Method:      http.MethodGet,
		Path:        "/v1/catalog/filters",
		Summary:     "Get local filter options and sets ordered newest first",
		Tags:        []string{"Catalog"},
	}), func(ctx context.Context, in *filtersInput) (*filtersOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, operationTimeout)
		defer cancel()
		filters, err := svc.GetFilters(ctx, in.Locale)
		if err != nil {
			return nil, publicError(err, logger)
		}
		for i, set := range filters.Sets {
			filters.Sets[i] = setOutput(set)
		}
		return &filtersOutput{Body: filters}, nil
	})
}
