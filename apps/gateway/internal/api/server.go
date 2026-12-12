package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/apikeys"
	"github.com/monarch-security/monarch/apps/gateway/internal/auth"
	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/lab"
	"github.com/monarch-security/monarch/apps/gateway/internal/metrics"
	"github.com/monarch-security/monarch/apps/gateway/internal/mfa"
	"github.com/monarch-security/monarch/apps/gateway/internal/notify"
	"github.com/monarch-security/monarch/apps/gateway/internal/oidc"
	"github.com/monarch-security/monarch/apps/gateway/internal/secure"
)

type Server struct {
	cfg       config.Config
	store     *database.Store
	auth      *auth.Service
	mfa       *mfa.Service
	oidc      *oidc.Service
	apiKeys   *apikeys.Service
	notify    *notify.Service
	metrics   *metrics.Metrics
	lab       *lab.Client
	secrets   *secure.SecretBox
	logger    *slog.Logger
	startedAt time.Time
}

func New(cfg config.Config, store *database.Store, authService *auth.Service, mfaService *mfa.Service, oidcService *oidc.Service, apiKeyService *apikeys.Service, notifyService *notify.Service, metricsService *metrics.Metrics, labClient *lab.Client, secrets *secure.SecretBox, logger *slog.Logger) *Server {
	return &Server{
		cfg:       cfg,
		store:     store,
		auth:      authService,
		mfa:       mfaService,
		oidc:      oidcService,
		apiKeys:   apiKeyService,
		notify:    notifyService,
		metrics:   metricsService,
		lab:       labClient,
		secrets:   secrets,
		logger:    logger,
		startedAt: time.Now().UTC(),
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.RealIP(s.cfg.TrustProxy))
	if s.metrics != nil {
		r.Use(s.metrics.Middleware)
	}
	r.Use(s.securityHeaders)
	r.Use(s.requestLogger)
	r.Use(s.recoverer)
	r.Use(s.workspaceContext)

	r.Get("/healthz", s.health)
	r.Get("/readyz", s.ready)
	if s.metrics != nil {
		r.Get("/metrics", s.prometheus)
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/login", s.login)
		r.Post("/auth/mfa/verify", s.mfaVerify)
		r.Get("/auth/oidc/enabled", s.oidcEnabled)
		r.Get("/auth/oidc/start", s.oidcStart)
		r.Get("/auth/oidc/callback", s.oidcCallback)

		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Use(s.requireSameOrigin)
			r.Use(s.enforceMFAEnrollment)
			r.Use(s.apiKeyScopeGuard)

			r.Group(func(r chi.Router) {
				r.Use(s.requireUserSession)
				r.Post("/auth/logout", s.logout)
				r.Post("/auth/password", s.changePassword)
				r.Post("/auth/mfa/setup", s.mfaSetup)
				r.Post("/auth/mfa/enable", s.mfaEnable)
				r.Post("/auth/mfa/disable", s.mfaDisable)
				r.Get("/auth/sessions", s.listSessions)
				r.Delete("/auth/sessions/{id}", s.revokeSession)
			})

			r.Get("/auth/me", s.me)
			r.Get("/tools", s.listTools)
			r.Get("/tools/{id}", s.getTool)
			r.With(s.requirePermission("tools:manage")).Patch("/tools/{id}", s.updateTool)
			r.With(s.requirePermission("tools:manage")).Post("/tools/{id}/enable", s.toolAction("enabled"))
			r.With(s.requirePermission("tools:manage")).Post("/tools/{id}/disable", s.toolAction("disabled"))
			r.With(s.requirePermission("tools:manage")).Post("/tools/{id}/archive", s.toolAction("archived"))
			r.Get("/tools/{id}/versions", s.listToolVersions)
			r.With(s.requirePermission("tools:manage")).Post("/tools/{id}/versions", s.createToolVersion)

			r.With(s.requirePermission("audit:read")).Get("/audit", s.listAudit)
			r.With(s.requirePermission("metrics:read")).Get("/metrics/summary", s.metricsSummary)
			r.Get("/system/info", s.systemInfo)

			r.With(s.requirePermission("users:manage")).Get("/users", s.listUsers)
			r.With(s.requirePermission("users:manage")).Post("/users", s.createUser)
			r.With(s.requirePermission("users:manage")).Patch("/users/{id}", s.updateUser)
			r.With(s.requirePermission("users:manage")).Post("/users/{id}/reset-password", s.resetUserPassword)
			r.With(s.requirePermission("users:manage")).Get("/roles", s.listRoles)

			r.With(s.requirePermission("service_accounts:manage")).Get("/service-accounts", s.listServiceAccounts)
			r.With(s.requirePermission("service_accounts:manage")).Post("/service-accounts", s.createServiceAccount)
			r.With(s.requirePermission("service_accounts:manage")).Patch("/service-accounts/{id}", s.updateServiceAccount)

			r.Get("/api-keys", s.listAPIKeys)
			r.Post("/api-keys", s.createAPIKey)
			r.Delete("/api-keys/{id}", s.revokeAPIKey)
			r.Post("/api-keys/{id}/rotate", s.rotateAPIKey)

			r.Get("/allowlists", s.listAllowlists)
			r.With(s.requirePermission("policies:manage")).Post("/allowlists", s.createAllowlist)
			r.With(s.requirePermission("policies:manage")).Patch("/allowlists/{id}", s.updateAllowlist)
			r.With(s.requirePermission("policies:manage")).Delete("/allowlists/{id}", s.deleteAllowlist)

			r.Get("/engagements", s.listEngagements)
			r.With(s.requirePermission("policies:manage")).Post("/engagements", s.createEngagement)
			r.With(s.requirePermission("policies:manage")).Patch("/engagements/{id}", s.updateEngagement)

			r.Get("/policies", s.listPolicies)
			r.With(s.requirePermission("policies:manage")).Post("/policies", s.createPolicy)
			r.With(s.requirePermission("policies:manage")).Patch("/policies/{id}", s.updatePolicy)
			r.Get("/policies/{id}/versions", s.listPolicyVersions)

			r.With(s.requirePermission("runs:read")).Get("/runs", s.listRuns)
			r.With(s.requirePermission("runs:read")).Get("/runs/{id}", s.getRun)
			r.With(s.requirePermission("runs:read")).Get("/runs/{id}/logs", s.listRunLogs)
			r.With(s.requirePermission("runs:read")).Get("/runs/{id}/events", s.streamRunEvents)
			r.With(s.requirePermission("runs:read")).Get("/runs/{id}/artifacts", s.runArtifacts)
			r.With(s.requirePermission("runs:execute")).Get("/simulations/definitions", s.simulationDefinitions)
			r.With(s.requirePermission("runs:execute")).Post("/simulations", s.startSimulation)
			r.With(s.requirePermission("runs:execute")).Post("/simulations/{id}/cancel", s.cancelRun)

			r.With(s.requirePermission("reports:read")).Get("/reports", s.listReports)
			r.With(s.requirePermission("reports:read")).Get("/reports/{id}", s.getReport)
			r.With(s.requirePermission("reports:read")).Get("/reports/{id}/export", s.exportReport)
			r.With(s.requirePermission("reports:import")).Post("/reports/import", s.importReport)

			r.With(s.requirePermission("settings:manage")).Get("/settings", s.getSettings)
			r.With(s.requirePermission("settings:manage")).Patch("/settings", s.updateSettings)

			r.With(s.requirePermission("notifications:manage")).Get("/notifications", s.listNotificationChannels)
			r.With(s.requirePermission("notifications:manage")).Post("/notifications", s.createNotificationChannel)
			r.With(s.requirePermission("notifications:manage")).Patch("/notifications/{id}", s.updateNotificationChannel)
			r.With(s.requirePermission("notifications:manage")).Delete("/notifications/{id}", s.deleteNotificationChannel)
			r.With(s.requirePermission("notifications:manage")).Post("/notifications/{id}/test", s.testNotificationChannel)
			r.With(s.requirePermission("notifications:manage")).Get("/notifications/deliveries", s.listNotificationDeliveries)

			r.With(s.requirePermission("runs:execute")).Get("/lab/status", s.labStatus)
			r.With(s.requirePermission("runs:execute")).Get("/lab/targets", s.listLabTargets)
			r.With(s.requirePermission("settings:manage")).Post("/lab/targets", s.createLabTarget)
			r.With(s.requirePermission("settings:manage")).Delete("/lab/targets/{id}", s.deleteLabTarget)
			r.With(s.requirePermission("runs:execute")).Get("/lab/strix/runs", s.labListStrix)
			r.With(s.requirePermission("runs:execute")).Post("/lab/strix/runs", s.labStartStrix)
			r.With(s.requirePermission("runs:execute")).Get("/lab/strix/runs/{id}", s.labGetStrix)
			r.With(s.requirePermission("runs:execute")).Get("/lab/strix/runs/{id}/events", s.labStrixEvents)
			r.With(s.requirePermission("runs:execute")).Post("/lab/strix/runs/{id}/cancel", s.labCancelStrix)
			r.With(s.requirePermission("runs:execute")).Get("/lab/strix/runs/{id}/findings", s.labStrixFindings)
			r.With(s.requirePermission("runs:execute")).Get("/lab/strix/findings", s.labStrixFindingsSummary)
			r.With(s.requirePermission("runs:execute"), s.requirePermission("reports:import")).Post("/lab/strix/runs/{id}/import", s.labImportStrix)
			r.With(s.requirePermission("runs:execute")).Get("/lab/artex/runs", s.labListArtex)
			r.With(s.requirePermission("runs:execute")).Post("/lab/artex/runs", s.labStartArtex)
			r.With(s.requirePermission("runs:execute")).Get("/lab/artex/runs/{id}", s.labGetArtex)
			r.With(s.requirePermission("runs:execute")).Post("/lab/artex/runs/{id}/cancel", s.labCancelArtex)
			r.With(s.requirePermission("runs:execute")).Get("/lab/artex/runs/{id}/findings", s.labArtexFindings)
			r.With(s.requirePermission("runs:execute"), s.requirePermission("reports:import")).Post("/lab/artex/runs/{id}/import", s.labImportArtex)
			r.With(s.requirePermission("runs:execute")).Get("/lab/llm", s.labGetLLM)
			r.With(s.requirePermission("settings:manage")).Put("/lab/llm", s.labSaveLLM)
			r.With(s.requirePermission("settings:manage")).Delete("/lab/llm", s.labClearLLM)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, http.StatusNotFound, "urn:monarch:errors:not-found", "Not found", "The requested endpoint does not exist.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "urn:monarch:errors:method-not-allowed", "Method not allowed", "The endpoint does not support this method.")
	})

	return r
}
