package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Server) importReport(w http.ResponseWriter, r *http.Request) {
	maxBytes := int64(s.cfg.MaxReportSizeMB) * 1024 * 1024
	maxBytes += 1024 * 1024
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("%w: report exceeds the maximum size", model.ErrInvalid))
		return
	}
	signature := strings.TrimSpace(r.Header.Get(reportSignatureHeader))
	if signature != "" || signatureRequired(principalTypeFrom(r.Context()), s.cfg.ReportSignatureRequired) {
		if err := VerifyReportSignature(s.cfg.ReportSigningSecret, r.Header.Get(reportTimestampHeader), signature, body, time.Now().UTC()); err != nil {
			s.logger.Warn("report signature rejected", "error", err, "request_id", httpx.RequestIDFrom(r.Context()))
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "urn:monarch:errors:report-signature", "Report signature rejected", "The report signature is missing or invalid.")
			return
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var request struct {
		ToolID       string          `json:"tool_id"`
		EngagementID *string         `json:"engagement_id"`
		ReportSchema string          `json:"report_schema_version"`
		ToolVersion  *string         `json:"tool_version"`
		Title        string          `json:"title"`
		Content      json.RawMessage `json:"content"`
		Metadata     json.RawMessage `json:"metadata"`
	}
	if err := httpx.DecodeJSONLimit(w, r, &request, maxBytes); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	title := strings.TrimSpace(request.Title)
	if title == "" {
		title = "Imported assessment report"
	}
	if len(title) > 200 {
		httpx.WriteError(w, r, httpx.NewValidationError("title must be at most 200 characters"))
		return
	}
	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(idempotencyKey) > 128 {
		httpx.WriteError(w, r, httpx.NewValidationError("Idempotency-Key must be at most 128 characters"))
		return
	}
	if idempotencyKey != "" {
		if existing, err := s.store.ReportByIdempotencyKey(r.Context(), s.auth.Workspace().ID, idempotencyKey); err == nil {
			httpx.WriteJSON(w, http.StatusOK, existing)
			return
		}
	}
	if len(request.Metadata) == 0 {
		request.Metadata = json.RawMessage(`{}`)
	}
	identity, _ := identityFrom(r.Context())
	limitMB := s.store.IntSetting(r.Context(), s.auth.Workspace().ID, "limits.max_report_size_mb", s.cfg.MaxReportSizeMB)
	if limitMB > s.cfg.MaxReportSizeMB {
		limitMB = s.cfg.MaxReportSizeMB
	}
	retentionDays := s.store.IntSetting(r.Context(), s.auth.Workspace().ID, "retention.report_days", 365)
	if retentionDays < 1 {
		retentionDays = 365
	}
	report, run, err := s.store.ImportReport(r.Context(), database.ReportImportInput{
		WorkspaceID:    s.auth.Workspace().ID,
		ToolID:         request.ToolID,
		EngagementID:   request.EngagementID,
		ReportSchema:   strings.TrimSpace(request.ReportSchema),
		ToolVersion:    request.ToolVersion,
		Title:          title,
		Content:        request.Content,
		Metadata:       request.Metadata,
		IdempotencyKey: stringOrNil(idempotencyKey),
		MaxSizeBytes:   int64(limitMB) * 1024 * 1024,
		RetentionDays:  retentionDays,
		UserID:         identity.User.ID,
	}, s.actor(r))
	if err != nil {
		if s.metrics != nil {
			s.metrics.ReportFailures.Inc()
		}
		httpx.WriteError(w, r, err)
		return
	}
	if s.metrics != nil {
		s.metrics.ReportsImported.Inc()
	}
	s.notify.PublishAsync(s.auth.Workspace().ID, "report.imported", map[string]any{
		"report_id": report.ID,
		"run_id":    run.ID,
		"tool":      report.ToolSlug,
		"title":     report.Name,
	})
	httpx.WriteJSON(w, http.StatusCreated, report)
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			httpx.WriteError(w, r, httpx.NewValidationError("limit must be between 1 and 200"))
			return
		}
		limit = parsed
	}
	filter := database.ReportFilter{
		Query: strings.TrimSpace(r.URL.Query().Get("q")),
		Tool:  strings.TrimSpace(r.URL.Query().Get("tool")),
		Limit: limit,
	}
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			httpx.WriteError(w, r, httpx.NewValidationError("cursor is invalid"))
			return
		}
		filter.BeforeAt = &at
		filter.BeforeID = id
	}
	items, err := s.store.ListReports(r.Context(), s.auth.Workspace().ID, filter)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	response := map[string]any{"reports": items}
	if len(items) == limit {
		last := items[len(items)-1]
		response["next_cursor"] = encodeCursor(last.CreatedAt, last.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (s *Server) getReport(w http.ResponseWriter, r *http.Request) {
	report, err := s.store.ReportByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, report)
}

func (s *Server) exportReport(w http.ResponseWriter, r *http.Request) {
	report, err := s.store.ReportByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	filename := sanitizeFilename(report.Name)
	if filename == "" {
		filename = "monarch-report"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename+".json"))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(report.Content)
}

func sanitizeFilename(value string) string {
	var builder strings.Builder
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			builder.WriteRune(char)
		} else if char == ' ' {
			builder.WriteRune('-')
		}
		if builder.Len() >= 80 {
			break
		}
	}
	return strings.Trim(builder.String(), "-")
}

func stringOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
