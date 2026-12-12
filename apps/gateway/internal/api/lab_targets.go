package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/lab"
)

// labTargetURLs returns the enabled runtime allowlist. The environment seed is
// used only when no rows exist yet, which keeps upgrades and tests working
// before the startup seed has run.
func (s *Server) labTargetURLs(ctx context.Context) ([]string, error) {
	items, err := s.store.ListLabTargets(ctx, s.auth.Workspace().ID)
	if err != nil {
		return nil, err
	}
	urls := make([]string, 0, len(items))
	for _, item := range items {
		if item.Enabled {
			urls = append(urls, item.URL)
		}
	}
	if len(items) == 0 {
		return append([]string{}, s.cfg.LabAllowedTargets...), nil
	}
	return urls, nil
}

func (s *Server) listLabTargets(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	items, err := s.store.ListLabTargets(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"targets": items})
}

func (s *Server) createLabTarget(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	var request struct {
		URL   string `json:"url"`
		Label string `json:"label"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	normalized, err := lab.NormalizeTarget(request.URL)
	if err != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("%s", err.Error()))
		return
	}
	item, err := s.store.CreateLabTarget(r.Context(), s.auth.Workspace().ID, normalized, strings.TrimSpace(request.Label), s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (s *Server) deleteLabTarget(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	if err := s.store.DeleteLabTarget(r.Context(), s.auth.Workspace().ID, r.PathValue("id"), s.actor(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
