package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	labpkg "github.com/monarch-security/monarch/apps/gateway/internal/lab"
)

type artexTask struct {
	ID          json.RawMessage `json:"id"`
	Description string          `json:"description"`
	Goal        string          `json:"goal"`
	Status      string          `json:"status"`
	CreatedAt   string          `json:"created_at"`
	Findings    map[string]any  `json:"findings"`
}

type artexProfile struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Format           string `json:"format"`
	Model            string `json:"model"`
	BaseURL          string `json:"base_url"`
	IsDefault        bool   `json:"is_default"`
	SessionHeaderKey string `json:"session_header_key"`
}

const artexProfileName = "monarch-lab"

var setupTokenPattern = regexp.MustCompile(`Setup token for the /setup page:\s*([0-9a-f]+)`)

func (c *controller) bootstrapArtex() {
	for attempt := 0; attempt < 30; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_, err := c.artexToken(ctx)
		cancel()
		if err == nil {
			c.logger.Info("Artex lab authentication ready", "url", c.artexURL)
			return
		}
		time.Sleep(10 * time.Second)
	}
	c.logger.Warn("Artex lab authentication not ready; configure Artex and set ARTEX_ADMIN_PASSWORD")
}

func (c *controller) artexToken(ctx context.Context) (string, error) {
	c.artexMu.Lock()
	if c.artexTokenValue != "" && time.Since(c.artexTokenAt) < 5*time.Minute {
		token := c.artexTokenValue
		c.artexMu.Unlock()
		return token, nil
	}
	c.artexMu.Unlock()
	var status struct {
		Initialized bool `json:"initialized"`
	}
	if err := c.artexJSON(ctx, "", http.MethodGet, "/api/auth/status", nil, &status); err != nil {
		return "", err
	}
	var response struct {
		Token string `json:"token"`
	}
	if !status.Initialized {
		setupToken, err := c.artexSetupToken(ctx)
		if err != nil {
			return "", err
		}
		body := map[string]string{"password": c.artexPassword, "setup_token": setupToken}
		if err := c.artexJSON(ctx, "", http.MethodPost, "/api/auth/init", body, &response); err != nil {
			return "", err
		}
		c.logger.Info("Artex lab administrator initialized")
	} else {
		body := map[string]string{"username": c.artexUser, "password": c.artexPassword}
		if err := c.artexJSON(ctx, "", http.MethodPost, "/api/auth/login", body, &response); err != nil {
			return "", fmt.Errorf("artex login failed (set ARTEX_ADMIN_PASSWORD to the console password): %w", err)
		}
	}
	if response.Token == "" {
		return "", fmt.Errorf("artex returned an empty token")
	}
	c.artexMu.Lock()
	c.artexTokenValue = response.Token
	c.artexTokenAt = time.Now()
	c.artexMu.Unlock()
	return response.Token, nil
}

func (c *controller) artexSetupToken(ctx context.Context) (string, error) {
	ids, err := c.dockerOutput(ctx, "ps", "-q",
		"--filter", "label=com.docker.compose.project=monarch-lab-artex",
		"--filter", "label=com.docker.compose.service=artex")
	if err != nil {
		return "", err
	}
	id := firstLine(ids)
	if id == "" {
		return "", fmt.Errorf("artex container is not running; start compose.lab-artex.yaml")
	}
	logs, err := c.dockerOutput(ctx, "logs", id)
	if err != nil {
		return "", err
	}
	match := setupTokenPattern.FindStringSubmatch(logs)
	if len(match) != 2 {
		return "", fmt.Errorf("artex setup token not found in container logs; set up Artex manually and set ARTEX_ADMIN_PASSWORD")
	}
	return match[1], nil
}

