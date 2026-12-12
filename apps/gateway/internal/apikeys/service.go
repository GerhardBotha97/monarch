package apikeys

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

var AllowedScopes = map[string]bool{
	"tools:read":     true,
	"reports:read":   true,
	"reports:import": true,
	"runs:read":      true,
	"metrics:read":   true,
	"audit:read":     true,
}

type Service struct {
	store  *database.Store
	pepper []byte
}

func NewService(store *database.Store, pepper string) *Service {
	return &Service{
		store:  store,
		pepper: []byte(pepper),
	}
}

type CreateInput struct {
	WorkspaceID      string
	Name             string
	ServiceAccountID *string
	UserID           *string
	Scopes           []string
	AllowedCIDRs     []string
	RateLimit        int
	ExpiresAt        *time.Time
}

func (s *Service) Create(ctx context.Context, in CreateInput, actor model.Actor) (model.APIKeyCreated, error) {
	if err := validateCreate(in); err != nil {
		return model.APIKeyCreated{}, err
	}
	keyID, _, token, hash, err := s.generateKey()
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	item := model.APIKey{
		WorkspaceID:      in.WorkspaceID,
		ServiceAccountID: in.ServiceAccountID,
		UserID:           in.UserID,
		Name:             strings.TrimSpace(in.Name),
		KeyID:            keyID,
		KeyPrefix:        displayPrefix(keyID),
		Scopes:           normalizeList(in.Scopes),
		AllowedCIDRs:     normalizeList(in.AllowedCIDRs),
		RateLimitPerMin:  in.RateLimit,
		ExpiresAt:        in.ExpiresAt,
	}
	created, err := s.store.CreateAPIKey(ctx, item, hash, actor)
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	return model.APIKeyCreated{APIKey: created, Secret: token}, nil
}

func (s *Service) Rotate(ctx context.Context, workspaceID, id string, actor model.Actor) (model.APIKeyCreated, error) {
	keyID, secret, _, hash, err := s.generateKey()
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	updated, err := s.store.RotateAPIKey(ctx, workspaceID, id, keyID, hash, actor)
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	return model.APIKeyCreated{APIKey: updated, Secret: tokenFor(keyID, secret)}, nil
}

func (s *Service) Authenticate(ctx context.Context, token, clientIP string) (model.Identity, model.APIKey, error) {
	keyID, secret, err := parseToken(token)
	if err != nil {
		return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
	}
	item, storedHash, err := s.store.APIKeyByPublicID(ctx, keyID)
	if errors.Is(err, model.ErrNotFound) {
		return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
	}
	if err != nil {
		return model.Identity{}, model.APIKey{}, err
	}
	if !hmac.Equal([]byte(storedHash), []byte(s.hashSecret(secret))) {
		return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
	}
	if item.RevokedAt != nil || !item.OwnerIsActive {
		return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
	}
	if item.ExpiresAt != nil && time.Now().After(*item.ExpiresAt) {
		return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
	}
	if !cidrAllowed(clientIP, item.AllowedCIDRs) {
		return model.Identity{}, model.APIKey{}, model.ErrForbidden
	}
	allowed, err := s.store.AllowAPIKeyRate(ctx, item.ID, item.RateLimitPerMin)
	if err != nil {
		return model.Identity{}, model.APIKey{}, err
	}
	if !allowed {
		return model.Identity{}, model.APIKey{}, model.ErrRateLimited
	}
	s.store.TouchAPIKey(ctx, item.ID)

	email := ""
	displayName := item.Name
	if item.OwnerEmail != nil {
		email = *item.OwnerEmail
	}
	if item.OwnerDisplayName != nil && *item.OwnerDisplayName != "" {
		displayName = *item.OwnerDisplayName
	}
	if item.ServiceAccount != nil {
		displayName = *item.ServiceAccount
		email = strings.ToLower(strings.ReplaceAll(*item.ServiceAccount, " ", ".")) + "@service.monarch"
	}
	ownerID := ""
	if item.ServiceAccountID != nil {
		ownerID = *item.ServiceAccountID
	} else if item.UserID != nil {
		ownerID = *item.UserID
	}
	identity := model.Identity{
		User: model.User{
			ID:          ownerID,
			WorkspaceID: item.WorkspaceID,
			Email:       email,
			DisplayName: displayName,
			IsActive:    true,
			CreatedAt:   item.CreatedAt,
			UpdatedAt:   item.CreatedAt,
		},
		Roles:       []string{"api_key"},
		Permissions: item.Scopes,
	}

	// User-owned keys are bounded by the owner's current roles. Reloading the
	// identity on every request means a downgrade or role change takes effect
	// immediately instead of waiting for the key to be rotated or revoked.
	if item.UserID != nil {
		owner, err := s.store.Identity(ctx, *item.UserID)
		if errors.Is(err, model.ErrNotFound) {
			return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
		}
		if err != nil {
			return model.Identity{}, model.APIKey{}, err
		}
		if !owner.User.IsActive {
			return model.Identity{}, model.APIKey{}, model.ErrUnauthorized
		}
		identity.User = owner.User
		identity.Roles = append(owner.Roles, "api_key")
		identity.Permissions = EffectivePermissions(item.Scopes, owner.Permissions)
	}
	return identity, item, nil
}

