package service

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUsernameTaken      = errors.New("username already taken")
	ErrEmailTaken         = errors.New("email already taken")
	ErrInvalidChallenge   = errors.New("invalid or expired authentication challenge")
	ErrInvalidEmailChange = errors.New("invalid or expired email change request")
	ErrConflict           = errors.New("conflicting persistence operation")
)

type User struct {
	ID              string
	Email           string
	Username        *string
	IsActive        bool
	EmailVerifiedAt time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (u User) RequiresOnboarding() bool { return u.Username == nil }

type ChallengePurpose string

const (
	PurposeSignIn               ChallengePurpose = "sign_in"
	PurposeAuthorizeEmailChange ChallengePurpose = "authorize_email_change"
	PurposeVerifyNewEmail       ChallengePurpose = "verify_new_email"
)

type AuthChallenge struct {
	ID                   string
	Email                string
	Purpose              ChallengePurpose
	EmailChangeRequestID *string
	CodeMAC              []byte
	FailedAttempts       int
	ExpiresAt            time.Time
	ConsumedAt           *time.Time
	InvalidatedAt        *time.Time
	CreatedAt            time.Time
}

type EmailChangeRequest struct {
	ID           string
	UserID       string
	CurrentEmail string
	NewEmail     string
	AuthorizedAt *time.Time
	CompletedAt  *time.Time
	CancelledAt  *time.Time
	ExpiresAt    time.Time
	CreatedAt    time.Time
}

type UserRepository interface {
	GetByID(ctx context.Context, id string) (User, error)
	GetByEmail(ctx context.Context, email string) (User, error)
	GetByIDForUpdate(ctx context.Context, id string) (User, error)
	GetOrCreateVerified(ctx context.Context, email string) (User, error)
	ClaimUsername(ctx context.Context, userID, username string) (User, error)
	UpdateEmail(ctx context.Context, userID, currentEmail, newEmail string) (User, error)
}

type SessionRepository interface {
	CreateSession(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error
	RotateSession(ctx context.Context, oldTokenHash, newTokenHash string, expiresAt time.Time) (string, error)
	RevokeSession(ctx context.Context, tokenHash string) error
	RevokeAllSessions(ctx context.Context, userID string) error
}

type ChallengeRepository interface {
	LockEmails(ctx context.Context, emails ...string) error
	Create(ctx context.Context, challenge AuthChallenge) (AuthChallenge, error)
	GetByID(ctx context.Context, id string) (AuthChallenge, error)
	GetByIDForUpdate(ctx context.Context, id string) (AuthChallenge, error)
	CountRecent(ctx context.Context, email string, since time.Time) (int64, error)
	CountRecentFailedAttempts(ctx context.Context, email string, since time.Time) (int64, error)
	LastRequestedAt(ctx context.Context, email string, purpose ChallengePurpose) (*time.Time, error)
	InvalidatePendingSignIn(ctx context.Context, email string) error
	InvalidatePendingEmailChange(ctx context.Context, requestID string, purpose ChallengePurpose) error
	Invalidate(ctx context.Context, id string) error
	RecordFailure(ctx context.Context, id string, maxAttempts int) error
	Consume(ctx context.Context, id string, maxAttempts int) error
}

type EmailChangeRepository interface {
	Create(ctx context.Context, request EmailChangeRequest) (EmailChangeRequest, error)
	GetByID(ctx context.Context, id string) (EmailChangeRequest, error)
	GetByIDForUpdate(ctx context.Context, id string) (EmailChangeRequest, error)
	CancelPending(ctx context.Context, userID string) error
	Authorize(ctx context.Context, id, userID string) error
	Complete(ctx context.Context, id, userID string) error
}

// Repositories are transaction-scoped when passed to WithinTx.
// Do not retain them or start background work with them.
type Repositories struct {
	Users        UserRepository
	Sessions     SessionRepository
	Challenges   ChallengeRepository
	EmailChanges EmailChangeRepository
}

type TransactionManager interface {
	WithinTx(ctx context.Context, fn func(Repositories) error) error
}
