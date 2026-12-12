package database

import (
	"encoding/json"
	"testing"
)

func TestValidateReportContent(t *testing.T) {
	tests := []struct {
		name      string
		content   string
		schema    string
		wantError bool
	}{
		{
			name:    "valid report",
			content: `{"schema_version":"1.0","summary":{"severity":"informational"},"findings":[{"id":"A","title":"Example","severity":"high"}]}`,
			schema:  "1.0",
		},
		{
			name:    "no findings is valid",
			content: `{"schema_version":"1.0","summary":{}}`,
			schema:  "1.0",
		},
		{
			name:      "top level array rejected",
			content:   `[]`,
			wantError: true,
		},
		{
			name:      "findings not an array rejected",
			content:   `{"findings":{"id":"A"}}`,
			wantError: true,
		},
		{
			name:      "missing severity rejected",
			content:   `{"findings":[{"id":"A","title":"Example"}]}`,
			wantError: true,
		},
		{
			name:      "unknown severity rejected",
			content:   `{"findings":[{"id":"A","title":"Example","severity":"urgent"}]}`,
			wantError: true,
		},
		{
			name:      "missing identifier rejected",
			content:   `{"findings":[{"severity":"high"}]}`,
			wantError: true,
		},
		{
			name:      "schema mismatch rejected",
			content:   `{"schema_version":"2.0","findings":[]}`,
			schema:    "1.0",
			wantError: true,
		},
		{
			name:      "schema version wrong type rejected",
			content:   `{"schema_version":1,"findings":[]}`,
			wantError: true,
		},
		{
			name:      "summary wrong type rejected",
			content:   `{"summary":[]}`,
			wantError: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateReportContent(json.RawMessage(test.content), test.schema)
			if test.wantError && err == nil {
				t.Fatal("expected validation error")
			}
			if !test.wantError && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}
