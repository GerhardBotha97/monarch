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