func (c *controller) startArtexRun(w http.ResponseWriter, r *http.Request) {
	var request startRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&request); err != nil && err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	policy, err := c.policyFor(request.AllowedTargets)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid target allowlist"})
		return
	}
	target, err := policy.Validate(request.Target)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	llm := c.resolveLLM(request.override())
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	token, err := c.artexToken(ctx)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": err.Error()})
		return
	}
	if llm.APIKey == "" {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": "add an LLM API key and model in the Monarch Lab settings"})
		return
	}
	if err := c.configureArtexLLM(ctx, token, llm); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "cannot configure the Artex LLM: " + err.Error()})
		return
	}
	taskID, err := c.createArtexTask(ctx, token, request, target)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	cidr, err := c.artexCIDR(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	scope := map[string]string{"kind": "cidr", "value": cidr, "reason": "Monarch lab network"}
	if err := c.artexJSON(ctx, token, http.MethodPost, "/api/tasks/"+taskID+"/scope", scope, &map[string]any{}); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "task created but scope approval failed: " + err.Error()})
		return
	}
	if targetScope := labpkg.ScopeForTarget(target); targetScope != nil {
		if err := c.artexJSON(ctx, token, http.MethodPost, "/api/tasks/"+taskID+"/scope", targetScope, &map[string]any{}); err != nil {
			c.logger.Warn("Artex target scope approval failed", "task_id", taskID, "target", target, "error", err)
		}
	}
	c.logger.Info("Artex lab task started", "task_id", taskID, "scope", cidr, "target", target, "model", llm.Model,
		"timeout_seconds", request.TimeoutSeconds, "task_mode", request.TaskMode)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": taskID, "status": "created", "target": target, "scope": cidr,
		"console_url": c.artexURL,
	})
}

func (c *controller) configureArtexLLM(ctx context.Context, token string, llm llmOverride) error {
	provider, model := artexModel(llm.Model)
	sum := sha256.Sum256([]byte(llm.APIKey + "\x00" + provider + "\x00" + model + "\x00" + llm.BaseURL))
	fingerprint := hex.EncodeToString(sum[:])
	c.artexLLMMu.Lock()
	cached := c.artexLLMKey
	c.artexLLMMu.Unlock()

	var list struct {
		Profiles []artexProfile `json:"profiles"`
	}
	if err := c.artexJSON(ctx, token, http.MethodGet, "/api/llm/profiles", nil, &list); err != nil {
		return err
	}
	var existing *artexProfile
	for i := range list.Profiles {
		if list.Profiles[i].Name == artexProfileName {
			existing = &list.Profiles[i]
			break
		}
	}
	if existing != nil && existing.IsDefault && existing.Format == provider && existing.Model == model &&
		strings.TrimRight(existing.BaseURL, "/") == strings.TrimRight(llm.BaseURL, "/") &&
		existing.SessionHeaderKey == "x-opencode-session" && cached == fingerprint {
		return nil
	}

	body := map[string]any{
		"name":               artexProfileName,
		"format":             provider,
		"model":              model,
		"base_url":           llm.BaseURL,
		"api_key":            llm.APIKey,
		"streaming":          true,
		"session_header_key": "x-opencode-session",
	}
	if existing != nil {
		if id, err := strconv.ParseInt(existing.ID, 10, 64); err == nil {
			body["id"] = id
		}
	}
	var saved struct {
		ID int64 `json:"id"`
	}
	if err := c.artexJSON(ctx, token, http.MethodPost, "/api/llm/profiles", body, &saved); err != nil {
		return err
	}
	if saved.ID == 0 {
		return fmt.Errorf("artex profile response did not include an id")
	}
	if err := c.artexJSON(ctx, token, http.MethodPost, "/api/llm/profiles/active", map[string]int64{"id": saved.ID}, &map[string]any{}); err != nil {
		return err
	}
	c.artexLLMMu.Lock()
	c.artexLLMKey = fingerprint
	c.artexLLMMu.Unlock()
	c.logger.Info("Artex LLM profile active", "profile", artexProfileName, "profile_id", saved.ID, "format", provider, "model", model, "base_url", llm.BaseURL, "session_header", "x-opencode-session")
	return nil
}

