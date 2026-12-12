package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

type auditListResponse struct {
	Events     []model.AuditEvent `json:"events"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	limit := 50
	if raw := query.Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			httpx.WriteError(w, r, httpx.NewValidationError("limit must be between 1 and 200"))
			return
		}
		limit = parsed
	}

	filter := database.AuditFilter{
		ActionPrefix: strings.TrimSpace(query.Get("action")),
		Outcome:      strings.TrimSpace(query.Get("outcome")),
		ResourceType: strings.TrimSpace(query.Get("resource_type")),
		ResourceID:   strings.TrimSpace(query.Get("resource_id")),
		Limit:        limit,
	}
	if cursor := query.Get("cursor"); cursor != "" {
		beforeTime, beforeID, err := decodeCursor(cursor)
		if err != nil {
			httpx.WriteError(w, r, httpx.NewValidationError("cursor is invalid"))
			return
		}
		filter.BeforeTime = &beforeTime
		filter.BeforeID = beforeID
	}

	events, err := s.store.ListAudit(r.Context(), s.auth.Workspace().ID, filter)
	if err != nil {
		s.logger.Error("list audit failed", "error", err)
		httpx.WriteError(w, r, err)
		return
	}

	response := auditListResponse{Events: events}
	if len(events) == limit {
		last := events[len(events)-1]
		response.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func encodeCursor(createdAt time.Time, id string) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", errors.New("malformed cursor")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", err
	}
	if _, err := uuid.Parse(parts[1]); err != nil {
		return time.Time{}, "", err
	}
	return createdAt, parts[1], nil
}
