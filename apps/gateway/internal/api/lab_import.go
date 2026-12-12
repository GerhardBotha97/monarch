package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/lab"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

// importLabFindings turns a Strix run's vulnerabilities.json into an inert
// Monarch report. When the lab run has a Monarch record the report is attached
// to it; otherwise a completed imported_assessment run is created.
func (s *Server) importLabFindings(ctx context.Context, actor model.Actor, labRunID string, existingRun *model.Run, auto bool) (model.Artifact, error) {
	workspaceID := s.auth.Workspace().ID
	engagement, err := s.store.EnsureLabEngagement(ctx, workspaceID, actor)
	if err != nil {
		return model.Artifact{}, err
	}
	if existingRun == nil {
		if run, err := s.store.RunByLabRunID(ctx, workspaceID, labRunID); err == nil {
			existingRun = &run
		}
	}
	idempotencyKey := "lab-strix-" + labRunID
	if existing, err := s.store.ReportByIdempotencyKey(ctx, workspaceID, idempotencyKey); err == nil {
		if existing.EngagementID == nil {
			if err := s.store.AssignArtifactEngagement(ctx, workspaceID, existing.ID, engagement.ID); err == nil {
				if refreshed, err := s.store.ReportByIdempotencyKey(ctx, workspaceID, idempotencyKey); err == nil {
					return refreshed, nil
				}
			}
		}
		return existing, nil
	} else if !errors.Is(err, model.ErrNotFound) {
		return model.Artifact{}, err
	}

	findings, err := s.lab.Findings(ctx, labRunID)
	if err != nil || len(findings) == 0 {
		return model.Artifact{}, fmt.Errorf("the Strix run has not produced vulnerabilities.json yet")
	}
	findings = normalizeFindingsPayload(findings)
	status, err := s.lab.Get(ctx, labRunID)
	if err != nil {
		return model.Artifact{}, err
	}
	tool, err := s.store.ToolByID(ctx, workspaceID, "strix")
	if err != nil {
		return model.Artifact{}, err
	}
	if tool.AdminState != "enabled" {
		return model.Artifact{}, fmt.Errorf("enable the Strix reporting integration before importing lab findings")
	}

	target := status.Target
	if target == "" {
		target = "http://juice-shop:3000"
	}
	payload, err := json.Marshal(map[string]any{
		"schema_version": "1.0",
		"source":         "strix-lab",
		"lab_run_id":     labRunID,
		"lab_status":     status.Status,
		"target":         target,
		"auto_imported":  auto,
		"findings":       findings,
	})
	if err != nil {
		return model.Artifact{}, err
	}
	limitMB := s.store.IntSetting(ctx, workspaceID, "limits.max_report_size_mb", s.cfg.MaxReportSizeMB)
	if limitMB > s.cfg.MaxReportSizeMB {
		limitMB = s.cfg.MaxReportSizeMB
	}
	retentionDays := s.store.IntSetting(ctx, workspaceID, "retention.report_days", 365)
	metadata, _ := json.Marshal(map[string]any{
		"source":        "strix-lab",
		"lab_run_id":    labRunID,
		"mode":          status.Mode,
		"auto_imported": auto,
	})
	userID := ""
	if existingRun != nil && existingRun.CreatedBy != nil {
		userID = *existingRun.CreatedBy
	} else if actor.ID != nil {
		userID = *actor.ID
	}
	var runID *string
	if existingRun != nil {
		runID = &existingRun.ID
	}
	report, run, err := s.store.ImportReport(ctx, database.ReportImportInput{
		WorkspaceID:    workspaceID,
		ToolID:         tool.ID,
		EngagementID:   &engagement.ID,
		RunID:          runID,
		ReportSchema:   tool.ReportSchema,
		Title:          "Strix lab scan " + strings.ToUpper(labRunID[:min(8, len(labRunID))]),
		Content:        payload,
		Metadata:       metadata,
		IdempotencyKey: &idempotencyKey,
		MaxSizeBytes:   int64(limitMB) * 1024 * 1024,
		RetentionDays:  retentionDays,
		UserID:         userID,
	}, actor)
	if err != nil {
		if s.metrics != nil {
			s.metrics.ReportFailures.Inc()
		}
		return model.Artifact{}, err
	}
	if s.metrics != nil {
		s.metrics.ReportsImported.Inc()
	}
	s.notify.PublishAsync(workspaceID, "report.imported", map[string]any{
		"report_id": report.ID, "run_id": run.ID, "tool": "strix", "title": report.Name, "auto": auto,
	})
	return report, nil
}

func labRunIDFromMetadata(run model.Run) string {
	var metadata struct {
		LabRunID string `json:"lab_run_id"`
	}
	if len(run.Metadata) > 0 {
		_ = json.Unmarshal(run.Metadata, &metadata)
	}
	return strings.TrimSpace(metadata.LabRunID)
}

