package mfa

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
	"github.com/monarch-security/monarch/apps/gateway/internal/secure"
)

type Service struct {
	store *database.Store
	box   *secure.SecretBox
}

func NewService(store *database.Store, box *secure.SecretBox) *Service {
	return &Service{store: store, box: box}
}

type SetupResult struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

func (s *Service) Setup(ctx context.Context, user model.User) (SetupResult, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "Monarch",
		AccountName: user.Email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
		SecretSize:  20,
	})
	if err != nil {
		return SetupResult{}, fmt.Errorf("generate TOTP key: %w", err)
	}
	encrypted, err := s.box.Seal(key.Secret())
	if err != nil {
		return SetupResult{}, fmt.Errorf("encrypt TOTP secret: %w", err)
	}
	if err := s.store.SetMFAPendingSecret(ctx, user.ID, encrypted); err != nil {
		return SetupResult{}, err
	}
	return SetupResult{Secret: key.Secret(), OTPAuthURL: key.URL()}, nil
}

func (s *Service) Enable(ctx context.Context, userID, code string) ([]string, error) {
	enabled, _, pending, err := s.store.MFAState(ctx, userID)
	if err != nil {
		return nil, err
	}
	if enabled {
		return nil, fmt.Errorf("%w: MFA is already enabled", model.ErrConflict)
	}
	if pending == nil {
		return nil, fmt.Errorf("%w: MFA setup has not been started", model.ErrInvalid)
	}
	secret, err := s.box.Open(*pending)
	if err != nil {
		return nil, fmt.Errorf("decrypt pending MFA secret: %w", err)
	}
	if !validTOTP(code, secret) {
		return nil, fmt.Errorf("%w: invalid authenticator code", model.ErrInvalid)
	}
	encrypted, err := s.box.Seal(secret)
	if err != nil {
		return nil, err
	}
	codes, hashes, err := generateRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	if err := s.store.EnableMFA(ctx, userID, encrypted, hashes); err != nil {
		return nil, err
	}
	return codes, nil
}

func (s *Service) Disable(ctx context.Context, userID, code string) error {
	ok, err := s.Verify(ctx, userID, code)
	if err != nil {
		return err
	}
	if !ok {
		return model.ErrInvalidCode
	}
	return s.store.DisableMFA(ctx, userID)
}

func (s *Service) Verify(ctx context.Context, userID, code string) (bool, error) {
	enabled, secret, _, err := s.store.MFAState(ctx, userID)
	if err != nil {
		return false, err
	}
	if !enabled || secret == nil {
		return false, nil
	}
	plaintext, err := s.box.Open(*secret)
	if err != nil {
		return false, fmt.Errorf("decrypt MFA secret: %w", err)
	}
	code = strings.TrimSpace(code)
	if validTOTP(code, plaintext) {
		return true, nil
	}
	used, err := s.store.UseRecoveryCode(ctx, userID, hashRecoveryCode(code))
	if err != nil {
		return false, err
	}
	return used, nil
}

func validTOTP(code, secret string) bool {
	valid, err := totp.ValidateCustom(code, secret, timeNow(), totp.ValidateOpts{
		Period:    30,
		Skew:      1,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return err == nil && valid
}

func generateRecoveryCodes(count int) ([]string, []string, error) {
	codes := make([]string, 0, count)
	hashes := make([]string, 0, count)
	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	for i := 0; i < count; i++ {
		raw := make([]byte, 5)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, err
		}
		encoded := encoding.EncodeToString(raw)
		code := strings.ToLower(encoded[:4] + "-" + encoded[4:])
		codes = append(codes, code)
		hashes = append(hashes, hashRecoveryCode(code))
	}
	return codes, hashes, nil
}

func hashRecoveryCode(code string) string {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// timeNow is a variable for tests.
var timeNow = func() time.Time { return time.Now() }
