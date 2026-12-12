package api

import (
	"context"
	"net/http"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": config.Version,
	})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "unavailable",
			"checks": map[string]string{"database": "unavailable"},
		})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ready",
		"checks": map[string]string{"database": "ready"},
	})
}

func (s *Server) metricsSummary(w http.ResponseWriter, r *http.Request) {
	workspaceID := s.auth.Workspace().ID
	summary, err := s.store.MetricsSummary(r.Context(), workspaceID, s.cfg.SessionIdle)
	if err != nil {
		s.logger.Error("metrics summary failed", "error", err)
		httpx.WriteError(w, r, err)
		return
	}
	total, completed, failed, cancelled, meanMS, err := s.store.SimulationMetrics(r.Context(), workspaceID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	reports, reportActivity, err := s.store.ReportMetrics(r.Context(), workspaceID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	runActivity, err := s.store.RunActivity(r.Context(), workspaceID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	keys, err := s.store.CountActiveAPIKeys(r.Context(), workspaceID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	terminal := completed + failed + cancelled
	successRate := 0.0
	if terminal > 0 {
		successRate = float64(completed) / float64(terminal) * 100
	}
	httpx.WriteJSON(w, http.StatusOK, model.MetricsSummaryV2{
		MetricsSummary:  summary,
		RunsTotal:       total,
		RunsCompleted:   completed,
		RunsFailed:      failed,
		RunsCancelled:   cancelled,
		ReportsImported: reports,
		ActiveAPIKeys:   keys,
		MeanDurationMS:  meanMS,
		SuccessRate:     successRate,
		RunActivity:     runActivity,
		ReportActivity:  reportActivity,
	})
}

func (s *Server) prometheus(w http.ResponseWriter, r *http.Request) {
	if s.metrics != nil {
		if tools, err := s.store.CountTools(r.Context(), s.auth.Workspace().ID); err == nil {
			s.metrics.RegisteredTools.Set(float64(tools))
		}
		if queued, active, err := s.store.JobCounts(r.Context(), s.auth.Workspace().ID); err == nil {
			s.metrics.JobsQueued.Set(float64(queued))
			s.metrics.JobsActive.Set(float64(active))
		}
		s.metrics.Handler().ServeHTTP(w, r)
	}
}

func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	databaseStatus := "ready"
	if err := s.store.Ping(ctx); err != nil {
		databaseStatus = "unavailable"
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"version":              config.Version,
		"environment":          s.cfg.Env,
		"started_at":           s.startedAt,
		"uptime_seconds":       int64(time.Since(s.startedAt).Seconds()),
		"database":             databaseStatus,
		"session_idle_minutes": int(s.cfg.SessionIdle.Minutes()),
		"session_max_hours":    int(s.cfg.SessionMax.Hours()),
		"workspace":            s.auth.Workspace(),
	})
}
