package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

func shortStopGrace(t *testing.T) {
	t.Helper()
	old := queueStopGrace
	queueStopGrace = 300 * time.Millisecond
	t.Cleanup(func() { queueStopGrace = old })
}

// A child that ignores SIGTERM must die with the group when the grace ends,
// not only the group leader.
func TestRunArgvKillsTheWholeGroupAfterTheGrace(t *testing.T) {
	shortStopGrace(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child")
	script := writeExe(t, "stubborn", "#!/bin/sh\ntrap '' TERM\nsleep 60 &\necho $! > \"$1.tmp\"\nmv \"$1.tmp\" \"$1\"\nwait\n")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runArgv(ctx, "", []string{script, pidFile}) }()
	waitFor(t, "the child", func() bool { _, err := os.Stat(pidFile); return err == nil })
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatalf("pid %q: %v", b, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("runArgv did not return after the stop")
	}
	waitFor(t, "the child that ignores SIGTERM to end", func() bool { return syscall.Kill(pid, 0) != nil })
}

// A stop is no failed try, and the record of the stopped agent stays, so a
// restart sees the run and decides from the group whether it is alive.
func TestQueueStopIsNoFailedTryAndKeepsTheActiveRecord(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	cfg := fixQueue(t, log)
	cfg.Agents = []queueAgent{{Command: []string{blockScript(t), log, "start {number}"}}}
	s := startQueue(t, cfg, queueEnv{
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{openIssue(5, "2026-01-01T00:00:00Z")}, nil
		},
		prs: staticPRs(),
	})
	waitFor(t, "the agent", func() bool { return len(readLines(t, log)) >= 1 })
	waitFor(t, "the active record", func() bool {
		st, err := loadQueueState(cfg.State)
		return err == nil && st.Active["acme/widgets#5"] > 0
	})
	s.stop(t)
	out := s.buf.String()
	if strings.Contains(out, "agent exited:") {
		t.Fatalf("a stop was logged as a failed agent:\n%s", out)
	}
	if !strings.Contains(out, "stopped with the queue") {
		t.Fatalf("the stop was not logged as a stop:\n%s", out)
	}
	st, err := loadQueueState(cfg.State)
	if err != nil {
		t.Fatal(err)
	}
	if st.Active["acme/widgets#5"] == 0 {
		t.Fatal("the active record was cleared by a stop")
	}
}

// A gate that hangs is stopped after queueCommandTimeout, and the queue goes on.
func TestQueueGateThatHangsIsStopped(t *testing.T) {
	old := queueCommandTimeout
	queueCommandTimeout = 300 * time.Millisecond
	t.Cleanup(func() { queueCommandTimeout = old })
	dir := t.TempDir()
	runs := filepath.Join(dir, "runs")
	cfg := oneAgentConfig([]string{"acme/widgets"})
	cfg.Gate = []string{writeExe(t, "hang", "#!/bin/sh\necho x >> \"$1\"\nexec sleep 60\n"), runs}
	cfg.Agents = []queueAgent{{Command: []string{appendScript(t), filepath.Join(dir, "out"), "{number}"}}}
	var spawned atomic.Int32
	s := startQueue(t, cfg, queueEnv{
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{openIssue(4, "2026-01-01T00:00:00Z")}, nil
		},
		spawn: func(string, int) (string, error) {
			spawned.Add(1)
			return os.MkdirTemp(dir, "ws")
		},
	})
	waitFor(t, "a second gate run", func() bool { return len(readLines(t, runs)) >= 2 })
	s.stop(t)
	if spawned.Load() != 0 {
		t.Fatalf("spawned %d time(s) behind a gate that never passed", spawned.Load())
	}
}
