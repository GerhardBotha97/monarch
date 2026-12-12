package apikeys

import (
	"strings"
	"testing"
)

func TestTokenRoundTrip(t *testing.T) {
	service := NewService(nil, "test-pepper")
	keyID, secret, token, hash, err := service.generateKey()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, "mnk_live_"+keyID+"_") {
		t.Fatalf("unexpected token %q", token)
	}
	gotID, gotSecret, err := parseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if gotID != keyID || gotSecret != secret {
		t.Fatal("parsed key does not match generated key")
	}
	if hash != service.hashSecret(secret) {
		t.Fatal("hash mismatch")
	}
	if displayPrefix(keyID) == "" {
		t.Fatal("empty display prefix")
	}
}

func TestParseTokenRejectsMalformed(t *testing.T) {
	for _, token := range []string{"", "mnk_live_x_y", "bearer", "mnk_test_deadbeef_deadbeef", "mnk_live_zzzz_zzzz"} {
		if _, _, err := parseToken(token); err == nil {
			t.Fatalf("expected %q to be rejected", token)
		}
	}
}

func TestCIDRAllowed(t *testing.T) {
	if !cidrAllowed("203.0.113.10", nil) {
		t.Fatal("empty CIDR list should allow")
	}
	if !cidrAllowed("203.0.113.10", []string{"203.0.113.0/24"}) {
		t.Fatal("matching CIDR should allow")
	}
	if cidrAllowed("198.51.100.10", []string{"203.0.113.0/24"}) {
		t.Fatal("non-matching CIDR should deny")
	}
	if cidrAllowed("not-an-ip", []string{"203.0.113.0/24"}) {
		t.Fatal("invalid IP should be denied when a list exists")
	}
}

func TestValidateCreate(t *testing.T) {
	valid := CreateInput{Name: "key", Scopes: []string{"tools:read"}, RateLimit: 60, UserID: ptr("user")}
	if err := validateCreate(valid); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	badScope := valid
	badScope.Scopes = []string{"runs:execute"}
	if err := validateCreate(badScope); err == nil {
		t.Fatal("expected execute scope to be rejected")
	}
	badCIDR := valid
	badCIDR.AllowedCIDRs = []string{"nope"}
	if err := validateCreate(badCIDR); err == nil {
		t.Fatal("expected invalid CIDR to be rejected")
	}
}

func TestEffectivePermissionsFollowsOwnerRoles(t *testing.T) {
	scopes := []string{"reports:read", "reports:import", "runs:read", "tools:read"}
	effective := EffectivePermissions(scopes, []string{"reports:read", "runs:read"})
	if strings.Join(effective, ",") != "reports:read,runs:read,tools:read" {
		t.Fatalf("unexpected effective permissions: %v", effective)
	}

	none := EffectivePermissions(scopes, nil)
	if strings.Join(none, ",") != "tools:read" {
		t.Fatalf("expected only tools:read without owner permissions, got %v", none)
	}
}

func ptr(value string) *string { return &value }
