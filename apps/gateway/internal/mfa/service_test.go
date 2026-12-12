package mfa

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestValidTOTP(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXP"
	fixed := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	timeNow = func() time.Time { return fixed }
	defer func() { timeNow = time.Now }()

	code, err := totp.GenerateCode(secret, fixed)
	if err != nil {
		t.Fatal(err)
	}
	if !validTOTP(code, secret) {
		t.Fatal("expected code to validate")
	}
	if validTOTP("000000", secret) {
		t.Fatal("unexpected code validation")
	}
}

func TestRecoveryCodeHashingNormalizes(t *testing.T) {
	first := hashRecoveryCode("ABCD-EFGH")
	second := hashRecoveryCode(" abcd efgh ")
	if first != second {
		t.Fatal("recovery code normalization failed")
	}
	if first == hashRecoveryCode("ABCD-EFGI") {
		t.Fatal("different recovery codes must not hash equally")
	}
}

func TestGenerateRecoveryCodes(t *testing.T) {
	codes, hashes, err := generateRecoveryCodes(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("expected 10 codes, got %d/%d", len(codes), len(hashes))
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if seen[code] {
			t.Fatal("duplicate recovery code")
		}
		seen[code] = true
		if len(code) != 9 {
			t.Fatalf("unexpected recovery code format %q", code)
		}
	}
}
