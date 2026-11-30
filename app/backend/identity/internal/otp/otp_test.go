package otp

import (
	"bytes"
	"regexp"
	"testing"
)

func TestGenerate(t *testing.T) {
	for i := 0; i < 100; i++ {
		code, err := Generate()
		if err != nil || !regexp.MustCompile(`^[0-9]{6}$`).MatchString(code) {
			t.Fatalf("invalid code: %q, %v", code, err)
		}
	}
}

func TestChallengeID(t *testing.T) {
	id, err := ChallengeID()
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("invalid UUID: %q, %v", id, err)
	}
}

func TestMACBinding(t *testing.T) {
	secret := bytes.Repeat([]byte{0x42}, 32)
	mac := MAC(secret, "id", "sign_in", "004281")
	if len(mac) != 32 || !Verify(secret, "id", "sign_in", "004281", mac) {
		t.Fatal("correct code rejected")
	}
	for _, tc := range [][3]string{{"other", "sign_in", "004281"}, {"id", "verify_new_email", "004281"}, {"id", "sign_in", "004282"}, {"id", "sign_in", "4281"}} {
		if Verify(secret, tc[0], tc[1], tc[2], mac) {
			t.Fatalf("invalid binding accepted: %v", tc)
		}
	}
	if Verify(bytes.Repeat([]byte{0x43}, 32), "id", "sign_in", "004281", mac) {
		t.Fatal("wrong key accepted")
	}
}
