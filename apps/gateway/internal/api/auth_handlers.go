package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/auth"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type identityResponse struct {
	model.Identity
	Workspace             model.Workspace `json:"workspace"`
	Session               *model.Session  `json:"session,omitempty"`
	MFAEnrollmentRequired bool            `json:"mfa_enrollment_required,omitempty"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	request.Email = strings.TrimSpace(request.Email)
	if request.Email == "" || request.Password == "" {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}

	result, err := s.auth.Login(r.Context(), request.Email, request.Password, requestMeta(r))
	if err != nil {
		if s.metrics != nil {
			s.metrics.AuthFailures.Inc()
		}
		httpx.WriteError(w, r, err)
		return
	}
	if result.MFARequired {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"mfa_required":    true,
			"challenge_token": result.ChallengeToken,
			"expires_in":      300,
		})
		return
	}
	s.setSessionCookie(w, result.Token)
	httpx.WriteJSON(w, http.StatusOK, identityResponse{
		Identity:              result.Identity,
		Workspace:             s.auth.Workspace(),
		Session:               &result.Session,
		MFAEnrollmentRequired: s.mfaEnrollmentRequired(r.Context(), result.Identity),
	})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	token := ""
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		token = cookie.Value
	}
	if err := s.auth.Logout(r.Context(), token, identity, requestMeta(r)); err != nil {
		s.logger.Error("logout failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
		httpx.WriteError(w, r, err)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	session, ok := sessionFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}

	var request changePasswordRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if request.CurrentPassword == "" || request.NewPassword == "" {
		httpx.WriteError(w, r, httpx.NewValidationError("current_password and new_password are required"))
		return
	}
	if err := s.auth.ChangePassword(r.Context(), identity, session, request.CurrentPassword, request.NewPassword, requestMeta(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mfaVerify(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ChallengeToken string `json:"challenge_token"`
		Code           string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	result, err := s.auth.VerifyMFA(r.Context(), request.ChallengeToken, request.Code, requestMeta(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.setSessionCookie(w, result.Token)
	httpx.WriteJSON(w, http.StatusOK, identityResponse{
		Identity:              result.Identity,
		Workspace:             s.auth.Workspace(),
		Session:               &result.Session,
		MFAEnrollmentRequired: s.mfaEnrollmentRequired(r.Context(), result.Identity),
	})
}

func (s *Server) mfaSetup(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	result, err := s.mfa.Setup(r.Context(), identity.User)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	_ = s.store.WriteAudit(r.Context(), model.AuditEvent{
		WorkspaceID: s.auth.Workspace().ID, ActorType: "user", ActorID: &identity.User.ID,
		ActorEmail: &identity.User.Email, Action: "auth.mfa.setup", ResourceType: "user",
		ResourceID: &identity.User.ID, Outcome: "success", RequestID: stringPointer(httpx.RequestIDFrom(r.Context())),
		IPAddress: stringPointer(httpx.ClientIPFrom(r.Context())), Metadata: json.RawMessage(`{}`),
	})
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (s *Server) mfaEnable(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	var request struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	codes, err := s.mfa.Enable(r.Context(), identity.User.ID, request.Code)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	_ = s.store.WriteAudit(r.Context(), model.AuditEvent{
		WorkspaceID: s.auth.Workspace().ID, ActorType: "user", ActorID: &identity.User.ID,
		ActorEmail: &identity.User.Email, Action: "auth.mfa.enabled", ResourceType: "user",
		ResourceID: &identity.User.ID, Outcome: "success", RequestID: stringPointer(httpx.RequestIDFrom(r.Context())),
		IPAddress: stringPointer(httpx.ClientIPFrom(r.Context())), Metadata: json.RawMessage(`{}`),
	})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (s *Server) mfaDisable(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	var request struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	valid, err := auth.VerifyPassword(identity.User.PasswordHash, request.Password)
	if err != nil || !valid {
		httpx.WriteError(w, r, model.ErrPasswordMismatch)
		return
	}
	if err := s.mfa.Disable(r.Context(), identity.User.ID, request.Code); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	_ = s.store.WriteAudit(r.Context(), model.AuditEvent{
		WorkspaceID: s.auth.Workspace().ID, ActorType: "user", ActorID: &identity.User.ID,
		ActorEmail: &identity.User.Email, Action: "auth.mfa.disabled", ResourceType: "user",
		ResourceID: &identity.User.ID, Outcome: "success", RequestID: stringPointer(httpx.RequestIDFrom(r.Context())),
		IPAddress: stringPointer(httpx.ClientIPFrom(r.Context())), Metadata: json.RawMessage(`{}`),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	session, _ := sessionFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, identityResponse{
		Identity:              identity,
		Workspace:             s.auth.Workspace(),
		Session:               &session,
		MFAEnrollmentRequired: s.mfaEnrollmentRequired(r.Context(), identity),
	})
}

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	sessions, err := s.auth.ListSessions(r.Context(), identity.User.ID)
	if err != nil {
		s.logger.Error("list sessions failed", "error", err)
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httpx.WriteError(w, r, model.ErrUnauthorized)
		return
	}
	sessionID := chi.URLParam(r, "id")
	if sessionID == "" {
		httpx.WriteError(w, r, model.ErrNotFound)
		return
	}
	if err := s.auth.RevokeSession(r.Context(), identity, sessionID, requestMeta(r)); err != nil {
		if err == model.ErrNotFound {
			httpx.WriteError(w, r, err)
			return
		}
		s.logger.Error("revoke session failed", "error", err)
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
