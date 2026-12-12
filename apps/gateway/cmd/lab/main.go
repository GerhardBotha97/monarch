package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	labpkg "github.com/monarch-security/monarch/apps/gateway/internal/lab"
)

type controller struct {
	logger          *slog.Logger
	token           string
	image           string
	network         string
	runsVolume      string
	runsDir         string
	target          string
	targetPolicy    labpkg.TargetPolicy
	artexURL        string
	artexUser       string
	artexPassword   string
	artexScope      string
	strixLLM        string
	llmAPIKey       string
	llmAPIBase      string
	strixTimeout    int
	strixFirstEvent int
	strixIdle       int
	strixTotal      int
	strixNoStream   bool
	dockerSocket    string
	client          *http.Client
	artexMu         sync.Mutex
	artexTokenValue string
	artexTokenAt    time.Time
	artexLLMMu      sync.Mutex
	artexLLMKey     string
}

type runStatus struct {
	ID           string          `json:"id"`
	Container    string          `json:"container"`
	Status       string          `json:"status"`
	ExitCode     int             `json:"exit_code"`
	CreatedAt    string          `json:"created_at"`
	Mode         string          `json:"mode"`
	Target       string          `json:"target,omitempty"`
	Findings     json.RawMessage `json:"findings,omitempty"`
	FindingsPath string          `json:"findings_path,omitempty"`
	Cancelled    bool            `json:"cancelled"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "monarch-lab-controller")
	allowedTargets := strings.Split(env("LAB_ALLOWED_TARGETS", firstNonEmpty(os.Getenv("LAB_TARGET"), "http://juice-shop:3000")), ",")
	targetPolicy, err := labpkg.NewTargetPolicy(allowedTargets)
	if err != nil {
		logger.Error("invalid lab target allowlist", "error", err)
		os.Exit(1)
	}
	defaultTarget, err := targetPolicy.Validate(os.Getenv("LAB_TARGET"))
	if err != nil {
		logger.Error("LAB_TARGET is not covered by LAB_ALLOWED_TARGETS", "error", err)
		os.Exit(1)
	}
	c := &controller{
		logger:          logger,
		token:           env("LAB_CONTROLLER_TOKEN", "monarch-lab-development-token"),
		image:           env("LAB_STRIX_IMAGE", "monarch-strix:lab"),
		network:         env("LAB_NETWORK", "monarch-lab"),
		runsVolume:      env("LAB_STRIX_RUNS_VOLUME", "monarch-lab-strix-runs"),
		runsDir:         env("LAB_STRIX_RUNS_DIR", "/runs"),
		target:          defaultTarget,
		targetPolicy:    targetPolicy,
		artexURL:        env("LAB_ARTEX_URL", "http://artex:8787"),
		artexUser:       env("ARTEX_ADMIN_USER", "ARTEX"),
		artexPassword:   env("ARTEX_ADMIN_PASSWORD", "monarch-lab-artex-password"),
		artexScope:      env("LAB_ARTEX_SCOPE_CIDR", ""),
		strixLLM:        firstNonEmpty(os.Getenv("STRIX_LLM"), "openai/deepseek-v4.1-flash"),
		llmAPIKey:       firstNonEmpty(os.Getenv("LLM_API_KEY"), os.Getenv("OPENCODE_API_KEY"), os.Getenv("OPENAI_API_KEY")),
		llmAPIBase:      firstNonEmpty(os.Getenv("LLM_API_BASE"), "https://opencode.ai/inference/go/openai/v1"),
		strixTimeout:    envInt("STRIX_LLM_TIMEOUT", 240),
		strixFirstEvent: envInt("STRIX_LLM_FIRST_EVENT_TIMEOUT", 90),
		strixIdle:       envInt("STRIX_LLM_STREAM_IDLE_TIMEOUT", 120),
		strixTotal:      envInt("STRIX_LLM_STREAM_TOTAL_TIMEOUT", 300),
		strixNoStream:   envBool("STRIX_LLM_DISABLE_STREAMING", true),
		dockerSocket:    env("LAB_DOCKER_SOCKET", "/var/run/docker.sock"),
		client:          &http.Client{Timeout: 3 * time.Second},
	}
	if err := os.MkdirAll(c.runsDir, 0o755); err != nil {
		logger.Error("cannot create runs directory", "error", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /status", c.auth(c.status))
	mux.HandleFunc("GET /strix/runs", c.auth(c.listRuns))
	mux.HandleFunc("POST /strix/runs", c.auth(c.startRun))
	mux.HandleFunc("GET /strix/runs/{id}", c.auth(c.getRun))
	mux.HandleFunc("GET /strix/runs/{id}/events", c.auth(c.streamLogs))
	mux.HandleFunc("POST /strix/runs/{id}/cancel", c.auth(c.cancelRun))
	mux.HandleFunc("GET /strix/runs/{id}/findings", c.auth(c.getFindings))
	mux.HandleFunc("GET /strix/findings", c.auth(c.latestFindings))
	mux.HandleFunc("GET /artex/runs", c.auth(c.listArtexRuns))
	mux.HandleFunc("POST /artex/runs", c.auth(c.startArtexRun))
	mux.HandleFunc("GET /artex/runs/{id}", c.auth(c.getArtexRun))
	mux.HandleFunc("GET /artex/runs/{id}/findings", c.auth(c.getArtexFindings))
	mux.HandleFunc("POST /artex/runs/{id}/cancel", c.auth(c.cancelArtexRun))

	addr := env("LAB_LISTEN", ":8090")
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 0, IdleTimeout: 60 * time.Second}
	logger.Info("lab controller listening", "address", addr, "image", c.image, "network", c.network, "target", c.target)
	go c.bootstrapArtex()
	go c.reapOrphanedSandboxes()
	go c.sandboxReaper()
	if err := server.ListenAndServe(); err != nil {
		logger.Error("lab controller stopped", "error", err)
		os.Exit(1)
	}
}

func (c *controller) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		provided := strings.TrimPrefix(header, "Bearer ")
		if c.token == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(c.token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (c *controller) status(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	dockerOK := c.docker(ctx, "version", "--format", "{{.Server.Version}}") == nil
	imageOK := c.docker(ctx, "image", "inspect", c.image) == nil
	juiceOK := c.reachable(ctx, c.target)
	artexOK := c.reachable(ctx, c.artexURL+"/api/health")
	writeJSON(w, http.StatusOK, map[string]any{
		"docker":          dockerOK,
		"strix_image":     imageOK,
		"strix_llm":       c.strixLLM != "",
		"llm_key":         c.llmAPIKey != "",
		"strix_ready":     dockerOK && imageOK && c.strixLLM != "" && c.llmAPIKey != "" && juiceOK,
		"juice_shop":      juiceOK,
		"artex":           artexOK,
		"target":          c.target,
		"allowed_targets": c.targetPolicy.Targets(),
		"network":         c.network,
		"artex_url":       c.artexURL,
		"llm_model":       c.strixLLM,
		"llm_base":        c.llmAPIBase,
	})
}

type llmOverride struct {
	APIKey  string
	Model   string
	BaseURL string
}

type startRequest struct {
	Target         string   `json:"target"`
	AllowedTargets []string `json:"allowed_targets,omitempty"`
	Mode           string   `json:"mode"`
	MaxTurns        int      `json:"max_turns"`
	MaxBudget       float64  `json:"max_budget"`
	FailOn          string   `json:"fail_on"`
	Instruction     string   `json:"instruction"`
	Skills          []string `json:"skills"`
	TimeoutSeconds  int      `json:"timeout_seconds"`
	Turbo           *bool    `json:"turbo"`
	CoverageEnabled *bool    `json:"coverage_enabled"`
	TaskMode        string   `json:"task_mode"`
	CoverageProfile string   `json:"coverage_profile"`
	PlanQuietMode   *bool    `json:"plan_quiet_mode"`
	LLMKey          string   `json:"llm_key"`
	LLMModel        string   `json:"llm_model"`
	LLMBaseURL      string   `json:"llm_base_url"`
}

func (r startRequest) override() llmOverride {
	return llmOverride{APIKey: r.LLMKey, Model: r.LLMModel, BaseURL: r.LLMBaseURL}
}

// resolveLLM prefers credentials supplied for this launch over the controller's
// environment defaults.
func (c *controller) resolveLLM(in llmOverride) llmOverride {
	out := llmOverride{
		APIKey:  strings.TrimSpace(in.APIKey),
		Model:   strings.TrimSpace(in.Model),
		BaseURL: strings.TrimSpace(in.BaseURL),
	}
	if out.APIKey == "" {
		out.APIKey = c.llmAPIKey
	}
	if out.Model == "" {
		out.Model = c.strixLLM
	}
	if out.BaseURL == "" {
		out.BaseURL = c.llmAPIBase
	}
	return out
}

// strixModel turns a bare model name into the LiteLLM provider/model form Strix
// requires. Names that already include a provider prefix are left alone.
func strixModel(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "/") {
		return raw
	}
	return "openai/" + raw
}

// artexModel maps the OpenCode/OpenAI-compatible model form onto Artex's
// separate provider and model fields.
func artexModel(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "openai/"):
		return "openai", strings.TrimPrefix(raw, "openai/")
	case strings.HasPrefix(raw, "anthropic/"):
		return "anthropic", strings.TrimPrefix(raw, "anthropic/")
	case strings.HasPrefix(raw, "ollama/"):
		return "ollama", strings.TrimPrefix(raw, "ollama/")
	default:
		return "openai", raw
	}
}

func (c *controller) policyFor(values []string) (labpkg.TargetPolicy, error) {
	if len(values) == 0 {
		return c.targetPolicy, nil
	}
	return labpkg.NewTargetPolicy(values)
}

func (c *controller) startRun(w http.ResponseWriter, r *http.Request) {
	var request startRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&request); err != nil {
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
	mode := strings.ToLower(strings.TrimSpace(request.Mode))
	if mode == "" {
		mode = "quick"
	}
	if mode != "quick" && mode != "standard" && mode != "deep" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mode must be quick, standard or deep"})
		return
	}
	maxTurns := request.MaxTurns
	if maxTurns == 0 {
		maxTurns = defaultMaxTurns(mode)
	}
	if maxTurns < 1 || maxTurns > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "max_turns must be between 1 and 1000"})
		return
	}
	if request.MaxBudget < 0 || request.MaxBudget > 1000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "max_budget must be between 0 and 1000 USD"})
		return
	}
	failOn := strings.ToLower(strings.TrimSpace(request.FailOn))
	if failOn == "" {
		failOn = "info"
	}
	switch failOn {
	case "critical", "high", "medium", "low", "info":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "fail_on must be critical, high, medium, low or info"})
		return
	}
	instruction := strings.TrimSpace(request.Instruction)
	if len(instruction) > 4000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "instruction is limited to 4000 characters"})
		return
	}
	skills, err := normalizeSkills(request.Skills)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	llm := c.resolveLLM(request.override())
	if llm.Model == "" || llm.APIKey == "" {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": "add an LLM API key and model in the Monarch Lab settings"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := c.docker(ctx, "image", "inspect", c.image); err != nil {
		writeJSON(w, http.StatusPreconditionFailed, map[string]string{"error": "Strix lab image is not built; run the lab profile build"})
		return
	}
	id := newRunID()
	runDir := filepath.Join(c.runsDir, id)
	if err := os.MkdirAll(runDir, 0o777); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot create run directory"})
		return
	}
	_ = os.Chmod(runDir, 0o777)
	name := containerName(id)
	extraHeaders, _ := json.Marshal(map[string]string{"x-opencode-session": "monarch-lab-" + id})
	args := []string{
		"run", "-d", "--name", name,
		"--label", "monarch.lab.tool=strix", "--label", "monarch.lab.run=" + id,
		"--label", "monarch.lab.mode=" + mode,
		"--label", "monarch.lab.target=" + target,
		"--network", c.network,
		"--memory", "2g", "--cpus", "2", "--pids-limit", "1000",
		"--security-opt", "no-new-privileges",
		"-v", c.dockerSocket + ":/var/run/docker.sock",
		"-v", c.runsVolume + ":/runs",
		"-w", "/runs/" + id,
		"-e", "STRIX_LLM=" + strixModel(llm.Model),
		"-e", "LLM_API_KEY=" + llm.APIKey,
		"-e", "LLM_API_BASE=" + llm.BaseURL,
		"-e", "LLM_EXTRA_HEADERS=" + string(extraHeaders),
		"-e", "LLM_TIMEOUT=" + strconv.Itoa(c.strixTimeout),
		"-e", "LLM_STREAM_FIRST_EVENT_TIMEOUT=" + strconv.Itoa(c.strixFirstEvent),
		"-e", "LLM_STREAM_IDLE_TIMEOUT=" + strconv.Itoa(c.strixIdle),
		"-e", "LLM_STREAM_TOTAL_TIMEOUT=" + strconv.Itoa(c.strixTotal),
		"-e", "LLM_DISABLE_STREAMING=" + strconv.FormatBool(c.strixNoStream),
		"-e", "STRIX_RUN_ID=" + id,
		"-e", "STRIX_RUN_TYPE=" + strixSandboxType,
		"-e", "STRIX_DOCKER_SANDBOX_NETWORK=" + c.network,
		"-e", "STRIX_SANDBOX_MEM_LIMIT=2g",
		"-e", "STRIX_SANDBOX_CPUS=2",
		"-e", "STRIX_SANDBOX_PIDS_LIMIT=512",
		c.image,
		"-n", "--target", target,
		"--scan-mode", mode,
		"--max-turns", strconv.Itoa(maxTurns),
		"--fail-on", failOn,
	}
	if request.MaxBudget > 0 {
		args = append(args, "--max-budget", strconv.FormatFloat(request.MaxBudget, 'f', 2, 64))
	}
	if instruction != "" {
		args = append(args, "--instruction", instruction)
	}
	if len(skills) > 0 {
		args = append(args, "--skills", strings.Join(skills, ","))
	}
	if output, err := c.dockerOutput(ctx, args...); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to start Strix: " + strings.TrimSpace(output)})
		return
	}
	c.logger.Info("Strix lab run started", "run_id", id, "mode", mode, "target", target, "model", strixModel(llm.Model),
		"max_turns", maxTurns, "max_budget", request.MaxBudget, "fail_on", failOn,
		"instruction_len", len(instruction), "skills", len(skills),
		"llm_timeout", c.strixTimeout, "disable_streaming", c.strixNoStream)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "container": name, "mode": mode, "target": target})
}

func (c *controller) listRuns(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	output, err := c.dockerOutput(ctx, "ps", "-a", "--filter", "label=monarch.lab.tool=strix", "--format", "{{.Names}}")
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	runs := []runStatus{}
	for _, name := range strings.Split(strings.TrimSpace(output), "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		id := strings.TrimPrefix(name, "monarch-lab-strix-")
		status := c.inspect(ctx, id)
		if status.ID != "" {
			runs = append(runs, status)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (c *controller) getRun(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	status := c.inspect(ctx, r.PathValue("id"))
	if status.ID == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (c *controller) cancelRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := c.docker(ctx, "kill", containerName(id)); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found or already stopped"})
		return
	}
	_ = os.WriteFile(filepath.Join(c.runsDir, id, "monarch-cancelled"), []byte("cancelled"), 0o644)
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	c.cleanupSandboxes(cleanupCtx, id)
	cleanupCancel()
	c.cleanupSandboxesSoon(id)
	status := c.inspect(ctx, id)
	writeJSON(w, http.StatusOK, status)
}

func (c *controller) getFindings(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	findings, path, err := c.readFindings(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "findings": findings, "path": path})
}

func (c *controller) streamLogs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx := r.Context()
	checkCtx, checkCancel := context.WithTimeout(ctx, 5*time.Second)
	_, inspectErr := c.dockerOutput(checkCtx, "inspect", "--format", "{{.State.Status}}", containerName(id))
	checkCancel()
	if inspectErr != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unavailable"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	emit := func(line string) {
		payload, _ := json.Marshal(map[string]string{"line": line})
		_, _ = fmt.Fprintf(w, "event: log\ndata: %s\n\n", payload)
		flusher.Flush()
	}
	emit("Monarch: live progress from Strix run " + id)
	path := c.waitForStrixLog(ctx, id)
	if path == "" {
		// Older runs (or very early startup) may not have the internal log.
		c.streamContainerLogs(ctx, id, emit)
	} else {
		c.followStrixLog(ctx, id, path, emit)
	}
	_, _ = fmt.Fprint(w, "event: done\ndata: {}\n\n")
	flusher.Flush()
}

func (c *controller) streamContainerLogs(ctx context.Context, id string, emit func(string)) {
	cmd := exec.CommandContext(ctx, "docker", "logs", "--follow", containerName(id))
	reader, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return
	}
	defer func() { _ = cmd.Wait() }()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		emit(scanner.Text())
	}
}

func (c *controller) inspect(ctx context.Context, id string) runStatus {
	status := runStatus{ID: id, Container: containerName(id), Status: "unknown", FindingsPath: filepath.Join(c.runsDir, id)}
	output, err := c.dockerOutput(ctx, "inspect", status.Container)
	if err != nil {
		return runStatus{}
	}
	var data []struct {
		State struct {
			Status     string `json:"Status"`
			ExitCode   int    `json:"ExitCode"`
			StartedAt  string `json:"StartedAt"`
			FinishedAt string `json:"FinishedAt"`
		} `json:"State"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		Created string `json:"Created"`
	}
	if err := json.Unmarshal([]byte(output), &data); err != nil || len(data) == 0 {
		return status
	}
	status.Status = data[0].State.Status
	status.ExitCode = data[0].State.ExitCode
	status.CreatedAt = data[0].Created
	if mode := data[0].Config.Labels["monarch.lab.mode"]; mode != "" {
		status.Mode = mode
	}
	if target := data[0].Config.Labels["monarch.lab.target"]; target != "" {
		status.Target = target
	}
	status.Cancelled = fileExists(filepath.Join(c.runsDir, id, "monarch-cancelled"))
	if findings, path, err := c.readFindings(id); err == nil {
		status.Findings = findings
		status.FindingsPath = path
	}
	return status
}

