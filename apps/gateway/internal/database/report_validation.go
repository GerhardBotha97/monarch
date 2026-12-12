package database

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

var reportSeverities = map[string]bool{
	"critical":      true,
	"high":          true,
	"medium":        true,
	"low":           true,
	"info":          true,
	"informational": true,
}

// ValidateReportContent applies the common Monarch report envelope to imported
// content. It is intentionally structural rather than a full per-tool JSON
// schema: the envelope must be an object, schema_version must be a string and
// match the tool when supplied, and findings must be an array of objects with a
// recognized severity and an identifying field.
func ValidateReportContent(content json.RawMessage, expectedSchema string) error {
	if len(content) == 0 {
		return fmt.Errorf("%w: report content is required", model.ErrInvalid)
	}
	var value any
	if err := json.Unmarshal(content, &value); err != nil {
		return fmt.Errorf("%w: report content must be valid JSON", model.ErrInvalid)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: report content must be a JSON object", model.ErrInvalid)
	}
	if rawSchema, present := object["schema_version"]; present && rawSchema != nil {
		schema, ok := rawSchema.(string)
		if !ok || strings.TrimSpace(schema) == "" {
			return fmt.Errorf("%w: schema_version must be a non-empty string", model.ErrInvalid)
		}
		schema = strings.TrimSpace(schema)
		if expectedSchema != "" && schema != expectedSchema {
			return fmt.Errorf("%w: report schema version %q does not match the tool schema %q", model.ErrInvalid, schema, expectedSchema)
		}
	}
	if rawSummary, present := object["summary"]; present && rawSummary != nil {
		if _, ok := rawSummary.(map[string]any); !ok {
			return fmt.Errorf("%w: summary must be a JSON object", model.ErrInvalid)
		}
	}
	rawFindings, present := object["findings"]
	if !present || rawFindings == nil {
		return nil
	}
	findings, ok := rawFindings.([]any)
	if !ok {
		return fmt.Errorf("%w: findings must be a JSON array", model.ErrInvalid)
	}
	for index, raw := range findings {
		finding, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%w: findings[%d] must be a JSON object", model.ErrInvalid, index)
		}
		rawSeverity, present := finding["severity"]
		if !present {
			return fmt.Errorf("%w: findings[%d].severity is required", model.ErrInvalid, index)
		}
		severity, ok := rawSeverity.(string)
		if !ok || !reportSeverities[strings.ToLower(strings.TrimSpace(severity))] {
			return fmt.Errorf("%w: findings[%d].severity is not a recognized severity", model.ErrInvalid, index)
		}
		if !hasFindingIdentifier(finding) {
			return fmt.Errorf("%w: findings[%d] must have a title, name or id", model.ErrInvalid, index)
		}
	}
	return nil
}

func hasFindingIdentifier(finding map[string]any) bool {
	for _, key := range []string{"title", "name", "id"} {
		value, ok := finding[key]
		if !ok {
			continue
		}
		text, ok := value.(string)
		if ok && strings.TrimSpace(text) != "" {
			return true
		}
	}
	return false
}
