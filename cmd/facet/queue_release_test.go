package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

type releaseRig struct {
	r      *queueRunner
	out    *bytes.Buffer
	issues []ghx.Issue
	prs    []ghx.OpenPR
	now    time.Time
}

func newReleaseRig(t *testing.T) *releaseRig {
	t.Helper()
	g := &releaseRig{out: &bytes.Buffer{}, now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	cfg := fixQueue(t, "unused")
	g.r = mustRunner(t, cfg, ownerSeams(queueEnv{
		out:  g.out,
		list: func(string, string) ([]ghx.Issue, error) { return g.issues, nil },
		prs:  func(string) ([]ghx.OpenPR, error) { return g.prs, nil },
		now:  func() time.Time { return g.now },
	}))
	return g
}

func (g *releaseRig) pick(t *testing.T) []queuedIssue {
	t.Helper()
	g.r.round = map[string]prListing{}
	run, err := g.r.candidate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// seedBlockedFix is issue 1 after its fix tries ran out.
func (g *releaseRig) seedBlockedFix(cleared bool) string {
	k := "acme/widgets#1"
	g.r.state.Started[k] = startedIssue{Repo: "acme/widgets", Number: 1, PR: 11, At: g.now.Add(-time.Hour), Marker: testMarker(1)}
	g.r.state.Done[k] = g.now.Add(-time.Hour)
	g.r.state.Fixes[k] = &fixRecord{PR: 11, Runs: 2, Blocked: true, Cleared: cleared}
	g.r.done[k] = true
	return k
}

func TestRemovingBlockLabelAfterBlockedFixWithClosedPRRestartsIssue(t *testing.T) {
	for _, cleared := range []bool{false, true} {
		g := newReleaseRig(t)
		k := g.seedBlockedFix(cleared)
		g.issues = []ghx.Issue{openIssue(1, "2026-01-01T00:00:00Z")}
		run := g.pick(t)
		if len(run) != 1 || run[0].key() != k {
			t.Fatalf("cleared=%v: pick = %v, want %s", cleared, keys(run), k)
		}
		st := g.r.state
		if st.Fixes[k] != nil || len(st.Started) != 0 || len(st.Done) != 0 || g.r.done[k] {
			t.Fatalf("cleared=%v: marks left: %+v %+v %+v", cleared, st.Fixes, st.Started, st.Done)
		}
	}
}

func TestRemovingBlockLabelAfterBlockedFixWithOpenPRResumesFixWithoutOrphaning(t *testing.T) {
	g := newReleaseRig(t)
	k := g.seedBlockedFix(true)
	g.issues = []ghx.Issue{openIssue(1, "2026-01-01T00:00:00Z")}
	g.prs = []ghx.OpenPR{redPR(11, "feature/1-thing")}
	if run := g.pick(t); len(run) != 0 {
		t.Fatalf("double start: %v", keys(run))
	}
	rec := g.r.state.Fixes[k]
	if rec == nil || rec.Blocked || rec.Runs != 0 {
		t.Fatalf("fix record = %+v", rec)
	}
	if s, ok := g.r.state.Started[k]; !ok || s.Marker != testMarker(1) {
		t.Fatalf("started = %+v", g.r.state.Started)
	}
}

func TestDoneEntryExpiresInMemoryAfterStartedKeep(t *testing.T) {
	g := newReleaseRig(t)
	k := "acme/widgets#1"
	g.issues = []ghx.Issue{openIssue(1, "2026-01-01T00:00:00Z")}
	g.r.state.Started[k] = startedIssue{Repo: "acme/widgets", Number: 1, At: g.now, Marker: testMarker(1)}
	g.r.markRunDone([]queuedIssue{{Repo: "acme/widgets", Issue: g.issues[0]}})
	if !g.r.done[k] || g.r.state.Done[k].IsZero() {
		t.Fatal("run not marked done")
	}
	g.now = g.now.Add(startedKeep - time.Minute)
	if run := g.pick(t); len(run) != 0 || !g.r.done[k] {
		t.Fatalf("expired early: %v %v", keys(run), g.r.done)
	}
	g.now = g.now.Add(time.Minute)
	if run := g.pick(t); len(run) != 1 || g.r.done[k] || len(g.r.state.Done) != 0 {
		t.Fatalf("not expired: %v %v %v", keys(run), g.r.done, g.r.state.Done)
	}
}

func TestIdleLogDistinguishesZeroListedFromAllSkipped(t *testing.T) {
	g := newReleaseRig(t)
	idle := func() string {
		g.out.Reset()
		if run := g.pick(t); len(run) != 0 {
			t.Fatalf("pick = %v", keys(run))
		}
		g.r.logIdle()
		return strings.TrimSpace(g.out.String())
	}
	stamp := g.now.Format(time.RFC3339)
	wait := g.r.cfg.Wait
	want := stamp + " queue: no open issue labelled " + g.r.cfg.Label + " to start; waiting " + wait.String()
	if got := idle(); got != want {
		t.Fatalf("zero listed:\n got %q\nwant %q", got, want)
	}
	g.issues = []ghx.Issue{
		labelled(1, "2026-01-01T00:00:00Z", "a", "blocked"),
		labelled(2, "2026-01-02T00:00:00Z", "b", "blocked"),
		labelled(3, "2026-01-03T00:00:00Z", "c", "blocked"),
		openIssue(4, "2026-01-04T00:00:00Z"),
		openIssue(5, "2026-01-05T00:00:00Z"),
	}
	g.r.state.Started["acme/widgets#4"] = startedIssue{Repo: "acme/widgets", Number: 4, At: g.now, Marker: testMarker(4)}
	g.r.done["acme/widgets#4"] = true
	g.r.retryAt["acme/widgets#5"] = g.now.Add(time.Hour)
	want = stamp + " queue: 0 of 5 open issue(s) labelled " + g.r.cfg.Label +
		" can start (3 blocked_label, 1 ran_no_pr, 1 retry_wait); waiting " + wait.String()
	if got := idle(); got != want {
		t.Fatalf("all skipped:\n got %q\nwant %q", got, want)
	}
}
