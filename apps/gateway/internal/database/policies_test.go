package database

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestValidateAllowlist(t *testing.T) {
	if err := validateAllowlist(AllowlistInput{Name: "ok", Type: "client_ip"}); err != nil {
		t.Fatalf("valid allowlist rejected: %v", err)
	}
	if err := validateAllowlist(AllowlistInput{Name: "ok", Type: "client_ip", Entries: []string{"192.0.2.10", "10.0.0.0/8", "2001:db8::/32"}}); err != nil {
		t.Fatalf("valid client IP entries rejected: %v", err)
	}
	if err := validateAllowlist(AllowlistInput{Name: "bad", Type: "client_ip", Entries: []string{"not-an-ip"}}); err == nil {
		t.Fatal("invalid client IP entry accepted")
	}
	if err := validateAllowlist(AllowlistInput{Name: "users", Type: "user", Entries: []string{"admin@example.com", "6f0e2a8e-8a3e-4c30-9b9f-3a6a1b2c3d4e"}}); err != nil {
		t.Fatalf("valid user entries rejected: %v", err)
	}
	if err := validateAllowlist(AllowlistInput{Name: "users", Type: "user", Entries: []string{"not a user"}}); err == nil {
		t.Fatal("invalid user entry accepted")
	}
	if err := validateAllowlist(AllowlistInput{Name: "tools", Type: "tool", Entries: []string{"strix", "artex"}}); err != nil {
		t.Fatalf("valid tool entries rejected: %v", err)
	}
	if err := validateAllowlist(AllowlistInput{Name: "tools", Type: "tool", Entries: []string{"Strix Tool"}}); err == nil {
		t.Fatal("invalid tool entry accepted")
	}
	if err := validateAllowlist(AllowlistInput{Name: "", Type: "client_ip"}); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := validateAllowlist(AllowlistInput{Name: "bad", Type: "command"}); err == nil {
		t.Fatal("unsupported type accepted")
	}
}

func TestEntryMatchesIP(t *testing.T) {
	tests := []struct {
		ip    string
		entry string
		want  bool
	}{
		{"203.0.113.10", "203.0.113.0/24", true},
		{"203.0.113.10", "203.0.113.10", true},
		{"198.51.100.10", "203.0.113.0/24", false},
		{"not-an-ip", "203.0.113.0/24", false},
		{"2001:db8::1", "2001:db8::/32", true},
	}
	for _, test := range tests {
		ip := net.ParseIP(test.ip)
		if got := entryMatchesIP(ip, test.entry); got != test.want {
			t.Fatalf("entryMatchesIP(%q, %q) = %v, want %v", test.ip, test.entry, got, test.want)
		}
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
