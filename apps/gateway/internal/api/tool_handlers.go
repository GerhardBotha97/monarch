package api

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
	"github.com/monarch-security/monarch/apps/gateway/internal/registry"
)

var versionPattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+-]{0,79}$`)

func (s *Server) listTools(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	if state != "" && state != "enabled" && state != "disabled" && state != "archived" {
		httpx.WriteError(w, r, httpx.NewValidationError("state must be enabled, disabled or archived"))
		return
	}
	tools, err := s.store.ListTools(r.Context(), s.auth.Workspace().ID, query, state)
	if err != nil {
		s.logger.Error("list tools failed", "error", err)
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tools": tools})
}

func (s *Server) getTool(w http.ResponseWriter, r *http.Request) {
	tool, err := s.store.ToolByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tool)
}

type updateToolRequest struct {
	Name             *string   `json:"name"`
	Description      *string   `json:"description"`
	Vendor           *string   `json:"vendor"`
	License          *string   `json:"license"`
	Homepage         *string   `json:"homepage"`
	UserGuide        *string   `json:"user_guide"`
	Capabilities     *[]string `json:"capabilities"`
	ReportSchema     *string   `json:"report_schema_version"`
	SupportedFormats *[]string `json:"supported_formats"`
}

func (s *Server) updateTool(w http.ResponseWriter, r *http.Request) {
	var request updateToolRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	update := database.ToolUpdate{}
	if request.Name != nil {
		value := strings.TrimSpace(*request.Name)
		if value == "" || len(value) > 120 {
			httpx.WriteError(w, r, httpx.NewValidationError("name is required and must be at most 120 characters"))
			return
		}
		update.Name = &value
	}
	if request.Description != nil {
		value := strings.TrimSpace(*request.Description)
		if len(value) > 2000 {
			httpx.WriteError(w, r, httpx.NewValidationError("description must be at most 2000 characters"))
			return
		}
		update.Description = &value
	}
	if request.Vendor != nil {
		value := strings.TrimSpace(*request.Vendor)
		if len(value) > 120 {
			httpx.WriteError(w, r, httpx.NewValidationError("vendor must be at most 120 characters"))
			return
		}
		update.Vendor = &value
	}
	if request.License != nil {
		value := strings.TrimSpace(*request.License)
		if len(value) > 80 {
			httpx.WriteError(w, r, httpx.NewValidationError("license must be at most 80 characters"))
			return
		}
		update.License = &value
	}
	if request.Homepage != nil {
		value, err := parseOptionalURL(*request.Homepage, "homepage")
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		update.HomepageSet = true
		update.Homepage = value
	}
	if request.UserGuide != nil {
		value, err := parseOptionalURL(*request.UserGuide, "user_guide")
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		update.UserGuideSet = true
		update.UserGuide = value
	}
	if request.Capabilities != nil {
		values := normalizeList(*request.Capabilities)
		if err := registry.ValidateCapabilities(values); err != nil {
			httpx.WriteError(w, r, httpx.NewValidationError("%v", err))
			return
		}
		update.Capabilities = &values
	}
	if request.ReportSchema != nil {
		value := strings.TrimSpace(*request.ReportSchema)
		if value == "" || len(value) > 40 {
			httpx.WriteError(w, r, httpx.NewValidationError("report_schema_version is required and must be at most 40 characters"))
			return
		}
		update.ReportSchema = &value
	}
	if request.SupportedFormats != nil {
		values := normalizeList(*request.SupportedFormats)
		if err := registry.ValidateFormats(values); err != nil {
			httpx.WriteError(w, r, httpx.NewValidationError("%v", err))
			return
		}
		update.SupportedFormats = &values
	}

	if update.Name == nil && update.Description == nil && update.Vendor == nil && update.License == nil &&
		!update.HomepageSet && !update.UserGuideSet && update.Capabilities == nil &&
		update.ReportSchema == nil && update.SupportedFormats == nil {
		httpx.WriteError(w, r, httpx.NewValidationError("no mutable fields were provided"))
		return
	}

	current, err := s.store.ToolByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if current.AdminState == "archived" {
		httpx.WriteError(w, r, httpx.NewValidationError("archived tools are immutable"))
		return
	}

	tool, err := s.store.UpdateTool(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), update, s.actor(r))
	if err != nil {
		s.logger.Error("update tool failed", "error", err, "tool_id", current.ID)
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tool)
}

func (s *Server) toolAction(target string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tool, err := s.store.TransitionTool(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), target, s.actor(r))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		s.notify.PublishAsync(s.auth.Workspace().ID, "tool."+target, map[string]any{"tool_id": tool.ID, "slug": tool.Slug, "state": tool.AdminState})
		httpx.WriteJSON(w, http.StatusOK, tool)
	}
}

func (s *Server) listToolVersions(w http.ResponseWriter, r *http.Request) {
	tool, err := s.store.ToolByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	versions, err := s.store.ListToolVersions(r.Context(), s.auth.Workspace().ID, tool.ID)
	if err != nil {
		s.logger.Error("list tool versions failed", "error", err, "tool_id", tool.ID)
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

type createToolVersionRequest struct {
	Version          string `json:"version"`
	SourceRepository string `json:"source_repository"`
	ReleaseNotesURL  string `json:"release_notes_url"`
	ReportSchema     string `json:"report_schema_version"`
	ContainerImage   string `json:"container_image"`
	ContainerDigest  string `json:"container_digest"`
}

func (s *Server) createToolVersion(w http.ResponseWriter, r *http.Request) {
	var request createToolVersionRequest
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	version := strings.TrimSpace(request.Version)
	if !versionPattern.MatchString(version) {
		httpx.WriteError(w, r, httpx.NewValidationError("version must be 1-80 characters using letters, digits, dot, underscore, plus or hyphen"))
		return
	}
	source, err := parseOptionalURL(request.SourceRepository, "source_repository")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	release, err := parseOptionalURL(request.ReleaseNotesURL, "release_notes_url")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	schema := strings.TrimSpace(request.ReportSchema)
	if len(schema) > 40 {
		httpx.WriteError(w, r, httpx.NewValidationError("report_schema_version must be at most 40 characters"))
		return
	}
	image, err := parseOptionalText(request.ContainerImage, "container_image", 255)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	digest, err := parseOptionalText(request.ContainerDigest, "container_digest", 255)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	created, err := s.store.CreateToolVersion(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"), model.ToolVersion{
		Version:          version,
		SourceRepository: source,
		ReleaseNotesURL:  release,
		ReportSchema:     schema,
		ContainerImage:   image,
		ContainerDigest:  digest,
	}, s.actor(r))
	if err != nil {
		if !errors.Is(err, model.ErrNotFound) && !errors.Is(err, model.ErrConflict) {
			s.logger.Error("create tool version failed", "error", err)
		}
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Server) actor(r *http.Request) model.Actor {
	identity, _ := identityFrom(r.Context())
	return model.Actor{
		Type:      principalTypeForAudit(r.Context()),
		ID:        &identity.User.ID,
		Email:     &identity.User.Email,
		RequestID: stringPointer(httpx.RequestIDFrom(r.Context())),
		IP:        stringPointer(httpx.ClientIPFrom(r.Context())),
	}
}

func normalizeList(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func parseOptionalURL(value, field string) (*string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, httpx.NewValidationError("%s must be an absolute http or https URL", field)
	}
	return &value, nil
}

func parseOptionalText(value, field string, max int) (*string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if len(value) > max || strings.ContainsAny(value, "\r\n") {
		return nil, httpx.NewValidationError("%s must be a single line of at most %d characters", field, max)
	}
	return &value, nil
}
