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

// ChallengeID generates an RFC 4122 version 4 UUID without another dependency.
func ChallengeID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate challenge ID: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func MAC(secret []byte, challengeID, purpose, code string) []byte {
	h := hmac.New(sha256.New, secret)
	fmt.Fprintf(h, "cardwise:otp:v1\x00%s\x00%s\x00%s", challengeID, purpose, code)
	return h.Sum(nil)
}

func Verify(secret []byte, challengeID, purpose, code string, expected []byte) bool {
	return hmac.Equal(MAC(secret, challengeID, purpose, code), expected)
}
