package workspace

import (
	"strings"
	"testing"
)

// A clone with nothing to lose holds nothing: every blocker needs a reason in
// the state, or reap would refuse every workspace.
func TestBlockersCleanCloneHoldsNothing(t *testing.T) {
	t.Parallel()
	st := &IssueState{Clone: []CloneState{{Dir: "a"}, {Dir: "b"}}}
	if b := st.Blockers(); len(b) != 0 {
		t.Errorf("a clean state is held by %v", b)
	}
}

// The unpushed line carries a caveat only for the doubt the state records:
// with every remote fetched and origin's default branch resolved, it states
// the count and nothing more.
func TestBlockersUnpushedCarriesNoCaveatWithoutDoubt(t *testing.T) {
	t.Parallel()
	st := &IssueState{Clone: []CloneState{{Dir: "a", Unpushed: 1}}}
	b := st.Blockers()
	if len(b) != 1 || strings.Contains(b[0], "could not") {
		t.Errorf("Blockers() = %v, want one unpushed line with no caveat", b)
	}
}

// A remote that could not be fetched holds the workspace on its own, even with
// no unpushed commit counted: the count was made against refs that may be
// stale.
func TestBlockersStaleRemoteHoldsWithoutUnpushedCommits(t *testing.T) {
	t.Parallel()
	st := &IssueState{Clone: []CloneState{{Dir: "a", StaleRemotes: []string{"origin"}}}}
	b := st.Blockers()
	if len(b) != 1 || !strings.Contains(b[0], "could not fetch origin") {
		t.Errorf("Blockers() = %v, want one naming the remote that could not be fetched", b)
	}
}