func (c *controller) readFindings(id string) (json.RawMessage, string, error) {
	root := filepath.Join(c.runsDir, id)
	var found string
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && entry.Name() == "vulnerabilities.json" {
			found = path
		}
		return nil
	})
	if found == "" {
		return nil, "", fmt.Errorf("no findings file yet")
	}
	data, err := os.ReadFile(found)
	if err != nil {
		return nil, "", err
	}
	if !json.Valid(data) {
		return nil, "", fmt.Errorf("findings file is not valid JSON")
	}
	return json.RawMessage(data), found, nil
}

func (c *controller) docker(ctx context.Context, args ...string) error {
	_, err := c.dockerOutput(ctx, args...)
	return err
}

func (c *controller) dockerOutput(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = append(os.Environ(), "DOCKER_HOST=unix://"+c.dockerSocket)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func (c *controller) reachable(ctx context.Context, url string) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	response, err := c.client.Do(request)
	if err != nil {
		return false
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode < 500
}

func containerName(id string) string { return "monarch-lab-strix-" + id }

func newRunID() string {
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw)
}

func defaultMaxTurns(mode string) int {
	switch mode {
	case "standard":
		return 300
	case "deep":
		return 500
	default:
		return 150
	}
}

var skillPattern = regexp.MustCompile(`^[A-Za-z0-9_/-]{1,64}$`)

func normalizeSkills(values []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if !skillPattern.MatchString(value) {
			return nil, fmt.Errorf("skills must be comma-separated names using letters, numbers, _, / or - (max 64 characters)")
		}
		if !seen[value] {
			out = append(out, value)
			seen[value] = true
		}
		if len(out) > 20 {
			return nil, fmt.Errorf("at most 20 skills may be selected")
		}
	}
	return out, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
