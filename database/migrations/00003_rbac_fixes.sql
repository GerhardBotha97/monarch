-- +goose Up
INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key
FROM roles r
JOIN permissions p ON p.key IN ('runs:read', 'ratelimit:manage', 'notifications:manage')
WHERE r.workspace_id = '00000000-0000-0000-0000-000000000001' AND r.key = 'super_admin'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions
WHERE permission_key IN ('runs:read', 'ratelimit:manage', 'notifications:manage')
  AND role_id IN (
    SELECT id FROM roles WHERE workspace_id = '00000000-0000-0000-0000-000000000001' AND key = 'super_admin'
  );
