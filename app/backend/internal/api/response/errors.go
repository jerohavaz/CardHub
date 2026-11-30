package response

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
)

func Error(err error, logger *zap.Logger) error {
	switch {
	case errors.Is(err, context.Canceled):
		return huma.NewError(http.StatusRequestTimeout, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return huma.NewError(http.StatusGatewayTimeout, "request timed out")
	default:
		logger.Error("operation failed", zap.String("error_type", fmt.Sprintf("%T", err)))
		return huma.NewError(http.StatusInternalServerError, "internal server error")
	}
}
