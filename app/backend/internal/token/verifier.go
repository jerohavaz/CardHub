package token

import (
	"crypto/ed25519"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type Verifier struct {
	publicKey ed25519.PublicKey
	issuer    string
	audience  string
}

func (v *Verifier) Verify(raw string) (uuid.UUID, error) {
	claims := &jwt.RegisteredClaims{}

	parsed, err := jwt.ParseWithClaims(
		raw,
		claims,
		func(_ *jwt.Token) (any, error) {
			return v.publicKey, nil
		},
		jwt.WithValidMethods([]string{"EdDSA"}),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(5*time.Second),
	)

	if err != nil || !parsed.Valid {
		return uuid.Nil, errors.New("invalid access token")
	}

	id, err := uuid.Parse(claims.Subject)
	if err != nil || len(claims.Subject) != 36 || id == uuid.Nil {
		return uuid.Nil, errors.New("invalid JWT subject")
	}

	return id, nil
}

func NewVerifier(key ed25519.PublicKey, issuer, audience string) (*Verifier, error) {
	if len(key) != ed25519.PublicKeySize || issuer == "" || audience == "" {
		return nil, errors.New("invalid JWT verifier configuration")
	}
	return &Verifier{
		publicKey: append(ed25519.PublicKey(nil), key...),
		issuer:    issuer,
		audience:  audience,
	}, nil
}
