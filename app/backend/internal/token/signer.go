package token

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type Config struct {
	Issuer    string
	Audience  string
	AccessTTL time.Duration
}

type Signer struct {
	privateKey ed25519.PrivateKey
	config     Config
}

func NewSigner(
	keyPath string,
	cfg Config,
) (*Signer, error) {
	if cfg.Issuer == "" ||
		cfg.Audience == "" ||
		cfg.AccessTTL <= 0 {
		return nil, errors.New("invalid JWT configuration")
	}

	privateKey, err := readPrivateKey(keyPath)
	if err != nil {
		return nil, err
	}

	return &Signer{privateKey: privateKey, config: cfg}, nil
}

func (s *Signer) Issue(userID uuid.UUID) (string, error) {
	if userID == uuid.Nil {
		return "", errors.New("user ID is required")
	}

	now := time.Now().UTC()

	claims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		Issuer:    s.config.Issuer,
		Audience:  jwt.ClaimStrings{s.config.Audience},
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.config.AccessTTL)),
	}

	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)

	signed, err := t.SignedString(s.privateKey)
	if err != nil {
		return "", fmt.Errorf("sign access token: %w", err)
	}

	return signed, nil
}

// PublicKey returns a copy of the verification key derived from the signing key.
func (s *Signer) PublicKey() ed25519.PublicKey {
	return append(ed25519.PublicKey(nil), s.privateKey.Public().(ed25519.PublicKey)...)
}
