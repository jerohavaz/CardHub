package api

import (
	"context"

	"cardhub/backend/gateway/internal/auth"

	"github.com/danielgtaylor/huma/v2"
	"google.golang.org/grpc/metadata"
)

func requireAuth(op huma.Operation) huma.Operation {
	op.Security = []map[string][]string{{"BearerAuth": {}}}
	return op
}

func authenticatedContext(ctx context.Context) (context.Context, error) {
	userID, ok := auth.UserID(ctx)
	if !ok {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	md.Set("x-user-id", userID)
	return metadata.NewOutgoingContext(ctx, md), nil
}
