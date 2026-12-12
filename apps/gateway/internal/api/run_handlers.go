package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Server) simulationDefinitions(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"definitions": []map[string]string{
		{"id": "synthetic-recon", "name": "Synthetic recon", "description": "Offline reconnaissance walkthrough against bundled synthetic fixtures."},
		{"id": "report-validator", "name": "Report validator", "description": "Offline report schema and checksum validation demonstration."},
		{"id": "synthetic-assessment", "name": "Synthetic assessment", "description": "Short offline assessment producing a synthetic findings artifact."},
	}})
}

func (s *Server) startSimulation(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Definition   string  `json:"definition"`
		EngagementID *string `json:"engagement_id"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if request.EngagementID != nil {
		ok, err := s.store.EngagementUsable(r.Context(), s.auth.Workspace().ID, *request.EngagementID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !ok {
			httpx.WriteError(w, r, httpx.NewValidationError("engagement must be approved and currently valid"))
			return
		}
	}
	run, err := s.store.CreateSimulation(r.Context(), s.auth.Workspace().ID, strings.TrimSpace(request.Definition), request.EngagementID, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, run)
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 200 {
			httpx.WriteError(w, r, httpx.NewValidationError("limit must be between 1 and 200"))
			return
		}
		limit = parsed
	}
	filter := database.RunFilter{
		Type:   strings.TrimSpace(r.URL.Query().Get("type")),
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		Limit:  limit,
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
	runs, err := s.store.ListRuns(r.Context(), s.auth.Workspace().ID, filter)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	response := map[string]any{"runs": runs}
	if len(runs) == limit {
		last := runs[len(runs)-1]
		response["next_cursor"] = encodeCursor(last.CreatedAt, last.ID)
	}
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.RunByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if run.Type == "lab_assessment" && s.lab != nil {
		if taskID := artexTaskIDFromMetadata(run); taskID != "" {
			if task, err := s.lab.GetArtex(r.Context(), taskID); err == nil {
				run = s.syncArtexRun(r.Context(), run, task)
			}
		} else if labRunID := labRunIDFromMetadata(run); labRunID != "" {
			if labRun, err := s.lab.Get(r.Context(), labRunID); err == nil {
				run = s.syncLabRun(r.Context(), run, labRun)
			}
		}
	}
	events, err := s.store.RunEvents(r.Context(), run.ID, 0, 200)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"run": run, "events": events})
}

func (s *Server) listRunLogs(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.RunByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	afterID, _ := strconv.ParseInt(r.URL.Query().Get("after_id"), 10, 64)
	limit := 500
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 1000 {
			limit = parsed
		}
	}
	logs, err := s.store.RunLogs(r.Context(), run.ID, afterID, limit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) runArtifacts(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.RunByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items, err := s.store.RunArtifacts(r.Context(), run.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"artifacts": items})
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.RunByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if run.Type == "lab_assessment" && s.lab != nil {
		if taskID := artexTaskIDFromMetadata(run); taskID != "" {
			if _, err := s.lab.CancelArtex(r.Context(), taskID); err != nil {
				s.logger.Warn("artex run cancel failed", "run_id", run.ID, "artex_task_id", taskID, "error", err)
			}
		} else if labRunID := labRunIDFromMetadata(run); labRunID != "" {
			if _, err := s.lab.Cancel(r.Context(), labRunID); err != nil {
				s.logger.Warn("lab run cancel failed", "run_id", run.ID, "lab_run_id", labRunID, "error", err)
			}
		}
	}
	run, err = s.store.CancelRun(r.Context(), s.auth.Workspace().ID, run.ID, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	s.notify.PublishAsync(s.auth.Workspace().ID, "run.cancelled", map[string]any{"run_id": run.ID, "module": run.ModuleID})
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (s *Server) streamRunEvents(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.RunByID(r.Context(), s.auth.Workspace().ID, chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "urn:monarch:errors:streaming", "Streaming unavailable", "The server cannot stream events.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "retry: 3000\n\n")

	afterID, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	if afterID == 0 {
		afterID, _ = strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	}
	writeState := func(current model.Run) {
		payload, _ := json.Marshal(current)
		_, _ = fmt.Fprintf(w, "event: state\ndata: %s\n\n", payload)
		flusher.Flush()
	}
	writeState(run)
	lastStatus := run.Status
	lastHeartbeat := time.Now()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		logs, err := s.store.RunLogs(r.Context(), run.ID, afterID, 200)
		if err != nil {
			return
		}
		for _, entry := range logs {
			payload, _ := json.Marshal(entry)
			_, _ = fmt.Fprintf(w, "id: %d\nevent: log\ndata: %s\n\n", entry.ID, payload)
			afterID = entry.ID
		}
		if len(logs) > 0 {
			flusher.Flush()
			lastHeartbeat = time.Now()
		}
		current, err := s.store.RunByID(r.Context(), s.auth.Workspace().ID, run.ID)
		if err != nil {
			return
		}
		if current.Status != lastStatus {
			lastStatus = current.Status
			writeState(current)
			lastHeartbeat = time.Now()
		}
		if current.Status == "completed" || current.Status == "failed" || current.Status == "cancelled" {
			_, _ = fmt.Fprint(w, "event: done\ndata: {}\n\n")
			flusher.Flush()
			return
		}
		if time.Since(lastHeartbeat) > 15*time.Second {
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
			lastHeartbeat = time.Now()
		}
	}
}
