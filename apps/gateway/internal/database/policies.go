package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) ListAllowlists(ctx context.Context, workspaceID string) ([]model.Allowlist, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, type, description, enabled, created_at, updated_at
		FROM allowlists WHERE workspace_id = $1::uuid ORDER BY name`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list allowlists: %w", err)
	}
	defer rows.Close()
	items := []model.Allowlist{}
	byID := map[string]int{}
	for rows.Next() {
		var item model.Allowlist
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Type, &item.Description, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.Entries = []model.AllowlistEntry{}
		byID[item.ID] = len(items)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return items, nil
	}
	entryRows, err := s.pool.Query(ctx, `
		SELECT e.id::text, e.allowlist_id::text, e.value, e.description, e.created_at
		FROM allowlist_entries e JOIN allowlists a ON a.id = e.allowlist_id
		WHERE a.workspace_id = $1::uuid ORDER BY e.value`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer entryRows.Close()
	for entryRows.Next() {
		var entry model.AllowlistEntry
		var allowlistID string
		if err := entryRows.Scan(&entry.ID, &allowlistID, &entry.Value, &entry.Description, &entry.CreatedAt); err != nil {
			return nil, err
		}
		if index, ok := byID[allowlistID]; ok {
			items[index].Entries = append(items[index].Entries, entry)
		}
	}
	return items, entryRows.Err()
}

type AllowlistInput struct {
	Name        string
	Type        string
	Description string
	Enabled     bool
	Entries     []string
}

func (s *Store) CreateAllowlist(ctx context.Context, workspaceID string, in AllowlistInput, actor model.Actor) (model.Allowlist, error) {
	in.Entries = normalizeStrings(in.Entries)
	if err := validateAllowlist(in); err != nil {
		return model.Allowlist{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Allowlist{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id := uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO allowlists (id, workspace_id, name, type, description, enabled, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::uuid)`,
		id, workspaceID, in.Name, in.Type, in.Description, in.Enabled, nullableUUID(actor.ID))
	if err != nil {
		return model.Allowlist{}, fmt.Errorf("create allowlist: %w", err)
	}
	if err := replaceAllowlistEntries(ctx, tx, id, in.Entries); err != nil {
		return model.Allowlist{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "allowlist.created", "allowlist", id, "success", map[string]any{"type": in.Type, "entries": in.Entries})); err != nil {
		return model.Allowlist{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Allowlist{}, err
	}
	return s.AllowlistByID(ctx, workspaceID, id)
}

