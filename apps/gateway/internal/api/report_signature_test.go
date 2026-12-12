package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func signReport(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyReportSignature(t *testing.T) {
	secret := "test-report-signing-secret"
	body := []byte(`{"findings":[]}`)
	now := time.Unix(1_800_000_000, 0)
	timestamp := strconv.FormatInt(now.Unix(), 10)

	if err := VerifyReportSignature(secret, timestamp, signReport(secret, timestamp, body), body, now); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := VerifyReportSignature(secret, timestamp, signReport(secret, timestamp, []byte(`{}`)), body, now); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("tampered body: %v, want ErrUnauthorized", err)
	}
	if err := VerifyReportSignature(secret, timestamp, "sha256=zz", body, now); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("malformed signature: %v, want ErrUnauthorized", err)
	}
	old := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	if err := VerifyReportSignature(secret, old, signReport(secret, old, body), body, now); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("expired timestamp: %v, want ErrUnauthorized", err)
	}
	if err := VerifyReportSignature(secret, timestamp, "", body, now); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("missing signature: %v, want ErrUnauthorized", err)
	}
	if err := VerifyReportSignature("", timestamp, "", body, now); err != nil {
		t.Fatalf("no configured secret should skip verification: %v", err)
	}
	if err := VerifyReportSignature("", timestamp, "sha256=00", body, now); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("signature without configured secret: %v, want ErrUnauthorized", err)
	}
}
