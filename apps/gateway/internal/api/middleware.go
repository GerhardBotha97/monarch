package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const sessionCookieName = "monarch_session"

type contextKey string

const (
	identityKey  contextKey = "identity"
	sessionKey   contextKey = "session"
	principalKey contextKey = "principal_type"
	apiKeyKey    contextKey = "api_key"
)

// workspaceContext supplies the tenant identifier consumed by the PostgreSQL
// row-level security policies on every API request, including unauthenticated
// login and OIDC callbacks.
func (s *Server) workspaceContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := database.WithWorkspace(r.Context(), s.auth.Workspace().ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func identityFrom(ctx context.Context) (model.Identity, bool) {
	value, ok := ctx.Value(identityKey).(model.Identity)
	return value, ok
}

func sessionFrom(ctx context.Context) (model.Session, bool) {
	value, ok := ctx.Value(sessionKey).(model.Session)
	return value, ok
}

func principalTypeFrom(ctx context.Context) string {
	value, _ := ctx.Value(principalKey).(string)
	return value
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := bearerToken(r); token != "" {
			if s.apiKeys == nil {
				httpx.WriteError(w, r, model.ErrUnauthorized)
				return
			}
			identity, key, err := s.apiKeys.Authenticate(r.Context(), token, httpx.ClientIPFrom(r.Context()))
			if err != nil {
				s.auditAPIKeyFailure(r, err)
				httpx.WriteError(w, r, err)
				return
			}
			ctx := context.WithValue(r.Context(), identityKey, identity)
			ctx = context.WithValue(ctx, principalKey, "api_key")
			ctx = context.WithValue(ctx, apiKeyKey, key)
			r = r.WithContext(ctx)
			allowed, err := s.store.ClientIPAllowed(r.Context(), s.auth.Workspace().ID, httpx.ClientIPFrom(r.Context()))
			if err != nil {
				httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "Policy evaluation failed.")
				return
			}
			if !allowed {
				s.auditPolicyDenial(r, identity, "client_ip_allowlist", key.ID)
				httpx.WriteError(w, r, model.ErrForbidden)
				return
			}
			userAllowed, err := s.store.UserAllowed(r.Context(), s.auth.Workspace().ID, identity.User.ID, identity.User.Email)
			if err != nil {
				httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "Policy evaluation failed.")
				return
			}
			if !userAllowed {
				s.auditPolicyDenial(r, identity, "user_allowlist", key.ID)
				httpx.WriteError(w, r, model.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, r, model.ErrUnauthorized)
			return
		}

		identity, session, err := s.auth.Authenticate(r.Context(), cookie.Value, requestMeta(r))
		if err != nil {
			if errors.Is(err, model.ErrUnauthorized) {
				s.clearSessionCookie(w)
				httpx.WriteError(w, r, model.ErrUnauthorized)
				return
			}
			s.logger.Error("session validation failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "Session validation failed.")
			return
		}
		ctx := context.WithValue(r.Context(), identityKey, identity)
		ctx = context.WithValue(ctx, sessionKey, session)
		ctx = context.WithValue(ctx, principalKey, "user")
		r = r.WithContext(ctx)
		allowed, err := s.store.ClientIPAllowed(r.Context(), s.auth.Workspace().ID, httpx.ClientIPFrom(r.Context()))
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "Policy evaluation failed.")
			return
		}
		if !allowed {
			s.auditPolicyDenial(r, identity, "client_ip_allowlist", "")
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
		userAllowed, err := s.store.UserAllowed(r.Context(), s.auth.Workspace().ID, identity.User.ID, identity.User.Email)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "Policy evaluation failed.")
			return
		}
		if !userAllowed {
			s.auditPolicyDenial(r, identity, "user_allowlist", "")
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireUserSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if principalTypeFrom(r.Context()) != "user" {
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) mfaEnrollmentRequired(ctx context.Context, identity model.Identity) bool {
	if identity.User.MFAEnabled || principalTypeFrom(ctx) == "api_key" {
		return false
	}
	isAdmin := false
	for _, role := range identity.Roles {
		if role == "super_admin" || role == "admin" {
			isAdmin = true
			break
		}
	}
	if !isAdmin {
		return false
	}
	if s.cfg.RequireAdminMFA {
		return true
	}
	return s.store.BoolSetting(ctx, s.auth.Workspace().ID, "auth.admin_mfa_required", false)
}

func (s *Server) enforceMFAEnrollment(next http.Handler) http.Handler {
	allowed := map[string]bool{
		"/api/v1/auth/me":          true,
		"/api/v1/auth/logout":      true,
		"/api/v1/auth/mfa/setup":   true,
		"/api/v1/auth/mfa/enable":  true,
		"/api/v1/auth/mfa/disable": true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if principalTypeFrom(r.Context()) == "api_key" || allowed[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		identity, ok := identityFrom(r.Context())
		if !ok {
			httpx.WriteError(w, r, model.ErrUnauthorized)
			return
		}
		if s.mfaEnrollmentRequired(r.Context(), identity) {
			httpx.WriteProblem(w, r, http.StatusForbidden, "urn:monarch:errors:mfa-enrollment-required", "MFA enrollment required", "Administrators must enroll an authenticator before using the control plane.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) apiKeyScopeGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if principalTypeFrom(r.Context()) != "api_key" {
			next.ServeHTTP(w, r)
			return
		}
		identity, _ := identityFrom(r.Context())
		if r.URL.Path == "/api/v1/auth/me" {
			next.ServeHTTP(w, r)
			return
		}
		required := requiredScope(r.Method, r.URL.Path)
		if required == "" || !hasPermission(identity, required) {
			s.auditDenial(r, identity, "api_key_scope:"+required)
			httpx.WriteError(w, r, model.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requiredScope(method, path string) string {
	switch {
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/tools"):
		return "tools:read"
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/reports"):
		return "reports:read"
	case method == http.MethodPost && path == "/api/v1/reports/import":
		return "reports:import"
	case method == http.MethodGet && strings.HasPrefix(path, "/api/v1/runs"):
		return "runs:read"
	case method == http.MethodGet && path == "/api/v1/metrics/summary":
		return "metrics:read"
	case method == http.MethodGet && path == "/api/v1/audit":
		return "audit:read"
	default:
		return ""
	}
}

func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func (s *Server) requirePermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity, ok := identityFrom(r.Context())
			if !ok {
				httpx.WriteError(w, r, model.ErrUnauthorized)
				return
			}
			for _, granted := range identity.Permissions {
				if granted == permission {
					next.ServeHTTP(w, r)
					return
				}
			}

			s.auditDenial(r, identity, permission)
			httpx.WriteError(w, r, model.ErrForbidden)
		})
	}
}

func (s *Server) auditDenial(r *http.Request, identity model.Identity, permission string) {
	metadata, _ := json.Marshal(map[string]string{
		"permission": permission,
		"path":       r.URL.Path,
		"method":     r.Method,
	})
	event := model.AuditEvent{
		WorkspaceID:  s.auth.Workspace().ID,
		ActorType:    principalTypeForAudit(r.Context()),
		ActorID:      &identity.User.ID,
		ActorEmail:   &identity.User.Email,
		Action:       "policy.denied",
		ResourceType: "endpoint",
		ResourceID:   stringPointer(r.URL.Path),
		Outcome:      "failure",
		RequestID:    stringPointer(httpx.RequestIDFrom(r.Context())),
		IPAddress:    stringPointer(httpx.ClientIPFrom(r.Context())),
		Metadata:     metadata,
	}
	if err := s.store.WriteAudit(r.Context(), event); err != nil {
		s.logger.Error("failed to write authorization denial", "error", err)
	}
	if s.metrics != nil {
		s.metrics.PolicyDenials.Inc()
	}
	s.notify.PublishAsync(s.auth.Workspace().ID, "policy.denied", map[string]string{"permission": permission, "path": r.URL.Path})
}

func (s *Server) auditPolicyDenial(r *http.Request, identity model.Identity, rule, keyID string) {
	metadata, _ := json.Marshal(map[string]string{
		"rule":   rule,
		"key_id": keyID,
		"path":   r.URL.Path,
	})
	_ = s.store.WriteAudit(r.Context(), model.AuditEvent{
		WorkspaceID:  s.auth.Workspace().ID,
		ActorType:    principalTypeForAudit(r.Context()),
		ActorID:      &identity.User.ID,
		ActorEmail:   &identity.User.Email,
		Action:       "policy.denied",
		ResourceType: "endpoint",
		ResourceID:   stringPointer(r.URL.Path),
		Outcome:      "failure",
		RequestID:    stringPointer(httpx.RequestIDFrom(r.Context())),
		IPAddress:    stringPointer(httpx.ClientIPFrom(r.Context())),
		Metadata:     metadata,
	})
	if s.metrics != nil {
		s.metrics.PolicyDenials.Inc()
	}
}

func (s *Server) auditAPIKeyFailure(r *http.Request, err error) {
	reason := "invalid_credentials"
	switch {
	case errors.Is(err, model.ErrForbidden):
		reason = "ip_not_allowed"
	case errors.Is(err, model.ErrRateLimited):
		reason = "rate_limited"
	}
	metadata, _ := json.Marshal(map[string]string{
		"reason": reason,
		"path":   r.URL.Path,
		"method": r.Method,
	})
	if writeErr := s.store.WriteAudit(r.Context(), model.AuditEvent{
		WorkspaceID:  s.auth.Workspace().ID,
		ActorType:    "anonymous",
		Action:       "auth.api_key_failed",
		ResourceType: "api_key",
		ResourceID:   stringPointer(r.URL.Path),
		Outcome:      "failure",
		RequestID:    stringPointer(httpx.RequestIDFrom(r.Context())),
		IPAddress:    stringPointer(httpx.ClientIPFrom(r.Context())),
		Metadata:     metadata,
	}); writeErr != nil {
		s.logger.Error("failed to write api key authentication failure", "error", writeErr)
	}
}

func principalTypeForAudit(ctx context.Context) string {
	if principalTypeFrom(ctx) == "api_key" {
		return "service_account"
	}
	return "user"
}

// requireSameOrigin provides CSRF protection for cookie-authenticated unsafe
// requests. SameSite=Lax is enabled on the session cookie as a second layer.
func (s *Server) requireSameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if principalTypeFrom(r.Context()) == "api_key" {
			next.ServeHTTP(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		origin := strings.TrimRight(r.Header.Get("Origin"), "/")
		if origin != "" && origin != s.cfg.PublicOrigin {
			httpx.WriteProblem(w, r, http.StatusForbidden, "urn:monarch:errors:cross-origin", "Request rejected", "The request origin is not allowed.")
			return
		}
		if origin == "" {
			if fetchSite := r.Header.Get("Sec-Fetch-Site"); fetchSite == "cross-site" {
				httpx.WriteProblem(w, r, http.StatusForbidden, "urn:monarch:errors:cross-origin", "Request rejected", "Cross-site requests are not allowed.")
				return
			}
			if referer := r.Header.Get("Referer"); referer != "" {
				parsed, err := url.Parse(referer)
				if err != nil || parsed.Scheme+"://"+parsed.Host != s.cfg.PublicOrigin {
					httpx.WriteProblem(w, r, http.StatusForbidden, "urn:monarch:errors:cross-origin", "Request rejected", "The request referrer is not allowed.")
					return
				}
			}
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *responseRecorder) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseRecorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}

func (w *responseRecorder) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *responseRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &responseRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)

		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		attributes := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", httpx.RequestIDFrom(r.Context()),
			"client_ip", httpx.ClientIPFrom(r.Context()),
		}
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			s.logger.Debug("http_request", attributes...)
			return
		}
		s.logger.Info("http_request", attributes...)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic recovered",
					"error", fmt.Sprint(recovered),
					"request_id", httpx.RequestIDFrom(r.Context()),
					"stack", string(debug.Stack()),
				)
				httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:internal", "Internal error", "The request could not be completed.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.SessionMax.Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func requestMeta(r *http.Request) model.RequestMeta {
	return model.RequestMeta{
		RequestID: httpx.RequestIDFrom(r.Context()),
		IP:        httpx.ClientIPFrom(r.Context()),
		UserAgent: r.UserAgent(),
	}
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
