package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/gitx"
)

// fakeCommitPRs answers MergedPRsForSHA with the same pull requests for every
// commit, and MergedPRForSHA with none, so only the pull-request heads can
// clear the workspace.
type fakeCommitPRs struct {
	prs []ghx.PRForCommit
	err error
}

func (fakeCommitPRs) ViewPR(string, string) (*ghx.PR, error) { return nil, nil }

func (fakeCommitPRs) MergedPRForSHA(string, string) (*ghx.PRForCommit, error) { return nil, nil }

func (f fakeCommitPRs) MergedPRsForSHA(string, string) ([]ghx.PRForCommit, error) {
	return f.prs, f.err
}

// pullHeadWorkspace leaves a local branch whose tip is an ancestor of
// refs/pull/1/head on origin, with no branch on origin holding either.
func pullHeadWorkspace(t *testing.T) (ws string) {
	t.Helper()
	ws, clone := issueWorkspace(t)
	g := gitx.Git{}
	run := func(args ...string) {
		t.Helper()
		if _, err := g.Run(clone, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(clone, name), []byte(name+"\n"), 0o666); err != nil {
			t.Fatal(err)
		}
		run("add", "-A")
		run("commit", "-qm", name)
	}
	run("checkout", "-qb", "1-x")
	commit("a.txt")
	run("checkout", "-qb", "other")
	commit("b.txt")
	run("push", "-q", "origin", "other:refs/pull/1/head")
	run("checkout", "-q", "1-x")
	run("branch", "-qD", "other")
	return ws
}

func TestCommitInsideMergedPullHeadCountsAsPushed(t *testing.T) {
	t.Parallel()
	ws := pullHeadWorkspace(t)
	pr := fakeCommitPRs{prs: []ghx.PRForCommit{{Number: 1, MergedAt: "2026-01-01T00:00:00Z"}}}
	st, err := InspectIssue(ws, gitx.Git{}, pr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := st.Blockers(); len(b) != 0 {
		t.Errorf("a commit inside a merged pull request's head must not hold, got %v", b)
	}
}

func TestCommitStaysHeldWhenThePullRequestsCannotBeListed(t *testing.T) {
	t.Parallel()
	ws := pullHeadWorkspace(t)
	for name, pr := range map[string]fakeCommitPRs{
		"api error": {err: os.ErrDeadlineExceeded},
		"none":      {},
		"wrong pr":  {prs: []ghx.PRForCommit{{Number: 2, MergedAt: "2026-01-01T00:00:00Z"}}},
	} {
		st, err := InspectIssue(ws, gitx.Git{}, pr, nil)
		if err != nil {
			t.Fatal(err)
		}
		if b := strings.Join(st.Blockers(), "\n"); !strings.Contains(b, "unpushed") {
			t.Errorf("%s: want an unpushed-commit hold, got %q", name, b)
		}
	}
}
