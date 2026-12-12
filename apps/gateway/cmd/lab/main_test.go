package main

import (
	"testing"

	labpkg "github.com/monarch-security/monarch/apps/gateway/internal/lab"
)

func TestPolicyForRequestTargets(t *testing.T) {
	base, err := labpkg.NewTargetPolicy([]string{"http://juice-shop:3000"})
	if err != nil {
		t.Fatal(err)
	}
	controller := &controller{targetPolicy: base}

	requestPolicy, err := controller.policyFor([]string{"https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := requestPolicy.Validate("https://example.com"); err != nil {
		t.Fatalf("request target rejected: %v", err)
	}
	if _, err := requestPolicy.Validate("http://juice-shop:3000"); err == nil {
		t.Fatal("request policy should not include the controller fallback")
	}

	fallbackPolicy, err := controller.policyFor(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fallbackPolicy.Validate("http://juice-shop:3000"); err != nil {
		t.Fatalf("fallback target rejected: %v", err)
	}
}

func TestStrixModel(t *testing.T) {
	cases := map[string]string{
		"":                      "",
		"deepseek-v4.1-flash":   "openai/deepseek-v4.1-flash",
		"openai/deepseek-v4.1":  "openai/deepseek-v4.1",
		"anthropic/claude-opus": "anthropic/claude-opus",
	}
	for input, want := range cases {
		if got := strixModel(input); got != want {
			t.Errorf("strixModel(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestArtexModel(t *testing.T) {
	cases := []struct {
		input    string
		provider string
		model    string
	}{
		{"deepseek-v4.1-flash", "openai", "deepseek-v4.1-flash"},
		{"openai/deepseek-v4.1-flash", "openai", "deepseek-v4.1-flash"},
		{"anthropic/claude-opus", "anthropic", "claude-opus"},
		{"ollama/llama3.2", "ollama", "llama3.2"},
	}
	for _, tc := range cases {
		provider, model := artexModel(tc.input)
		if provider != tc.provider || model != tc.model {
			t.Errorf("artexModel(%q) = (%q, %q), want (%q, %q)", tc.input, provider, model, tc.provider, tc.model)
		}
	}
}

func TestDefaultMaxTurns(t *testing.T) {
	cases := map[string]int{"quick": 150, "standard": 300, "deep": 500, "unknown": 150}
	for mode, want := range cases {
		if got := defaultMaxTurns(mode); got != want {
			t.Errorf("defaultMaxTurns(%q) = %d, want %d", mode, got, want)
		}
	}
}

func TestNormalizeSkills(t *testing.T) {
	got, err := normalizeSkills([]string{"idor", " xss ", "idor", "auth/jwt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "idor" || got[1] != "xss" || got[2] != "auth/jwt" {
		t.Fatalf("unexpected skills: %#v", got)
	}
	if _, err := normalizeSkills([]string{"bad skill"}); err == nil {
		t.Fatal("invalid skill accepted")
	}
}
