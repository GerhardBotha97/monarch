package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
	"github.com/monarch-security/monarch/apps/gateway/internal/notify"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	time.Local = time.UTC
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})).
		With("service", "monarch-worker", "name", cfg.WorkerName, "version", config.Version)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	dsn, runtimeRole := cfg.DatabaseURL, database.RuntimeRole
	if cfg.RuntimeDatabaseURL != "" {
		dsn, runtimeRole = cfg.RuntimeDatabaseURL, ""
	}
	pool, err := database.OpenRuntime(ctx, dsn, runtimeRole)
	if err != nil {
		return err
	}
	defer pool.Close()
	store := database.New(pool)
	workspace, err := store.DefaultWorkspace(ctx)
	if err != nil {
		return err
	}
	ctx = database.WithWorkspace(ctx, workspace.ID)
	notifier := notify.NewService(store, cfg, logger)
	logger.Info("worker started", "concurrency", cfg.WorkerConcurrency)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		maintenanceLoop(ctx, store, logger)
	}()

	for index := 0; index < cfg.WorkerConcurrency; index++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			workerLoop(ctx, store, notifier, workspace.ID, cfg, logger, slot)
		}(index)
	}

	<-ctx.Done()
	wg.Wait()
	logger.Info("worker stopped")
	return nil
}

func workerLoop(ctx context.Context, store *database.Store, notifier *notify.Service, workspaceID string, cfg config.Config, logger *slog.Logger, slot int) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		job, err := store.ClaimJob(ctx, cfg.WorkerName)
		if errors.Is(err, model.ErrNotFound) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Error("claim job failed", "slot", slot, "error", err)
			time.Sleep(2 * time.Second)
			continue
		}
		processJob(ctx, store, notifier, workspaceID, cfg, logger, job)
	}
}

func maintenanceLoop(ctx context.Context, store *database.Store, logger *slog.Logger) {
	lastReconcile := time.Time{}
	lastRetention := time.Time{}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if time.Since(lastReconcile) > 15*time.Second {
			if count, err := store.RequeueExpiredJobs(ctx); err != nil {
				logger.Error("job reconciliation failed", "error", err)
			} else if count > 0 {
				logger.Warn("reconciled expired job leases", "count", count)
			}
			lastReconcile = time.Now()
		}
		if time.Since(lastRetention) > 6*time.Hour {
			result, err := store.CleanupRetention(ctx)
			if err != nil {
				logger.Error("retention cleanup failed", "error", err)
			} else if result.Runs+result.RunLogs+result.Reports+result.Audit+result.Sessions > 0 {
				logger.Info("retention cleanup completed", "runs", result.Runs, "logs", result.RunLogs, "reports", result.Reports, "audit", result.Audit, "sessions", result.Sessions)
			}
			lastRetention = time.Now()
		}
	}
}

func processJob(ctx context.Context, store *database.Store, notifier *notify.Service, workspaceID string, cfg config.Config, logger *slog.Logger, job model.Job) {
	logger.Info("job claimed", "job_id", job.ID, "run_id", job.RunID, "kind", job.Kind, "attempt", job.Attempts)
	jobCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	// Background cleanup still needs the tenant context so RLS updates the
	// claimed job and run instead of matching no rows.
	dbCtx := database.WithWorkspace(context.Background(), workspaceID)

	heartbeatStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatStop:
				return
			case <-ticker.C:
				ok, err := store.HeartbeatJob(dbCtx, job.ID, cfg.WorkerName)
				if err != nil {
					logger.Warn("job heartbeat failed", "job_id", job.ID, "error", err)
					continue
				}
				if !ok {
					logger.Warn("job lease lost; cancelling local work", "job_id", job.ID)
					cancel()
					return
				}
			}
		}
	}()

	artifact, runErr := executeSimulation(jobCtx, store, logger, job)
	close(heartbeatStop)

	if runErr == nil {
		if artifact == nil {
			runErr = errors.New("simulation produced no artifact")
		} else if _, err := store.CompleteRunAndJob(dbCtx, workspaceID, job.ID, job.RunID, cfg.WorkerName, job.Attempts, *artifact, model.Actor{Type: "system"}); err != nil {
			if errors.Is(err, model.ErrLeaseLost) {
				logger.Warn("job lease lost before completion", "job_id", job.ID)
				return
			}
			logger.Error("job completion failed", "job_id", job.ID, "error", err)
			runErr = err
		} else {
			notifier.PublishAsync(workspaceID, "run.completed", map[string]any{"run_id": job.RunID, "kind": job.Kind})
			logger.Info("job completed", "job_id", job.ID, "run_id", job.RunID)
			return
		}
	}

	if store.RunCancelled(dbCtx, job.RunID) {
		_ = store.FinishRunAndJob(dbCtx, workspaceID, job.ID, job.RunID, cfg.WorkerName, job.Attempts, "cancelled", "cancelled_by_user", model.Actor{Type: "system"})
		return
	}
	if errors.Is(runErr, context.DeadlineExceeded) {
		if err := store.FinishRunAndJob(dbCtx, workspaceID, job.ID, job.RunID, cfg.WorkerName, job.Attempts, "failed", "simulation_timeout", model.Actor{Type: "system"}); err == nil {
			notifier.PublishAsync(workspaceID, "run.failed", map[string]any{"run_id": job.RunID, "error": "simulation timeout"})
		}
		return
	}
	if errors.Is(runErr, context.Canceled) {
		if err := store.RetryJob(dbCtx, job.ID, job.RunID, cfg.WorkerName, job.Attempts, 5, "worker shutdown"); err != nil && !errors.Is(err, model.ErrLeaseLost) {
			logger.Warn("job retry release failed", "job_id", job.ID, "error", err)
		}
		return
	}
	if job.Attempts < job.MaxAttempts {
		logger.Warn("job failed; scheduling retry", "job_id", job.ID, "error", runErr)
		if err := store.RetryJob(dbCtx, job.ID, job.RunID, cfg.WorkerName, job.Attempts, 15, runErr.Error()); err != nil {
			if !errors.Is(err, model.ErrLeaseLost) {
				logger.Warn("job retry scheduling failed", "job_id", job.ID, "error", err)
			}
			return
		}
		_ = store.AppendRunEvent(dbCtx, job.RunID, "run.retrying", map[string]string{"error": runErr.Error()})
		return
	}
	if err := store.FinishRunAndJob(dbCtx, workspaceID, job.ID, job.RunID, cfg.WorkerName, job.Attempts, "failed", runErr.Error(), model.Actor{Type: "system"}); err == nil {
		notifier.PublishAsync(workspaceID, "run.failed", map[string]any{"run_id": job.RunID, "error": runErr.Error()})
	}
	logger.Error("job failed", "job_id", job.ID, "error", runErr)
}

