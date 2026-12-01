package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/workspace"
)

// The narrowing is asked again just before each deletion: a workspace that
// --closed would leave out by then (its pull request reopened while the
// prompt waited) is skipped, not deleted.
func TestReapBatchAsksTheNarrowingAgainBeforeDeleting(t *testing.T) {
	_, free, _ := reapableRoot(t)
	calls := 0
	narrow := func(*workspace.IssueState) string {
		calls++
		if calls > 1 {
			return "its pull request was reopened"
		}
		return ""
	}
	var out bytes.Buffer
	if err := reapBatch(&out, []string{free}, true, false, narrow, nil); err != nil {
		t.Fatal(err)
	}
	if !exists(t, free) {
		t.Fatalf("reap deleted a workspace the narrowing left out at deletion time:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "skipped") {
		t.Errorf("the output does not say the workspace was skipped:\n%s", out.String())
	}
}