// EffectivePermissions intersects the scopes granted to an API key with the
// permissions the owner currently holds. Read-only tool discovery is available
// to every authenticated principal, so it does not require an RBAC permission.
func EffectivePermissions(keyScopes, ownerPermissions []string) []string {
	granted := make(map[string]bool, len(ownerPermissions))
	for _, permission := range ownerPermissions {
		granted[permission] = true
	}
	effective := make([]string, 0, len(keyScopes))
	for _, scope := range keyScopes {
		if scope == "tools:read" || granted[scope] {
			effective = append(effective, scope)
		}
	}
	return effective
}

func validateCreate(in CreateInput) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return fmt.Errorf("%w: name is required and must be at most 120 characters", model.ErrInvalid)
	}
	if len(in.Scopes) == 0 {
		return fmt.Errorf("%w: at least one scope is required", model.ErrInvalid)
	}
	for _, scope := range in.Scopes {
		if !AllowedScopes[scope] {
			return fmt.Errorf("%w: unsupported scope %q", model.ErrInvalid, scope)
		}
	}
	if in.RateLimit < 1 || in.RateLimit > 10000 {
		return fmt.Errorf("%w: rate limit must be between 1 and 10000 per minute", model.ErrInvalid)
	}
	for _, cidr := range in.AllowedCIDRs {
		if _, _, err := net.ParseCIDR(cidr); err != nil {
			return fmt.Errorf("%w: invalid CIDR %q", model.ErrInvalid, cidr)
		}
	}
	if (in.ServiceAccountID == nil) == (in.UserID == nil) {
		return fmt.Errorf("%w: exactly one key owner is required", model.ErrInvalid)
	}
	return nil
}

func (s *Service) generateKey() (string, string, string, string, error) {
	keyIDRaw := make([]byte, 8)
	secretRaw := make([]byte, 32)
	if _, err := rand.Read(keyIDRaw); err != nil {
		return "", "", "", "", err
	}
	if _, err := rand.Read(secretRaw); err != nil {
		return "", "", "", "", err
	}
	keyID := hex.EncodeToString(keyIDRaw)
	secret := hex.EncodeToString(secretRaw)
	return keyID, secret, tokenFor(keyID, secret), s.hashSecret(secret), nil
}

func (s *Service) hashSecret(secret string) string {
	mac := hmac.New(sha256.New, s.pepper)
	_, _ = mac.Write([]byte(secret))
	return hex.EncodeToString(mac.Sum(nil))
}

func tokenFor(keyID, secret string) string {
	return "mnk_live_" + keyID + "_" + secret
}

func displayPrefix(keyID string) string {
	return "mnk_live_" + keyID[:8] + "…"
}

func parseToken(token string) (string, string, error) {
	parts := strings.SplitN(strings.TrimSpace(token), "_", 4)
	if len(parts) != 4 || parts[0] != "mnk" || parts[1] != "live" {
		return "", "", errors.New("malformed key")
	}
	if len(parts[2]) != 16 || len(parts[3]) != 64 {
		return "", "", errors.New("malformed key")
	}
	if _, err := hex.DecodeString(parts[2]); err != nil {
		return "", "", err
	}
	if _, err := hex.DecodeString(parts[3]); err != nil {
		return "", "", err
	}
	return parts[2], parts[3], nil
}

func cidrAllowed(clientIP string, cidrs []string) bool {
	if len(cidrs) == 0 {
		return true
	}
	ip := net.ParseIP(clientIP)
	if ip == nil {
		return false
	}
	for _, value := range cidrs {
		_, network, err := net.ParseCIDR(value)
		if err == nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

func normalizeList(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			result = append(result, trimmed)
		}
	}
	return result
}