type simulationPayload struct {
	Definition string `json:"definition"`
}

func executeSimulation(ctx context.Context, store *database.Store, logger *slog.Logger, job model.Job) (*database.ArtifactInput, error) {
	var payload simulationPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return nil, fmt.Errorf("invalid job payload: %w", err)
	}
	if payload.Definition == "" {
		return nil, errors.New("simulation definition is missing")
	}
	if err := store.MarkRunRunning(ctx, job.RunID); err != nil {
		return nil, err
	}
	if err := store.AppendRunEvent(ctx, job.RunID, "run.started", map[string]string{"definition": payload.Definition}); err != nil {
		return nil, err
	}

	steps := []struct {
		level   string
		message string
	}{
		{"info", "Initializing isolated synthetic fixture"},
		{"info", "Loading offline assessment plan: " + payload.Definition},
		{"debug", "Sandbox network path: disabled by design"},
		{"info", "Enumerating synthetic assets (fixture-only)"},
		{"info", "Evaluating fixture policies and controls"},
		{"warn", "Synthetic finding: verbose error banner in fixture service"},
		{"warn", "Synthetic finding: outdated fixture dependency marker"},
		{"info", "Correlating synthetic observations"},
		{"info", "Generating normalized assessment artifact"},
		{"info", "Validating artifact schema and checksum"},
	}
	for index, step := range steps {
		if ok := sleepOrCancel(ctx, store, job.RunID, 250*time.Millisecond); !ok {
			return nil, context.Canceled
		}
		if _, err := store.AppendRunLog(ctx, job.RunID, step.level, step.message); err != nil {
			return nil, err
		}
		if index == 4 {
			if err := store.AppendRunEvent(ctx, job.RunID, "run.progress", map[string]int{"percent": 40}); err != nil {
				return nil, err
			}
		}
	}
	if ok := sleepOrCancel(ctx, store, job.RunID, 300*time.Millisecond); !ok {
		return nil, context.Canceled
	}
	if store.RunCancelled(ctx, job.RunID) {
		return nil, context.Canceled
	}
	report := map[string]any{
		"schema_version": "1.0",
		"kind":           "synthetic-assessment",
		"definition":     payload.Definition,
		"generated_by":   "monarch-simulator",
		"target":         "synthetic-fixture-only",
		"summary": map[string]any{
			"observations": 2,
			"severity":     "informational",
			"network":      "isolated",
		},
		"findings": []map[string]any{
			{"id": "SYN-001", "title": "Verbose fixture error banner", "severity": "low"},
			{"id": "SYN-002", "title": "Outdated fixture dependency marker", "severity": "informational"},
		},
	}
	content, _ := json.Marshal(report)
	metadata, _ := json.Marshal(map[string]any{"synthetic": true, "definition": payload.Definition})
	if _, err := store.AppendRunLog(ctx, job.RunID, "info", "Simulation work finished; committing result"); err != nil {
		return nil, err
	}
	logger.Info("simulation work finished", "run_id", job.RunID, "definition", payload.Definition)
	return &database.ArtifactInput{
		Name:     "Synthetic assessment report",
		Content:  content,
		Metadata: metadata,
	}, nil
}

func sleepOrCancel(ctx context.Context, store *database.Store, runID string, duration time.Duration) bool {
	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
		if store.RunCancelled(ctx, runID) {
			return false
		}
	}
	return true
}
