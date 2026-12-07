package main

import (
	"fmt"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

// draftUnqueued turns a queue pull request into a draft, with one comment,
// when its issue lost the queue label and the pull request is open and not
// green. A missing label stops new and fix runs; a draft says so on the pull
// request itself, where the person who removed the label will look. A green
// one is left to land (landStop). It reports whether it acted.
func (r *queueRunner) draftUnqueued(iss queuedIssue, pr ghx.OpenPR, verdict prVerdict) bool {
	if pr.IsDraft || verdict == prGreen || r.roundStop(iss) != r.noLabelWhy() {
		return false
	}
	k := iss.key()
	if r.dry {
		r.logf("dry-run: would turn %s PR #%d into a draft: the issue lost the %s label", k, pr.Number, r.cfg.Label)
		return false
	}
	if r.env.draft == nil {
		return false
	}
	// The listing may be older than the draft just made: once per head.
	acted := false
	r.noteOnce(k+" draft", "head "+pr.HeadRefOid, func() { acted = r.makeDraft(iss, pr) })
	return acted
}

func (r *queueRunner) makeDraft(iss queuedIssue, pr ghx.OpenPR) bool {
	k := iss.key()
	if err := r.env.draft(iss.Repo, pr.Number); err != nil {
		r.mu.Lock()
		delete(r.noted, k+" draft")
		r.mu.Unlock()
		r.logf("queue: %s PR #%d: turn it into a draft: %v; trying again next round", k, pr.Number, err)
		return false
	}
	r.logf("queue: %s PR #%d: the issue lost the %s label and the pull request is not green; turned it into a draft", k, pr.Number, r.cfg.Label)
	if r.env.comment == nil {
		return true
	}
	body := fmt.Sprintf("The queue turned this pull request into a draft: issue #%d no longer carries the `%s` label and the checks are not green. "+
		"A missing `%s` label stops new and fix runs, not a green landing. "+
		"Put the label back and mark the pull request ready for review to have the queue pick it up again.",
		iss.Issue.Number, r.cfg.Label, r.cfg.Label)
	if err := r.env.comment(iss.Repo, pr.Number, body); err != nil {
		r.logf("queue: %s PR #%d: comment the draft: %v", k, pr.Number, err)
	}
	return true
}
