package main

import "testing"

func TestNormalizeSeverity(t *testing.T) {
	cases := map[string]string{
		"CRITICAL": "critical",
		" High ":   "high",
		"medium":   "medium",
		"low":      "low",
		"":         "unknown",
		"info":     "unknown",
	}
	for input, want := range cases {
		if got := normalizeSeverity(input); got != want {
			t.Errorf("normalizeSeverity(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSeverityRank(t *testing.T) {
	order := []string{"critical", "high", "medium", "low", "unknown"}
	for want, severity := range order {
		if got := severityRank(severity); got != want {
			t.Errorf("severityRank(%q) = %d, want %d", severity, got, want)
		}
	}
}
