package main

import "testing"

func TestFormatStrixLogLine(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		want   string
		wanted bool
	}{
		{
			name:   "agent turn",
			input:  `2026-12-12 07:59:20.373 DEBUG   juice-shop-3000_e435 - openai.agents: Starting turn 15, current_agent=Auth and JWT Specialist`,
			want:   `[07:59:20] Agent Auth and JWT Specialist · turn 15`,
			wanted: true,
		},
		{
			name:   "llm request",
			input:  `2026-12-12 07:59:26.583 DEBUG   juice-shop-3000_e435 - strix.llm.request_log: llm_request route=openai provider=openai upstream=- upstream_error=- model=openai/deepseek-v4.1-flash host=opencode.ai outcome=success status=200 request_id=- response_id=- stream=1 duration_ms=11508 ttft_ms=2994 req_bytes=326584 res_bytes=3944 finish=- in=83497 out=892 cached=79744 cost=- agent=aab489d9 attempt=0`,
			want:   `[07:59:26] LLM success status=200 · 11.5s · in 83.5k · out 892 · cached 79.7k`,
			wanted: true,
		},
		{
			name:   "tool call",
			input:  `2026-12-12 07:59:27.371 DEBUG   juice-shop-3000_e435 - openai.agents: Invoking tool create_agent`,
			want:   `[07:59:27] Tool create_agent`,
			wanted: true,
		},
		{
			name:   "agent factory",
			input:  `2026-12-12 07:59:27.399 INFO    juice-shop-3000_e435 - strix.agents.factory: Built child agent 'Data Exposure Specialist' (skills=2, tools=45, scan_mode=quick, whitebox=False)`,
			want:   `[07:59:27] Agent: Built child agent 'Data Exposure Specialist' (skills=2, tools=45, scan_mode=quick, whitebox=False)`,
			wanted: true,
		},
		{
			name:   "error",
			input:  `2026-12-12 07:59:27.399 ERROR   juice-shop-3000_e435 - strix.core.engine: provider failed`,
			want:   `[07:59:27] ERROR Engine: provider failed`,
			wanted: true,
		},
		{
			name:   "tracing noise",
			input:  `2026-12-12 07:59:27.399 DEBUG   juice-shop-3000_e435 - openai.agents: Tracing is disabled. Not creating span`,
			wanted: false,
		},
		{
			name:   "coverage noise",
			input:  `2026-12-12 07:59:26.596 INFO    juice-shop-3000_e435 - strix.report.coverage: Saved coverage record to: /runs/x (6 surface(s), 12 gap(s))`,
			wanted: false,
		},
		{
			name:   "empty sarif",
			input:  `2026-12-12 07:59:26.598 INFO    juice-shop-3000_e435 - strix.report.sarif: Wrote SARIF 2.1.0 report: /runs/x (0 results)`,
			wanted: false,
		},
		{
			name:   "sarif findings are noisy",
			input:  `2026-12-12 07:59:26.598 INFO    juice-shop-3000_e435 - strix.report.sarif: Wrote SARIF 2.1.0 report: /runs/x (14 results)`,
			wanted: false,
		},
		{
			name:   "writer index noise",
			input:  `2026-12-12 08:08:02 INFO    juice-shop-3000_e435 - strix.report.writer: Updated vulnerability index: /runs/x/vulnerabilities.csv`,
			wanted: false,
		},
		{
			name:   "added vulnerability",
			input:  `2026-12-12 08:07:59.275 INFO    juice-shop-3000_e435 - strix.report.state: Added vulnerability report: vuln-0014 - Order tracking endpoint discloses any order to unauthenticated callers (IDOR)`,
			want:   `[08:07:59] Findings: Added vulnerability report: vuln-0014 - Order tracking endpoint discloses any order to unauthenticated callers (IDOR)`,
			wanted: true,
		},
		{
			name:   "vulnerability report tool",
			input:  `2026-12-12 08:08:00.650 INFO    juice-shop-3000_e435 - strix.tools.reporting.tool: Vulnerability report created: id=vuln-0014 severity=low cvss=3.7 title=Order tracking endpoint discloses any order to unauthenticated callers (IDOR)`,
			want:   `[08:08:00] Findings: Vulnerability report created: id=vuln-0014 severity=low cvss=3.7 title=Order tracking endpoint discloses any order to unauthenticated callers (IDOR)`,
			wanted: true,
		},
		{
			name:   "llm stream error",
			input:  `2026-12-12 08:10:55.123 WARNING juice-shop-3000_e435 - strix.llm.request_log: llm_request route=openai provider=openai upstream=- upstream_error=- model=openai/deepseek-v4.1-flash host=opencode.ai outcome=error status=- request_id=- response_id=- stream=1 duration_ms=172447 ttft_ms=- req_bytes=496455 res_bytes=- finish=- in=- out=- cached=- cost=- agent=07058599 attempt=0 error=stream_first_event_timeout: attempt cancelled before the reply was consumed`,
			want:   `[08:10:55] LLM error status=- · 172.4s · stream_first_event_timeout: attempt cancelled before the reply was consumed`,
			wanted: true,
		},
		{
			name:   "coverage detail",
			input:  `2026-12-12 08:12:32.000 INFO    juice-shop-3000_e435 - strix.tools.coverage.tools: Coverage recorded: id=11bcc1 outcome=ruled_out surface=PUT /api/Quantitys/{id}`,
			want:   `[08:12:32] Coverage: id=11bcc1 outcome=ruled_out surface=PUT /api/Quantitys/{id}`,
			wanted: true,
		},
		{
			name:   "model route noise",
			input:  `2026-12-12 08:12:29.000 INFO    juice-shop-3000_e435 - strix.config.models: OpenAI API route for openai/deepseek-v4.1-flash: chat_completions`,
			wanted: false,
		},
		{
			name:   "unstructured",
			input:  `Traceback (most recent call last):`,
			wanted: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := formatStrixLogLine(tc.input)
			if ok != tc.wanted {
				t.Fatalf("wanted=%v got=%v line=%q", tc.wanted, ok, got)
			}
			if tc.wanted && got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
