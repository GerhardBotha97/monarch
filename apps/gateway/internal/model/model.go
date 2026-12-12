package model

import (
	"encoding/json"
	"time"
)

type Workspace struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type User struct {
	ID           string     `json:"id"`
	WorkspaceID  string     `json:"workspace_id"`
	Email        string     `json:"email"`
	DisplayName  string     `json:"display_name"`
	PasswordHash string     `json:"-"`
	MFASecret    *string    `json:"-"`
	MFAEnabled   bool       `json:"mfa_enabled"`
	IsActive     bool       `json:"is_active"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type Identity struct {
	User        User     `json:"user"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

type Session struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	IPAddress  string     `json:"ip_address"`
	UserAgent  string     `json:"user_agent"`
}

type Tool struct {
	ID                string          `json:"id"`
	WorkspaceID       string          `json:"workspace_id"`
	Slug              string          `json:"slug"`
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	Vendor            string          `json:"vendor"`
	License           string          `json:"license"`
	IntegrationType   string          `json:"integration_type"`
	AdminState        string          `json:"admin_state"`
	InstallationState string          `json:"installation_state"`
	HealthState       string          `json:"health_state"`
	VersionState      string          `json:"version_state"`
	CurrentVersion    *string         `json:"current_version"`
	Homepage          *string         `json:"homepage"`
	UserGuide         *string         `json:"user_guide"`
	Capabilities      []string        `json:"capabilities"`
	ReportSchema      string          `json:"report_schema_version"`
	SupportedFormats  []string        `json:"supported_formats"`
	Manifest          json.RawMessage `json:"-"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type ToolSeed struct {
	Slug             string
	Name             string
	Description      string
	Vendor           string
	License          string
	IntegrationType  string
	Homepage         *string
	UserGuide        *string
	ReportSchema     string
	Capabilities     []string
	SupportedFormats []string
	Manifest         json.RawMessage
}

type ToolVersion struct {
	ID                 string          `json:"id"`
	ToolID             string          `json:"tool_id"`
	Version            string          `json:"version"`
	SourceRepository   *string         `json:"source_repository"`
	ReleaseNotesURL    *string         `json:"release_notes_url"`
	ReportSchema       string          `json:"report_schema_version"`
	ContainerImage     *string         `json:"container_image"`
	ContainerDigest    *string         `json:"container_digest"`
	VerificationStatus string          `json:"verification_status"`
	IsDeprecated       bool            `json:"is_deprecated"`
	RegisteredBy       *string         `json:"registered_by"`
	RegisteredAt       time.Time       `json:"registered_at"`
	VerifiedBy         *string         `json:"verified_by"`
	VerifiedAt         *time.Time      `json:"verified_at"`
	Metadata           json.RawMessage `json:"-"`
}

type AuditEvent struct {
	ID           string          `json:"id"`
	WorkspaceID  string          `json:"workspace_id"`
	ActorType    string          `json:"actor_type"`
	ActorID      *string         `json:"actor_id"`
	ActorEmail   *string         `json:"actor_email"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   *string         `json:"resource_id"`
	Outcome      string          `json:"outcome"`
	RequestID    *string         `json:"request_id"`
	IPAddress    *string         `json:"ip_address"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
}

// RequestMeta carries non-secret request attribution used for audit events.
type RequestMeta struct {
	RequestID string
	IP        string
	UserAgent string
}

// Actor carries request attribution for audit events.
type Actor struct {
	Type      string
	ID        *string
	Email     *string
	RequestID *string
	IP        *string
}

type ActivityPoint struct {
	Date   string `json:"date"`
	Events int64  `json:"events"`
}

type MetricsSummary struct {
	RegisteredTools int64           `json:"registered_tools"`
	EnabledTools    int64           `json:"enabled_tools"`
	ArchivedTools   int64           `json:"archived_tools"`
	ActiveSessions  int64           `json:"active_sessions"`
	AuditEvents24h  int64           `json:"audit_events_24h"`
	Activity        []ActivityPoint `json:"activity"`
	GeneratedAt     time.Time       `json:"generated_at"`
}
