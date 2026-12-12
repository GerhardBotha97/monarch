package lab

import (
	"strings"
	"testing"
)

func TestTargetPolicyDefaultAndPrefix(t *testing.T) {
	policy, err := NewTargetPolicy([]string{"http://juice-shop:3000", "https://app.example.com/api/"})
	if err != nil {
		t.Fatal(err)
	}
	if policy.Default() != "http://juice-shop:3000" {
		t.Fatalf("unexpected default %q", policy.Default())
	}
	if got, err := policy.Validate(""); err != nil || got != "http://juice-shop:3000" {
		t.Fatalf("empty target: %q %v", got, err)
	}
	if got, err := policy.Validate("https://APP.example.com:443/api/v1/users"); err != nil || got != "https://app.example.com/api/v1/users" {
		t.Fatalf("prefix target: %q %v", got, err)
	}
	if _, err := policy.Validate("https://app.example.com/other"); err == nil {
		t.Fatal("expected unlisted path to be rejected")
	}
	if _, err := policy.Validate("https://evil.example.com"); err == nil {
		t.Fatal("expected unlisted host to be rejected")
	}
}

func TestTargetPolicyRejectsUnsafeURLs(t *testing.T) {
	policy, err := NewTargetPolicy([]string{"http://juice-shop:3000"})
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"ftp://juice-shop:3000",
		"http://user:pass@juice-shop:3000",
		"http://juice-shop:3000/?next=http://evil",
		"http://juice-shop:3000/#fragment",
		"http://juice-shop:4000",
		"http://other:3000",
	} {
		if _, err := policy.Validate(target); err == nil {
			t.Fatalf("expected %q to be rejected", target)
		}
	}
}

func TestTargetPolicyRequiresAnEntry(t *testing.T) {
	if _, err := NewTargetPolicy([]string{"", "  "}); err == nil {
		t.Fatal("expected empty policy to fail closed")
	}
	if strings.TrimSpace(ScopeForTarget("https://app.example.com")["value"]) != "app.example.com" {
		t.Fatal("expected hostname scope")
	}
	if ScopeForTarget("http://203.0.113.10:8080")["value"] != "203.0.113.10/32" {
		t.Fatal("expected IPv4 host scope")
	}
}

func TestNormalizeTarget(t *testing.T) {
	got, err := NormalizeTarget("HTTP://Juice-Shop:3000/")
	if err != nil {
		t.Fatal(err)
	}
	if got != "http://juice-shop:3000" {
		t.Fatalf("normalized target = %q", got)
	}
	if _, err := NormalizeTarget("file:///etc/passwd"); err == nil {
		t.Fatal("expected non-http target to be rejected")
	}
}
