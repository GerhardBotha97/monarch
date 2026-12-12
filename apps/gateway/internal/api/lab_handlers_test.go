package api

import (
	"testing"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/database"
)

func TestLabLLMView(t *testing.T) {
	empty := labLLMView(database.LabLLMSettings{}, false, "openai/default", "https://default.example/v1")
	if empty.Configured {
		t.Fatal("empty settings must not be configured")
	}
	if empty.Model != "openai/default" || empty.BaseURL != "https://default.example/v1" {
		t.Fatalf("defaults not applied: %+v", empty)
	}
	if empty.UpdatedAt != "" {
		t.Fatalf("zero updated_at must be omitted: %q", empty.UpdatedAt)
	}

	updated := time.Date(2026, 12, 12, 7, 30, 0, 0, time.UTC)
	stored := database.LabLLMSettings{
		Model:            "deepseek-v4.1-flash",
		BaseURL:          "https://opencode.ai/inference/go/openai/v1",
		APIKeyCiphertext: "ciphertext",
		APIKeyHint:       "••••1234",
		UpdatedAt:        updated,
	}
	view := labLLMView(stored, false, "", "")
	if !view.Configured || view.Source != "database" {
		t.Fatalf("stored key must be reported as database configuration: %+v", view)
	}
	if view.Model != stored.Model || view.BaseURL != stored.BaseURL || view.KeyHint != stored.APIKeyHint {
		t.Fatalf("stored values not preserved: %+v", view)
	}
	if view.UpdatedAt != updated.Format(time.RFC3339) {
		t.Fatalf("unexpected updated_at: %q", view.UpdatedAt)
	}

	env := labLLMView(database.LabLLMSettings{}, true, "openai/default", "https://default.example/v1")
	if !env.Configured || env.Source != "environment" {
		t.Fatalf("environment key must be reported as fallback: %+v", env)
	}
}

func TestMaskAPIKey(t *testing.T) {
	if got := maskAPIKey("abc"); got != "••••" {
		t.Fatalf("short key mask = %q", got)
	}
	if got := maskAPIKey("test-runtime-key-1234"); got != "••••1234" {
		t.Fatalf("long key mask = %q", got)
	}
}
