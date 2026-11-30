package grpc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cardhub/backend/identity/internal/service"
	identityv1 "cardhub/backend/protocol/gen/identity/v1"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Handler struct {
	identityv1.UnimplementedIdentityServiceServer
	svc *service.Service
	log *zap.Logger
}

var _ identityv1.IdentityServiceServer = (*Handler)(nil)

func New(svc *service.Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Authentication

func (h *Handler) RequestAuthChallenge(ctx context.Context, req *identityv1.RequestAuthChallengeRequest) (*identityv1.RequestAuthChallengeResponse, error) {
	challenge, err := h.svc.RequestAuthChallenge(ctx, req.GetEmail())
	if err != nil {
		return nil, h.mapError(err)
	}

	return &identityv1.RequestAuthChallengeResponse{
		ChallengeId: challenge.ChallengeID,
		ExpiresIn:   challenge.ExpiresIn,
		ResendAfter: challenge.ResendAfter,
	}, nil
}

func (h *Handler) VerifyAuthChallenge(ctx context.Context, req *identityv1.VerifyAuthChallengeRequest) (*identityv1.VerifyAuthChallengeResponse, error) {
	result, err := h.svc.VerifyAuthChallenge(ctx, req.GetChallengeId(), req.GetCode())
	if err != nil {
		return nil, h.mapError(err)
	}

	return &identityv1.VerifyAuthChallengeResponse{
		AccessToken:        result.AccessToken,
		RefreshToken:       result.RefreshToken,
		OnboardingRequired: result.OnboardingRequired,
	}, nil
}

// Sessions

func (h *Handler) RefreshToken(ctx context.Context, req *identityv1.RefreshTokenRequest) (*identityv1.RefreshTokenResponse, error) {
	tokens, err := h.svc.RefreshToken(ctx, req.GetRefreshToken())
	if err != nil {
		return nil, h.mapError(err)
	}

	return &identityv1.RefreshTokenResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
	}, nil
}

func (h *Handler) Logout(ctx context.Context, req *identityv1.LogoutRequest) (*identityv1.LogoutResponse, error) {
	if err := h.svc.Logout(ctx, req.GetRefreshToken()); err != nil {
		return nil, h.mapError(err)
	}
	return &identityv1.LogoutResponse{}, nil
}

func (h *Handler) LogoutAll(ctx context.Context, _ *identityv1.LogoutAllRequest) (*identityv1.LogoutAllResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.LogoutAll(ctx, userID); err != nil {
		return nil, h.mapError(err)
	}
	return &identityv1.LogoutAllResponse{}, nil
}

// Users

func (h *Handler) GetMe(ctx context.Context, _ *identityv1.GetMeRequest) (*identityv1.GetMeResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return nil, err
	}
	user, err := h.svc.GetMe(ctx, userID)
	if err != nil {
		return nil, h.mapError(err)
	}

	return &identityv1.GetMeResponse{
		UserId:             user.ID,
		Email:              user.Email,
		Username:           user.Username,
		OnboardingRequired: user.RequiresOnboarding(),
	}, nil
}

func (h *Handler) ClaimUsername(ctx context.Context, req *identityv1.ClaimUsernameRequest) (*identityv1.ClaimUsernameResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return nil, err
	}
	user, err := h.svc.ClaimUsername(ctx, userID, req.GetUsername())
	if err != nil {
		return nil, h.mapError(err)
	}
	if user.Username == nil {
		return nil, h.mapError(errors.New("username claim returned no username"))
	}
	return &identityv1.ClaimUsernameResponse{Username: *user.Username}, nil
}

// Email change

func (h *Handler) RequestEmailChange(ctx context.Context, req *identityv1.RequestEmailChangeRequest) (*identityv1.RequestEmailChangeResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return nil, err
	}
	result, err := h.svc.RequestEmailChange(ctx, userID, req.GetNewEmail())
	if err != nil {
		return nil, h.mapError(err)
	}

	return &identityv1.RequestEmailChangeResponse{
		EmailChangeRequestId: result.EmailChangeRequestID,
		ChallengeId:          result.ChallengeID,
		ExpiresIn:            result.ExpiresIn,
		ResendAfter:          result.ResendAfter,
	}, nil
}

