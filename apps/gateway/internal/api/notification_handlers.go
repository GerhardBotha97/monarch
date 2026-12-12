package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

var allowedNotificationEvents = map[string]bool{
	"run.completed":   true,
	"run.failed":      true,
	"run.cancelled":   true,
	"report.imported": true,
	"tool.enabled":    true,
	"tool.disabled":   true,
	"tool.archived":   true,
	"api_key.created": true,
	"api_key.revoked": true,
	"api_key.rotated": true,
	"policy.denied":   true,
}

func (s *Server) listNotificationChannels(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListNotificationChannels(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"channels": items})
}

func (s *Server) createNotificationChannel(w http.ResponseWriter, r *http.Request) {
	item, ok := decodeNotificationChannel(w, r)
	if !ok {
		return
	}
	item.WorkspaceID = s.auth.Workspace().ID
	created, err := s.store.CreateNotificationChannel(r.Context(), item, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) updateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	item, ok := decodeNotificationChannel(w, r)
	if !ok {
		return
	}
	updated, err := s.store.UpdateNotificationChannel(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), item, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteNotificationChannel(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteNotificationChannel(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), s.actor(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) testNotificationChannel(w http.ResponseWriter, r *http.Request) {
	if err := s.notify.DeliverTest(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id")); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "delivered"})
}

func (s *Server) listNotificationDeliveries(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListNotificationDeliveries(r.Context(), s.auth.Workspace().ID, 50)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deliveries": items})
}

func decodeNotificationChannel(w http.ResponseWriter, r *http.Request) (model.NotificationChannel, bool) {
	var request struct {
		Name    string          `json:"name"`
		Kind    string          `json:"kind"`
		Config  json.RawMessage `json:"config"`
		Events  []string        `json:"events"`
		Enabled bool            `json:"enabled"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return model.NotificationChannel{}, false
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || len(name) > 120 {
		httpx.WriteError(w, r, httpx.NewValidationError("name is required and must be at most 120 characters"))
		return model.NotificationChannel{}, false
	}
	switch request.Kind {
	case "webhook", "slack", "email":
	default:
		httpx.WriteError(w, r, httpx.NewValidationError("kind must be webhook, slack or email"))
		return model.NotificationChannel{}, false
	}
	if len(request.Events) == 0 {
		httpx.WriteError(w, r, httpx.NewValidationError("at least one event subscription is required"))
		return model.NotificationChannel{}, false
	}
	for _, event := range request.Events {
		if !allowedNotificationEvents[event] {
			httpx.WriteError(w, r, httpx.NewValidationError("unsupported event %q", event))
			return model.NotificationChannel{}, false
		}
	}
	if len(request.Config) == 0 {
		request.Config = json.RawMessage(`{}`)
	}
	var config map[string]any
	if err := json.Unmarshal(request.Config, &config); err != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("config must be a JSON object"))
		return model.NotificationChannel{}, false
	}
	return model.NotificationChannel{
		Name: name, Kind: request.Kind, Config: request.Config, Events: request.Events, Enabled: request.Enabled,
	}, true
}
