package api

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/httpx"
	"github.com/monarch-security/monarch/apps/gateway/internal/lab"
)

func (s *Server) labStatus(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetLabLLMSettings(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		s.logger.Warn("cannot read lab LLM settings", "error", err)
	}
	targets, targetErr := s.labTargetURLs(r.Context())
	if targetErr != nil {
		s.logger.Warn("cannot read lab targets; using environment seed", "error", targetErr)
		targets = s.cfg.LabAllowedTargets
	}
	if !s.cfg.LabEnabled || s.lab == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"enabled": false, "juice_shop_url": s.cfg.JuiceShopURL, "artex_url": s.cfg.ArtexURL, "allowed_targets": targets, "llm": labLLMView(settings, false, "", "")})
		return
	}
	status, err := s.lab.Status(r.Context())
	if err != nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"enabled": true, "controller": false, "error": "lab controller is not running",
			"juice_shop_url": s.cfg.JuiceShopURL, "artex_url": s.cfg.ArtexURL,
			"allowed_targets": targets,
			"llm":             labLLMView(settings, false, "", ""),
		})
		return
	}
	envKey := status.LLMKey
	status.LLMKey = status.LLMKey || settings.APIKeyCiphertext != ""
	// Readiness covers the controller, image and LLM. Target reachability is
	// checked per launch because the runtime allowlist may not include the
	// controller's historical Juice Shop default.
	status.StrixReady = status.Docker && status.StrixImage && status.StrixLLM && status.LLMKey
	status.AllowedTargets = targets
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"enabled": true, "controller": true, "controller_status": status,
		"juice_shop_url": s.cfg.JuiceShopURL, "artex_url": s.cfg.ArtexURL,
		"allowed_targets": targets,
		"llm":             labLLMView(settings, envKey, status.LLMModel, status.LLMBase),
	})
}

func labLLMView(settings database.LabLLMSettings, envKey bool, defaultModel, defaultBase string) lab.RuntimeLLMConfig {
	view := lab.RuntimeLLMConfig{
		Model:   settings.Model,
		BaseURL: settings.BaseURL,
		KeyHint: settings.APIKeyHint,
	}
	if !settings.UpdatedAt.IsZero() {
		view.UpdatedAt = settings.UpdatedAt.UTC().Format(time.RFC3339)
	}
	if settings.Model == "" {
		view.Model = defaultModel
	}
	if settings.BaseURL == "" {
		view.BaseURL = defaultBase
	}
	switch {
	case settings.APIKeyCiphertext != "":
		view.Configured = true
		view.Source = "database"
	case envKey:
		view.Configured = true
		view.Source = "environment"
	}
	return view
}