func artexTaskID(run lab.ArtexRun) string {
	return strings.Trim(string(run.ID), `"`)
}

func artexTaskIDFromMetadata(run model.Run) string {
	var metadata struct {
		ArtexTaskID string `json:"artex_task_id"`
	}
	if len(run.Metadata) > 0 {
		_ = json.Unmarshal(run.Metadata, &metadata)
	}
	return strings.TrimSpace(metadata.ArtexTaskID)
}

func artexRunKey(taskID string) string {
	return "artex:" + taskID
}

func labRunOutcome(run lab.Run) (string, string) {
	switch run.Status {
	case "exited":
		if run.Cancelled {
			return "cancelled", "lab_cancelled"
		}
		if run.ExitCode == 0 || run.ExitCode == 2 {
			return "completed", "lab_completed"
		}
		return "failed", fmt.Sprintf("lab_exit_%d", run.ExitCode)
	case "dead":
		return "failed", "lab_container_dead"
	default:
		return "", ""
	}
}

func artexOutcome(run lab.ArtexRun) (string, string) {
	switch run.Status {
	case "done":
		return "completed", "artex_completed"
	case "failed":
		return "failed", "artex_failed"
	case "timeout":
		return "failed", "artex_timeout"
	default:
		return "", ""
	}
}

func artexFindingTotal(findings map[string]any) int {
	total := 0
	for _, value := range findings {
		switch count := value.(type) {
		case float64:
			total += int(count)
		case int:
			total += count
		}
	}
	return total
}

func (s *Server) importLabArtexFindings(ctx context.Context, actor model.Actor, taskID string, existingRun *model.Run, auto bool) (model.Artifact, error) {
	workspaceID := s.auth.Workspace().ID
	engagement, err := s.store.EnsureLabEngagement(ctx, workspaceID, actor)
	if err != nil {
		return model.Artifact{}, err
	}
	if existingRun == nil {
		if run, err := s.store.RunByLabRunID(ctx, workspaceID, artexRunKey(taskID)); err == nil {
			existingRun = &run
		}
	}
	idempotencyKey := "lab-artex-" + taskID
	if existing, err := s.store.ReportByIdempotencyKey(ctx, workspaceID, idempotencyKey); err == nil {
		if existing.EngagementID == nil {
			if err := s.store.AssignArtifactEngagement(ctx, workspaceID, existing.ID, engagement.ID); err == nil {
				if refreshed, err := s.store.ReportByIdempotencyKey(ctx, workspaceID, idempotencyKey); err == nil {
					return refreshed, nil
				}
			}
		}
		return existing, nil
	} else if !errors.Is(err, model.ErrNotFound) {
		return model.Artifact{}, err
	}

	findings, err := s.lab.ArtexFindings(ctx, taskID)
	if err != nil || len(findings) == 0 {
		return model.Artifact{}, fmt.Errorf("the Artex task has no findings yet")
	}
	findings = normalizeFindingsPayload(findings)
	task, err := s.lab.GetArtex(ctx, taskID)
	if err != nil {
		return model.Artifact{}, err
	}
	tool, err := s.store.ToolByID(ctx, workspaceID, "artex")
	if err != nil {
		return model.Artifact{}, err
	}
	if tool.AdminState != "enabled" {
		return model.Artifact{}, fmt.Errorf("enable the Artex reporting integration before importing lab findings")
	}
	payload, err := json.Marshal(map[string]any{
		"schema_version": "1.0",
		"source":         "artex-lab",
		"artex_task_id":  taskID,
		"task_status":    task.Status,
		"target":         "http://juice-shop:3000",
		"auto_imported":  auto,
		"findings":       findings,
	})
	if err != nil {
		return model.Artifact{}, err
	}
	limitMB := s.store.IntSetting(ctx, workspaceID, "limits.max_report_size_mb", s.cfg.MaxReportSizeMB)
	if limitMB > s.cfg.MaxReportSizeMB {
		limitMB = s.cfg.MaxReportSizeMB
	}
	retentionDays := s.store.IntSetting(ctx, workspaceID, "retention.report_days", 365)
	metadata, _ := json.Marshal(map[string]any{
		"source":        "artex-lab",
		"artex_task_id": taskID,
		"mode":          "artex",
		"auto_imported": auto,
	})
	userID := ""
	if existingRun != nil && existingRun.CreatedBy != nil {
		userID = *existingRun.CreatedBy
	} else if actor.ID != nil {
		userID = *actor.ID
	}
	var runID *string
	if existingRun != nil {
		runID = &existingRun.ID
	}
	report, run, err := s.store.ImportReport(ctx, database.ReportImportInput{
		WorkspaceID:    workspaceID,
		ToolID:         tool.ID,
		EngagementID:   &engagement.ID,
		RunID:          runID,
		ReportSchema:   tool.ReportSchema,
		Title:          "Artex lab scan " + taskID,
		Content:        payload,
		Metadata:       metadata,
		IdempotencyKey: &idempotencyKey,
		MaxSizeBytes:   int64(limitMB) * 1024 * 1024,
		RetentionDays:  retentionDays,
		UserID:         userID,
	}, actor)
	if err != nil {
		if s.metrics != nil {
			s.metrics.ReportFailures.Inc()
		}
		return model.Artifact{}, err
	}
	if s.metrics != nil {
		s.metrics.ReportsImported.Inc()
	}
	s.notify.PublishAsync(workspaceID, "report.imported", map[string]any{
		"report_id": report.ID, "run_id": run.ID, "tool": "artex", "title": report.Name, "auto": auto,
	})
	return report, nil
}