func (s *Store) UpdateAllowlist(ctx context.Context, workspaceID, id string, in AllowlistInput, actor model.Actor) (model.Allowlist, error) {
	in.Entries = normalizeStrings(in.Entries)
	if err := validateAllowlist(in); err != nil {
		return model.Allowlist{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Allowlist{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	oldRows, err := tx.Query(ctx, `
		SELECT e.value FROM allowlist_entries e JOIN allowlists a ON a.id = e.allowlist_id
		WHERE e.allowlist_id = $1::uuid AND a.workspace_id = $2::uuid
		ORDER BY e.value`, id, workspaceID)
	if err != nil {
		return model.Allowlist{}, err
	}
	var before []string
	for oldRows.Next() {
		var value string
		if err := oldRows.Scan(&value); err != nil {
			oldRows.Close()
			return model.Allowlist{}, err
		}
		before = append(before, value)
	}
	oldRows.Close()
	if err := oldRows.Err(); err != nil {
		return model.Allowlist{}, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE allowlists SET name = $3, type = $4, description = $5, enabled = $6, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid`,
		id, workspaceID, in.Name, in.Type, in.Description, in.Enabled)
	if err != nil {
		return model.Allowlist{}, err
	}
	if tag.RowsAffected() == 0 {
		return model.Allowlist{}, model.ErrNotFound
	}
	if err := replaceAllowlistEntries(ctx, tx, id, in.Entries); err != nil {
		return model.Allowlist{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "allowlist.updated", "allowlist", id, "success", map[string]any{
		"type": in.Type, "before": before, "after": in.Entries,
	})); err != nil {
		return model.Allowlist{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Allowlist{}, err
	}
	return s.AllowlistByID(ctx, workspaceID, id)
}

func (s *Store) DeleteAllowlist(ctx context.Context, workspaceID, id string, actor model.Actor) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var name, listType string
	if err := tx.QueryRow(ctx, `
		SELECT name, type FROM allowlists WHERE id = $1::uuid AND workspace_id = $2::uuid`,
		id, workspaceID).Scan(&name, &listType); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrNotFound
		}
		return err
	}
	var entries []string
	rows, err := tx.Query(ctx, `SELECT value FROM allowlist_entries WHERE allowlist_id = $1::uuid ORDER BY value`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, value)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM allowlists WHERE id = $1::uuid AND workspace_id = $2::uuid`, id, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "allowlist.deleted", "allowlist", id, "success", map[string]any{
		"name": name, "type": listType, "entries": entries,
	})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) AllowlistByID(ctx context.Context, workspaceID, id string) (model.Allowlist, error) {
	var item model.Allowlist
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, name, type, description, enabled, created_at, updated_at
		FROM allowlists WHERE workspace_id = $1::uuid AND id = $2::uuid`, workspaceID, id).
		Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Type, &item.Description, &item.Enabled, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Allowlist{}, model.ErrNotFound
	}
	if err != nil {
		return model.Allowlist{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, value, description, created_at FROM allowlist_entries WHERE allowlist_id = $1::uuid ORDER BY value`, id)
	if err != nil {
		return model.Allowlist{}, err
	}
	defer rows.Close()
	item.Entries = []model.AllowlistEntry{}
	for rows.Next() {
		var entry model.AllowlistEntry
		if err := rows.Scan(&entry.ID, &entry.Value, &entry.Description, &entry.CreatedAt); err != nil {
			return model.Allowlist{}, err
		}
		item.Entries = append(item.Entries, entry)
	}
	return item, rows.Err()
}

var allowlistToolPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func validateAllowlist(in AllowlistInput) error {
	if len(in.Name) == 0 || len(in.Name) > 120 {
		return fmt.Errorf("%w: name is required and must be at most 120 characters", model.ErrInvalid)
	}
	switch in.Type {
	case "client_ip", "user", "tool":
	default:
		return fmt.Errorf("%w: type must be client_ip, user or tool", model.ErrInvalid)
	}
	if len(in.Description) > 1000 {
		return fmt.Errorf("%w: description is too long", model.ErrInvalid)
	}
	if len(in.Entries) > 1000 {
		return fmt.Errorf("%w: too many entries", model.ErrInvalid)
	}
	for _, entry := range in.Entries {
		switch in.Type {
		case "client_ip":
			if !validIPOrCIDR(entry) {
				return fmt.Errorf("%w: invalid client IP or CIDR entry %q", model.ErrInvalid, entry)
			}
		case "user":
			if !validUserEntry(entry) {
				return fmt.Errorf("%w: invalid user entry %q", model.ErrInvalid, entry)
			}
		case "tool":
			if !allowlistToolPattern.MatchString(entry) {
				return fmt.Errorf("%w: invalid tool entry %q", model.ErrInvalid, entry)
			}
		}
	}
	return nil
}

func validIPOrCIDR(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if strings.Contains(value, "/") {
		_, _, err := net.ParseCIDR(value)
		return err == nil
	}
	return net.ParseIP(value) != nil
}

func validUserEntry(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if _, err := uuid.Parse(value); err == nil {
		return true
	}
	if strings.ContainsAny(value, " \t\r\n") {
		return false
	}
	at := strings.LastIndex(value, "@")
	return at > 0 && at < len(value)-1 && strings.Contains(value[at+1:], ".")
}

func replaceAllowlistEntries(ctx context.Context, tx pgx.Tx, allowlistID string, entries []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM allowlist_entries WHERE allowlist_id = $1::uuid`, allowlistID); err != nil {
		return err
	}
	for _, value := range normalizeStrings(entries) {
		if _, err := tx.Exec(ctx, `
			INSERT INTO allowlist_entries (id, allowlist_id, value) VALUES ($1::uuid, $2::uuid, $3)`,
			uuid.NewString(), allowlistID, value); err != nil {
			return fmt.Errorf("insert allowlist entry: %w", err)
		}
	}
	return nil
}

func (s *Store) ClientIPAllowed(ctx context.Context, workspaceID, clientIP string) (bool, error) {
	var lists int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT a.id) FROM allowlists a
		WHERE a.workspace_id = $1::uuid AND a.enabled AND a.type = 'client_ip'`, workspaceID).Scan(&lists); err != nil {
		return false, err
	}
	if lists == 0 {
		return true, nil
	}
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT e.value FROM allowlists a JOIN allowlist_entries e ON e.allowlist_id = a.id
		WHERE a.workspace_id = $1::uuid AND a.enabled AND a.type = 'client_ip'`, workspaceID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return false, err
		}
		if entryMatchesIP(ip, value) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func entryMatchesIP(ip net.IP, value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if strings.Contains(value, "/") {
		_, network, err := net.ParseCIDR(value)
		return err == nil && network.Contains(ip)
	}
	candidate := net.ParseIP(value)
	return candidate != nil && candidate.Equal(ip)
}

func (s *Store) ToolAllowed(ctx context.Context, workspaceID, toolSlug string) (bool, error) {
	var lists int
	var match bool
	err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT a.id),
		       EXISTS (
		         SELECT 1 FROM allowlists a2 JOIN allowlist_entries e ON e.allowlist_id = a2.id
		         WHERE a2.workspace_id = $1::uuid AND a2.enabled AND a2.type = 'tool' AND e.value = $2
		       )
		FROM allowlists a
		WHERE a.workspace_id = $1::uuid AND a.enabled AND a.type = 'tool'`, workspaceID, toolSlug).Scan(&lists, &match)
	if err != nil {
		return false, err
	}
	return lists == 0 || match, nil
}

