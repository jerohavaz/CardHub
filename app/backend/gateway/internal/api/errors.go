package api

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func publicError(err error, logger *zap.Logger) error {
	switch status.Code(err) {
	case codes.InvalidArgument:
		return huma.Error400BadRequest(
			status.Convert(err).Message(),
		)
	case codes.AlreadyExists:
		return huma.Error409Conflict(status.Convert(err).Message())
	case codes.FailedPrecondition:
		return huma.Error409Conflict(status.Convert(err).Message())
	case codes.Aborted:
		return huma.Error409Conflict("conflicting operation")
	case codes.ResourceExhausted:
		return huma.NewError(http.StatusTooManyRequests, "too many requests, try again later")
	case codes.Canceled:
		return huma.NewError(http.StatusRequestTimeout, "request canceled")
	case codes.Unauthenticated:
		return huma.Error401Unauthorized("unauthorized")
	case codes.PermissionDenied:
		return huma.Error403Forbidden("forbidden")
	case codes.NotFound:
		return huma.Error404NotFound("resource not found")
	case codes.DeadlineExceeded:
		return huma.Error504GatewayTimeout("service timed out")
	case codes.Unavailable:
		return huma.Error503ServiceUnavailable("service unavailable")
	default:
		logger.Error("backend gRPC error", zap.String("code", status.Code(err).String()))
		return huma.Error502BadGateway("backend request failed")
	}
}
