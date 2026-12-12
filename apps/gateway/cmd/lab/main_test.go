package main

import "testing"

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
