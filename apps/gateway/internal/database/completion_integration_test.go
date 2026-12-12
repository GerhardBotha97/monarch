package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

// TestCompleteRunAndJobFencesLease is an integration test. It is skipped unless
// MONARCH_TEST_DATABASE_URL points at a disposable migrated PostgreSQL database.
func TestCompleteRunAndJobFencesLease(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the lease-fencing integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := New(pool)

	workspaceID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, slug, name) VALUES ($1::uuid, $2, $3)`,
		workspaceID, "lease-test-"+workspaceID[:8], "Lease Test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1::uuid`, workspaceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
	})

	runID := uuid.NewString()
	jobID := uuid.NewString()
	if _, err := pool.Exec(ctx, `
		INSERT INTO runs (id, workspace_id, type, module_id, status, started_at)
		VALUES ($1::uuid, $2::uuid, 'simulation', 'lease-test', 'running', now())`, runID, workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO jobs (id, workspace_id, run_id, kind, status, attempts, lease_owner, lease_expires_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'simulation', 'running', 1, 'worker-a', now() + interval '60 seconds')`,
		jobID, workspaceID, runID); err != nil {
		t.Fatal(err)
	}

	artifact := ArtifactInput{
		Name:     "lease test artifact",
		Content:  json.RawMessage(`{"findings":[]}`),
		Metadata: json.RawMessage(`{}`),
	}
	actor := model.Actor{Type: "system"}

	if _, err := store.CompleteRunAndJob(ctx, workspaceID, jobID, runID, "worker-b", 1, artifact, actor); !errors.Is(err, model.ErrLeaseLost) {
		t.Fatalf("wrong lease owner: got %v, want ErrLeaseLost", err)
	}
	if _, err := store.CompleteRunAndJob(ctx, workspaceID, jobID, runID, "worker-a", 2, artifact, actor); !errors.Is(err, model.ErrLeaseLost) {
		t.Fatalf("wrong attempt: got %v, want ErrLeaseLost", err)
	}
	item, err := store.CompleteRunAndJob(ctx, workspaceID, jobID, runID, "worker-a", 1, artifact, actor)
	if err != nil {
		t.Fatalf("correct completion failed: %v", err)
	}
	if item.SHA256 == "" || item.SizeBytes == 0 {
		t.Fatal("artifact checksum and size were not populated")
	}
	if _, err := store.CompleteRunAndJob(ctx, workspaceID, jobID, runID, "worker-a", 1, artifact, actor); !errors.Is(err, model.ErrLeaseLost) {
		t.Fatalf("second completion: got %v, want ErrLeaseLost", err)
	}

	var runStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM runs WHERE id = $1::uuid`, runID).Scan(&runStatus); err != nil {
		t.Fatal(err)
	}
	if runStatus != "completed" {
		t.Fatalf("run status = %q, want completed", runStatus)
	}
	var artifacts int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM artifacts WHERE run_id = $1::uuid`, runID).Scan(&artifacts); err != nil {
		t.Fatal(err)
	}
	if artifacts != 1 {
		t.Fatalf("artifacts = %d, want 1", artifacts)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE resource_id = $1 AND action = 'run.completed'`, runID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("completion audit rows = %d, want 1", audits)
	}
}

func TestAppendRunLogConcurrent(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the run-log integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := New(pool)

	workspaceID := uuid.NewString()
	runID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, slug, name) VALUES ($1::uuid, $2, $3)`,
		workspaceID, "log-test-"+workspaceID[:8], "Log Test"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO runs (id, workspace_id, type, module_id, status, started_at)
		VALUES ($1::uuid, $2::uuid, 'simulation', 'log-test', 'running', now())`, runID, workspaceID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1::uuid`, workspaceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
	})

	const workers = 10
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for index := 0; index < workers; index++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			if _, err := store.AppendRunLog(ctx, runID, "info", fmt.Sprintf("concurrent-%d", index)); err != nil {
				errCh <- err
			}
		}(index)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent append failed: %v", err)
	}
	var count, distinct int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(DISTINCT sequence) FROM run_logs WHERE run_id = $1::uuid`, runID).Scan(&count, &distinct); err != nil {
		t.Fatal(err)
	}
	if count != workers || distinct != workers {
		t.Fatalf("logs = %d, distinct sequences = %d, want %d", count, distinct, workers)
	}
}

