package main

import (
	"context"
	"strings"
	"time"
)

const (
	strixSandboxRunLabel  = "strix-run-id"
	strixSandboxTypeLabel = "strix-run-type"
	strixSandboxType      = "monarch-lab"
)

// cleanupSandboxes removes the sandbox containers created by one Strix run.
// Sandboxes are labelled by Strix from STRIX_RUN_ID/STRIX_RUN_TYPE.
func (c *controller) cleanupSandboxes(ctx context.Context, runID string) {
	output, err := c.dockerOutput(ctx, "ps", "-aq", "--filter", "label="+strixSandboxRunLabel+"="+runID)
	if err != nil {
		return
	}
	ids := strings.Fields(output)
	if len(ids) == 0 {
		return
	}
	if output, err := c.dockerOutput(ctx, append([]string{"rm", "-f"}, ids...)...); err != nil {
		c.logger.Warn("cannot remove Strix sandbox containers", "run_id", runID, "error", strings.TrimSpace(output))
		return
	}
	c.logger.Info("removed Strix sandbox containers", "run_id", runID, "count", len(ids))
}

// cleanupSandboxesSoon retries after a cancel so a sandbox that was being
// created concurrently with the parent's kill is still removed.
func (c *controller) cleanupSandboxesSoon(runID string) {
	go func() {
		for attempt := 1; attempt <= 3; attempt++ {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			c.cleanupSandboxes(ctx, runID)
			cancel()
		}
	}()
}

// reapOrphanedSandboxes removes labelled sandboxes whose parent Strix
// container is no longer running. It covers crashes that bypass cancel.
func (c *controller) reapOrphanedSandboxes() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := c.dockerOutput(ctx, "ps", "-aq", "--filter", "label="+strixSandboxTypeLabel+"="+strixSandboxType)
	if err != nil {
		return
	}
	for _, id := range strings.Fields(output) {
		runID, err := c.dockerOutput(ctx, "inspect", "--format", `{{index .Config.Labels "`+strixSandboxRunLabel+`"}}`, id)
		if err != nil {
			continue
		}
		runID = strings.TrimSpace(runID)
		if runID == "" || c.containerRunning(ctx, runID) {
			continue
		}
		c.cleanupSandboxes(ctx, runID)
	}
}

func (c *controller) sandboxReaper() {
	for {
		time.Sleep(5 * time.Minute)
		c.reapOrphanedSandboxes()
	}
}
