package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/mfa"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const loginRateLimit = 5

type Service struct {
	store     *database.Store
	cfg       config.Config
	workspace model.Workspace
	logger    *slog.Logger
	dummyHash string
	mfa       *mfa.Service
	now       func() time.Time
}

func NewService(store *database.Store, cfg config.Config, workspace model.Workspace, logger *slog.Logger, mfaService *mfa.Service) (*Service, error) {
	dummyHash, err := HashPassword("monarch-timing-equalizer-not-a-real-password")
	if err != nil {
		return nil, fmt.Errorf("prepare authentication timing hash: %w", err)
	}
	return &Service{
		store:     store,
		cfg:       cfg,
		workspace: workspace,
		logger:    logger,
		dummyHash: dummyHash,
		mfa:       mfaService,
		now:       time.Now,
	}, nil
}

type LoginResult struct {
	Token          string
	Identity       model.Identity
	Session        model.Session
	MFARequired    bool
	ChallengeToken string
}

func (s *Service) Workspace() model.Workspace {
	return s.workspace
}

func (s *Service) Bootstrap(ctx context.Context) (bool, error) {
	ctx = database.WithWorkspace(ctx, s.workspace.ID)
	count, err := s.store.CountUsers(ctx)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, nil
	}
	if s.cfg.BootstrapAdminPass == "" {
		return false, errors.New("no users exist and MONARCH_BOOTSTRAP_ADMIN_PASSWORD is not set")
	}
	if s.cfg.Env == "production" && s.cfg.BootstrapAdminPass == "monarch-dev-password-change-me" {
		return false, errors.New("the development bootstrap password is not allowed in production")
	}
	if err := ValidatePassword(s.cfg.BootstrapAdminPass); err != nil {
		return false, fmt.Errorf("bootstrap administrator password: %w", err)
	}
	hash, err := HashPassword(s.cfg.BootstrapAdminPass)
	if err != nil {
		return false, err
	}
	email := strings.ToLower(strings.TrimSpace(s.cfg.BootstrapAdminEmail))
	if email == "" || !strings.Contains(email, "@") {
		return false, errors.New("MONARCH_BOOTSTRAP_ADMIN_EMAIL must be a valid email address")
	}
	return s.store.BootstrapAdmin(ctx, s.workspace.ID, email, "Monarch Administrator", hash)
}

func (s *Service) Login(ctx context.Context, email, password string, meta model.RequestMeta) (LoginResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return LoginResult{}, model.ErrUnauthorized
	}
	if len(email) > 254 || len(password) > maxPasswordLen {
		return LoginResult{}, model.ErrUnauthorized
	}

	if ok, err := s.loginAllowed(ctx, "ip", meta.IP); err != nil {
		return LoginResult{}, err
	} else if !ok {
		s.auditLoginFailure(ctx, email, meta, "rate_limited")
		return LoginResult{}, model.ErrRateLimited
	}
	if ok, err := s.loginAllowed(ctx, "email", email); err != nil {
		return LoginResult{}, err
	} else if !ok {
		s.auditLoginFailure(ctx, email, meta, "rate_limited")
		return LoginResult{}, model.ErrRateLimited
	}

	user, err := s.store.UserByEmail(ctx, s.workspace.ID, email)
	if errors.Is(err, model.ErrNotFound) {
		// Run a real verification so unknown-account timing is closer to a
		// failed password check.
		_, _ = VerifyPassword(s.dummyHash, password)
		s.auditLoginFailure(ctx, email, meta, "invalid_credentials")
		return LoginResult{}, model.ErrUnauthorized
	}
	if err != nil {
		return LoginResult{}, err
	}
	if !user.IsActive {
		s.auditLoginFailure(ctx, email, meta, "account_disabled")
		return LoginResult{}, model.ErrUnauthorized
	}

	valid, err := VerifyPassword(user.PasswordHash, password)
	if err != nil {
		s.logger.Error("password hash verification failed", "user_id", user.ID, "error", err)
		s.auditLoginFailure(ctx, email, meta, "invalid_credentials")
		return LoginResult{}, model.ErrUnauthorized
	}
	if !valid {
		s.auditLoginFailure(ctx, email, meta, "invalid_credentials")
		return LoginResult{}, model.ErrUnauthorized
	}

	if user.MFAEnabled {
		challenge, _, err := newSessionToken()
		if err != nil {
			return LoginResult{}, err
		}
		if err := s.store.CreateMFAChallenge(ctx, user.ID, hashToken(challenge), s.now().UTC().Add(5*time.Minute)); err != nil {
			return LoginResult{}, err
		}
		return LoginResult{MFARequired: true, ChallengeToken: challenge}, nil
	}
	return s.issueSession(ctx, user, meta, "password")
}

