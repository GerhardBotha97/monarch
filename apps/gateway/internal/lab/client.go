package lab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	base  string
	token string
	http  *http.Client
}

type Status struct {
	Docker     bool   `json:"docker"`
	StrixImage bool   `json:"strix_image"`
	StrixLLM   bool   `json:"strix_llm"`
	LLMKey     bool   `json:"llm_key"`
	StrixReady bool   `json:"strix_ready"`
	JuiceShop  bool   `json:"juice_shop"`
	Artex      bool   `json:"artex"`
	Target     string `json:"target"`
	Network    string `json:"network"`
	ArtexURL   string `json:"artex_url"`
	LLMModel   string `json:"llm_model"`
	LLMBase    string `json:"llm_base"`
	// AllowedTargets is the operator-configured lab target allowlist.
	AllowedTargets []string `json:"allowed_targets,omitempty"`
}

type Run struct {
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
	MonarchRunID string          `json:"monarch_run_id,omitempty"`
}

type ArtexRun struct {
	ID           json.RawMessage `json:"id"`
	Description  string          `json:"description"`
	Goal         string          `json:"goal"`
	Status       string          `json:"status"`
	CreatedAt    string          `json:"created_at"`
	Findings     map[string]any  `json:"findings"`
	Target       string          `json:"target,omitempty"`
	Scope        string          `json:"scope,omitempty"`
	ConsoleURL   string          `json:"console_url,omitempty"`
	MonarchRunID string          `json:"monarch_run_id,omitempty"`
}

// LLMCredentials are supplied per launch from the Monarch control plane. The
// lab controller falls back to its own environment when a field is empty.
type LLMCredentials struct {
	APIKey  string `json:"llm_key,omitempty"`
	Model   string `json:"llm_model,omitempty"`
	BaseURL string `json:"llm_base_url,omitempty"`
}

// StrixOptions are the validated, allowlisted CLI options exposed by the Lab UI.
type StrixOptions struct {
	Target         string   `json:"target,omitempty"`
	AllowedTargets []string `json:"allowed_targets,omitempty"`
	Mode           string   `json:"mode"`
	MaxTurns       int      `json:"max_turns,omitempty"`
	MaxBudget      float64  `json:"max_budget,omitempty"`
	FailOn         string   `json:"fail_on,omitempty"`
	Instruction    string   `json:"instruction,omitempty"`
	Skills         []string `json:"skills,omitempty"`
}

// ArtexOptions are the task-level options exposed by the Lab UI.
type ArtexOptions struct {
	Target          string   `json:"target,omitempty"`
	AllowedTargets  []string `json:"allowed_targets,omitempty"`
	TimeoutSeconds  int      `json:"timeout_seconds,omitempty"`
	Turbo           *bool    `json:"turbo,omitempty"`
	CoverageEnabled *bool    `json:"coverage_enabled,omitempty"`
	TaskMode        string   `json:"task_mode,omitempty"`
	CoverageProfile string   `json:"coverage_profile,omitempty"`
	PlanQuietMode   *bool    `json:"plan_quiet_mode,omitempty"`
}

// RuntimeLLMConfig is the non-secret view of the stored credential row.
type RuntimeLLMConfig struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source,omitempty"`
	Model      string `json:"model,omitempty"`
	BaseURL    string `json:"base_url,omitempty"`
	KeyHint    string `json:"api_key_hint,omitempty"`
	UpdatedAt  string `json:"updated_at,omitempty"`
}

type Finding struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Severity  string   `json:"severity"`
	CVSS      *float64 `json:"cvss"`
	Endpoint  string   `json:"endpoint"`
	Method    string   `json:"method"`
	Timestamp string   `json:"timestamp"`
}

type FindingsSummary struct {
	RunID     string         `json:"run_id"`
	Status    string         `json:"status"`
	Mode      string         `json:"mode"`
	CreatedAt string         `json:"created_at"`
	Counts    map[string]int `json:"counts"`
	Total     int            `json:"total"`
	Findings  []Finding      `json:"findings"`
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		token: token,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	var status Status
	if err := c.request(ctx, http.MethodGet, "/status", nil, &status); err != nil {
		return Status{}, err
	}
	return status, nil
}

