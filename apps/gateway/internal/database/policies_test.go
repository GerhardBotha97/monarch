package database

import (
	"encoding/json"
	"testing"
	"time"
)

func TestValidateAllowlist(t *testing.T) {
	if err := validateAllowlist(AllowlistInput{Name: "ok", Type: "client_ip"}); err != nil {
		t.Fatalf("valid allowlist rejected: %v", err)
	}
	if err := validateAllowlist(AllowlistInput{Name: "", Type: "client_ip"}); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := validateAllowlist(AllowlistInput{Name: "bad", Type: "command"}); err == nil {
		t.Fatal("unsupported type accepted")
	}
}

func TestValidateEngagement(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	valid := EngagementInput{Name: "engagement", Status: "approved", ValidFrom: &start, ValidUntil: &end}
	if err := validateEngagement(valid); err != nil {
		t.Fatalf("valid engagement rejected: %v", err)
	}
	invalid := valid
	invalid.ValidUntil = &start
	invalid.ValidFrom = &end
	if err := validateEngagement(invalid); err == nil {
		t.Fatal("inverted validity accepted")
	}
	invalidStatus := valid
	invalidStatus.Status = "live"
	if err := validateEngagement(invalidStatus); err == nil {
		t.Fatal("invalid status accepted")
	}
}

func TestValidatePolicy(t *testing.T) {
	valid := PolicyInput{Name: "policy", Type: "access", Document: json.RawMessage(`{"rules":[]}`)}
	if err := validatePolicy(valid); err != nil {
		t.Fatalf("valid policy rejected: %v", err)
	}
	bad := valid
	bad.Document = json.RawMessage(`{not-json}`)
	if err := validatePolicy(bad); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	empty := valid
	empty.Document = nil
	if err := validatePolicy(empty); err == nil {
		t.Fatal("empty document accepted")
	}
}
