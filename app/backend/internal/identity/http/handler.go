package identityhttp

import (
	"time"

	identity "cardhub/backend/internal/identity/service"

	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/zap"
)

const (
	operationTimeout = 5 * time.Second
	emailTimeout     = 25 * time.Second
)

func Register(h huma.API, svc *identity.Service, logger *zap.Logger) {
	registerAuth(h, svc, logger)
	registerSession(h, svc, logger)
	registerUser(h, svc, logger)
	registerEmailChange(h, svc, logger)
}