func (s *Service) VerifyMFA(ctx context.Context, challengeToken, code string, meta model.RequestMeta) (LoginResult, error) {
	if challengeToken == "" || code == "" {
		return LoginResult{}, model.ErrUnauthorized
	}
	userID, err := s.store.MFAChallengeUser(ctx, hashToken(challengeToken))
	if errors.Is(err, model.ErrUnauthorized) {
		return LoginResult{}, model.ErrUnauthorized
	}
	if err != nil {
		return LoginResult{}, err
	}
	if ok, err := s.loginAllowed(ctx, "mfa", userID); err != nil {
		return LoginResult{}, err
	} else if !ok {
		s.auditLoginFailure(ctx, "", meta, "mfa_rate_limited")
		return LoginResult{}, model.ErrRateLimited
	}
	user, err := s.store.UserByID(ctx, userID)
	if err != nil || !user.IsActive {
		return LoginResult{}, model.ErrUnauthorized
	}
	if s.mfa == nil {
		return LoginResult{}, model.ErrUnauthorized
	}
	ok, err := s.mfa.Verify(ctx, userID, code)
	if err != nil {
		return LoginResult{}, err
	}
	if !ok {
		s.auditLoginFailure(ctx, user.Email, meta, "mfa_invalid_code")
		return LoginResult{}, model.ErrInvalidCode
	}
	if _, err := s.store.ConsumeMFAChallenge(ctx, hashToken(challengeToken)); err != nil {
		return LoginResult{}, err
	}
	s.resetLoginRate(ctx, "mfa", userID)
	return s.issueSession(ctx, user, meta, "mfa")
}

// IssueSessionForUser is used by trusted alternative authentication flows such
// as OIDC, where the identity provider has already authenticated the user.
func (s *Service) IssueSessionForUser(ctx context.Context, user model.User, meta model.RequestMeta, method string) (LoginResult, error) {
	if !user.IsActive {
		return LoginResult{}, model.ErrUnauthorized
	}
	return s.issueSession(ctx, user, meta, method)
}

func (s *Service) issueSession(ctx context.Context, user model.User, meta model.RequestMeta, method string) (LoginResult, error) {
	token, tokenHash, err := newSessionToken()
	if err != nil {
		return LoginResult{}, err
	}
	now := s.now().UTC()
	session := model.Session{
		ID:         uuid.NewString(),
		UserID:     user.ID,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(s.cfg.SessionMax),
		IPAddress:  meta.IP,
		UserAgent:  truncate(meta.UserAgent, 512),
	}
	audit := model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "user",
		ActorID:      &user.ID,
		ActorEmail:   &user.Email,
		Action:       "auth.login",
		ResourceType: "session",
		ResourceID:   &session.ID,
		Outcome:      "success",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     json.RawMessage(fmt.Sprintf(`{"method":%q}`, method)),
	}
	if err := s.store.CreateSession(ctx, session, tokenHash, audit); err != nil {
		return LoginResult{}, err
	}
	if err := s.store.UpdateLastLogin(ctx, user.ID); err != nil {
		s.logger.Warn("failed to update last login", "user_id", user.ID, "error", err)
	}
	s.resetLoginRate(ctx, "ip", meta.IP)
	s.resetLoginRate(ctx, "email", user.Email)

	identity, err := s.store.Identity(ctx, user.ID)
	if err != nil {
		return LoginResult{}, err
	}
	s.logger.Info("authentication succeeded", "user_id", user.ID, "method", method, "request_id", meta.RequestID)
	return LoginResult{Token: token, Identity: identity, Session: session}, nil
}

func (s *Service) CreateMFAChallenge(ctx context.Context, userID string) (string, error) {
	challenge, _, err := newSessionToken()
	if err != nil {
		return "", err
	}
	if err := s.store.CreateMFAChallenge(ctx, userID, hashToken(challenge), s.now().UTC().Add(5*time.Minute)); err != nil {
		return "", err
	}
	return challenge, nil
}

func (s *Service) Authenticate(ctx context.Context, token string, meta model.RequestMeta) (model.Identity, model.Session, error) {
	if token == "" {
		return model.Identity{}, model.Session{}, model.ErrUnauthorized
	}
	hash := hashToken(token)
	session, user, err := s.store.SessionByTokenHash(ctx, hash)
	if errors.Is(err, model.ErrNotFound) {
		return model.Identity{}, model.Session{}, model.ErrUnauthorized
	}
	if err != nil {
		return model.Identity{}, model.Session{}, err
	}

	now := s.now().UTC()
	if session.RevokedAt != nil || !now.Before(session.ExpiresAt) || !user.IsActive {
		return model.Identity{}, model.Session{}, model.ErrUnauthorized
	}
	if now.Sub(session.LastSeenAt) > s.cfg.SessionIdle {
		_ = s.store.RevokeSession(ctx, user.ID, session.ID)
		s.auditSessionRejected(ctx, user, session, meta, "idle_timeout")
		return model.Identity{}, model.Session{}, model.ErrUnauthorized
	}

	identity, err := s.store.Identity(ctx, user.ID)
	if err != nil {
		return model.Identity{}, model.Session{}, err
	}
	if err := s.store.TouchSession(ctx, session.ID); err != nil {
		s.logger.Warn("failed to touch session", "session_id", session.ID, "error", err)
	}
	return identity, session, nil
}

