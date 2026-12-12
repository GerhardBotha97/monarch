package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

const toolColumns = `
	id::text, workspace_id::text, slug, name, description, vendor, license,
	integration_type, admin_state, installation_state, health_state, version_state,
	current_version, homepage, user_guide, capabilities, report_schema_version,
	supported_formats, manifest, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanTool(row scanner) (model.Tool, error) {
	var tool model.Tool
	err := row.Scan(
		&tool.ID, &tool.WorkspaceID, &tool.Slug, &tool.Name, &tool.Description,
		&tool.Vendor, &tool.License, &tool.IntegrationType, &tool.AdminState,
		&tool.InstallationState, &tool.HealthState, &tool.VersionState,
		&tool.CurrentVersion, &tool.Homepage, &tool.UserGuide, &tool.Capabilities,
		&tool.ReportSchema, &tool.SupportedFormats, &tool.Manifest, &tool.CreatedAt, &tool.UpdatedAt,
	)
	return tool, err
}

func (s *Store) ListTools(ctx context.Context, workspaceID, query, state string) ([]model.Tool, error) {
	const q = `
		SELECT ` + toolColumns + `
		FROM tools
		WHERE workspace_id = $1::uuid
		  AND ($2 = '' OR admin_state = $2)
		  AND ($3 = '' OR name ILIKE '%' || $3 || '%' OR slug ILIKE '%' || $3 || '%' OR description ILIKE '%' || $3 || '%')
		ORDER BY created_at ASC`

	rows, err := s.pool.Query(ctx, q, workspaceID, state, query)
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}
	defer rows.Close()

	tools := []model.Tool{}
	for rows.Next() {
		tool, err := scanTool(rows)
		if err != nil {
			return nil, fmt.Errorf("scan tool: %w", err)
		}
		tools = append(tools, tool)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tools: %w", err)
	}
	return tools, nil
}

func (s *Store) ToolByID(ctx context.Context, workspaceID, idOrSlug string) (model.Tool, error) {
	const q = `
		SELECT ` + toolColumns + `
		FROM tools
		WHERE workspace_id = $1::uuid AND (id::text = $2 OR slug = $2)`
	tool, err := scanTool(s.pool.QueryRow(ctx, q, workspaceID, idOrSlug))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Tool{}, model.ErrNotFound
	}
	if err != nil {
		return model.Tool{}, fmt.Errorf("load tool: %w", err)
	}
	return tool, nil
}

type ToolUpdate struct {
	Name             *string
	Description      *string
	Vendor           *string
	License          *string
	Homepage         *string
	HomepageSet      bool
	UserGuide        *string
	UserGuideSet     bool
	Capabilities     *[]string
	ReportSchema     *string
	SupportedFormats *[]string
}

func (s *Store) UpdateTool(ctx context.Context, workspaceID, idOrSlug string, update ToolUpdate, actor model.Actor) (model.Tool, error) {
	var homepage any
	if update.Homepage != nil {
		homepage = *update.Homepage
	}
	var userGuide any
	if update.UserGuide != nil {
		userGuide = *update.UserGuide
	}

	var capabilities any
	if update.Capabilities != nil {
		capabilities = *update.Capabilities
	}
	var supportedFormats any
	if update.SupportedFormats != nil {
		supportedFormats = *update.SupportedFormats
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Tool{}, fmt.Errorf("begin update transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var toolID, adminState string
	err = tx.QueryRow(ctx, `
		SELECT id::text, admin_state
		FROM tools
		WHERE workspace_id = $1::uuid AND (id::text = $2 OR slug = $2)
		FOR UPDATE`, workspaceID, idOrSlug).Scan(&toolID, &adminState)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Tool{}, model.ErrNotFound
	}
	if err != nil {
		return model.Tool{}, fmt.Errorf("lock tool for update: %w", err)
	}
	if adminState == "archived" {
		return model.Tool{}, fmt.Errorf("%w: archived tools are immutable", model.ErrInvalidTransition)
	}

	const q = `
		UPDATE tools SET
			name = COALESCE($2, name),
			description = COALESCE($3, description),
			vendor = COALESCE($4, vendor),
			license = COALESCE($5, license),
			homepage = CASE WHEN $6::boolean THEN $7 ELSE homepage END,
			user_guide = CASE WHEN $8::boolean THEN $9 ELSE user_guide END,
			capabilities = COALESCE($10, capabilities),
			report_schema_version = COALESCE($11, report_schema_version),
			supported_formats = COALESCE($12, supported_formats),
			updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $13::uuid
		RETURNING ` + toolColumns

	tool, err := scanTool(tx.QueryRow(ctx, q,
		toolID,
		optionalString(update.Name), optionalString(update.Description),
		optionalString(update.Vendor), optionalString(update.License),
		update.HomepageSet, homepage, update.UserGuideSet, userGuide,
		capabilities, optionalString(update.ReportSchema), supportedFormats,
		workspaceID,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Tool{}, model.ErrNotFound
	}
	if err != nil {
		return model.Tool{}, fmt.Errorf("update tool: %w", err)
	}

	changed := map[string]any{}
	if update.Name != nil {
		changed["name"] = true
	}
	if update.Description != nil {
		changed["description"] = true
	}
	if update.Vendor != nil {
		changed["vendor"] = true
	}
	if update.License != nil {
		changed["license"] = true
	}
	if update.HomepageSet {
		changed["homepage"] = true
	}
	if update.UserGuideSet {
		changed["user_guide"] = true
	}
	if update.Capabilities != nil {
		changed["capabilities"] = true
	}
	if update.ReportSchema != nil {
		changed["report_schema_version"] = true
	}
	if update.SupportedFormats != nil {
		changed["supported_formats"] = true
	}

	event := newAuditEvent(workspaceID, actor, "tool.updated", "tool", tool.ID, "success", changed)
	if err := insertAudit(ctx, tx, event); err != nil {
		return model.Tool{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Tool{}, fmt.Errorf("commit tool update: %w", err)
	}
	return tool, nil
}

func (s *Store) TransitionTool(ctx context.Context, workspaceID, idOrSlug, target string, actor model.Actor) (model.Tool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Tool{}, fmt.Errorf("begin transition transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var toolID, currentState string
	err = tx.QueryRow(ctx, `
		SELECT id::text, admin_state
		FROM tools
		WHERE workspace_id = $1::uuid AND (id::text = $2 OR slug = $2)
		FOR UPDATE`, workspaceID, idOrSlug).Scan(&toolID, &currentState)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Tool{}, model.ErrNotFound
	}
	if err != nil {
		return model.Tool{}, fmt.Errorf("lock tool: %w", err)
	}

	if currentState == "archived" {
		return model.Tool{}, fmt.Errorf("%w: archived tools are immutable", model.ErrInvalidTransition)
	}
	if currentState == target {
		return model.Tool{}, fmt.Errorf("%w: tool is already %s", model.ErrInvalidTransition, target)
	}
	if target == "enabled" && currentState != "disabled" {
		return model.Tool{}, fmt.Errorf("%w: only disabled tools can be enabled", model.ErrInvalidTransition)
	}

	const q = `
		UPDATE tools SET admin_state = $3, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING ` + toolColumns
	tool, err := scanTool(tx.QueryRow(ctx, q, toolID, workspaceID, target))
	if err != nil {
		return model.Tool{}, fmt.Errorf("transition tool: %w", err)
	}

	action := "tool." + target
	event := newAuditEvent(workspaceID, actor, action, "tool", tool.ID, "success", map[string]any{
		"from": currentState,
		"to":   target,
	})
	if err := insertAudit(ctx, tx, event); err != nil {
		return model.Tool{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Tool{}, fmt.Errorf("commit tool transition: %w", err)
	}
	return tool, nil
}

func (s *Store) ListToolVersions(ctx context.Context, workspaceID, idOrSlug string) ([]model.ToolVersion, error) {
	const q = `
		SELECT tv.id::text, tv.tool_id::text, tv.version, tv.source_repository, tv.release_notes_url,
		       tv.report_schema_version, tv.container_image, tv.container_digest, tv.verification_status,
		       tv.is_deprecated, tv.registered_by::text, tv.registered_at, tv.verified_by::text,
		       tv.verified_at, tv.metadata
		FROM tool_versions tv
		JOIN tools t ON t.id = tv.tool_id
		WHERE t.workspace_id = $1::uuid AND (t.id::text = $2 OR t.slug = $2)
		ORDER BY tv.registered_at DESC, tv.version DESC`

	rows, err := s.pool.Query(ctx, q, workspaceID, idOrSlug)
	if err != nil {
		return nil, fmt.Errorf("list tool versions: %w", err)
	}
	defer rows.Close()

	versions := []model.ToolVersion{}
	for rows.Next() {
		var version model.ToolVersion
		if err := rows.Scan(
			&version.ID, &version.ToolID, &version.Version, &version.SourceRepository,
			&version.ReleaseNotesURL, &version.ReportSchema, &version.ContainerImage,
			&version.ContainerDigest, &version.VerificationStatus, &version.IsDeprecated,
			&version.RegisteredBy, &version.RegisteredAt, &version.VerifiedBy,
			&version.VerifiedAt, &version.Metadata,
		); err != nil {
			return nil, fmt.Errorf("scan tool version: %w", err)
		}
		versions = append(versions, version)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool versions: %w", err)
	}
	return versions, nil
}

func (s *Store) CreateToolVersion(ctx context.Context, workspaceID, idOrSlug string, version model.ToolVersion, actor model.Actor) (model.ToolVersion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.ToolVersion{}, fmt.Errorf("begin version transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var toolID, reportSchema, adminState string
	err = tx.QueryRow(ctx, `
		SELECT id::text, report_schema_version, admin_state
		FROM tools
		WHERE workspace_id = $1::uuid AND (id::text = $2 OR slug = $2)
		FOR UPDATE`, workspaceID, idOrSlug).Scan(&toolID, &reportSchema, &adminState)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ToolVersion{}, model.ErrNotFound
	}
	if err != nil {
		return model.ToolVersion{}, fmt.Errorf("lock tool for version: %w", err)
	}
	if adminState == "archived" {
		return model.ToolVersion{}, fmt.Errorf("%w: archived tools are immutable", model.ErrInvalidTransition)
	}
	if version.ReportSchema == "" {
		version.ReportSchema = reportSchema
	}
	if len(version.Metadata) == 0 {
		version.Metadata = json.RawMessage(`{}`)
	}
	version.ID = uuid.NewString()
	version.ToolID = toolID
	version.VerificationStatus = "unverified"
	if actor.ID != nil {
		version.RegisteredBy = actor.ID
	}

	const insert = `
		INSERT INTO tool_versions (
			id, tool_id, version, source_repository, release_notes_url, report_schema_version,
			container_image, container_digest, verification_status, registered_by, metadata
		) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10::uuid, $11::jsonb)
		RETURNING registered_at`
	err = tx.QueryRow(ctx, insert,
		version.ID, toolID, version.Version, optionalString(version.SourceRepository), optionalString(version.ReleaseNotesURL),
		version.ReportSchema, optionalString(version.ContainerImage), optionalString(version.ContainerDigest),
		version.VerificationStatus, nullableUUID(version.RegisteredBy), version.Metadata,
	).Scan(&version.RegisteredAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.ToolVersion{}, fmt.Errorf("%w: version %s is already registered", model.ErrConflict, version.Version)
		}
		return model.ToolVersion{}, fmt.Errorf("insert tool version: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE tools SET current_version = $2, updated_at = now() WHERE id = $1::uuid`,
		toolID, version.Version,
	); err != nil {
		return model.ToolVersion{}, fmt.Errorf("update current version: %w", err)
	}

	event := newAuditEvent(workspaceID, actor, "tool.version.registered", "tool", toolID, "success", map[string]any{
		"version":        version.Version,
		"schema_version": version.ReportSchema,
	})
	if err := insertAudit(ctx, tx, event); err != nil {
		return model.ToolVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.ToolVersion{}, fmt.Errorf("commit tool version: %w", err)
	}
	return version, nil
}

