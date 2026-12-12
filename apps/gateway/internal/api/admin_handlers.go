package api

import (
	"net/http"
	"net/mail"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/auth"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
)

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := s.store.ListRoles(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"roles": roles})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email       string   `json:"email"`
		DisplayName string   `json:"display_name"`
		Password    string   `json:"password"`
		Roles       []string `json:"roles"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	address, err := mail.ParseAddress(strings.TrimSpace(request.Email))
	if err != nil || len(address.Address) > 254 {
		httpx.WriteError(w, r, httpx.NewValidationError("a valid email address is required"))
		return
	}
	displayName := strings.TrimSpace(request.DisplayName)
	if displayName == "" || len(displayName) > 120 {
		httpx.WriteError(w, r, httpx.NewValidationError("display_name is required and must be at most 120 characters"))
		return
	}
	if err := auth.ValidatePassword(request.Password); err != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("%v", err))
		return
	}
	if len(request.Roles) == 0 {
		httpx.WriteError(w, r, httpx.NewValidationError("at least one role is required"))
		return
	}
	hash, err := auth.HashPassword(request.Password)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	user, err := s.store.CreateUser(r.Context(), s.auth.Workspace().ID, address.Address, displayName, hash, request.Roles, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, user)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	var request struct {
		DisplayName *string   `json:"display_name"`
		IsActive    *bool     `json:"is_active"`
		Roles       *[]string `json:"roles"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if request.DisplayName != nil {
		value := strings.TrimSpace(*request.DisplayName)
		if value == "" || len(value) > 120 {
			httpx.WriteError(w, r, httpx.NewValidationError("display_name must be 1-120 characters"))
			return
		}
		request.DisplayName = &value
	}
	var roles []string
	if request.Roles != nil {
		roles = *request.Roles
		if len(roles) == 0 {
			httpx.WriteError(w, r, httpx.NewValidationError("a user must retain at least one role"))
			return
		}
	}
	user, err := s.store.UpdateUser(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), request.DisplayName, request.IsActive, roles, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, user)
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Password string `json:"password"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := auth.ValidatePassword(request.Password); err != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("%v", err))
		return
	}
	hash, err := auth.HashPassword(request.Password)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := s.store.ResetUserPassword(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), hash, s.actor(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
