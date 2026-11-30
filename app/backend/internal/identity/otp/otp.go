// Package otp provides cryptographic primitives for six-digit email challenges.
package otp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"math/big"
)

func Generate() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("generate OTP: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func MAC(secret []byte, challengeID, purpose, code string) []byte {
	h := hmac.New(sha256.New, secret)
	// hash.Hash.Write never returns an error.
	_, _ = fmt.Fprintf(h, "cardwise:otp:v1\x00%s\x00%s\x00%s", challengeID, purpose, code)
	return h.Sum(nil)
}

func Verify(secret []byte, challengeID, purpose, code string, expected []byte) bool {
	return hmac.Equal(MAC(secret, challengeID, purpose, code), expected)
}
