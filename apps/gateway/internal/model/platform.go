package model

import (
	"encoding/json"
	"time"
)

type Role struct {
	ID          string   `json:"id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

type UserSummary struct {
	User
	Roles []string `json:"roles"`
}

type ServiceAccount struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
	CreatedBy   *string   `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type APIKey struct {
	ID               string     `json:"id"`
	WorkspaceID      string     `json:"workspace_id"`
	ServiceAccountID *string    `json:"service_account_id"`
	ServiceAccount   *string    `json:"service_account_name"`
	UserID           *string    `json:"user_id"`
	Name             string     `json:"name"`
	KeyID            string     `json:"-"`
	KeyPrefix        string     `json:"key_prefix"`
	Scopes           []string   `json:"scopes"`
	AllowedCIDRs     []string   `json:"allowed_cidrs"`
	RateLimitPerMin  int        `json:"rate_limit_per_minute"`
	ExpiresAt        *time.Time `json:"expires_at"`
	LastUsedAt       *time.Time `json:"last_used_at"`
	RevokedAt        *time.Time `json:"revoked_at"`
	CreatedBy        *string    `json:"created_by"`
	CreatedAt        time.Time  `json:"created_at"`
	OwnerIsActive    bool       `json:"-"`
	OwnerEmail       *string    `json:"-"`
	OwnerDisplayName *string    `json:"-"`
}

type APIKeyCreated struct {
	APIKey
	Secret string `json:"secret"`
}

type LabTarget struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	URL         string    `json:"url"`
	Label       string    `json:"label"`
	Enabled     bool      `json:"enabled"`
	CreatedBy   *string   `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Allowlist struct {
	ID          string           `json:"id"`
	WorkspaceID string           `json:"workspace_id"`
	Name        string           `json:"name"`
	Type        string           `json:"type"`
	Description string           `json:"description"`
	Enabled     bool             `json:"enabled"`
	Entries     []AllowlistEntry `json:"entries"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type AllowlistEntry struct {
	ID          string    `json:"id"`
	Value       string    `json:"value"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Engagement struct {
	ID                    string     `json:"id"`
	WorkspaceID           string     `json:"workspace_id"`
	Name                  string     `json:"name"`
	ClientName            string     `json:"client_name"`
	OwnerID               *string    `json:"owner_id"`
	OwnerEmail            *string    `json:"owner_email"`
	Status                string     `json:"status"`
	AuthorizationEvidence string     `json:"authorization_evidence"`
	Scope                 string     `json:"scope"`
	ValidFrom             *time.Time `json:"valid_from"`
	ValidUntil            *time.Time `json:"valid_until"`
	ReviewNotes           string     `json:"review_notes"`
	RunCount              int        `json:"run_count"`
	ReportCount           int        `json:"report_count"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type Policy struct {
	ID             string          `json:"id"`
	WorkspaceID    string          `json:"workspace_id"`
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	Description    string          `json:"description"`
	Enabled        bool            `json:"enabled"`
	CurrentVersion int             `json:"current_version"`
	Document       json.RawMessage `json:"document"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type PolicyVersion struct {
	ID        string          `json:"id"`
	PolicyID  string          `json:"policy_id"`
	Version   int             `json:"version"`
	Document  json.RawMessage `json:"document"`
	Note      string          `json:"note"`
	CreatedBy *string         `json:"created_by"`
	CreatedAt time.Time       `json:"created_at"`
}

type Run struct {
	ID             string          `json:"id"`
	WorkspaceID    string          `json:"workspace_id"`
	EngagementID   *string         `json:"engagement_id"`
	Type           string          `json:"type"`
	ModuleID       string          `json:"module_id"`
	ModuleVersion  *string         `json:"module_version"`
	Status         string          `json:"status"`
	CreatedBy      *string         `json:"created_by"`
	CreatedByEmail *string         `json:"created_by_email"`
	CreatedAt      time.Time       `json:"created_at"`
	StartedAt      *time.Time      `json:"started_at"`
	CompletedAt    *time.Time      `json:"completed_at"`
	DurationMS     *int            `json:"duration_ms"`
	ExitReason     *string         `json:"exit_reason"`
	LogCount       int             `json:"log_count"`
	ArtifactCount  int             `json:"artifact_count"`
	Metadata       json.RawMessage `json:"metadata"`
}

type RunLog struct {
	ID        int64     `json:"id"`
	RunID     string    `json:"run_id"`
	Sequence  int64     `json:"sequence"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type RunEvent struct {
	ID        int64           `json:"id"`
	RunID     string          `json:"run_id"`
	Type      string          `json:"event_type"`
	Detail    json.RawMessage `json:"detail"`
	CreatedAt time.Time       `json:"created_at"`
}

type Job struct {
	ID             string          `json:"id"`
	WorkspaceID    string          `json:"workspace_id"`
	RunID          string          `json:"run_id"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	Payload        json.RawMessage `json:"payload"`
	Attempts       int             `json:"attempts"`
	MaxAttempts    int             `json:"max_attempts"`
	LeaseOwner     *string         `json:"lease_owner"`
	LeaseExpiresAt *time.Time      `json:"lease_expires_at"`
	CreatedAt      time.Time       `json:"created_at"`
}

type Artifact struct {
	ID             string          `json:"id"`
	WorkspaceID    string          `json:"workspace_id"`
	RunID          *string         `json:"run_id"`
	ToolID         *string         `json:"tool_id"`
	ToolSlug       *string         `json:"tool_slug"`
	ToolName       *string         `json:"tool_name"`
	EngagementID   *string         `json:"engagement_id"`
	Kind           string          `json:"kind"`
	Name           string          `json:"name"`
	ContentType    string          `json:"content_type"`
	SizeBytes      int64           `json:"size_bytes"`
	SHA256         string          `json:"sha256"`
	Content        json.RawMessage `json:"content,omitempty"`
	ContentBytes   []byte          `json:"-"`
	Metadata       json.RawMessage `json:"metadata"`
	IdempotencyKey *string         `json:"idempotency_key"`
	CreatedBy      *string         `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
	ExpiresAt      *time.Time      `json:"expires_at"`
}

type NotificationChannel struct {
	ID          string          `json:"id"`
	WorkspaceID string          `json:"workspace_id"`
	Name        string          `json:"name"`
	Kind        string          `json:"kind"`
	Config      json.RawMessage `json:"config"`
	Events      []string        `json:"events"`
	Enabled     bool            `json:"enabled"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type NotificationDelivery struct {
	ID          string          `json:"id"`
	ChannelID   string          `json:"channel_id"`
	ChannelName string          `json:"channel_name"`
	Event       string          `json:"event"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	Attempts    int             `json:"attempts"`
	LastError   *string         `json:"last_error"`
	CreatedAt   time.Time       `json:"created_at"`
	DeliveredAt *time.Time      `json:"delivered_at"`
}

type Setting struct {
	Key         string          `json:"key"`
	Value       json.RawMessage `json:"value"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Description string          `json:"description,omitempty"`
}

type MetricsSummaryV2 struct {
	MetricsSummary
	RunsTotal       int64           `json:"runs_total"`
	RunsCompleted   int64           `json:"runs_completed"`
	RunsFailed      int64           `json:"runs_failed"`
	RunsCancelled   int64           `json:"runs_cancelled"`
	ReportsImported int64           `json:"reports_imported"`
	ActiveAPIKeys   int64           `json:"active_api_keys"`
	MeanDurationMS  int64           `json:"mean_duration_ms"`
	SuccessRate     float64         `json:"success_rate"`
	RunActivity     []ActivityPoint `json:"run_activity"`
	ReportActivity  []ActivityPoint `json:"report_activity"`
}