func (h *Handler) AuthorizeEmailChange(ctx context.Context, req *identityv1.AuthorizeEmailChangeRequest) (*identityv1.AuthorizeEmailChangeResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return nil, err
	}
	challenge, err := h.svc.AuthorizeEmailChange(ctx, userID, req.GetEmailChangeRequestId(), req.GetChallengeId(), req.GetCode())
	if err != nil {
		return nil, h.mapError(err)
	}

	return &identityv1.AuthorizeEmailChangeResponse{
		ChallengeId: challenge.ChallengeID,
		ExpiresIn:   challenge.ExpiresIn,
		ResendAfter: challenge.ResendAfter,
	}, nil
}

func (h *Handler) ConfirmEmailChange(ctx context.Context, req *identityv1.ConfirmEmailChangeRequest) (*identityv1.ConfirmEmailChangeResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ConfirmEmailChange(ctx, userID, req.GetEmailChangeRequestId(), req.GetChallengeId(), req.GetCode()); err != nil {
		return nil, h.mapError(err)
	}
	return &identityv1.ConfirmEmailChangeResponse{}, nil
}

// authenticatedUserID extracts the identity verified by the gateway. Metadata
// itself is not authentication: the gRPC server must restrict access to trusted
// internal callers, and the gateway must set this header from verified JWTs only.
func authenticatedUserID(ctx context.Context) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "missing authentication")
	}
	ids := md.Get("x-user-id")
	if len(ids) != 1 || strings.TrimSpace(ids[0]) == "" {
		return "", status.Error(codes.Unauthenticated, "missing or ambiguous user identity")
	}
	return ids[0], nil
}

// mapError translates domain errors to safe public gRPC statuses. Do not expose
// wrapped persistence or SMTP errors or log request bodies, OTPs, or tokens.
func (h *Handler) mapError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request timed out")
	case errors.Is(err, service.ErrInvalidEmail):
		return status.Error(codes.InvalidArgument, "invalid email")
	case errors.Is(err, service.ErrInvalidUsername):
		return status.Error(codes.InvalidArgument, "invalid username")
	case errors.Is(err, service.ErrInvalidID):
		return status.Error(codes.InvalidArgument, "invalid ID")
	case errors.Is(err, service.ErrInvalidChallenge):
		return status.Error(codes.Unauthenticated, "invalid or expired authentication challenge")
	case errors.Is(err, service.ErrInvalidSession):
		return status.Error(codes.Unauthenticated, "invalid or expired session")
	case errors.Is(err, service.ErrAccountDisabled):
		return status.Error(codes.PermissionDenied, "account disabled")
	case errors.Is(err, service.ErrNotFound):
		return status.Error(codes.NotFound, "user not found")
	case errors.Is(err, service.ErrUsernameTaken):
		return status.Error(codes.AlreadyExists, "username already taken")
	case errors.Is(err, service.ErrEmailTaken):
		return status.Error(codes.AlreadyExists, "email already taken")
	case errors.Is(err, service.ErrUsernameAlreadyClaimed):
		return status.Error(codes.FailedPrecondition, "username already claimed")
	case errors.Is(err, service.ErrInvalidEmailChange):
		return status.Error(codes.FailedPrecondition, "invalid or expired email change request")
	case errors.Is(err, service.ErrConflict):
		return status.Error(codes.Aborted, "conflicting operation")
	case errors.Is(err, service.ErrRateLimited):
		return status.Error(codes.ResourceExhausted, "authentication rate limit exceeded")
	case errors.Is(err, service.ErrMailUnavailable):
		return status.Error(codes.Unavailable, "email delivery unavailable")
	default:
		// Avoid logging arbitrary error messages which may contain sensitive data.
		h.log.Error("identity operation failed", zap.String("error_type", fmt.Sprintf("%T", err)))
		return status.Error(codes.Internal, "internal server error")
	}
}