func (s *Service) Logout(ctx context.Context, token string, identity model.Identity, meta model.RequestMeta) error {
	if token == "" {
		return nil
	}
	hash := hashToken(token)
	if err := s.store.RevokeSessionByHash(ctx, hash); err != nil {
		return err
	}
	return s.store.WriteAudit(ctx, model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "user",
		ActorID:      &identity.User.ID,
		ActorEmail:   &identity.User.Email,
		Action:       "auth.logout",
		ResourceType: "session",
		Outcome:      "success",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     json.RawMessage(`{}`),
	})
}

func (s *Service) ListSessions(ctx context.Context, userID string) ([]model.Session, error) {
	return s.store.ListSessions(ctx, userID)
}

func (s *Service) ChangePassword(ctx context.Context, identity model.Identity, session model.Session, currentPassword, newPassword string, meta model.RequestMeta) error {
	if ok, err := s.loginAllowed(ctx, "password", identity.User.ID); err != nil {
		return err
	} else if !ok {
		s.auditPasswordChange(ctx, identity, meta, "rate_limited")
		return model.ErrRateLimited
	}

	valid, err := VerifyPassword(identity.User.PasswordHash, currentPassword)
	if err != nil {
		s.logger.Error("password verification failed during change", "user_id", identity.User.ID, "error", err)
		return model.ErrUnauthorized
	}
	if !valid {
		s.auditPasswordChange(ctx, identity, meta, "current_password_mismatch")
		return model.ErrPasswordMismatch
	}
	if err := ValidatePassword(newPassword); err != nil {
		return fmt.Errorf("%w: %v", model.ErrInvalid, err)
	}
	if currentPassword == newPassword {
		return fmt.Errorf("%w: the new password must differ from the current password", model.ErrInvalid)
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}

	event := model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "user",
		ActorID:      &identity.User.ID,
		ActorEmail:   &identity.User.Email,
		Action:       "auth.password.changed",
		ResourceType: "user",
		ResourceID:   &identity.User.ID,
		Outcome:      "success",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     json.RawMessage(`{"revoked_other_sessions":true}`),
	}
	if err := s.store.UpdatePassword(ctx, identity.User.ID, session.ID, hash, event); err != nil {
		return err
	}
	s.resetLoginRate(ctx, "password", identity.User.ID)
	s.logger.Info("password changed", "user_id", identity.User.ID, "request_id", meta.RequestID)
	return nil
}

func (s *Service) loginAllowed(ctx context.Context, scope, key string) (bool, error) {
	return s.store.AllowLoginRate(ctx, s.workspace.ID, scope, key, loginRateLimit)
}

func (s *Service) resetLoginRate(ctx context.Context, scope, key string) {
	if err := s.store.ResetLoginRate(ctx, s.workspace.ID, scope, key); err != nil {
		s.logger.Warn("failed to reset login rate window", "scope", scope, "error", err)
	}
}

func (s *Service) auditPasswordChange(ctx context.Context, identity model.Identity, meta model.RequestMeta, reason string) {
	metadata, _ := json.Marshal(map[string]string{"reason": reason})
	_ = s.store.WriteAudit(ctx, model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "user",
		ActorID:      &identity.User.ID,
		ActorEmail:   &identity.User.Email,
		Action:       "auth.password.changed",
		ResourceType: "user",
		ResourceID:   &identity.User.ID,
		Outcome:      "failure",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     metadata,
	})
}

func (s *Service) RevokeSession(ctx context.Context, identity model.Identity, sessionID string, meta model.RequestMeta) error {
	if err := s.store.RevokeSession(ctx, identity.User.ID, sessionID); err != nil {
		return err
	}
	return s.store.WriteAudit(ctx, model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "user",
		ActorID:      &identity.User.ID,
		ActorEmail:   &identity.User.Email,
		Action:       "auth.session.revoked",
		ResourceType: "session",
		ResourceID:   &sessionID,
		Outcome:      "success",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     json.RawMessage(`{}`),
	})
}

func (s *Service) auditLoginFailure(ctx context.Context, email string, meta model.RequestMeta, reason string) {
	metadata, _ := json.Marshal(map[string]string{"reason": reason})
	event := model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "anonymous",
		ActorEmail:   &email,
		Action:       "auth.login",
		ResourceType: "session",
		Outcome:      "failure",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     metadata,
	}
	if err := s.store.WriteAudit(ctx, event); err != nil {
		s.logger.Error("failed to write login failure audit event", "error", err)
	}
}

func (s *Service) auditSessionRejected(ctx context.Context, user model.User, session model.Session, meta model.RequestMeta, reason string) {
	metadata, _ := json.Marshal(map[string]string{"reason": reason})
	_ = s.store.WriteAudit(ctx, model.AuditEvent{
		WorkspaceID:  s.workspace.ID,
		ActorType:    "user",
		ActorID:      &user.ID,
		ActorEmail:   &user.Email,
		Action:       "auth.session.rejected",
		ResourceType: "session",
		ResourceID:   &session.ID,
		Outcome:      "failure",
		RequestID:    stringPtr(meta.RequestID),
		IPAddress:    stringPtr(meta.IP),
		Metadata:     metadata,
	})
}

func newSessionToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func stringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}
