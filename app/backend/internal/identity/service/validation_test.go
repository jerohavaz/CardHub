package service

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	email, err := normalizeEmail(" User@Example.com ")
	if err != nil || email != "user@example.com" {
		t.Fatalf("unexpected normalization: %q, %v", email, err)
	}
	for _, value := range []string{"", "invalid", "Name <user@example.com>", "user@example.com\r\nBcc: other@example.com", strings.Repeat("a", 255) + "@example.com"} {
		if _, err := normalizeEmail(value); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("expected invalid email: %v", err)
		}
	}
}
func TestInputPatterns(t *testing.T) {
	if !validID("123e4567-e89b-12d3-a456-426614174000") || validID("not-a-uuid") {
		t.Fatal("UUID validation")
	}
	if !codePattern.MatchString("000123") || codePattern.MatchString("12345") || codePattern.MatchString("12345a") {
		t.Fatal("OTP validation")
	}
	if !usernamePattern.MatchString("Card_123") || usernamePattern.MatchString("ab") || usernamePattern.MatchString("a-b") {
		t.Fatal("username validation")
	}
}
func TestRefreshTokenValidation(t *testing.T) {
	token, err := generateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if !validRefreshToken(token) || validRefreshToken(token+"=") || validRefreshToken("invalid") {
		t.Fatal("refresh token validation")
	}
	if len(hashRefreshToken(token)) != 64 {
		t.Fatal("refresh token digest length")
	}
}
