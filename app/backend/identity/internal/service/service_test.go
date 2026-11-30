package service

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"go.uber.org/zap"
)

const testUserID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
const testChangeID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

var errFake = errors.New("simulated failure")

type fakeState struct {
	now         time.Time
	users       map[string]User
	challenges  map[string]AuthChallenge
	changes     map[string]EmailChangeRequest
	sessions    map[string]string
	failSession bool
}

type fakeStore struct{ state *fakeState }

func (f *fakeStore) repositories() Repositories {
	return Repositories{Users: fakeUsers{f.state}, Challenges: fakeChallenges{f.state}, Sessions: fakeSessions{f.state}, EmailChanges: fakeChanges{f.state}}
}

// Fake rollback semantics, not a substitute for PostgreSQL integration tests.
func (f *fakeStore) WithinTx(_ context.Context, fn func(Repositories) error) error {
	original := *f.state
	original.users = maps.Clone(f.state.users)
	original.challenges = maps.Clone(f.state.challenges)
	original.changes = maps.Clone(f.state.changes)
	original.sessions = maps.Clone(f.state.sessions)
	if err := fn(f.repositories()); err != nil {
		*f.state = original
		return err
	}
	return nil
}

type fakeUsers struct{ s *fakeState }

func (f fakeUsers) GetByID(_ context.Context, id string) (User, error) {
	u, ok := f.s.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
func (f fakeUsers) GetByIDForUpdate(ctx context.Context, id string) (User, error) {
	return f.GetByID(ctx, id)
}
func (f fakeUsers) GetByEmail(_ context.Context, email string) (User, error) {
	for _, u := range f.s.users {
		if u.Email == email {
			return u, nil
		}
	}
	return User{}, ErrNotFound
}
func (f fakeUsers) GetOrCreateVerified(ctx context.Context, email string) (User, error) {
	u, err := f.GetByEmail(ctx, email)
	if err == nil {
		return u, nil
	}
	u = User{ID: testUserID, Email: email, IsActive: true, EmailVerifiedAt: f.s.now}
	f.s.users[u.ID] = u
	return u, nil
}
func (f fakeUsers) ClaimUsername(ctx context.Context, id, name string) (User, error) {
	u, err := f.GetByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	u.Username = &name
	f.s.users[id] = u
	return u, nil
}
func (f fakeUsers) UpdateEmail(ctx context.Context, id, old, new string) (User, error) {
	u, err := f.GetByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	if u.Email != old {
		return User{}, ErrConflict
	}
	if _, err := f.GetByEmail(ctx, new); err == nil {
		return User{}, ErrEmailTaken
	}
	u.Email = new
	f.s.users[id] = u
	return u, nil
}

type fakeChallenges struct{ s *fakeState }

func (f fakeChallenges) LockEmails(context.Context, ...string) error { return nil }
func (f fakeChallenges) Create(_ context.Context, c AuthChallenge) (AuthChallenge, error) {
	c.CreatedAt = f.s.now
	f.s.challenges[c.ID] = c
	return c, nil
}
func (f fakeChallenges) GetByID(_ context.Context, id string) (AuthChallenge, error) {
	c, ok := f.s.challenges[id]
	if !ok {
		return AuthChallenge{}, ErrInvalidChallenge
	}
	return c, nil
}
func (f fakeChallenges) GetByIDForUpdate(ctx context.Context, id string) (AuthChallenge, error) {
	return f.GetByID(ctx, id)
}
func (f fakeChallenges) CountRecent(_ context.Context, email string, since time.Time) (int64, error) {
	var n int64
	for _, c := range f.s.challenges {
		if c.Email == email && !c.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}
func (f fakeChallenges) CountRecentFailedAttempts(_ context.Context, email string, since time.Time) (int64, error) {
	var n int64
	for _, c := range f.s.challenges {
		if c.Email == email && !c.CreatedAt.Before(since) {
			n += int64(c.FailedAttempts)
		}
	}
	return n, nil
}
func (f fakeChallenges) LastRequestedAt(_ context.Context, email string, p ChallengePurpose) (*time.Time, error) {
	var last *time.Time
	for _, c := range f.s.challenges {
		if c.Email == email && c.Purpose == p && (last == nil || c.CreatedAt.After(*last)) {
			t := c.CreatedAt
			last = &t
		}
	}
	return last, nil
}
func (f fakeChallenges) InvalidatePendingSignIn(ctx context.Context, email string) error {
	for id, c := range f.s.challenges {
		if c.Email == email && c.Purpose == PurposeSignIn {
			_ = f.Invalidate(ctx, id)
		}
	}
	return nil
}
func (f fakeChallenges) InvalidatePendingEmailChange(ctx context.Context, id string, p ChallengePurpose) error {
	for cid, c := range f.s.challenges {
		if c.EmailChangeRequestID != nil && *c.EmailChangeRequestID == id && c.Purpose == p {
			_ = f.Invalidate(ctx, cid)
		}
	}
	return nil
}
func (f fakeChallenges) Invalidate(ctx context.Context, id string) error {
	c, err := f.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if c.ConsumedAt == nil && c.InvalidatedAt == nil {
		t := f.s.now
		c.InvalidatedAt = &t
		f.s.challenges[id] = c
	}
	return nil
}
func (f fakeChallenges) RecordFailure(ctx context.Context, id string, max int) error {
	c, err := f.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if c.FailedAttempts >= max || c.ConsumedAt != nil || c.InvalidatedAt != nil || !c.ExpiresAt.After(f.s.now) {
		return ErrInvalidChallenge
	}
	c.FailedAttempts++
	f.s.challenges[id] = c
	return nil
}
func (f fakeChallenges) Consume(ctx context.Context, id string, max int) error {
	c, err := f.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if c.FailedAttempts >= max || c.ConsumedAt != nil || c.InvalidatedAt != nil || !c.ExpiresAt.After(f.s.now) {
		return ErrInvalidChallenge
	}
	t := f.s.now
	c.ConsumedAt = &t
	f.s.challenges[id] = c
	return nil
}

type fakeSessions struct{ s *fakeState }

func (f fakeSessions) CreateSession(_ context.Context, id, hash string, _ time.Time) error {
	if f.s.failSession {
		return errFake
	}
	f.s.sessions[hash] = id
	return nil
}
func (f fakeSessions) RotateSession(_ context.Context, old, new string, _ time.Time) (string, error) {
	id, ok := f.s.sessions[old]
	if !ok {
		return "", ErrInvalidSession
	}
	delete(f.s.sessions, old)
	f.s.sessions[new] = id
	return id, nil
}
func (f fakeSessions) RevokeSession(_ context.Context, hash string) error {
	delete(f.s.sessions, hash)
	return nil
}
func (f fakeSessions) RevokeAllSessions(_ context.Context, id string) error {
	for hash, uid := range f.s.sessions {
		if uid == id {
			delete(f.s.sessions, hash)
		}
	}
	return nil
}

type fakeChanges struct{ s *fakeState }

func (f fakeChanges) Create(_ context.Context, r EmailChangeRequest) (EmailChangeRequest, error) {
	r.ID = testChangeID
	r.CreatedAt = f.s.now
	f.s.changes[r.ID] = r
	return r, nil
}
func (f fakeChanges) GetByID(_ context.Context, id string) (EmailChangeRequest, error) {
	r, ok := f.s.changes[id]
	if !ok {
		return EmailChangeRequest{}, ErrInvalidEmailChange
	}
	return r, nil
}
func (f fakeChanges) GetByIDForUpdate(ctx context.Context, id string) (EmailChangeRequest, error) {
	return f.GetByID(ctx, id)
}
func (f fakeChanges) CancelPending(_ context.Context, id string) error {
	for rid, r := range f.s.changes {
		if r.UserID == id && r.CancelledAt == nil && r.CompletedAt == nil {
			t := f.s.now
			r.CancelledAt = &t
			f.s.changes[rid] = r
		}
	}
	return nil
}
func (f fakeChanges) Authorize(ctx context.Context, id, user string) error {
	r, err := f.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if r.UserID != user || r.AuthorizedAt != nil {
		return ErrInvalidEmailChange
	}
	t := f.s.now
	r.AuthorizedAt = &t
	f.s.changes[id] = r
	return nil
}
func (f fakeChanges) Complete(ctx context.Context, id, user string) error {
	r, err := f.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if r.UserID != user || r.AuthorizedAt == nil {
		return ErrInvalidEmailChange
	}
	t := f.s.now
	r.CompletedAt = &t
	f.s.changes[id] = r
	return nil
}

type fakeMailer struct {
	code, email      string
	purpose          ChallengePurpose
	fail, failNotify bool
	notified         string
}

func (f *fakeMailer) send(email, code string, p ChallengePurpose) error {
	f.email, f.code, f.purpose = email, code, p
	if f.fail {
		return errFake
	}
	return nil
}
func (f *fakeMailer) SendSignInCode(_ context.Context, e, c string, _ int) error {
	return f.send(e, c, PurposeSignIn)
}
func (f *fakeMailer) SendEmailChangeAuthorizationCode(_ context.Context, e, c string, _ int) error {
	return f.send(e, c, PurposeAuthorizeEmailChange)
}
func (f *fakeMailer) SendNewEmailVerificationCode(_ context.Context, e, c string, _ int) error {
	return f.send(e, c, PurposeVerifyNewEmail)
}
func (f *fakeMailer) SendEmailChanged(_ context.Context, e string) error {
	f.notified = e
	if f.failNotify {
		return errFake
	}
	return nil
}

type fakeSigner struct{ fail bool }

func (f *fakeSigner) Issue(id string) (string, error) {
	if f.fail {
		return "", errFake
	}
	return "signed-for-" + id, nil
}

func setup(t *testing.T) (*Service, *fakeState, *fakeMailer, *fakeSigner) {
	t.Helper()
	state := &fakeState{now: time.Now().UTC(), users: map[string]User{}, challenges: map[string]AuthChallenge{}, sessions: map[string]string{}, changes: map[string]EmailChangeRequest{}}
	store := &fakeStore{state}
	mail := &fakeMailer{}
	signer := &fakeSigner{}
	svc, err := New(store.repositories(), store, mail, signer, DefaultConfig(bytes.Repeat([]byte{1}, 32), 30*24*time.Hour), zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return state.now }
	return svc, state, mail, signer
}
func mustRequest(t *testing.T, s *Service, email string) Challenge {
	t.Helper()
	c, err := s.RequestAuthChallenge(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func wrongCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}
func requireError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestSignInAndOnboarding(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	c := mustRequest(t, s, " User@Example.com ")
	if len(state.users) != 0 || m.email != "user@example.com" {
		t.Fatal("account created before proof or email not normalized")
	}
	result, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	if err != nil || !result.OnboardingRequired || len(state.sessions) != 1 {
		t.Fatalf("verification: %+v %v", result, err)
	}
	_, err = s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	requireError(t, err, ErrInvalidChallenge)
	u, err := s.ClaimUsername(ctx, testUserID, "collector")
	if err != nil || u.RequiresOnboarding() {
		t.Fatalf("username: %+v %v", u, err)
	}
	_, err = s.ClaimUsername(ctx, testUserID, "different")
	requireError(t, err, ErrUsernameAlreadyClaimed)
	state.now = state.now.Add(time.Minute)
	next := mustRequest(t, s, m.email)
	result, err = s.VerifyAuthChallenge(ctx, next.ChallengeID, m.code)
	if err != nil || result.OnboardingRequired || len(state.users) != 1 {
		t.Fatalf("returning user: %+v %v", result, err)
	}
}
func TestFailedAttemptsPersist(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	c := mustRequest(t, s, "user@example.com")
	for i := 0; i < s.cfg.MaxAttempts; i++ {
		_, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, wrongCode(m.code))
		requireError(t, err, ErrInvalidChallenge)
	}
	if state.challenges[c.ChallengeID].FailedAttempts != s.cfg.MaxAttempts {
		t.Fatal("failed attempts lost")
	}
	_, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	requireError(t, err, ErrInvalidChallenge)
}
func TestRollbackOnSessionFailure(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	c := mustRequest(t, s, "user@example.com")
	state.failSession = true
	_, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	requireError(t, err, errFake)
	if len(state.users) != 0 || state.challenges[c.ChallengeID].ConsumedAt != nil {
		t.Fatal("partial authentication committed")
	}
	state.failSession = false
	if _, err = s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code); err != nil {
		t.Fatal(err)
	}
}
func TestResendExpiryAndDeliveryFailure(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	c := mustRequest(t, s, "user@example.com")
	_, err := s.RequestAuthChallenge(ctx, m.email)
	requireError(t, err, ErrRateLimited)
	state.now = state.now.Add(time.Minute)
	next := mustRequest(t, s, m.email)
	_, err = s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	requireError(t, err, ErrInvalidChallenge)
	state.now = state.now.Add(s.cfg.OTPTTL)
	_, err = s.VerifyAuthChallenge(ctx, next.ChallengeID, m.code)
	requireError(t, err, ErrInvalidChallenge)
	m.fail = true
	_, err = s.RequestAuthChallenge(ctx, m.email)
	requireError(t, err, ErrMailUnavailable)
	for _, c := range state.challenges {
		if c.InvalidatedAt == nil {
			t.Fatal("failed send left an active challenge")
		}
	}
}
func TestRefreshRollback(t *testing.T) {
	s, state, m, signer := setup(t)
	ctx := context.Background()
	c := mustRequest(t, s, "user@example.com")
	result, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	if err != nil {
		t.Fatal(err)
	}
	signer.fail = true
	_, err = s.RefreshToken(ctx, result.RefreshToken)
	requireError(t, err, errFake)
	if _, ok := state.sessions[hashRefreshToken(result.RefreshToken)]; !ok {
		t.Fatal("old refresh token lost on signing failure")
	}
	signer.fail = false
	next, err := s.RefreshToken(ctx, result.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.RefreshToken(ctx, result.RefreshToken)
	requireError(t, err, ErrInvalidSession)
	if err = s.Logout(ctx, next.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if len(state.sessions) != 0 {
		t.Fatal("logout failed")
	}
}
func TestEmailChange(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	c := mustRequest(t, s, "old@example.com")
	if _, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code); err != nil {
		t.Fatal(err)
	}
	change, err := s.RequestEmailChange(ctx, testUserID, "new@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if m.purpose != PurposeAuthorizeEmailChange || m.email != "old@example.com" {
		t.Fatal("wrong old address delivery")
	}
	_, err = s.VerifyAuthChallenge(ctx, change.ChallengeID, m.code)
	requireError(t, err, ErrInvalidChallenge)
	_, err = s.AuthorizeEmailChange(ctx, testChangeID, change.EmailChangeRequestID, change.ChallengeID, m.code)
	requireError(t, err, ErrInvalidEmailChange)
	next, err := s.AuthorizeEmailChange(ctx, testUserID, change.EmailChangeRequestID, change.ChallengeID, m.code)
	if err != nil {
		t.Fatal(err)
	}
	if m.email != "new@example.com" || m.purpose != PurposeVerifyNewEmail {
		t.Fatal("wrong new address delivery")
	}
	m.failNotify = true
	if err = s.ConfirmEmailChange(ctx, testUserID, change.EmailChangeRequestID, next.ChallengeID, m.code); err != nil {
		t.Fatal(err)
	}
	if state.users[testUserID].Email != "new@example.com" || len(state.sessions) != 0 || m.notified != "old@example.com" {
		t.Fatal("email change incomplete")
	}
	err = s.ConfirmEmailChange(ctx, testUserID, change.EmailChangeRequestID, next.ChallengeID, m.code)
	requireError(t, err, ErrInvalidEmailChange)
}

func TestLimitsAcrossChallenges(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		c := mustRequest(t, s, "user@example.com")
		for j := 0; j < s.cfg.MaxAttempts; j++ {
			_, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, wrongCode(m.code))
			requireError(t, err, ErrInvalidChallenge)
		}
		state.now = state.now.Add(s.cfg.ResendCooldown)
	}
	c := mustRequest(t, s, "user@example.com")
	_, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	requireError(t, err, ErrRateLimited)
	state.now = state.now.Add(s.cfg.ResendCooldown)
	_ = mustRequest(t, s, "user@example.com")
	state.now = state.now.Add(s.cfg.ResendCooldown)
	_, err = s.RequestAuthChallenge(ctx, "user@example.com")
	requireError(t, err, ErrRateLimited)
}