// RegisterToolFromManifest inserts a declarative registry entry if the slug is
// not already present. Existing administrative state is never overwritten.
func (s *Store) RegisterToolFromManifest(ctx context.Context, workspaceID string, seed model.ToolSeed, actor model.Actor) (model.Tool, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Tool{}, false, fmt.Errorf("begin manifest transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if len(seed.Manifest) == 0 {
		seed.Manifest = json.RawMessage(`{}`)
	}
	if seed.Capabilities == nil {
		seed.Capabilities = []string{}
	}
	if seed.SupportedFormats == nil {
		seed.SupportedFormats = []string{}
	}

	const q = `
		INSERT INTO tools (
			id, workspace_id, slug, name, description, vendor, license, integration_type,
			homepage, user_guide, capabilities, report_schema_version, supported_formats, manifest
		) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::jsonb)
		ON CONFLICT (workspace_id, slug) DO NOTHING
		RETURNING ` + toolColumns

	tool, err := scanTool(tx.QueryRow(ctx, q,
		uuid.NewString(), workspaceID, seed.Slug, seed.Name, seed.Description, seed.Vendor,
		seed.License, seed.IntegrationType, optionalString(seed.Homepage), optionalString(seed.UserGuide),
		seed.Capabilities, seed.ReportSchema, seed.SupportedFormats, seed.Manifest,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		existing, loadErr := scanTool(tx.QueryRow(ctx, `
			SELECT `+toolColumns+` FROM tools WHERE workspace_id = $1::uuid AND slug = $2`,
			workspaceID, seed.Slug))
		if loadErr != nil {
			return model.Tool{}, false, fmt.Errorf("load existing manifest tool: %w", loadErr)
		}
		return existing, false, nil
	}
	if err != nil {
		return model.Tool{}, false, fmt.Errorf("insert manifest tool: %w", err)
	}

	event := newAuditEvent(workspaceID, actor, "tool.registered", "tool", tool.ID, "success", map[string]any{
		"slug":        seed.Slug,
		"source":      "manifest",
		"integration": seed.IntegrationType,
	})
	if err := insertAudit(ctx, tx, event); err != nil {
		return model.Tool{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Tool{}, false, fmt.Errorf("commit manifest tool: %w", err)
	}
	return tool, true, nil
}

func optionalString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func newAuditEvent(workspaceID string, actor model.Actor, action, resourceType, resourceID, outcome string, metadata any) model.AuditEvent {
	raw, err := json.Marshal(metadata)
	if err != nil {
		raw = []byte(`{}`)
	}
	if actor.Type == "" {
		actor.Type = "system"
	}
	return model.AuditEvent{
		WorkspaceID:  workspaceID,
		ActorType:    actor.Type,
		ActorID:      actor.ID,
		ActorEmail:   actor.Email,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   &resourceID,
		Outcome:      outcome,
		RequestID:    actor.RequestID,
		IPAddress:    actor.IP,
		Metadata:     raw,
	}
}
