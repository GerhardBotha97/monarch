package api

import (
	"encoding/json"
	"testing"

	"github.com/monarch-security/monarch/apps/gateway/internal/lab"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

func TestLabRunOutcome(t *testing.T) {
	cases := []struct {
		name   string
		run    lab.Run
		status string
		reason string
	}{
		{"success", lab.Run{Status: "exited", ExitCode: 0}, "completed", "lab_completed"},
		{"findings threshold", lab.Run{Status: "exited", ExitCode: 2}, "completed", "lab_completed"},
		{"cancelled", lab.Run{Status: "exited", ExitCode: 137, Cancelled: true}, "cancelled", "lab_cancelled"},
		{"failure", lab.Run{Status: "exited", ExitCode: 1}, "failed", "lab_exit_1"},
		{"dead", lab.Run{Status: "dead"}, "failed", "lab_container_dead"},
		{"running", lab.Run{Status: "running"}, "", ""},
		{"created", lab.Run{Status: "created"}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, reason := labRunOutcome(tc.run)
			if status != tc.status || reason != tc.reason {
				t.Fatalf("got (%q, %q), want (%q, %q)", status, reason, tc.status, tc.reason)
			}
		})
	}
}

func TestLabRunIDFromMetadata(t *testing.T) {
	cases := map[string]string{
		`{"lab_run_id":"abc123","mode":"quick"}`: "abc123",
		`{"mode":"quick"}`:                       "",
		`{}`:                                     "",
	}
	for raw, want := range cases {
		got := labRunIDFromMetadata(model.Run{Metadata: json.RawMessage(raw)})
		if got != want {
			t.Errorf("labRunIDFromMetadata(%s) = %q, want %q", raw, got, want)
		}
	}
}

func TestArtexOutcome(t *testing.T) {
	cases := []struct {
		status string
		want   string
		reason string
	}{
		{"done", "completed", "artex_completed"},
		{"failed", "failed", "artex_failed"},
		{"timeout", "failed", "artex_timeout"},
		{"running", "", ""},
		{"paused", "", ""},
		{"created", "", ""},
	}
	for _, tc := range cases {
		status, reason := artexOutcome(lab.ArtexRun{Status: tc.status})
		if status != tc.want || reason != tc.reason {
			t.Errorf("artexOutcome(%q) = (%q, %q), want (%q, %q)", tc.status, status, reason, tc.want, tc.reason)
		}
	}
}

func TestArtexFindingTotal(t *testing.T) {
	if got := artexFindingTotal(map[string]any{"high": float64(2), "low": 1, "critical": float64(0)}); got != 3 {
		t.Fatalf("artexFindingTotal = %d, want 3", got)
	}
}

func TestArtexTaskID(t *testing.T) {
	cases := map[string]string{
		`"42"`: "42",
		`42`:   "42",
	}
	for raw, want := range cases {
		if got := artexTaskID(lab.ArtexRun{ID: json.RawMessage(raw)}); got != want {
			t.Errorf("artexTaskID(%s) = %q, want %q", raw, got, want)
		}
	}
}