func TestReportWorkspaceIsolation(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the workspace-isolation integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := New(pool)

	workspaceA := uuid.NewString()
	workspaceB := uuid.NewString()
	for _, workspace := range []struct{ id, slug string }{
		{workspaceA, "report-a-" + workspaceA[:8]},
		{workspaceB, "report-b-" + workspaceB[:8]},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, slug, name) VALUES ($1::uuid, $2, $3)`,
			workspace.id, workspace.slug, "Report Test"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, workspaceID := range []string{workspaceA, workspaceB} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1::uuid`, workspaceID)
			_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
		}
	})

	item, err := insertArtifact(ctx, pool, model.Artifact{
		WorkspaceID: workspaceA,
		Kind:        "report",
		Name:        "workspace isolation artifact",
		Content:     json.RawMessage(`{"findings":[]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReportByID(ctx, workspaceA, item.ID); err != nil {
		t.Fatalf("owner workspace read failed: %v", err)
	}
	if _, err := store.ReportByID(ctx, workspaceB, item.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("cross-workspace read = %v, want ErrNotFound", err)
	}
}

func TestLoginRateWindowsAreShared(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the login-rate integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := New(pool)

	workspaceID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, slug, name) VALUES ($1::uuid, $2, $3)`,
		workspaceID, "rate-"+workspaceID[:8], "Rate Test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM login_rate_windows WHERE workspace_id = $1::uuid`, workspaceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
	})

	for attempt := 1; attempt <= 2; attempt++ {
		allowed, err := store.AllowLoginRate(ctx, workspaceID, "ip", "203.0.113.9", 2)
		if err != nil {
			t.Fatal(err)
		}
		if !allowed {
			t.Fatalf("attempt %d should be allowed", attempt)
		}
	}
	allowed, err := store.AllowLoginRate(ctx, workspaceID, "ip", "203.0.113.9", 2)
	if err != nil {
		t.Fatal(err)
	}
	if allowed {
		t.Fatal("third attempt should be rate limited")
	}
	allowed, err = store.AllowLoginRate(ctx, workspaceID, "ip", "198.51.100.4", 2)
	if err != nil {
		t.Fatal(err)
	}
	if !allowed {
		t.Fatal("a different key should not be limited")
	}
	if err := store.ResetLoginRate(ctx, workspaceID, "ip", "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	allowed, err = store.AllowLoginRate(ctx, workspaceID, "ip", "203.0.113.9", 2)
	if err != nil {
		t.Fatal(err)
	}
	if !allowed {
		t.Fatal("reset should clear the window")
	}
}

func TestRowLevelSecurityEnforcesWorkspace(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the row-level-security integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ownerPool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer ownerPool.Close()
	runtimePool, err := OpenRuntime(ctx, dsn, "monarch_runtime")
	if err != nil {
		t.Fatal(err)
	}
	defer runtimePool.Close()

	workspaceA := uuid.NewString()
	workspaceB := uuid.NewString()
	for _, workspace := range []struct{ id, slug string }{
		{workspaceA, "rls-a-" + workspaceA[:8]},
		{workspaceB, "rls-b-" + workspaceB[:8]},
	} {
		if _, err := ownerPool.Exec(ctx, `INSERT INTO workspaces (id, slug, name) VALUES ($1::uuid, $2, $3)`,
			workspace.id, workspace.slug, "RLS Test"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, workspaceID := range []string{workspaceA, workspaceB} {
			_, _ = ownerPool.Exec(context.Background(), `DELETE FROM lab_targets WHERE workspace_id = $1::uuid`, workspaceID)
			_, _ = ownerPool.Exec(context.Background(), `DELETE FROM runs WHERE workspace_id = $1::uuid`, workspaceID)
			_, _ = ownerPool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1::uuid`, workspaceID)
			_, _ = ownerPool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
		}
	})

	runA := uuid.NewString()
	if _, err := ownerPool.Exec(ctx, `
		INSERT INTO runs (id, workspace_id, type, module_id, status, started_at)
		VALUES ($1::uuid, $2::uuid, 'simulation', 'rls-test', 'completed', now())`, runA, workspaceA); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct{ workspaceID, url string }{
		{workspaceA, "http://workspace-a:80"},
		{workspaceB, "http://workspace-b:80"},
	} {
		if _, err := ownerPool.Exec(ctx, `
			INSERT INTO lab_targets (id, workspace_id, url) VALUES ($1::uuid, $2::uuid, $3)`,
			uuid.NewString(), target.workspaceID, target.url); err != nil {
			t.Fatal(err)
		}
	}

	workspaceCtx := WithWorkspace(ctx, workspaceA)
	var visible int
	if err := runtimePool.QueryRow(workspaceCtx, `SELECT count(*) FROM runs`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 1 {
		t.Fatalf("runtime role sees %d rows for workspace A, want 1", visible)
	}
	if err := runtimePool.QueryRow(workspaceCtx, `SELECT count(*) FROM runs WHERE workspace_id = $1::uuid`, workspaceB).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("runtime role sees %d rows from another workspace, want 0", visible)
	}
	if err := runtimePool.QueryRow(context.Background(), `SELECT count(*) FROM runs`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("missing workspace context returned %d rows, want 0", visible)
	}
	if err := runtimePool.QueryRow(workspaceCtx, `SELECT count(*) FROM lab_targets`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 1 {
		t.Fatalf("runtime role sees %d lab targets for workspace A, want 1", visible)
	}
	if err := runtimePool.QueryRow(workspaceCtx, `SELECT count(*) FROM lab_targets WHERE workspace_id = $1::uuid`, workspaceB).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("runtime role sees %d lab targets from another workspace, want 0", visible)
	}

	_, err = runtimePool.Exec(workspaceCtx, `
		INSERT INTO audit_events (id, workspace_id, actor_type, action, resource_type, outcome)
		VALUES ($1::uuid, $2::uuid, 'system', 'rls.test', 'test', 'success')`, uuid.NewString(), workspaceB)
	if err == nil {
		t.Fatal("expected cross-workspace insert to be rejected by RLS")
	}
}

func TestLabTargetsSeedAndCRUD(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the lab-target integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := New(pool)

	workspaceID := uuid.NewString()
	if _, err := pool.Exec(ctx, `INSERT INTO workspaces (id, slug, name) VALUES ($1::uuid, $2, $3)`,
		workspaceID, "targets-"+workspaceID[:8], "Targets Test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM lab_targets WHERE workspace_id = $1::uuid`, workspaceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1::uuid`, workspaceID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
	})
	ctx = WithWorkspace(ctx, workspaceID)
	actor := model.Actor{Type: "system"}

	seeded, err := store.SeedLabTargets(ctx, workspaceID, []string{"http://target-a:80", "http://target-b:80"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if seeded != 2 {
		t.Fatalf("seeded %d targets, want 2", seeded)
	}
	seeded, err = store.SeedLabTargets(ctx, workspaceID, []string{"http://target-c:80"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if seeded != 0 {
		t.Fatalf("second seed inserted %d targets, want 0", seeded)
	}

	item, err := store.CreateLabTarget(ctx, workspaceID, "http://target-c:80", "Target C", actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateLabTarget(ctx, workspaceID, "http://target-c:80", "Duplicate", actor); !errors.Is(err, model.ErrConflict) {
		t.Fatalf("duplicate target = %v, want ErrConflict", err)
	}
	items, err := store.ListLabTargets(ctx, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("listed %d targets, want 3", len(items))
	}
	if err := store.DeleteLabTarget(ctx, workspaceID, item.ID, actor); err != nil {
		t.Fatal(err)
	}
	items, err = store.ListLabTargets(ctx, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("listed %d targets after delete, want 2", len(items))
	}
	for _, remaining := range items {
		if err := store.DeleteLabTarget(ctx, workspaceID, remaining.ID, actor); err != nil {
			t.Fatal(err)
		}
	}
	seeded, err = store.SeedLabTargets(ctx, workspaceID, []string{"http://target-a:80"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if seeded != 0 {
		t.Fatalf("seed restored %d targets after deletion, want 0", seeded)
	}
	items, err = store.ListLabTargets(ctx, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("listed %d targets after deleting all, want 0", len(items))
	}
	settings, err := store.ListSettings(ctx, workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, setting := range settings {
		if strings.HasPrefix(setting.Key, "internal.") {
			t.Fatalf("internal setting leaked through ListSettings: %q", setting.Key)
		}
	}
}
