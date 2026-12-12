package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
)

var settingDescriptions = map[string]string{
	"retention.run_days":        "Run metadata retention in days",
	"retention.log_days":        "Detailed run log retention in days",
	"retention.report_days":     "Imported report retention in days",
	"retention.audit_days":      "Audit event retention in days",
	"limits.max_report_size_mb": "Maximum report upload size in MB",
	"auth.admin_mfa_required":   "Require MFA enrollment for privileged accounts",
	"notifications.enabled":     "Enable outbound notification delivery",
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListSettings(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	values := map[string]json.RawMessage{}
	for _, item := range items {
		values[item.Key] = item.Value
		_ = item
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"settings":     values,
		"descriptions": settingDescriptions,
	})
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var request map[string]json.RawMessage
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if len(request) == 0 {
		httpx.WriteError(w, r, httpx.NewValidationError("at least one setting is required"))
		return
	}
	values := map[string]any{}
	for key, raw := range request {
		switch key {
		case "retention.run_days", "retention.log_days", "retention.report_days", "retention.audit_days":
			var value int
			if err := json.Unmarshal(raw, &value); err != nil || value < 1 || value > 3650 {
				httpx.WriteError(w, r, httpx.NewValidationError("%s must be an integer between 1 and 3650", key))
				return
			}
			values[key] = value
		case "limits.max_report_size_mb":
			var value int
			if err := json.Unmarshal(raw, &value); err != nil || value < 1 || value > s.cfg.MaxReportSizeMB {
				httpx.WriteError(w, r, httpx.NewValidationError("limits.max_report_size_mb must be between 1 and %d", s.cfg.MaxReportSizeMB))
				return
			}
			values[key] = value
		case "auth.admin_mfa_required", "notifications.enabled":
			var value bool
			if err := json.Unmarshal(raw, &value); err != nil {
				httpx.WriteError(w, r, httpx.NewValidationError("%s must be a boolean", key))
				return
			}
			values[key] = value
		default:
			httpx.WriteError(w, r, httpx.NewValidationError("unknown setting %q", strings.TrimSpace(key)))
			return
		}
	}
	if err := s.store.SetSettings(r.Context(), s.auth.Workspace().ID, values, s.actor(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.getSettings(w, r)
}
