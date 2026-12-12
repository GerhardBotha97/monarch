package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func (s *Store) ListNotificationChannels(ctx context.Context, workspaceID string) ([]model.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, kind, config, events, enabled, created_at, updated_at
		FROM notification_channels WHERE workspace_id = $1::uuid ORDER BY name`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.NotificationChannel{}
	for rows.Next() {
		var item model.NotificationChannel
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Kind, &item.Config, &item.Events, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateNotificationChannel(ctx context.Context, item model.NotificationChannel, actor model.Actor) (model.NotificationChannel, error) {
	item.ID = uuid.NewString()
	err := s.pool.QueryRow(ctx, `
		INSERT INTO notification_channels (id, workspace_id, name, kind, config, events, enabled, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5::jsonb, $6, $7, $8::uuid)
		RETURNING created_at, updated_at`,
		item.ID, item.WorkspaceID, item.Name, item.Kind, item.Config, item.Events, item.Enabled, nullableUUID(actor.ID)).
		Scan(&item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return model.NotificationChannel{}, err
	}
	if err := s.WriteAudit(ctx, newAuditEvent(item.WorkspaceID, actor, "notification.created", "notification", item.ID, "success", map[string]any{"kind": item.Kind})); err != nil {
		return model.NotificationChannel{}, err
	}
	return item, nil
}

func (s *Store) UpdateNotificationChannel(ctx context.Context, workspaceID, id string, item model.NotificationChannel, actor model.Actor) (model.NotificationChannel, error) {
	err := s.pool.QueryRow(ctx, `
		UPDATE notification_channels SET name = $3, kind = $4, config = $5::jsonb, events = $6, enabled = $7, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING created_at, updated_at`, id, workspaceID, item.Name, item.Kind, item.Config, item.Events, item.Enabled).
		Scan(&item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.NotificationChannel{}, model.ErrNotFound
	}
	if err != nil {
		return model.NotificationChannel{}, err
	}
	item.ID = id
	item.WorkspaceID = workspaceID
	if err := s.WriteAudit(ctx, newAuditEvent(workspaceID, actor, "notification.updated", "notification", id, "success", nil)); err != nil {
		return model.NotificationChannel{}, err
	}
	return item, nil
}

func (s *Store) DeleteNotificationChannel(ctx context.Context, workspaceID, id string, actor model.Actor) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM notification_channels WHERE id = $1::uuid AND workspace_id = $2::uuid`, id, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return s.WriteAudit(ctx, newAuditEvent(workspaceID, actor, "notification.deleted", "notification", id, "success", nil))
}

func (s *Store) NotificationChannelsForEvent(ctx context.Context, workspaceID, event string) ([]model.NotificationChannel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, kind, config, events, enabled, created_at, updated_at
		FROM notification_channels
		WHERE workspace_id = $1::uuid AND enabled AND $2 = ANY(events)
		ORDER BY name`, workspaceID, event)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.NotificationChannel{}
	for rows.Next() {
		var item model.NotificationChannel
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Kind, &item.Config, &item.Events, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreateNotificationDelivery(ctx context.Context, channelID, event string, payload json.RawMessage) (string, error) {
	id := uuid.NewString()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_deliveries (id, channel_id, event, payload) VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)`,
		id, channelID, event, payload)
	return id, err
}

func (s *Store) FinishNotificationDelivery(ctx context.Context, id, status, lastError string) {
	_, _ = s.pool.Exec(ctx, `
		UPDATE notification_deliveries SET status = $2, attempts = attempts + 1, last_error = NULLIF($3, ''),
			delivered_at = CASE WHEN $2 = 'delivered' THEN now() ELSE delivered_at END
		WHERE id = $1::uuid`, id, status, lastError)
}

func (s *Store) ListNotificationDeliveries(ctx context.Context, workspaceID string, limit int) ([]model.NotificationDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id::text, d.channel_id::text, c.name, d.event, d.payload, d.status, d.attempts,
		       d.last_error, d.created_at, d.delivered_at
		FROM notification_deliveries d JOIN notification_channels c ON c.id = d.channel_id
		WHERE c.workspace_id = $1::uuid ORDER BY d.created_at DESC LIMIT $2`, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.NotificationDelivery{}
	for rows.Next() {
		var item model.NotificationDelivery
		if err := rows.Scan(&item.ID, &item.ChannelID, &item.ChannelName, &item.Event, &item.Payload, &item.Status,
			&item.Attempts, &item.LastError, &item.CreatedAt, &item.DeliveredAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
