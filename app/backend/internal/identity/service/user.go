package service

import (
	"context"
	"regexp"
	"strings"
)

func (s *Service) GetMe(ctx context.Context, userID string) (User, error) {
	if !validID(userID) {
		return User{}, ErrInvalidID
	}
	user, err := s.repos.Users.GetByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if !user.IsActive {
		return User{}, ErrAccountDisabled
	}
	return user, nil
}

func (s *Service) ClaimUsername(ctx context.Context, userID, username string) (User, error) {
	if !validID(userID) {
		return User{}, ErrInvalidID
	}
	username = strings.TrimSpace(username)
	if !usernamePattern.MatchString(username) {
		return User{}, ErrInvalidUsername
	}
	var result User
	err := s.tx.WithinTx(ctx, func(r Repositories) error {
		user, err := r.Users.GetByIDForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		if !user.IsActive {
			return ErrAccountDisabled
		}
		if user.Username != nil {
			if *user.Username != username {
				return ErrUsernameAlreadyClaimed
			}
			result = user // idempotent retry of the same claim
			return nil
		}
		result, err = r.Users.ClaimUsername(ctx, userID, username)
		return err
	})
	if err != nil {
		return User{}, err
	}
	return result, nil
}

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]{3,30}$`)
