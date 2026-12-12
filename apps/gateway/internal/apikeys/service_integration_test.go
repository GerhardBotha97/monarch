package apikeys

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

// TestAuthenticateReloadsOwnerRoles is an integration test for the API-key
// authorization boundary. It runs only when MONARCH_TEST_DATABASE_URL points at
// a disposable migrated database.
func TestAuthenticateReloadsOwnerRoles(t *testing.T) {
	dsn := os.Getenv("MONARCH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set MONARCH_TEST_DATABASE_URL to run the API-key role integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := database.New(pool)
	workspace, err := store.DefaultWorkspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ctx = database.WithWorkspace(ctx, workspace.ID)
	actor := model.Actor{Type: "system"}
	email := fmt.Sprintf("apikey-role-%s@example.com", uuid.NewString()[:8])
	user, err := store.CreateUser(ctx, workspace.ID, email, "API Key Role Test", "unused", []string{"analyst"}, actor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM api_keys WHERE user_id = $1::uuid`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1::uuid`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1::uuid AND (resource_id = $2 OR actor_email = $3)`, workspace.ID, user.ID, email)
	})

	service := NewService(store, "test-api-key-pepper")
	created, err := service.Create(ctx, CreateInput{
		WorkspaceID: workspace.ID,
		Name:        "role reload test",
		UserID:      &user.ID,
		Scopes:      []string{"reports:import", "reports:read", "tools:read"},
		RateLimit:   60,
	}, actor)
	if err != nil {
		t.Fatal(err)
	}

	identity, _, err := service.Authenticate(ctx, created.Secret, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if !hasPermission(identity.Permissions, "reports:import") {
		t.Fatalf("analyst key should have reports:import, got %v", identity.Permissions)
	}

	if _, err := store.UpdateUser(ctx, workspace.ID, user.ID, nil, nil, []string{"viewer"}, actor); err != nil {
		t.Fatal(err)
	}
	identity, _, err = service.Authenticate(ctx, created.Secret, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if hasPermission(identity.Permissions, "reports:import") {
		t.Fatalf("downgraded key still has reports:import: %v", identity.Permissions)
	}
	if !hasPermission(identity.Permissions, "reports:read") {
		t.Fatalf("downgraded key should keep reports:read: %v", identity.Permissions)
	}

	active := false
	if _, err := store.UpdateUser(ctx, workspace.ID, user.ID, nil, &active, nil, actor); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Authenticate(ctx, created.Secret, "127.0.0.1"); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("disabled owner should invalidate the key, got %v", err)
	}
}

func hasPermission(values []string, permission string) bool {
	for _, value := range values {
		if value == permission {
			return true
		}
	}
	return false
}