func (s *Server) labGetLLM(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	settings, err := s.store.GetLabLLMSettings(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	envKey, model, base := false, "", ""
	if status, err := s.lab.Status(r.Context()); err == nil {
		envKey, model, base = status.LLMKey, status.LLMModel, status.LLMBase
	}
	httpx.WriteJSON(w, http.StatusOK, labLLMView(settings, envKey, model, base))
}

func (s *Server) labSaveLLM(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	var request struct {
		Model   string `json:"model"`
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	model := strings.TrimSpace(request.Model)
	baseURL := strings.TrimRight(strings.TrimSpace(request.BaseURL), "/")
	apiKey := strings.TrimSpace(request.APIKey)
	if model == "" {
		httpx.WriteError(w, r, httpx.NewValidationError("model is required"))
		return
	}
	if len(model) > 200 {
		httpx.WriteError(w, r, httpx.NewValidationError("model is too long"))
		return
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("base_url must be an http(s) URL without embedded credentials"))
		return
	}
	if len(apiKey) > 4096 {
		httpx.WriteError(w, r, httpx.NewValidationError("api_key is too long"))
		return
	}
	existing, err := s.store.GetLabLLMSettings(r.Context(), s.auth.Workspace().ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	settings := database.LabLLMSettings{
		Model:            model,
		BaseURL:          baseURL,
		APIKeyCiphertext: existing.APIKeyCiphertext,
		APIKeyHint:       existing.APIKeyHint,
	}
	if apiKey != "" {
		if s.secrets == nil {
			httpx.WriteError(w, r, fmt.Errorf("secret storage is not configured"))
			return
		}
		sealed, err := s.secrets.Seal(apiKey)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		settings.APIKeyCiphertext = sealed
		settings.APIKeyHint = maskAPIKey(apiKey)
	}
	saved, err := s.store.SaveLabLLMSettings(r.Context(), s.auth.Workspace().ID, settings, s.actor(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, labLLMView(saved, false, "", ""))
}

func (s *Server) labClearLLM(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	if err := s.store.ClearLabLLMSettings(r.Context(), s.auth.Workspace().ID, s.actor(r)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) labCredentials(ctx context.Context) (lab.LLMCredentials, error) {
	settings, err := s.store.GetLabLLMSettings(ctx, s.auth.Workspace().ID)
	if err != nil {
		return lab.LLMCredentials{}, err
	}
	credentials := lab.LLMCredentials{Model: settings.Model, BaseURL: settings.BaseURL}
	if settings.APIKeyCiphertext == "" {
		return credentials, nil
	}
	if s.secrets == nil {
		return lab.LLMCredentials{}, fmt.Errorf("secret storage is not configured")
	}
	key, err := s.secrets.Open(settings.APIKeyCiphertext)
	if err != nil {
		return lab.LLMCredentials{}, fmt.Errorf("stored lab API key cannot be decrypted; save it again")
	}
	credentials.APIKey = key
	return credentials, nil
}

func maskAPIKey(key string) string {
	runes := []rune(key)
	if len(runes) <= 4 {
		return "••••"
	}
	return "••••" + string(runes[len(runes)-4:])
}

func (s *Server) labStartStrix(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	var request struct {
		Target      string   `json:"target"`
		Mode        string   `json:"mode"`
		MaxTurns    int      `json:"max_turns"`
		MaxBudget   float64  `json:"max_budget"`
		FailOn      string   `json:"fail_on"`
		Instruction string   `json:"instruction"`
		Skills      []string `json:"skills"`
	}
	if err := httpx.DecodeJSON(w, r, &request); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	targets, err := s.labTargetURLs(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if len(targets) == 0 {
		httpx.WriteError(w, r, httpx.NewValidationError("no approved lab targets are configured"))
		return
	}
	target, err := lab.ValidateTarget(request.Target, targets)
	if err != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("%s", err.Error()))
		return
	}
	mode := strings.ToLower(strings.TrimSpace(request.Mode))
	if mode == "" {
		mode = "quick"
	}
	credentials, err := s.labCredentials(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	actor := s.actor(r)
	engagement, err := s.store.EnsureLabEngagement(r.Context(), s.auth.Workspace().ID, actor)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	run, err := s.lab.Start(r.Context(), lab.StrixOptions{
		Target:         target,
		AllowedTargets: targets,
		Mode:           mode,
		MaxTurns:       request.MaxTurns,
		MaxBudget:      request.MaxBudget,
		FailOn:         request.FailOn,
		Instruction:    request.Instruction,
		Skills:         request.Skills,
	}, credentials)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Lab controller error", err.Error())
		return
	}
	runTarget := run.Target
	if runTarget == "" {
		runTarget = target
	}
	dbRun, err := s.store.CreateLabRun(r.Context(), s.auth.Workspace().ID, &engagement.ID, "strix", run.ID, runTarget, mode, nil, actor)
	if err != nil {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		_, _ = s.lab.Cancel(cleanupCtx, run.ID)
		cleanupCancel()
		httpx.WriteError(w, r, err)
		return
	}
	run.MonarchRunID = dbRun.ID
	httpx.WriteJSON(w, http.StatusCreated, run)
}

func (s *Server) labListStrix(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	runs, err := s.lab.List(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Lab controller error", err.Error())
		return
	}
	for index := range runs {
		if run, err := s.store.RunByLabRunID(r.Context(), s.auth.Workspace().ID, runs[index].ID); err == nil {
			runs[index].MonarchRunID = run.ID
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) labGetStrix(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	run, err := s.lab.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Lab controller error", err.Error())
		return
	}
	if stored, err := s.store.RunByLabRunID(r.Context(), s.auth.Workspace().ID, run.ID); err == nil {
		run.MonarchRunID = stored.ID
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (s *Server) labCancelStrix(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	run, err := s.lab.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Lab controller error", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (s *Server) labStrixFindings(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	findings, err := s.lab.Findings(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Findings unavailable", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "findings": findings})
}

func (s *Server) labStrixFindingsSummary(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	findings, err := s.lab.FindingsSummary(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Findings unavailable", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, findings)
}

func (s *Server) labStrixEvents(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	body, err := s.lab.Stream(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Lab stream unavailable", err.Error())
		return
	}
	defer func() { _ = body.Close() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		_, _ = fmt.Fprint(w, scanner.Text()+"\n")
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func (s *Server) labImportStrix(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	report, err := s.importLabFindings(r.Context(), s.actor(r), r.PathValue("id"), nil, false)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, "urn:monarch:errors:lab", "Findings import failed", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, report)
}

func (s *Server) labListArtex(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	runs, err := s.lab.ListArtex(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Artex controller error", err.Error())
		return
	}
	for index := range runs {
		taskID := artexTaskID(runs[index])
		if taskID == "" {
			continue
		}
		if stored, err := s.store.RunByLabRunID(r.Context(), s.auth.Workspace().ID, artexRunKey(taskID)); err == nil {
			runs[index].MonarchRunID = stored.ID
			s.syncArtexRun(r.Context(), stored, runs[index])
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) labStartArtex(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	var options lab.ArtexOptions
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &options); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	targets, err := s.labTargetURLs(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if len(targets) == 0 {
		httpx.WriteError(w, r, httpx.NewValidationError("no approved lab targets are configured"))
		return
	}
	target, err := lab.ValidateTarget(options.Target, targets)
	if err != nil {
		httpx.WriteError(w, r, httpx.NewValidationError("%s", err.Error()))
		return
	}
	options.Target = target
	options.AllowedTargets = targets
	credentials, err := s.labCredentials(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	actor := s.actor(r)
	engagement, err := s.store.EnsureLabEngagement(r.Context(), s.auth.Workspace().ID, actor)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	run, err := s.lab.StartArtex(r.Context(), options, credentials)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Artex controller error", err.Error())
		return
	}
	taskID := artexTaskID(run)
	if taskID == "" {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Artex controller error", "The Artex task response did not include an id.")
		return
	}
	runTarget := run.Target
	if runTarget == "" {
		runTarget = target
	}
	dbRun, err := s.store.CreateLabRun(r.Context(), s.auth.Workspace().ID, &engagement.ID, "artex", artexRunKey(taskID), runTarget, "artex", map[string]any{"artex_task_id": taskID}, actor)
	if err != nil {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		_, _ = s.lab.CancelArtex(cleanupCtx, taskID)
		cleanupCancel()
		httpx.WriteError(w, r, err)
		return
	}
	run.MonarchRunID = dbRun.ID
	httpx.WriteJSON(w, http.StatusCreated, run)
}

func (s *Server) labGetArtex(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	run, err := s.lab.GetArtex(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Artex controller error", err.Error())
		return
	}
	taskID := artexTaskID(run)
	if taskID != "" {
		if stored, err := s.store.RunByLabRunID(r.Context(), s.auth.Workspace().ID, artexRunKey(taskID)); err == nil {
			run.MonarchRunID = stored.ID
			s.syncArtexRun(r.Context(), stored, run)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (s *Server) labCancelArtex(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	taskID := r.PathValue("id")
	run, err := s.lab.CancelArtex(r.Context(), taskID)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Artex controller error", err.Error())
		return
	}
	if stored, err := s.store.RunByLabRunID(r.Context(), s.auth.Workspace().ID, artexRunKey(taskID)); err == nil {
		run.MonarchRunID = stored.ID
		_, _ = s.store.CancelRun(r.Context(), s.auth.Workspace().ID, stored.ID, s.actor(r))
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

func (s *Server) labArtexFindings(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	findings, err := s.lab.ArtexFindings(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadGateway, "urn:monarch:errors:lab", "Artex findings unavailable", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "findings": findings})
}

func (s *Server) labImportArtex(w http.ResponseWriter, r *http.Request) {
	if !s.labEnabled(w, r) {
		return
	}
	report, err := s.importLabArtexFindings(r.Context(), s.actor(r), r.PathValue("id"), nil, false)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusUnprocessableEntity, "urn:monarch:errors:lab", "Findings import failed", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, report)
}

func (s *Server) labEnabled(w http.ResponseWriter, r *http.Request) bool {
	if !s.cfg.LabEnabled || s.lab == nil {
		httpx.WriteProblem(w, r, http.StatusNotFound, "urn:monarch:errors:lab-disabled", "Lab disabled", "The lab profile is not enabled on this gateway.")
		return false
	}
	return true
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
