package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

type strixFinding struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Severity  string   `json:"severity"`
	CVSS      *float64 `json:"cvss"`
	Endpoint  string   `json:"endpoint"`
	Method    string   `json:"method"`
	Timestamp string   `json:"timestamp"`
}

type findingsSummary struct {
	RunID     string         `json:"run_id"`
	Status    string         `json:"status"`
	Mode      string         `json:"mode"`
	CreatedAt string         `json:"created_at"`
	Counts    map[string]int `json:"counts"`
	Total     int            `json:"total"`
	Findings  []strixFinding `json:"findings"`
}

type runFindings struct {
	status   runStatus
	findings []strixFinding
}

// latestFindings returns a compact summary of the most recent Strix run that
// has findings, so dashboards can poll it without pulling every run payload.
func (c *controller) latestFindings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	output, err := c.dockerOutput(ctx, "ps", "-a", "--filter", "label=monarch.lab.tool=strix", "--format", "{{.Names}}")
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}
	candidates := []runFindings{}
	for _, name := range strings.Split(strings.TrimSpace(output), "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		status := c.inspect(ctx, strings.TrimPrefix(name, "monarch-lab-strix-"))
		if status.ID == "" {
			continue
		}
		findings := []strixFinding{}
		if len(status.Findings) > 0 {
			_ = json.Unmarshal(status.Findings, &findings)
			for i := range findings {
				findings[i].Severity = normalizeSeverity(findings[i].Severity)
			}
		}
		candidates = append(candidates, runFindings{status: status, findings: findings})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].status.CreatedAt > candidates[j].status.CreatedAt
	})

	var chosen *runFindings
	for i := range candidates {
		if len(candidates[i].findings) > 0 {
			chosen = &candidates[i]
			break
		}
	}
	if chosen == nil && len(candidates) > 0 {
		chosen = &candidates[0]
	}

	summary := findingsSummary{
		Counts:   map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0, "unknown": 0},
		Findings: []strixFinding{},
	}
	if chosen != nil {
		summary.RunID = chosen.status.ID
		summary.Status = chosen.status.Status
		summary.Mode = chosen.status.Mode
		summary.CreatedAt = chosen.status.CreatedAt
		summary.Findings = chosen.findings
	}
	sort.SliceStable(summary.Findings, func(i, j int) bool {
		left, right := summary.Findings[i], summary.Findings[j]
		if severityRank(left.Severity) != severityRank(right.Severity) {
			return severityRank(left.Severity) < severityRank(right.Severity)
		}
		leftScore, rightScore := -1.0, -1.0
		if left.CVSS != nil {
			leftScore = *left.CVSS
		}
		if right.CVSS != nil {
			rightScore = *right.CVSS
		}
		if leftScore != rightScore {
			return leftScore > rightScore
		}
		return left.ID < right.ID
	})
	for _, finding := range summary.Findings {
		summary.Counts[normalizeSeverity(finding.Severity)]++
	}
	summary.Total = len(summary.Findings)
	const maxSummaryFindings = 50
	if len(summary.Findings) > maxSummaryFindings {
		summary.Findings = summary.Findings[:maxSummaryFindings]
	}
	writeJSON(w, http.StatusOK, summary)
}

func normalizeSeverity(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "critical":
		return "critical"
	case "high":
		return "high"
	case "medium":
		return "medium"
	case "low":
		return "low"
	default:
		return "unknown"
	}
}

func severityRank(severity string) int {
	switch normalizeSeverity(severity) {
	case "critical":
		return 0
	case "high":
		return 1
	case "medium":
		return 2
	case "low":
		return 3
	default:
		return 4
	}
}
