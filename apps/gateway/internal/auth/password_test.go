package auth

import (
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	password := "correct horse battery staple"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
	if strings.Contains(hash, password) {
		t.Fatal("hash contains plaintext password")
	}

	ok, err := VerifyPassword(hash, password)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatal("expected password to verify")
	}

	ok, err = VerifyPassword(hash, password+"x")
	if err != nil {
		t.Fatalf("VerifyPassword wrong password: %v", err)
	}
	if ok {
		t.Fatal("expected wrong password to fail")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("expected short password to be rejected")
	}
	if err := ValidatePassword(strings.Repeat("a", 15)); err != nil {
		t.Fatalf("expected 15 characters to be accepted: %v", err)
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	cases := []string{
		"",
		"not-a-hash",
		"$argon2id$v=19$m=1,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
	}
	for _, candidate := range cases {
		if _, err := VerifyPassword(candidate, "whatever"); err == nil {
			t.Fatalf("expected %q to be rejected", candidate)
		}
	}
}

func TestLimiter(t *testing.T) {
	limiter := NewLimiter(2, time.Minute)
	if allowed, _ := limiter.Allow("key"); !allowed {
		t.Fatal("first request should be allowed")
	}
	if allowed, _ := limiter.Allow("key"); !allowed {
		t.Fatal("second request should be allowed")
	}
	if allowed, retry := limiter.Allow("key"); allowed || retry <= 0 {
		t.Fatal("third request should be limited with a retry duration")
	}
	if allowed, _ := limiter.Allow("other"); !allowed {
		t.Fatal("a different key should not be limited")
	}
}