func (c *Client) Start(ctx context.Context, options StrixOptions, credentials LLMCredentials) (Run, error) {
	body, _ := json.Marshal(struct {
		StrixOptions
		LLMCredentials
	}{StrixOptions: options, LLMCredentials: credentials})
	var run Run
	if err := c.request(ctx, http.MethodPost, "/strix/runs", body, &run); err != nil {
		return Run{}, err
	}
	return run, nil
}

func (c *Client) List(ctx context.Context) ([]Run, error) {
	var response struct {
		Runs []Run `json:"runs"`
	}
	if err := c.request(ctx, http.MethodGet, "/strix/runs", nil, &response); err != nil {
		return nil, err
	}
	return response.Runs, nil
}

func (c *Client) Get(ctx context.Context, id string) (Run, error) {
	var run Run
	if err := c.request(ctx, http.MethodGet, "/strix/runs/"+id, nil, &run); err != nil {
		return Run{}, err
	}
	return run, nil
}

func (c *Client) Cancel(ctx context.Context, id string) (Run, error) {
	var run Run
	if err := c.request(ctx, http.MethodPost, "/strix/runs/"+id+"/cancel", nil, &run); err != nil {
		return Run{}, err
	}
	return run, nil
}

func (c *Client) Findings(ctx context.Context, id string) (json.RawMessage, error) {
	var response struct {
		Findings json.RawMessage `json:"findings"`
	}
	if err := c.request(ctx, http.MethodGet, "/strix/runs/"+id+"/findings", nil, &response); err != nil {
		return nil, err
	}
	return response.Findings, nil
}

func (c *Client) FindingsSummary(ctx context.Context) (FindingsSummary, error) {
	var summary FindingsSummary
	if err := c.request(ctx, http.MethodGet, "/strix/findings", nil, &summary); err != nil {
		return FindingsSummary{}, err
	}
	return summary, nil
}

func (c *Client) ListArtex(ctx context.Context) ([]ArtexRun, error) {
	var response struct {
		Runs []ArtexRun `json:"runs"`
	}
	if err := c.request(ctx, http.MethodGet, "/artex/runs", nil, &response); err != nil {
		return nil, err
	}
	return response.Runs, nil
}

func (c *Client) StartArtex(ctx context.Context, options ArtexOptions, credentials LLMCredentials) (ArtexRun, error) {
	body, _ := json.Marshal(struct {
		ArtexOptions
		LLMCredentials
	}{ArtexOptions: options, LLMCredentials: credentials})
	var run ArtexRun
	if err := c.request(ctx, http.MethodPost, "/artex/runs", body, &run); err != nil {
		return ArtexRun{}, err
	}
	return run, nil
}

func (c *Client) GetArtex(ctx context.Context, id string) (ArtexRun, error) {
	var run ArtexRun
	if err := c.request(ctx, http.MethodGet, "/artex/runs/"+id, nil, &run); err != nil {
		return ArtexRun{}, err
	}
	return run, nil
}

func (c *Client) ArtexFindings(ctx context.Context, id string) (json.RawMessage, error) {
	var response struct {
		Findings json.RawMessage `json:"findings"`
	}
	if err := c.request(ctx, http.MethodGet, "/artex/runs/"+id+"/findings", nil, &response); err != nil {
		return nil, err
	}
	return response.Findings, nil
}

func (c *Client) CancelArtex(ctx context.Context, id string) (ArtexRun, error) {
	var run ArtexRun
	if err := c.request(ctx, http.MethodPost, "/artex/runs/"+id+"/cancel", nil, &run); err != nil {
		return ArtexRun{}, err
	}
	return run, nil
}

func (c *Client) Stream(ctx context.Context, id string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/strix/runs/"+id+"/events", nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	client := &http.Client{Timeout: 0}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("lab controller returned %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	return response.Body, nil
}

func (c *Client) request(ctx context.Context, method, path string, body []byte, target any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		payload, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("lab controller returned %d: %s", response.StatusCode, strings.TrimSpace(string(payload)))
	}
	return json.NewDecoder(response.Body).Decode(target)
}
