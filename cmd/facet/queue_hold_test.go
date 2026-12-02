package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

// A hold raised while a run is going starts nothing and leaves the queue in
// its loop: the heartbeat stays fresh, removing the hold resumes the starts,
// and a hold with no run left ends the queue.
func TestQueueStaysUpUnderAHoldWhileARunIsGoing(t *testing.T) {
	dir := t.TempDir()
	hold := filepath.Join(dir, "hold")
	cfg := oneAgentConfig(nil)
	cfg.Max = 3
	cfg.PerRepo = 3
	cfg.Hold = []string{hold}
	cfg.Heartbeat = filepath.Join(dir, "heartbeat.json")
	var listed atomic.Int32
	listed.Store(1)
	var started atomic.Int32
	release := make(chan struct{})
	q := startQueue(t, cfg, queueEnv{
		list: func(string, string) ([]ghx.Issue, error) {
			all := []ghx.Issue{
				openIssue(1, "2026-01-01T00:00:00Z"),
				openIssue(2, "2026-01-02T00:00:00Z"),
			}
			return all[:listed.Load()], nil
		},
		run: func(ctx context.Context, _ string, _ []string) error {
			started.Add(1)
			select {
			case <-release:
			case <-ctx.Done():
			}
			return nil
		},
	})
	waitFor(t, "the first run", func() bool { return started.Load() == 1 })
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	listed.Store(2)
	waitFor(t, "the hold to be seen", func() bool {
		return strings.Contains(q.buf.String(), "starting nothing while 1 run(s) finish")
	})
	beat := func() time.Time {
		hb, found, err := readHeartbeatFile(cfg.Heartbeat)
		if err != nil || !found {
			t.Fatalf("heartbeat: found %v, %v", found, err)
		}
		return hb.At
	}
	first := beat()
	waitFor(t, "a newer heartbeat under the hold", func() bool { return beat().After(first) })
	if got := started.Load(); got != 1 {
		t.Fatalf("%d runs started under the hold", got)
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a start after the hold is removed", func() bool { return started.Load() == 2 })
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	close(release)
	select {
	case err := <-q.errCh:
		if err != nil {
			t.Fatal(err)
		}
		q.errCh <- nil
	case <-time.After(5 * time.Second):
		t.Fatal("the held queue did not stop once its runs ended")
	}
}

// An agent that runs git or gh in a pseudo-terminal must not end up waiting in
// a pager, whatever pager the queue itself inherited.
func TestQueueRunsGetNoPager(t *testing.T) {
	for _, name := range []string{"PAGER", "GH_PAGER", "GIT_PAGER"} {
		t.Setenv(name, "less")
	}
	log := filepath.Join(t.TempDir(), "log")
	env := writeExe(t, "env", "#!/bin/sh\nprintf '%s %s %s\\n' \"$PAGER\" \"$GH_PAGER\" \"$GIT_PAGER\" >> \"$1\"\n")
	r := &queueRunner{}
	if err := r.runAgent(context.Background(), "", []string{env, log}, nil); err != nil {
		t.Fatal(err)
	}
	if got := readLines(t, log); !slices.Equal(got, []string{"cat cat cat"}) {
		t.Fatalf("pagers = %q", got)
	}
}