func TestDisabledAccount(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	state.users[testUserID] = User{ID: testUserID, Email: "user@example.com", IsActive: false}
	c := mustRequest(t, s, "user@example.com")
	_, err := s.VerifyAuthChallenge(ctx, c.ChallengeID, m.code)
	requireError(t, err, ErrAccountDisabled)
	if len(state.sessions) != 0 || state.challenges[c.ChallengeID].ConsumedAt == nil {
		t.Fatal("disabled account authenticated or code not consumed")
	}
}

func TestEmailChangeFailurePersists(t *testing.T) {
	s, state, m, _ := setup(t)
	ctx := context.Background()
	state.users[testUserID] = User{ID: testUserID, Email: "old@example.com", IsActive: true}
	change, err := s.RequestEmailChange(ctx, testUserID, "new@example.com")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.AuthorizeEmailChange(ctx, testUserID, change.EmailChangeRequestID, change.ChallengeID, wrongCode(m.code))
	requireError(t, err, ErrInvalidChallenge)
	if state.challenges[change.ChallengeID].FailedAttempts != 1 {
		t.Fatal("authorization failure not persisted")
	}
	next, err := s.AuthorizeEmailChange(ctx, testUserID, change.EmailChangeRequestID, change.ChallengeID, m.code)
	if err != nil {
		t.Fatal(err)
	}
	err = s.ConfirmEmailChange(ctx, testUserID, change.EmailChangeRequestID, next.ChallengeID, wrongCode(m.code))
	requireError(t, err, ErrInvalidChallenge)
	if state.challenges[next.ChallengeID].FailedAttempts != 1 || state.users[testUserID].Email != "old@example.com" {
		t.Fatal("confirmation failure incorrectly handled")
	}
}
