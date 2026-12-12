package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/apikeys"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Server) listServiceAccounts(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListServiceAccounts(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"service_accounts": items})
}

func (s *Server) createServiceAccount(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || len(name) > 120 {
		httpx.WriteError(w, r, httpx.NewValidationError("name is required and must be at most 120 characters"))
		return
	}
	if len(request.Description) > 1000 {
		httpx.WriteError(w, r, httpx.NewValidationError("description must be at most 1000 characters"))
		return
	}
	item, err := s.store.CreateServiceAccount(r.Context(), s.auth.Workspace().ID, name, strings.TrimSpace(request.Description), s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (s *Server) updateServiceAccount(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		IsActive    *bool   `json:"is_active"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if request.Name != nil {
		value := strings.TrimSpace(*request.Name)
		if value == "" || len(value) > 120 {
			httpx.WriteError(w, r, httpx.NewValidationError("name must be 1-120 characters"))
			return
		}
		request.Name = &value
	}
	if request.Description != nil && len(*request.Description) > 1000 {
		httpx.WriteError(w, r, httpx.NewValidationError("description must be at most 1000 characters"))
		return
	}
	item, err := s.store.UpdateServiceAccount(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), request.Name, request.Description, request.IsActive, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	identity, _ := identityFrom(r.Context())
	canManage := hasPermission(identity, "apikeys:manage")
	if !canManage && !hasPermission(identity, "apikeys:create") {
		httpx.WriteError(w, r, model.ErrForbidden)
		return
	}
	var (
		items []model.APIKey
		err   error
	)
	if canManage {
		items, err = s.store.ListAPIKeys(r.Context(), s.auth.Workspace().ID)
	} else {
		items, err = s.store.ListAPIKeysForUser(r.Context(), s.auth.Workspace().ID, identity.User.ID)
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"api_keys": items})
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	identity, _ := identityFrom(r.Context())
	var request struct {
		Name             string   `json:"name"`
		OwnerType        string   `json:"owner_type"`
		ServiceAccountID *string  `json:"service_account_id"`
		OwnerID          *string  `json:"owner_id"`
		Scopes           []string `json:"scopes"`
		ExpiresInDays    int      `json:"expires_in_days"`
		RateLimit        int      `json:"rate_limit_per_minute"`
		AllowedCIDRs     []string `json:"allowed_cidrs"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	canManage := hasPermission(identity, "apikeys:manage")
	canCreateOwn := hasPermission(identity, "apikeys:create")
	if !canManage && !canCreateOwn {
		httpx.WriteError(w, r, model.ErrForbidden)
		return
	}
	if request.RateLimit == 0 {
		request.RateLimit = 120
	}
	var expiresAt *time.Time
	if request.ExpiresInDays < 0 || request.ExpiresInDays > 3650 {
		httpx.WriteError(w, r, httpx.NewValidationError("expires_in_days must be between 0 and 3650"))
		return
	}
	if request.ExpiresInDays > 0 {
		value := time.Now().UTC().AddDate(0, 0, request.ExpiresInDays)
		expiresAt = &value
	}
	input := apikeys.CreateInput{
		WorkspaceID:  s.auth.Workspace().ID,
		Name:         request.Name,
		Scopes:       request.Scopes,
		AllowedCIDRs: request.AllowedCIDRs,
		RateLimit:    request.RateLimit,
		ExpiresAt:    expiresAt,
	}
	switch request.OwnerType {
	case "service_account":
		if !canManage {
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
		if request.ServiceAccountID == nil || *request.ServiceAccountID == "" {
			httpx.WriteError(w, r, httpx.NewValidationError("service_account_id is required"))
			return
		}
		active, err := s.store.ServiceAccountActive(r.Context(), *request.ServiceAccountID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !active {
			httpx.WriteError(w, r, httpx.NewValidationError("service account is disabled"))
			return
		}
		input.ServiceAccountID = request.ServiceAccountID
	case "user":
		ownerID := identity.User.ID
		if request.OwnerID != nil && *request.OwnerID != "" {
			if !canManage {
				httpx.WriteError(w, r, model.ErrForbidden)
				return
			}
			ownerID = *request.OwnerID
		}
		input.UserID = &ownerID
	default:
		httpx.WriteError(w, r, httpx.NewValidationError("owner_type must be service_account or user"))
		return
	}

	created, err := s.apiKeys.Create(r.Context(), input, s.actor(r))
	if err != nil {
		s.logger.Error("create API key failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
		httpx.WriteError(w, r, err)
		return
	}
	s.notify.PublishAsync(s.auth.Workspace().ID, "api_key.created", map[string]any{"key_id": created.ID, "name": created.Name, "scopes": created.Scopes})
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	identity, _ := identityFrom(r.Context())
	if !hasPermission(identity, "apikeys:manage") {
		key, err := s.store.APIKeyByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if key.UserID == nil || *key.UserID != identity.User.ID {
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
	}
	item, err := s.store.RevokeAPIKey(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.notify.PublishAsync(s.auth.Workspace().ID, "api_key.revoked", map[string]any{"key_id": item.ID, "name": item.Name})
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (s *Server) rotateAPIKey(w http.ResponseWriter, r *http.Request) {
	identity, _ := identityFrom(r.Context())
	if !hasPermission(identity, "apikeys:manage") {
		key, err := s.store.APIKeyByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if key.UserID == nil || *key.UserID != identity.User.ID {
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
	}
	created, err := s.apiKeys.Rotate(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.notify.PublishAsync(s.auth.Workspace().ID, "api_key.rotated", map[string]any{"key_id": created.ID, "name": created.Name})
	httpx.WriteJSON(w, http.StatusOK, created)
}

func hasPermission(identity model.Identity, permission string) bool {
	for _, value := range identity.Permissions {
		if value == permission {
			return true
		}
	}
	return false
}