func (s *Server) syncArtexRun(ctx context.Context, run model.Run, task lab.ArtexRun) model.Run {
	status, reason := artexOutcome(task)
	if status != "" && (run.Status == "queued" || run.Status == "running") {
		if err := s.store.FinishRun(ctx, run.ID, status, reason); err == nil {
			_ = s.store.AppendRunEvent(ctx, run.ID, "lab."+status, map[string]any{
				"tool":          "artex",
				"artex_task_id": artexTaskID(task),
				"task_status":   task.Status,
			})
		}
	}
	if status != "" && artexFindingTotal(task.Findings) > 0 && run.ArtifactCount == 0 {
		if _, err := s.importLabArtexFindings(ctx, model.Actor{Type: "system"}, artexTaskID(task), &run, true); err != nil {
			s.logger.Debug("artex auto-import skipped", "run_id", run.ID, "artex_task_id", artexTaskID(task), "error", err)
		}
	}
	updated, err := s.store.RunByID(ctx, run.WorkspaceID, run.ID)
	if err != nil {
		return run
	}
	return updated
}

// SyncArtexRuns reconciles Artex task state and auto-imports finished tasks.
func (s *Server) SyncArtexRuns(ctx context.Context) {
	if s.lab == nil || !s.cfg.LabEnabled {
		return
	}
	tasks, err := s.lab.ListArtex(ctx)
	if err != nil {
		return
	}
	workspaceID := s.auth.Workspace().ID
	for _, task := range tasks {
		taskID := artexTaskID(task)
		if taskID == "" {
			continue
		}
		run, err := s.store.RunByLabRunID(ctx, workspaceID, artexRunKey(taskID))
		if errors.Is(err, model.ErrNotFound) {
			continue
		}
		if err != nil {
			continue
		}
		s.syncArtexRun(ctx, run, task)
	}
}

func (s *Server) syncLabRun(ctx context.Context, run model.Run, labRun lab.Run) model.Run {
	if status, reason := labRunOutcome(labRun); status != "" && (run.Status == "queued" || run.Status == "running") {
		if err := s.store.FinishRun(ctx, run.ID, status, reason); err == nil {
			_ = s.store.AppendRunEvent(ctx, run.ID, "lab."+status, map[string]any{
				"lab_run_id": labRun.ID,
				"lab_status": labRun.Status,
				"exit_code":  labRun.ExitCode,
				"cancelled":  labRun.Cancelled,
			})
		}
	}
	if labRun.Status == "exited" && len(labRun.Findings) > 0 && run.ArtifactCount == 0 {
		if _, err := s.importLabFindings(ctx, model.Actor{Type: "system"}, labRun.ID, &run, true); err != nil {
			s.logger.Debug("lab auto-import skipped", "run_id", run.ID, "lab_run_id", labRun.ID, "error", err)
		}
	}
	updated, err := s.store.RunByID(ctx, run.WorkspaceID, run.ID)
	if err != nil {
		return run
	}
	return updated
}

// SyncLabRuns reconciles lab container state and auto-imports finished scans.
func (s *Server) SyncLabRuns(ctx context.Context) {
	if s.lab == nil || !s.cfg.LabEnabled {
		return
	}
	runs, err := s.lab.List(ctx)
	if err != nil {
		return
	}
	workspaceID := s.auth.Workspace().ID
	for _, labRun := range runs {
		run, err := s.store.RunByLabRunID(ctx, workspaceID, labRun.ID)
		if errors.Is(err, model.ErrNotFound) {
			continue
		}
		if err != nil {
			continue
		}
		s.syncLabRun(ctx, run, labRun)
	}
}

func (s *Server) RunLabSync(ctx context.Context) {
	s.SyncLabRuns(ctx)
	s.SyncArtexRuns(ctx)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.SyncLabRuns(ctx)
			s.SyncArtexRuns(ctx)
		}
	}
}

// normalizeFindingsPayload accepts either a bare findings array or a wrapper
// object with a findings key. The common report validator expects an array.
func normalizeFindingsPayload(raw json.RawMessage) json.RawMessage {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err == nil {
		if findings, ok := object["findings"]; ok {
			return findings
		}
	}
	return raw
}
