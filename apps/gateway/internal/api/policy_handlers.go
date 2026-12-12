package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
)

func (s *Server) listAllowlists(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListAllowlists(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"allowlists": items})
}

func (s *Server) createAllowlist(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeAllowlistInput(w, r)
	if !ok {
		return
	}
	item, err := s.store.CreateAllowlist(r.Context(), s.auth.Workspace().ID, in, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (s *Server) updateAllowlist(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeAllowlistInput(w, r)
	if !ok {
		return
	}
	item, err := s.store.UpdateAllowlist(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), in, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (s *Server) deleteAllowlist(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteAllowlist(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), s.actor(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeAllowlistInput(w http.ResponseWriter, r *http.Request) (database.AllowlistInput, bool) {
	var request struct {
		Name        string   `json:"name"`
		Type        string   `json:"type"`
		Description string   `json:"description"`
		Enabled     bool     `json:"enabled"`
		Entries     []string `json:"entries"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return database.AllowlistInput{}, false
	}
	return database.AllowlistInput{
		Name: strings.TrimSpace(request.Name), Type: request.Type, Description: strings.TrimSpace(request.Description),
		Enabled: request.Enabled, Entries: request.Entries,
	}, true
}

func (s *Server) listEngagements(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListEngagements(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"engagements": items})
}

func (s *Server) createEngagement(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeEngagementInput(w, r)
	if !ok {
		return
	}
	item, err := s.store.CreateEngagement(r.Context(), s.auth.Workspace().ID, in, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (s *Server) updateEngagement(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeEngagementInput(w, r)
	if !ok {
		return
	}
	item, err := s.store.UpdateEngagement(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), in, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func decodeEngagementInput(w http.ResponseWriter, r *http.Request) (database.EngagementInput, bool) {
	var request struct {
		Name                  string  `json:"name"`
		ClientName            string  `json:"client_name"`
		OwnerID               *string `json:"owner_id"`
		Status                string  `json:"status"`
		AuthorizationEvidence string  `json:"authorization_evidence"`
		Scope                 string  `json:"scope"`
		ValidFrom             string  `json:"valid_from"`
		ValidUntil            string  `json:"valid_until"`
		ReviewNotes           string  `json:"review_notes"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return database.EngagementInput{}, false
	}
	in := database.EngagementInput{
		Name: strings.TrimSpace(request.Name), ClientName: strings.TrimSpace(request.ClientName),
		OwnerID: request.OwnerID, Status: request.Status, AuthorizationEvidence: request.AuthorizationEvidence,
		Scope: request.Scope, ReviewNotes: request.ReviewNotes,
	}
	if request.ValidFrom != "" {
		value, err := time.Parse("2006-01-02", request.ValidFrom)
		if err != nil {
			httpx.WriteError(w, r, httpx.NewValidationError("valid_from must use YYYY-MM-DD"))
			return database.EngagementInput{}, false
		}
		in.ValidFrom = &value
	}
	if request.ValidUntil != "" {
		value, err := time.Parse("2006-01-02", request.ValidUntil)
		if err != nil {
			httpx.WriteError(w, r, httpx.NewValidationError("valid_until must use YYYY-MM-DD"))
			return database.EngagementInput{}, false
		}
		in.ValidUntil = &value
	}
	return in, true
}

func (s *Server) listPolicies(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListPolicies(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"policies": items})
}

func (s *Server) createPolicy(w http.ResponseWriter, r *http.Request) {
	in, ok := decodePolicyInput(w, r)
	if !ok {
		return
	}
	item, err := s.store.CreatePolicy(r.Context(), s.auth.Workspace().ID, in, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (s *Server) updatePolicy(w http.ResponseWriter, r *http.Request) {
	in, ok := decodePolicyInput(w, r)
	if !ok {
		return
	}
	item, err := s.store.UpdatePolicy(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), in, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (s *Server) listPolicyVersions(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListPolicyVersions(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"versions": items})
}

func decodePolicyInput(w http.ResponseWriter, r *http.Request) (database.PolicyInput, bool) {
	var request struct {
		Name        string          `json:"name"`
		Type        string          `json:"type"`
		Description string          `json:"description"`
		Enabled     bool            `json:"enabled"`
		Document    json.RawMessage `json:"document"`
		Note        string          `json:"note"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return database.PolicyInput{}, false
	}
	return database.PolicyInput{
		Name: strings.TrimSpace(request.Name), Type: strings.TrimSpace(request.Type),
		Description: strings.TrimSpace(request.Description), Enabled: request.Enabled,
		Document: request.Document, Note: strings.TrimSpace(request.Note),
	}, true
}
