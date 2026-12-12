package api

import (
	"net/http"
	"net/url"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
)

const oidcStateCookie = "monarch_oidc_state"

func (s *Server) oidcEnabled(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": s.oidc != nil && s.oidc.Enabled()})
}

func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil || !s.oidc.Enabled() {
		httpx.WriteProblem(w, r, http.StatusNotFound, "urn:monarch:errors:not-found", "SSO not configured", "Enterprise SSO is not enabled on this gateway.")
		return
	}
	target, state, err := s.oidc.AuthCodeURL(r.Context(), r.URL.Query().Get("redirect"))
	if err != nil {
		s.logger.Error("OIDC start failed", "error", err)
		http.Redirect(w, r, "/login?error=sso_unavailable", http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookie,
		Value:    state,
		Path:     "/api/v1/auth/oidc",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil || !s.oidc.Enabled() {
		http.Redirect(w, r, "/login?error=sso_unavailable", http.StatusFound)
		return
	}
	state := r.URL.Query().Get("state")
	cookie, _ := r.Cookie(oidcStateCookie)
	cookieState := ""
	if cookie != nil {
		cookieState = cookie.Value
	}
	user, redirectPath, err := s.oidc.Exchange(r.Context(), r.URL.Query().Get("code"), state, cookieState)
	if err != nil {
		s.logger.Warn("OIDC callback failed", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
		http.Redirect(w, r, "/login?error=sso_failed", http.StatusFound)
		return
	}
	result, err := s.auth.IssueSessionForUser(r.Context(), user, requestMeta(r), "oidc")
	if err != nil {
		s.logger.Error("OIDC session issue failed", "error", err)
		http.Redirect(w, r, "/login?error=sso_failed", http.StatusFound)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oidcStateCookie, Value: "", Path: "/api/v1/auth/oidc", MaxAge: -1, Expires: time.Unix(0, 0), HttpOnly: true})
	s.setSessionCookie(w, result.Token)
	http.Redirect(w, r, safeRedirectPath(redirectPath), http.StatusFound)
}

func safeRedirectPath(path string) string {
	if path == "" {
		return "/"
	}
	parsed, err := url.Parse(path)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Path == "" || parsed.Path[0] != '/' || (len(parsed.Path) > 1 && parsed.Path[1] == '/') {
		return "/"
	}
	return parsed.Path
}
