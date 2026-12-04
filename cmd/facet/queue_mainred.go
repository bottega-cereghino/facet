package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

// mainFixLabel on an issue lets its pull request land while the base branch
// is red, so a fix for a broken main can recover it.
const mainFixLabel = "fixes-main"

// baseRunTTL is how long the runs of a base branch stay cached.
const baseRunTTL = time.Minute

// cachedBaseHold is one base branch's red reason, cached for baseRunTTL.
type cachedBaseHold struct {
	why string
	at  time.Time
}

// baseRedReason is why the base branch is red, or empty. Each workflow is
// judged by its latest finished run. A run still in progress or queued does
// not clear an earlier failure. A cancelled, skipped, neutral or stale run
// was superseded and is passed over for the run before it. A workflow with
// no finished run says nothing.
func baseRedReason(runs []ghx.BranchRun) string {
	sorted := append([]ghx.BranchRun(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt > sorted[j].CreatedAt })
	seen := map[string]bool{}
	var red []string
	for _, run := range sorted {
		if seen[run.WorkflowName] || !strings.EqualFold(run.Status, "completed") {
			continue
		}
		switch strings.ToLower(run.Conclusion) {
		case "cancelled", "skipped", "neutral", "stale", "":
			continue
		case "success":
		default:
			red = append(red, fmt.Sprintf("%s run %d is %s", run.WorkflowName, run.ID, strings.ToLower(run.Conclusion)))
		}
		seen[run.WorkflowName] = true
	}
	sort.Strings(red)
	return strings.Join(red, "; ")
}

// baseHold is why nothing lands in repo now: its base branch is red, or its
// runs cannot be read. Empty means nothing is held. It logs the reason once
// per repo state and logs again when the state changes or the hold ends.
func (r *queueRunner) baseHold(repo, branch string) string {
	if r.env.baseRuns == nil {
		return ""
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return ""
	}
	key := repo + "\n" + branch
	now := r.env.now()
	r.mu.Lock()
	got, ok := r.baseHolds[key]
	r.mu.Unlock()
	if !ok || now.Sub(got.at) >= baseRunTTL {
		runs, err := r.env.baseRuns(repo, branch)
		why := ""
		if err != nil {
			why = fmt.Sprintf("cannot read the runs of %s: %v", branch, err)
		} else {
			why = baseRedReason(runs)
		}
		got = cachedBaseHold{why: why, at: now}
		r.mu.Lock()
		r.baseHolds[key] = got
		r.mu.Unlock()
	}
	if got.why == "" {
		r.mu.Lock()
		delete(r.noted, key+" base red")
		r.mu.Unlock()
		return ""
	}
	r.noteOnce(key+" base red", got.why, func() {
		r.logf("queue: %s: %s is red (%s); landing nothing there until it is green; a pull request whose issue has the %s label may land", repo, branch, got.why, mainFixLabel)
	})
	return got.why
}

// mayLandOnRedBase reports whether the issue carries the fixes-main label
// now. It reads the issue again; an issue that cannot be read does not ask.
func (r *queueRunner) mayLandOnRedBase(iss queuedIssue) bool {
	if r.env.issue == nil {
		return false
	}
	got, err := r.env.issue(iss.Repo, iss.Issue.Number)
	if err != nil || got == nil {
		return false
	}
	return hasLabel(got, mainFixLabel)
}