func (s *Store) UserAllowed(ctx context.Context, workspaceID, userID, email string) (bool, error) {
	var lists int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT a.id) FROM allowlists a
		WHERE a.workspace_id = $1::uuid AND a.enabled AND a.type = 'user'`, workspaceID).Scan(&lists); err != nil {
		return false, err
	}
	if lists == 0 {
		return true, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT e.value FROM allowlists a JOIN allowlist_entries e ON e.allowlist_id = a.id
		WHERE a.workspace_id = $1::uuid AND a.enabled AND a.type = 'user'`, workspaceID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	trimmedID := strings.TrimSpace(userID)
	trimmedEmail := strings.TrimSpace(email)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return false, err
		}
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if (trimmedID != "" && value == trimmedID) || (trimmedEmail != "" && strings.EqualFold(value, trimmedEmail)) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (s *Store) ListEngagements(ctx context.Context, workspaceID string) ([]model.Engagement, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id::text, e.workspace_id::text, e.name, e.client_name, e.owner_id::text, u.email,
		       e.status, e.authorization_evidence, e.scope, e.valid_from, e.valid_until, e.review_notes,
		       e.created_at, e.updated_at,
		       (SELECT count(*) FROM runs r WHERE r.engagement_id = e.id),
		       (SELECT count(*) FROM artifacts a WHERE a.engagement_id = e.id AND a.kind = 'report')
		FROM engagements e LEFT JOIN users u ON u.id = e.owner_id
		WHERE e.workspace_id = $1::uuid ORDER BY e.created_at DESC`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list engagements: %w", err)
	}
	defer rows.Close()
	items := []model.Engagement{}
	for rows.Next() {
		var item model.Engagement
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.ClientName, &item.OwnerID, &item.OwnerEmail,
			&item.Status, &item.AuthorizationEvidence, &item.Scope, &item.ValidFrom, &item.ValidUntil,
			&item.ReviewNotes, &item.CreatedAt, &item.UpdatedAt, &item.RunCount, &item.ReportCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type EngagementInput struct {
	Name                  string
	ClientName            string
	OwnerID               *string
	Status                string
	AuthorizationEvidence string
	Scope                 string
	ValidFrom             *time.Time
	ValidUntil            *time.Time
	ReviewNotes           string
}

func (s *Store) CreateEngagement(ctx context.Context, workspaceID string, in EngagementInput, actor model.Actor) (model.Engagement, error) {
	if err := validateEngagement(in); err != nil {
		return model.Engagement{}, err
	}
	id := uuid.NewString()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Engagement{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO engagements (id, workspace_id, name, client_name, owner_id, status, authorization_evidence,
			scope, valid_from, valid_until, review_notes, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5::uuid, $6, $7, $8, $9, $10, $11, $12::uuid)`,
		id, workspaceID, in.Name, in.ClientName, nullableUUID(in.OwnerID), in.Status, in.AuthorizationEvidence,
		in.Scope, in.ValidFrom, in.ValidUntil, in.ReviewNotes, nullableUUID(actor.ID))
	if err != nil {
		return model.Engagement{}, fmt.Errorf("create engagement: %w", err)
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "engagement.created", "engagement", id, "success", map[string]any{"status": in.Status})); err != nil {
		return model.Engagement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Engagement{}, err
	}
	return s.EngagementByID(ctx, workspaceID, id)
}

