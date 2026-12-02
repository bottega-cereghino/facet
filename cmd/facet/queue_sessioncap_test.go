package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/claudex"
	"github.com/bottega-cereghino/facet/internal/ghx"
)

func writeTranscript(t *testing.T, dir string, tokens int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","message":{"content":[{"type":"text","text":"opened the parser, tests unfinished"}],` +
		`"usage":{"input_tokens":10,"cache_read_input_tokens":` + itoa(tokens) + `,"cache_creation_input_tokens":5}}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(`{"type":"user"}`+"\n"+line), 0o644); err != nil {
		t.Fatal(err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestContextOfSumsInputAndCacheTokens(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, 299985)
	got, err := claudex.ContextOf(dir, time.Now().Add(-time.Hour))
	if err != nil || got != 300000 {
		t.Fatalf("contextOf = %d, %v; want 300000", got, err)
	}
	// A transcript older than the run is another run's.
	got, err = claudex.ContextOf(dir, time.Now().Add(time.Hour))
	if err != nil || got != 0 {
		t.Fatalf("old transcript counted: %d, %v", got, err)
	}
}

func capRun(t *testing.T, tokens int) (log, notified string, comments *[]string, stop func()) {
	t.Helper()
	projects := t.TempDir()
	log = filepath.Join(t.TempDir(), "log")
	notified = filepath.Join(t.TempDir(), "notify")
	cfg := oneAgentConfig([]string{"acme/widgets"})
	cfg.Agents = []queueAgent{{Command: []string{writeExe(t, "agent", `#!/bin/sh
printf 'start\n' >> "$1"
d="$2/$(pwd -P | sed 's/[^A-Za-z0-9]/-/g')"
mkdir -p "$d"
printf '{"type":"assistant","message":{"content":[{"type":"text","text":"opened the parser, tests unfinished"}],"usage":{"input_tokens":10,"cache_read_input_tokens":`+itoa(tokens)+`,"cache_creation_input_tokens":5}}}\n' > "$d/s.jsonl"
sleep 30
`), log, projects}}}
	cfg.Wait = time.Hour
	cfg.SessionCap = &queueSessionCap{Limit: 300000, Projects: projects, Interval: 20 * time.Millisecond,
		Notify: []string{appendScript(t), notified, "{repo}#{number} {context}"}}
	var mu sync.Mutex
	got := []string{}
	env := queueEnv{
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{openIssue(1, "2026-01-01T00:00:00Z")}, nil
		},
		prs: staticPRs(),
		comment: func(_ string, _ int, body string) error {
			mu.Lock()
			got = append(got, body)
			mu.Unlock()
			return nil
		},
	}
	s := startQueue(t, cfg, env)
	comments = &got
	return log, notified, comments, func() { s.stop(t) }
}

func TestQueueEndsARunPastTheSessionCap(t *testing.T) {
	log, notified, comments, stop := capRun(t, 300000)
	waitFor(t, "the notify", func() bool { return len(readLines(t, notified)) >= 1 })
	stop()
	if got := readLines(t, notified); got[0] != "acme/widgets#1 300015" {
		t.Fatalf("notify = %q", got)
	}
	if len(readLines(t, log)) != 1 {
		t.Fatalf("starts = %q", readLines(t, log))
	}
	if len(*comments) != 1 || !strings.Contains((*comments)[0], "300015 tokens") || !strings.Contains((*comments)[0], "tests unfinished") {
		t.Fatalf("comments = %q", *comments)
	}
}

func TestQueueLeavesARunUnderTheSessionCap(t *testing.T) {
	log, notified, comments, stop := capRun(t, 100000)
	waitFor(t, "the start", func() bool { return len(readLines(t, log)) >= 1 })
	time.Sleep(300 * time.Millisecond)
	stop()
	if len(readLines(t, notified)) != 0 || len(*comments) != 0 {
		t.Fatalf("an agent under the cap was ended: %q %q", readLines(t, notified), *comments)
	}
}

func TestNormalizeSessionCapRefusesBadValues(t *testing.T) {
	zero := 0
	if _, err := normalizeSessionCap(&queueSessionCapFile{Limit: &zero}); err == nil {
		t.Fatal("limit 0 accepted")
	}
	if _, err := normalizeSessionCap(&queueSessionCapFile{Interval: "soon"}); err == nil {
		t.Fatal("bad interval accepted")
	}
	c, err := normalizeSessionCap(&queueSessionCapFile{Projects: "/p"})
	if err != nil || c.Limit != 300000 || c.Projects != "/p" {
		t.Fatalf("defaults = %+v, %v", c, err)
	}
	if c, err := normalizeSessionCap(nil); c != nil || err != nil {
		t.Fatal("nil block must stay nil")
	}
}
