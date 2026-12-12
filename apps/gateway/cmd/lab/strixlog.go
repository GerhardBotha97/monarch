package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	strixLogReplayLines = 200
	strixLogReplayBytes = 1 << 20
)

var strixLogPattern = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}) (\d{2}:\d{2}:\d{2})\.\d+ (DEBUG|INFO|WARNING|WARN|ERROR)\s+(\S+) - (.+)$`)

// strixLogPath locates the detailed log Strix writes inside its run directory.
func (c *controller) strixLogPath(id string) string {
	var found string
	_ = filepath.WalkDir(filepath.Join(c.runsDir, id), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() && entry.Name() == "strix.log" {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func (c *controller) waitForStrixLog(ctx context.Context, id string) string {
	deadline := time.Now().Add(20 * time.Second)
	for {
		if path := c.strixLogPath(id); path != "" {
			return path
		}
		if time.Now().After(deadline) {
			return ""
		}
		select {
		case <-ctx.Done():
			return ""
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// followStrixLog replays the recent filtered history and then tails new lines.
// It returns when the run container stops writing and is no longer running, or
// when the client disconnects.
func (c *controller) followStrixLog(ctx context.Context, id, path string, emit func(string)) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()

	if info, err := file.Stat(); err == nil {
		offset := info.Size() - strixLogReplayBytes
		if offset < 0 {
			offset = 0
		}
		if _, err := file.Seek(offset, io.SeekStart); err == nil {
			replay := make([]string, 0, strixLogReplayLines)
			scanner := bufio.NewScanner(file)
			scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
			first := offset > 0
			for scanner.Scan() {
				line := scanner.Text()
				if first {
					first = false // seek can land mid-line
					continue
				}
				if formatted, ok := formatStrixLogLine(line); ok {
					replay = append(replay, formatted)
					if len(replay) > strixLogReplayLines {
						replay = replay[1:]
					}
				}
			}
			for _, line := range replay {
				emit(line)
			}
		}
	}
	if _, err := file.Seek(0, io.SeekEnd); err != nil {
		return
	}

	reader := bufio.NewReader(file)
	var partial string
	idleSince := time.Now()
	running := true
	lastCheck := time.Now()
	for {
		chunk, err := reader.ReadString('\n')
		if chunk != "" {
			partial += chunk
			for {
				index := strings.IndexByte(partial, '\n')
				if index < 0 {
					break
				}
				line := strings.TrimRight(partial[:index], "\r")
				partial = partial[index+1:]
				if formatted, ok := formatStrixLogLine(line); ok {
					emit(formatted)
				}
				idleSince = time.Now()
			}
		}
		if err == nil {
			continue
		}
		if err != io.EOF {
			return
		}
		if time.Since(lastCheck) >= 2*time.Second {
			running = c.containerRunning(ctx, id)
			lastCheck = time.Now()
		}
		if !running && time.Since(idleSince) >= 750*time.Millisecond {
			if partial != "" {
				if formatted, ok := formatStrixLogLine(partial); ok {
					emit(formatted)
				}
			}
			return
		}
		if running && time.Since(idleSince) >= 30*time.Second {
			emit(fmt.Sprintf("[%s] Waiting for the next Strix event (LLM call in progress)…", time.Now().UTC().Format("15:04:05")))
			idleSince = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func (c *controller) containerRunning(ctx context.Context, id string) bool {
	checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	output, err := c.dockerOutput(checkCtx, "inspect", "--format", "{{.State.Running}}", containerName(id))
	return err == nil && strings.TrimSpace(output) == "true"
}

// formatStrixLogLine turns Strix's Python log into concise console lines and
// drops the repetitive DEBUG traffic that would otherwise drown the stream.
func formatStrixLogLine(line string) (string, bool) {
	match := strixLogPattern.FindStringSubmatch(strings.TrimSpace(line))
	if len(match) != 6 {
		return "", false
	}
	clock, level, message := match[2], match[3], match[5]

	if strings.Contains(message, "llm_request route=") {
		return formatStrixLLMRequest(clock, message), true
	}
	if level == "DEBUG" {
		switch {
		case strings.Contains(message, "Starting turn "):
			return formatStrixTurn(clock, message), true
		case strings.Contains(message, "Invoking tool "):
			tool := message[strings.Index(message, "Invoking tool ")+len("Invoking tool "):]
			return fmt.Sprintf("[%s] Tool %s", clock, strings.TrimSpace(tool)), true
		case strings.Contains(message, "Turn ") && strings.Contains(message, " complete"):
			return "", false
		case strings.HasPrefix(message, "openai.agents: Tracing is disabled"),
			strings.HasPrefix(message, "openai.agents: Processing output item"),
			strings.HasPrefix(message, "openai.agents: No conversation_id"),
			strings.HasPrefix(message, "openai.agents: Calling LLM"):
			return "", false
		default:
			return "", false
		}
	}

	switch {
	case strings.HasPrefix(message, "strix.report.usage:"):
		return "", false
	case strings.HasPrefix(message, "strix.config.models: OpenAI API route"):
		return "", false
	case strings.HasPrefix(message, "strix.report.state: Essential scan data saved"):
		return "", false
	case strings.HasPrefix(message, "strix.report.coverage: Saved coverage record"):
		return "", false
	case strings.HasPrefix(message, "strix.report.writer: Updated vulnerability index"):
		return "", false
	case strings.HasPrefix(message, "strix.report.sarif:"):
		return "", false
	case strings.HasPrefix(message, "strix.skills: Loaded skill"),
		strings.HasPrefix(message, "strix.skills: load_skills:"):
		return "", false
	case strings.HasPrefix(message, "strix.report.state: Added vulnerability report"):
		return formatStrixMessage(clock, level, strings.TrimSpace(strings.TrimPrefix(message, "strix.report.state:")), "Findings"), true
	}
	return formatStrixMessage(clock, level, message, ""), true
}

func formatStrixMessage(clock, level, message, label string) string {
	if label == "" {
		for prefix, name := range map[string]string{
			"strix.core.agents:":              "Agent",
			"strix.core.engine:":              "Engine",
			"strix.agents.factory:":           "Agent",
			"strix.tools.agents_graph.tools:": "Agent",
			"strix.report.coverage:":          "Coverage",
			"strix.report.state:":             "State",
			"strix.report.writer:":            "Findings",
			"strix.report.dedupe:":            "Findings",
			"strix.tools.reporting.tool:":     "Findings",
			"strix.tools.coverage.tools:":     "Coverage",
			"strix.report.sarif:":             "Findings",
		} {
			if strings.HasPrefix(message, prefix) {
				label = name
				message = strings.TrimSpace(strings.TrimPrefix(message, prefix))
				message = strings.TrimPrefix(message, "Coverage recorded: ")
				break
			}
		}
	}
	if label != "" {
		message = label + ": " + message
	}
	if level != "INFO" {
		message = level + " " + message
	}
	return fmt.Sprintf("[%s] %s", clock, message)
}

func formatStrixTurn(clock, message string) string {
	turn := ""
	if index := strings.Index(message, "Starting turn "); index >= 0 {
		rest := message[index+len("Starting turn "):]
		if comma := strings.IndexByte(rest, ','); comma > 0 {
			turn = rest[:comma]
		}
	}
	agent := ""
	if index := strings.Index(message, "current_agent="); index >= 0 {
		agent = strings.TrimSpace(message[index+len("current_agent="):])
	}
	if agent == "" {
		agent = "Strix"
	}
	if turn == "" {
		return fmt.Sprintf("[%s] Agent %s", clock, agent)
	}
	return fmt.Sprintf("[%s] Agent %s · turn %s", clock, agent, turn)
}

func formatStrixLLMRequest(clock, message string) string {
	fields := strings.Fields(message)
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		if index := strings.IndexByte(field, '='); index > 0 {
			values[field[:index]] = field[index+1:]
		}
	}
	outcome := values["outcome"]
	if outcome == "" {
		outcome = "unknown"
	}
	status := values["status"]
	if status == "" {
		status = "-"
	}
	parts := []string{fmt.Sprintf("[%s] LLM %s status=%s", clock, outcome, status)}
	if duration := values["duration_ms"]; duration != "" && duration != "-" {
		if ms, err := strconv.Atoi(duration); err == nil {
			parts = append(parts, fmt.Sprintf("%.1fs", float64(ms)/1000))
		}
	}
	if in := values["in"]; in != "" && in != "-" {
		parts = append(parts, "in "+compactCount(in))
	}
	if out := values["out"]; out != "" && out != "-" {
		parts = append(parts, "out "+compactCount(out))
	}
	if cached := values["cached"]; cached != "" && cached != "-" {
		parts = append(parts, "cached "+compactCount(cached))
	}
	if outcome != "success" {
		detail := ""
		if index := strings.Index(message, " error="); index >= 0 {
			detail = strings.TrimSpace(message[index+len(" error="):])
		}
		if detail == "" && values["upstream_error"] != "-" {
			detail = values["upstream_error"]
		}
		if detail != "" {
			if len(detail) > 160 {
				detail = detail[:157] + "..."
			}
			parts = append(parts, detail)
		}
	}
	return strings.Join(parts, " · ")
}

func compactCount(raw string) string {
	value, err := strconv.Atoi(raw)
	if err != nil {
		return raw
	}
	switch {
	case value >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(value)/1_000_000)
	case value >= 1_000:
		return fmt.Sprintf("%.1fk", float64(value)/1_000)
	default:
		return strconv.Itoa(value)
	}
}