func (s *Store) UpdateEngagement(ctx context.Context, workspaceID, id string, in EngagementInput, actor model.Actor) (model.Engagement, error) {
	if err := validateEngagement(in); err != nil {
		return model.Engagement{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Engagement{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE engagements SET name = $3, client_name = $4, owner_id = $5::uuid, status = $6,
			authorization_evidence = $7, scope = $8, valid_from = $9, valid_until = $10,
			review_notes = $11, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid`,
		id, workspaceID, in.Name, in.ClientName, nullableUUID(in.OwnerID), in.Status, in.AuthorizationEvidence,
		in.Scope, in.ValidFrom, in.ValidUntil, in.ReviewNotes)
	if err != nil {
		return model.Engagement{}, err
	}
	if tag.RowsAffected() == 0 {
		return model.Engagement{}, model.ErrNotFound
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "engagement.updated", "engagement", id, "success", map[string]any{"status": in.Status})); err != nil {
		return model.Engagement{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Engagement{}, err
	}
	return s.EngagementByID(ctx, workspaceID, id)
}

func (s *Store) EngagementByID(ctx context.Context, workspaceID, id string) (model.Engagement, error) {
	var item model.Engagement
	err := s.pool.QueryRow(ctx, `
		SELECT e.id::text, e.workspace_id::text, e.name, e.client_name, e.owner_id::text, u.email,
		       e.status, e.authorization_evidence, e.scope, e.valid_from, e.valid_until, e.review_notes,
		       e.created_at, e.updated_at,
		       (SELECT count(*) FROM runs r WHERE r.engagement_id = e.id),
		       (SELECT count(*) FROM artifacts a WHERE a.engagement_id = e.id AND a.kind = 'report')
		FROM engagements e LEFT JOIN users u ON u.id = e.owner_id
		WHERE e.workspace_id = $1::uuid AND e.id = $2::uuid`, workspaceID, id).
		Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.ClientName, &item.OwnerID, &item.OwnerEmail,
			&item.Status, &item.AuthorizationEvidence, &item.Scope, &item.ValidFrom, &item.ValidUntil,
			&item.ReviewNotes, &item.CreatedAt, &item.UpdatedAt, &item.RunCount, &item.ReportCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Engagement{}, model.ErrNotFound
	}
	return item, err
}

// LabEngagementName is the managed authorization record for the lab target
// allowlist. The name is retained for continuity with existing deployments.
const LabEngagementName = "Monarch Lab — OWASP Juice Shop"

// EnsureLabEngagement returns the approved engagement used by lab assessments,
// creating it when absent. Re-running a lab scan keeps the record usable.
func (s *Store) EnsureLabEngagement(ctx context.Context, workspaceID string, actor model.Actor) (model.Engagement, error) {
	id := uuid.NewString()
	var storedID string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO engagements (id, workspace_id, name, client_name, owner_id, status, authorization_evidence,
			scope, valid_from, valid_until, review_notes, created_by)
		VALUES ($1::uuid, $2::uuid, $3, 'Monarch Lab', $4::uuid, 'approved',
			'Operator-approved targets from MONARCH_LAB_ALLOWED_TARGETS in the local lab profile',
			'Operator-configured lab target allowlist (OWASP Juice Shop is the default)', CURRENT_DATE, NULL,
			'Managed automatically by the Monarch lab profile.', $4::uuid)
		ON CONFLICT (workspace_id, name) DO UPDATE SET
			status = 'approved',
			scope = EXCLUDED.scope,
			valid_from = COALESCE(engagements.valid_from, CURRENT_DATE),
			valid_until = NULL,
			owner_id = COALESCE(engagements.owner_id, EXCLUDED.owner_id),
			updated_at = now()
		RETURNING id::text`, id, workspaceID, LabEngagementName, nullableUUID(actor.ID)).Scan(&storedID)
	if err != nil {
		return model.Engagement{}, fmt.Errorf("ensure lab engagement: %w", err)
	}
	return s.EngagementByID(ctx, workspaceID, storedID)
}

// AssignArtifactEngagement links an already-imported report (and its run) to an
// engagement without changing the report content.
func (s *Store) AssignArtifactEngagement(ctx context.Context, workspaceID, artifactID, engagementID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		UPDATE artifacts SET engagement_id = $3::uuid
		WHERE id = $1::uuid AND workspace_id = $2::uuid`, artifactID, workspaceID, engagementID); err != nil {
		return fmt.Errorf("assign artifact engagement: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE runs SET engagement_id = $3::uuid
		WHERE workspace_id = $2::uuid AND type IN ('imported_assessment', 'lab_assessment')
		  AND id = (SELECT run_id FROM artifacts WHERE id = $1::uuid)`, artifactID, workspaceID, engagementID); err != nil {
		return fmt.Errorf("assign run engagement: %w", err)
	}
	return tx.Commit(ctx)
}

func validateEngagement(in EngagementInput) error {
	if len(in.Name) == 0 || len(in.Name) > 200 {
		return fmt.Errorf("%w: name is required and must be at most 200 characters", model.ErrInvalid)
	}
	switch in.Status {
	case "draft", "approved", "rejected", "expired":
	default:
		return fmt.Errorf("%w: invalid engagement status", model.ErrInvalid)
	}
	if in.ValidFrom != nil && in.ValidUntil != nil && in.ValidUntil.Before(*in.ValidFrom) {
		return fmt.Errorf("%w: valid_until must not precede valid_from", model.ErrInvalid)
	}
	if len(in.AuthorizationEvidence) > 10000 || len(in.Scope) > 10000 || len(in.ReviewNotes) > 10000 {
		return fmt.Errorf("%w: engagement text fields are too long", model.ErrInvalid)
	}
	return nil
}

func (s *Store) EngagementUsable(ctx context.Context, workspaceID, id string) (bool, error) {
	var status string
	var from, until *time.Time
	err := s.pool.QueryRow(ctx, `SELECT status, valid_from, valid_until FROM engagements WHERE id = $1::uuid AND workspace_id = $2::uuid`, id, workspaceID).Scan(&status, &from, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, model.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	now := time.Now()
	if status != "approved" {
		return false, nil
	}
	if from != nil && now.Before(*from) {
		return false, nil
	}
	// valid_until is a date; treat the end of that UTC day as inclusive.
	if until != nil && now.After(until.Add(24*time.Hour)) {
		return false, nil
	}
	return true, nil
}

func (s *Store) ListPolicies(ctx context.Context, workspaceID string) ([]model.Policy, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.workspace_id::text, p.name, p.type, p.description, p.enabled,
		       p.current_version, COALESCE(pv.document, '{}'::jsonb), p.created_at, p.updated_at
		FROM policies p
		LEFT JOIN policy_versions pv ON pv.policy_id = p.id AND pv.version = p.current_version
		WHERE p.workspace_id = $1::uuid ORDER BY p.name`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list policies: %w", err)
	}
	defer rows.Close()
	items := []model.Policy{}
	for rows.Next() {
		var item model.Policy
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Type, &item.Description, &item.Enabled,
			&item.CurrentVersion, &item.Document, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type PolicyInput struct {
	Name        string
	Type        string
	Description string
	Enabled     bool
	Document    json.RawMessage
	Note        string
}

func (s *Store) CreatePolicy(ctx context.Context, workspaceID string, in PolicyInput, actor model.Actor) (model.Policy, error) {
	if err := validatePolicy(in); err != nil {
		return model.Policy{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Policy{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id := uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO policies (id, workspace_id, name, type, description, enabled, current_version, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, 1, $7::uuid)`,
		id, workspaceID, in.Name, in.Type, in.Description, in.Enabled, nullableUUID(actor.ID))
	if err != nil {
		return model.Policy{}, fmt.Errorf("create policy: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO policy_versions (id, policy_id, version, document, note, created_by)
		VALUES ($1::uuid, $2::uuid, 1, $3::jsonb, $4, $5::uuid)`,
		uuid.NewString(), id, in.Document, in.Note, nullableUUID(actor.ID)); err != nil {
		return model.Policy{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "policy.created", "policy", id, "success", map[string]any{"type": in.Type})); err != nil {
		return model.Policy{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Policy{}, err
	}
	return s.PolicyByID(ctx, workspaceID, id)
}

func (s *Store) UpdatePolicy(ctx context.Context, workspaceID, id string, in PolicyInput, actor model.Actor) (model.Policy, error) {
	if err := validatePolicy(in); err != nil {
		return model.Policy{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Policy{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var version int
	err = tx.QueryRow(ctx, `SELECT current_version FROM policies WHERE id = $1::uuid AND workspace_id = $2::uuid FOR UPDATE`, id, workspaceID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Policy{}, model.ErrNotFound
	}
	if err != nil {
		return model.Policy{}, err
	}
	version++
	_, err = tx.Exec(ctx, `
		UPDATE policies SET name = $3, type = $4, description = $5, enabled = $6, current_version = $7, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid`,
		id, workspaceID, in.Name, in.Type, in.Description, in.Enabled, version)
	if err != nil {
		return model.Policy{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO policy_versions (id, policy_id, version, document, note, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4::jsonb, $5, $6::uuid)`,
		uuid.NewString(), id, version, in.Document, in.Note, nullableUUID(actor.ID)); err != nil {
		return model.Policy{}, err
	}
	if err := insertAudit(ctx, tx, newAuditEvent(workspaceID, actor, "policy.updated", "policy", id, "success", map[string]any{"version": version})); err != nil {
		return model.Policy{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Policy{}, err
	}
	return s.PolicyByID(ctx, workspaceID, id)
}

func (s *Store) PolicyByID(ctx context.Context, workspaceID, id string) (model.Policy, error) {
	var item model.Policy
	err := s.pool.QueryRow(ctx, `
		SELECT p.id::text, p.workspace_id::text, p.name, p.type, p.description, p.enabled,
		       p.current_version, COALESCE(pv.document, '{}'::jsonb), p.created_at, p.updated_at
		FROM policies p
		LEFT JOIN policy_versions pv ON pv.policy_id = p.id AND pv.version = p.current_version
		WHERE p.workspace_id = $1::uuid AND p.id = $2::uuid`, workspaceID, id).
		Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Type, &item.Description, &item.Enabled,
			&item.CurrentVersion, &item.Document, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Policy{}, model.ErrNotFound
	}
	return item, err
}

func (s *Store) ListPolicyVersions(ctx context.Context, workspaceID, id string) ([]model.PolicyVersion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pv.id::text, pv.policy_id::text, pv.version, pv.document, pv.note, pv.created_by::text, pv.created_at
		FROM policy_versions pv JOIN policies p ON p.id = pv.policy_id
		WHERE p.workspace_id = $1::uuid AND p.id = $2::uuid
		ORDER BY pv.version DESC`, workspaceID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.PolicyVersion{}
	for rows.Next() {
		var item model.PolicyVersion
		if err := rows.Scan(&item.ID, &item.PolicyID, &item.Version, &item.Document, &item.Note, &item.CreatedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func validatePolicy(in PolicyInput) error {
	if len(in.Name) == 0 || len(in.Name) > 120 {
		return fmt.Errorf("%w: name is required and must be at most 120 characters", model.ErrInvalid)
	}
	if len(in.Type) == 0 || len(in.Type) > 80 {
		return fmt.Errorf("%w: type is required", model.ErrInvalid)
	}
	if len(in.Document) == 0 || len(in.Document) > 64*1024 {
		return fmt.Errorf("%w: document is required and must be at most 64 KB", model.ErrInvalid)
	}
	var value any
	if err := json.Unmarshal(in.Document, &value); err != nil {
		return fmt.Errorf("%w: document must be valid JSON", model.ErrInvalid)
	}
	return nil
}

func normalizeStrings(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}
