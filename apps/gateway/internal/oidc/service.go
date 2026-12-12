package oidc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

type Service struct {
	store     *database.Store
	cfg       config.OIDCConfig
	workspace model.Workspace
	logger    *slog.Logger
	provider  *oidc.Provider
	verifier  *oidc.IDTokenVerifier
	oauth     *oauth2.Config
}

type Claims struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
	Name          string `json:"name"`
	PreferredName string `json:"preferred_username"`
}

func NewService(ctx context.Context, store *database.Store, cfg config.Config, workspace model.Workspace, logger *slog.Logger) (*Service, error) {
	service := &Service{store: store, cfg: cfg.OIDC, workspace: workspace, logger: logger}
	if cfg.OIDC.Issuer == "" {
		return service, nil
	}
	discoveryCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(discoveryCtx, cfg.OIDC.Issuer)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}
	service.provider = provider
	service.verifier = provider.Verifier(&oidc.Config{ClientID: cfg.OIDC.ClientID})
	service.oauth = &oauth2.Config{
		ClientID:     cfg.OIDC.ClientID,
		ClientSecret: cfg.OIDC.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  cfg.OIDC.RedirectURL,
		Scopes:       cfg.OIDC.Scopes,
	}
	return service, nil
}

func (s *Service) Enabled() bool {
	return s.provider != nil
}

func (s *Service) AuthCodeURL(ctx context.Context, redirectPath string) (string, string, error) {
	if !s.Enabled() {
		return "", "", model.ErrNotFound
	}
	state, err := randomToken()
	if err != nil {
		return "", "", err
	}
	nonce, err := randomToken()
	if err != nil {
		return "", "", err
	}
	if err := s.store.CreateOIDCState(ctx, s.workspace.ID, state, nonce, safeRedirect(redirectPath), time.Now().Add(10*time.Minute)); err != nil {
		return "", "", err
	}
	return s.oauth.AuthCodeURL(state, oidc.Nonce(nonce)), state, nil
}

// Exchange consumes the state and returns the authenticated user after
// matching or creating a local account.
func (s *Service) Exchange(ctx context.Context, code, state, cookieState string) (model.User, string, error) {
	if !s.Enabled() {
		return model.User{}, "", model.ErrNotFound
	}
	if state == "" || state != cookieState {
		return model.User{}, "", model.ErrUnauthorized
	}
	nonce, redirectPath, err := s.store.ConsumeOIDCState(ctx, s.workspace.ID, state)
	if err != nil {
		return model.User{}, "", err
	}
	token, err := s.oauth.Exchange(ctx, code)
	if err != nil {
		return model.User{}, "", fmt.Errorf("exchange OIDC code: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return model.User{}, "", fmt.Errorf("OIDC response did not contain an ID token")
	}
	idToken, err := s.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return model.User{}, "", fmt.Errorf("verify OIDC ID token: %w", err)
	}
	if idToken.Nonce != nonce {
		return model.User{}, "", fmt.Errorf("OIDC nonce mismatch")
	}
	var claims Claims
	if err := idToken.Claims(&claims); err != nil {
		return model.User{}, "", err
	}
	if claims.Email == "" {
		return model.User{}, "", fmt.Errorf("OIDC provider did not return an email claim")
	}
	if claims.EmailVerified != nil && !*claims.EmailVerified {
		return model.User{}, "", fmt.Errorf("OIDC email is not verified")
	}
	user, err := s.resolveUser(ctx, claims)
	if err != nil {
		return model.User{}, "", err
	}
	return user, redirectPath, nil
}

func (s *Service) resolveUser(ctx context.Context, claims Claims) (model.User, error) {
	if userID, err := s.store.OIDCUser(ctx, s.cfg.Issuer, claims.Subject); err == nil {
		user, err := s.store.UserByID(ctx, userID)
		if err != nil {
			return model.User{}, err
		}
		return user, nil
	} else if !errors.Is(err, model.ErrNotFound) {
		return model.User{}, err
	}

	user, err := s.store.UserByEmail(ctx, s.workspace.ID, claims.Email)
	if err == nil {
		if err := s.store.LinkOIDCIdentity(ctx, user.ID, s.cfg.Issuer, claims.Subject, claims.Email); err != nil {
			return model.User{}, err
		}
		return user, nil
	}
	if !errors.Is(err, model.ErrNotFound) {
		return model.User{}, err
	}
	if !s.cfg.AutoCreate {
		return model.User{}, fmt.Errorf("%w: no local Monarch account matches this SSO identity", model.ErrForbidden)
	}
	displayName := claims.Name
	if displayName == "" {
		displayName = claims.PreferredName
	}
	if displayName == "" {
		displayName = claims.Email
	}
	user, err = s.store.CreateOIDCUser(ctx, s.workspace.ID, claims.Email, displayName, s.cfg.DefaultRole)
	if err != nil {
		return model.User{}, err
	}
	if err := s.store.LinkOIDCIdentity(ctx, user.ID, s.cfg.Issuer, claims.Subject, claims.Email); err != nil {
		return model.User{}, err
	}
	return user, nil
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func safeRedirect(path string) string {
	if len(path) == 0 || path[0] != '/' || (len(path) > 1 && path[1] == '/') {
		return "/"
	}
	if strings.HasPrefix(path, "/login") {
		return "/"
	}
	return path
}
