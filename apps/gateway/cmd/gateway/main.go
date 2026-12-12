package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/api"
	"github.com/monarch-security/monarch/apps/gateway/internal/apikeys"
	"github.com/monarch-security/monarch/apps/gateway/internal/auth"
	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/lab"
	"github.com/monarch-security/monarch/apps/gateway/internal/metrics"
	"github.com/monarch-security/monarch/apps/gateway/internal/mfa"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
	"github.com/monarch-security/monarch/apps/gateway/internal/notify"
	"github.com/monarch-security/monarch/apps/gateway/internal/oidc"
	"github.com/monarch-security/monarch/apps/gateway/internal/registry"
	"github.com/monarch-security/monarch/apps/gateway/internal/secure"
	"github.com/monarch-security/monarch/apps/gateway/internal/telemetry"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	// Persist and render timestamps in UTC regardless of the host timezone.
	time.Local = time.UTC

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})).
		With("service", "monarch-gateway", "version", config.Version, "environment", cfg.Env)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dsn, runtimeRole := cfg.DatabaseURL, database.RuntimeRole
	if cfg.RuntimeDatabaseURL != "" {
		// A dedicated runtime login is already non-owner; no SET ROLE needed.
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

	secretBox, err := secure.NewSecretBox(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	mfaService := mfa.NewService(store, secretBox)
	authService, err := auth.NewService(store, cfg, workspace, logger, mfaService)
	if err != nil {
		return err
	}
	created, err := authService.Bootstrap(ctx)
	if err != nil {
		return err
	}
	if created {
		logger.Warn("bootstrap administrator created; change the bootstrap password login before production use",
			"email", cfg.BootstrapAdminEmail,
		)
	}

	oidcService, err := oidc.NewService(ctx, store, cfg, workspace, logger)
	if err != nil {
		return err
	}
	apiKeyService := apikeys.NewService(store, cfg.APIKeyPepper)
	notifyService := notify.NewService(store, cfg, logger)
	metricsService := metrics.New()
	labClient := lab.NewClient(cfg.LabControllerURL, cfg.LabControllerToken)

	if err := loadManifests(ctx, store, workspace.ID, cfg.ManifestsDir, logger); err != nil {
		return err
	}

	var seedTargets []string
	if len(cfg.LabAllowedTargets) > 0 {
		policy, err := lab.NewTargetPolicy(cfg.LabAllowedTargets)
		if err != nil {
			return fmt.Errorf("lab target allowlist: %w", err)
		}
		seedTargets = policy.Targets()
	}
	seeded, err := store.SeedLabTargets(database.WithWorkspace(ctx, workspace.ID), workspace.ID, seedTargets, model.Actor{Type: "system"})
	if err != nil {
		return err
	}
	if seeded > 0 {
		logger.Info("lab targets seeded from environment", "count", seeded)
	}

	apiServer := api.New(cfg, store, authService, mfaService, oidcService, apiKeyService, notifyService, metricsService, labClient, secretBox, logger)
	router := apiServer.Router()
	if cfg.LabEnabled {
		go apiServer.RunLabSync(database.WithWorkspace(ctx, workspace.ID))
	}
	shutdownTelemetry, err := telemetry.Setup(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = shutdownTelemetry(shutdownCtx)
	}()
	if cfg.OTLPEndpoint != "" {
		router = telemetry.Wrap(router)
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("gateway listening", "address", cfg.HTTPAddr, "public_origin", cfg.PublicOrigin)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutdown requested")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("gateway stopped")
	return nil
}

func loadManifests(ctx context.Context, store *database.Store, workspaceID, dir string, logger *slog.Logger) error {
	ctx = database.WithWorkspace(ctx, workspaceID)
	manifests, err := registry.LoadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			logger.Warn("tool manifests directory not found; registry bootstrap skipped", "path", dir)
			return nil
		}
		return err
	}
	if len(manifests) == 0 {
		logger.Warn("tool manifests directory is empty; registry bootstrap skipped", "path", dir)
		return nil
	}

	for _, item := range manifests {
		tool, inserted, err := store.RegisterToolFromManifest(ctx, workspaceID, item.Seed, model.Actor{Type: "system"})
		if err != nil {
			return err
		}
		if inserted {
			logger.Info("tool registered from manifest", "tool_id", tool.ID, "slug", tool.Slug, "manifest", item.File)
		} else {
			logger.Info("tool manifest already registered; administrative state preserved", "slug", tool.Slug, "state", tool.AdminState)
		}
	}
	return nil
}
