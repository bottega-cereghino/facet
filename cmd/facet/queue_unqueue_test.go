package main

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

type draftCalls struct {
	mu       sync.Mutex
	drafted  []string
	comments []string
}

func (d *draftCalls) draft(repo string, n int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.drafted = append(d.drafted, queuedIssue{Repo: repo, Issue: ghx.Issue{Number: n}}.key())
	return nil
}

func (d *draftCalls) comment(repo string, n int, body string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.comments = append(d.comments, queuedIssue{Repo: repo, Issue: ghx.Issue{Number: n}}.key()+" "+body)
	return nil
}

func (d *draftCalls) snapshot() ([]string, []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.drafted...), append([]string(nil), d.comments...)
}

// An issue that lost the queue label stops fixes and starts, not a green
// landing: the green pull request merges, the red one becomes a draft with
// one comment and gets no fix run, and nothing is labelled blocked.
func TestQueueLandsAGreenPRWhoseIssueLostTheLabel(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	cfg := fixQueue(t, log)
	seedState(t, cfg.State, []int{1, 2}, nil)
	land := &landCalls{}
	labels := &labelCalls{}
	drafts := &draftCalls{}
	ticks := &countCalls{}
	green := landPR(11, "feature/1-bell", "CLEAN")
	red := redPR(12, "feature/2-horn")
	s := startQueue(t, cfg, land.env(queueEnv{
		list:     func(repo, _ string) ([]ghx.Issue, error) { ticks.add(repo); return nil, nil },
		prs:      staticPRs(green, red),
		addLabel: labels.add,
		draft:    drafts.draft,
		comment:  drafts.comment,
		issue: func(_ string, n int) (*ghx.Issue, error) {
			return &ghx.Issue{Number: n, State: "OPEN"}, nil
		},
	}))
	waitFor(t, "five rounds", func() bool { return ticks.get("acme/widgets") >= 5 })
	s.stop(t)
	merged := false
	for _, c := range land.list() {
		if strings.HasPrefix(c, "merge acme/widgets#11 ") {
			merged = true
		}
		if strings.Contains(c, "#12") {
			t.Errorf("acted on the red pull request: %q", c)
		}
	}
	if !merged {
		t.Errorf("the green pull request did not land: %q\n%s", land.list(), s.buf.String())
	}
	if got := readLines(t, log); len(got) != 0 || len(labels.list()) != 0 {
		t.Errorf("runs %q, labels %q", got, labels.list())
	}
	drafted, comments := drafts.snapshot()
	if len(drafted) != 1 || drafted[0] != "acme/widgets#12" {
		t.Errorf("drafted %q, want only #12", drafted)
	}
	if len(comments) != 1 || !strings.Contains(comments[0], "acme/widgets#12 ") || !strings.Contains(comments[0], "next") {
		t.Errorf("comments %q", comments)
	}
}

// A blocked issue still stops a landing, and no draft is made of its pull
// request: the issue is a person's already.
func TestQueueDoesNotLandOrDraftABlockedIssuesPR(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	cfg := fixQueue(t, log)
	seedState(t, cfg.State, []int{1, 2}, nil)
	land := &landCalls{}
	drafts := &draftCalls{}
	ticks := &countCalls{}
	s := startQueue(t, cfg, land.env(queueEnv{
		list:    func(repo, _ string) ([]ghx.Issue, error) { ticks.add(repo); return nil, nil },
		prs:     staticPRs(landPR(11, "feature/1-bell", "CLEAN"), redPR(12, "feature/2-horn")),
		draft:   drafts.draft,
		comment: drafts.comment,
		issue: func(_ string, n int) (*ghx.Issue, error) {
			return &ghx.Issue{Number: n, State: "OPEN", Labels: []ghx.Label{{Name: "next"}, {Name: "blocked"}}}, nil
		},
	}))
	waitFor(t, "five rounds", func() bool { return ticks.get("acme/widgets") >= 5 })
	s.stop(t)
	drafted, _ := drafts.snapshot()
	if len(land.list()) != 0 || len(drafted) != 0 {
		t.Fatalf("landed %q, drafted %q", land.list(), drafted)
	}
}