func (c *controller) createArtexTask(ctx context.Context, token string, request startRequest, target string) (string, error) {
	timeout := request.TimeoutSeconds
	if timeout == 0 {
		timeout = 900
	}
	if timeout < 60 || timeout > 3600 {
		return "", fmt.Errorf("timeout_seconds must be between 60 and 3600")
	}
	turbo := true
	if request.Turbo != nil {
		turbo = *request.Turbo
	}
	coverage := true
	if request.CoverageEnabled != nil {
		coverage = *request.CoverageEnabled
	}
	taskMode := strings.ToLower(strings.TrimSpace(request.TaskMode))
	if taskMode == "" {
		taskMode = "goal"
	}
	switch taskMode {
	case "goal", "coverage":
	default:
		return "", fmt.Errorf("task_mode must be goal or coverage")
	}
	profile := strings.ToLower(strings.TrimSpace(request.CoverageProfile))
	switch profile {
	case "", "web_api", "auth_access", "recon_surface":
	default:
		return "", fmt.Errorf("coverage_profile must be web_api, auth_access or recon_surface")
	}
	if taskMode == "coverage" {
		coverage = true
		if profile == "" {
			profile = "web_api"
		}
	}
	planQuiet := true
	if request.PlanQuietMode != nil {
		planQuiet = *request.PlanQuietMode
	}
	payload := map[string]any{
		"name":        "Monarch lab — authorized target",
		"description": "Authorized lab assessment of " + target,
		"goal":        "Assess the authorized target at " + target + ". Identify and validate vulnerabilities, record findings and stop after a bounded assessment. Do not contact any other host. Prefer short, bounded probes and keep individual commands under two minutes.",
		"target_gate": false,
		"turbo":       turbo,
		// Use the normal plan-then-execute flow. A seed intent is capped at 20%
		// of the task timeout; a long first command can overrun that cap and
		// Artex 0.7.1 then pauses the task on the resulting sandbox error.
		"seed_first_intent": false,
		"timeout_seconds":   timeout,
		"coverage_enabled":  coverage,
		"task_mode":         taskMode,
		"plan_quiet_mode":   planQuiet,
	}
	if profile != "" {
		payload["coverage_profile"] = profile
	}
	var created artexTask
	if err := c.artexJSON(ctx, token, http.MethodPost, "/api/tasks", payload, &created); err != nil {
		return "", err
	}
	id := strings.Trim(string(created.ID), `"`)
	if id == "" || id == "null" {
		return "", fmt.Errorf("artex task response did not include an id")
	}
	return id, nil
}

func (c *controller) listArtexRuns(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	token, err := c.artexToken(ctx)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": err.Error()})
		return
	}
	var response struct {
		Tasks []artexTask `json:"tasks"`
	}
	if err := c.artexJSON(ctx, token, http.MethodGet, "/api/tasks", nil, &response); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	tasks := response.Tasks
	if len(tasks) > 20 {
		tasks = tasks[:20]
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": tasks})
}

func (c *controller) getArtexRun(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	token, err := c.artexToken(ctx)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": err.Error()})
		return
	}
	var task artexTask
	if err := c.artexJSON(ctx, token, http.MethodGet, "/api/tasks/"+r.PathValue("id"), nil, &task); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (c *controller) getArtexFindings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	token, err := c.artexToken(ctx)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": err.Error()})
		return
	}
	findings := []map[string]any{}
	if err := c.artexJSON(ctx, token, http.MethodGet, "/api/exploration/findings?task="+url.QueryEscape(r.PathValue("id")), nil, &findings); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "findings": findings})
}

func (c *controller) cancelArtexRun(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	token, err := c.artexToken(ctx)
	if err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": err.Error()})
		return
	}
	var task artexTask
	if err := c.artexJSON(ctx, token, http.MethodPost, "/api/tasks/"+r.PathValue("id")+"/control", map[string]string{"action": "pause"}, &task); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (c *controller) artexCIDR(ctx context.Context) (string, error) {
	if c.artexScope != "" {
		return c.artexScope, nil
	}
	output, err := c.dockerOutput(ctx, "network", "inspect", c.network, "--format", "{{range .IPAM.Config}}{{.Subnet}} {{end}}")
	if err != nil {
		return "", err
	}
	cidr := strings.Fields(strings.TrimSpace(output))
	if len(cidr) == 0 {
		return "", fmt.Errorf("could not determine lab network CIDR")
	}
	return cidr[0], nil
}

func (c *controller) artexJSON(ctx context.Context, token, method, path string, body any, target any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.artexURL, "/")+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return fmt.Errorf("artex request failed: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		payload, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("artex returned %d: %s", response.StatusCode, strings.TrimSpace(string(payload)))
	}
	return json.NewDecoder(response.Body).Decode(target)
}

func firstLine(value string) string {
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
