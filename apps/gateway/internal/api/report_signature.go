package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const (
	reportSignatureHeader = "X-Monarch-Signature"
	reportTimestampHeader = "X-Monarch-Timestamp"
	reportSignatureSkew   = 5 * time.Minute
)

// VerifyReportSignature checks the optional HMAC attached to an API-key report
// import. The signed payload is "<unix timestamp>.<raw request body>".
func VerifyReportSignature(secret string, timestamp, signature string, body []byte, now time.Time) error {
	timestamp = strings.TrimSpace(timestamp)
	signature = strings.TrimSpace(signature)
	if secret == "" {
		if signature != "" {
			return fmt.Errorf("%w: report signature verification is not configured", model.ErrUnauthorized)
		}
		return nil
	}
	if signature == "" {
		return fmt.Errorf("%w: report signature is required", model.ErrUnauthorized)
	}
	if timestamp == "" {
		return fmt.Errorf("%w: report signature timestamp is required", model.ErrUnauthorized)
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: report signature timestamp is invalid", model.ErrUnauthorized)
	}
	signedAt := time.Unix(seconds, 0)
	skew := now.Sub(signedAt)
	if skew < 0 {
		skew = -skew
	}
	if skew > reportSignatureSkew {
		return fmt.Errorf("%w: report signature timestamp is outside the allowed window", model.ErrUnauthorized)
	}
	encoded := strings.TrimPrefix(signature, "sha256=")
	provided, err := hex.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("%w: report signature is malformed", model.ErrUnauthorized)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return fmt.Errorf("%w: report signature does not match", model.ErrUnauthorized)
	}
	return nil
}

func signatureRequired(principal string, configured bool) bool {
	return configured && principal == "api_key"
}
