package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

// runWithCIWait runs the queue with one issue and a CI probe, and reports
// whether an agent started and what the queue logged.
func runWithCIWait(t *testing.T, limit int, probe func(string) (int, error)) (bool, string) {
	t.Helper()
	cfg := oneAgentConfig(nil)
	cfg.MaxWaitingCI = limit
	var started atomic.Int32
	q := startQueue(t, cfg, queueEnv{
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{openIssue(1, "2026-01-01T00:00:00Z")}, nil
		},
		waitingCI: probe,
		run: func(ctx context.Context, _ string, _ []string) error {
			started.Add(1)
			return nil
		},
	})
	deadline := time.Now().Add(2 * time.Second)
	for started.Load() == 0 && !strings.Contains(q.buf.String(), "ci:") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	q.stop(t)
	return started.Load() > 0, q.buf.String()
}

func TestQueueStartsWithEightCIJobsWaiting(t *testing.T) {
	started, log := runWithCIWait(t, defaultMaxWaitingCI, func(string) (int, error) { return 8, nil })
	if !started {
		t.Fatalf("8 waiting jobs held the queue:\n%s", log)
	}
	if strings.Contains(log, "ci:") {
		t.Fatalf("log mentions ci for 8 jobs:\n%s", log)
	}
}

func TestQueueHoldsWithNineCIJobsWaiting(t *testing.T) {
	started, log := runWithCIWait(t, defaultMaxWaitingCI, func(string) (int, error) { return 9, nil })
	if started {
		t.Fatalf("9 waiting jobs did not hold the queue:\n%s", log)
	}
	if got := strings.Count(log, "ci: 9 jobs waiting for a runner, more than 8: starting no new work"); got != 1 {
		t.Fatalf("want the reason once, got %d:\n%s", got, log)
	}
}

func TestQueueHoldsAndReportsAnUnreadableCIcount(t *testing.T) {
	started, log := runWithCIWait(t, defaultMaxWaitingCI, func(string) (int, error) { return 0, errors.New("HTTP 502") })
	if started {
		t.Fatalf("an unreadable count was treated as zero:\n%s", log)
	}
	if !strings.Contains(log, "ci: cannot count waiting jobs (acme/widgets: HTTP 502): starting no new work") {
		t.Fatalf("log =\n%s", log)
	}
}

func TestQueueConfigMaxWaitingCI(t *testing.T) {
	dir := t.TempDir()
	load := func(body string) (queueConfig, error) {
		p := filepath.Join(dir, "q.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return loadQueueConfig(p)
	}
	cfg, err := load(`{"repos":["acme/widgets"],"agents":[{"command":["true","{prompt}"]}]}`)
	if err != nil || cfg.MaxWaitingCI != 8 {
		t.Fatalf("default = %d, %v; want 8", cfg.MaxWaitingCI, err)
	}
	cfg, err = load(`{"maxWaitingCI":3,"repos":["acme/widgets"],"agents":[{"command":["true","{prompt}"]}]}`)
	if err != nil || cfg.MaxWaitingCI != 3 {
		t.Fatalf("set = %d, %v; want 3", cfg.MaxWaitingCI, err)
	}
	if _, err = load(`{"maxWaitingCI":-1,"repos":["acme/widgets"],"agents":[{"command":["true","{prompt}"]}]}`); err == nil || !strings.Contains(err.Error(), "fix:") {
		t.Fatalf("negative: err = %v", err)
	}
}
