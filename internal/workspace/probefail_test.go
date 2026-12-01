package workspace

import (
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
	"github.com/bottega-cereghino/facet/internal/gitx/gitxtest"
)

// probeFailFree names the git calls whose failure is no safety signal: the
// branch name is shown, never judged.
var probeFailFree = map[string]bool{
	"rev-parse\x00--abbrev-ref\x00HEAD": true,
}

// heldBy reports whether a clone state alone holds the workspace.
func heldBy(c CloneState) []string {
	return (&IssueState{Clone: []CloneState{c}}).Blockers()
}

// probeFailClones builds the clones the probe test runs on: a clean one, one
// with a commit no remote has, and one with a stash, so the probes that run
// only when there is something to judge are reached too.
func probeFailClones(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}

	_, clean := issueWorkspace(t)
	out["clean"] = clean

	_, ahead := issueWorkspace(t)
	writeTestFile(t, filepath.Join(ahead, "new.txt"), "x\n")
	mustGit(t, ahead, "add", "new.txt")
	mustGit(t, ahead, "commit", "-q", "-m", "local only")
	out["unpushed"] = ahead

	_, stashed := issueWorkspace(t)
	writeTestFile(t, filepath.Join(stashed, "stash.txt"), "x\n")
	mustGit(t, stashed, "add", "stash.txt")
	mustGit(t, stashed, "stash", "-q")
	out["stashed"] = stashed
	return out
}

// failEachCall runs run once with a recording runner, then once per git call
// it made with that call alone failing, by its place in the run (the same
// argv made by two probes is two chances to drop an error), and reports each
// failure after which run's blockers are empty.
func failEachCall(t *testing.T, name string, free func(args []string) bool, run func(gitx.Runner) []string) {
	t.Helper()
	rec := &gitxtest.Runner{Real: gitx.Git{}}
	run(rec)
	if len(rec.Calls) == 0 {
		t.Fatalf("%s: no git call was made", name)
	}
	for i, call := range rec.Calls {
		key := strings.Join(call, "\x00")
		if probeFailFree[key] || (free != nil && free(call)) {
			continue
		}
		var n atomic.Int64
		git := &gitxtest.Runner{
			Real:   gitx.Git{},
			OnCall: func(string, []string) { n.Add(1) },
			Fail:   func(args []string) bool { return n.Load() == int64(i+1) && strings.Join(args, "\x00") == key },
			Err:    errors.New("planted failure"),
		}
		if len(run(git)) == 0 {
			t.Errorf("%s: call %d, git %s, failed and nothing holds",
				name, i+1, strings.ReplaceAll(key, "\x00", " "))
		}
	}
}

// inspectClone promises that a git probe which fails is recorded, never read
// as a clean answer. Every git call it makes on a real clone is failed in
// turn, and the clone must then hold the workspace: the clean clone gains a
// reason, and the others, which hold for their own, keep one. Without this a
// dropped error check reads a failed `git status` as an empty tree and lets
// reap delete the clone.
func TestInspectCloneHoldsWhenAnyProbeFails(t *testing.T) {
	t.Parallel()
	for name, clone := range probeFailClones(t) {
		gone := filepath.Dir(clone)
		if name == "clean" {
			if b := heldBy(inspectClone(gitx.Git{}, "repo", clone, gone, "o/repo", nil)); len(b) != 0 {
				t.Fatalf("%s: the clone is held before any probe fails: %v", name, b)
			}
		}
		failEachCall(t, name, nil, func(git gitx.Runner) []string {
			return heldBy(inspectClone(git, "repo", clone, gone, "o/repo", nil))
		})
	}
}

// The same holds for the whole workspace, the files beside its clones and the
// census included: a workspace that sits in an enclosing repository, which
// has committed and pushed the one file beside the clone, holds nothing until
// a probe fails.
func TestInspectHoldsWhenAnyProbeFails(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ws, _ := longLivedWorkspace(t, root)
	enclosing := filepath.Join(root, "Workspaces")
	mustGit(t, enclosing, "init", "-q", "-b", "main")
	mustGit(t, enclosing, "config", "user.email", "t@example.com")
	mustGit(t, enclosing, "config", "user.name", "t")
	writeTestFile(t, filepath.Join(enclosing, ".gitignore"), "delivery/repo/\n")
	writeTestFile(t, filepath.Join(ws, "notes.md"), "committed\n")
	mustGit(t, enclosing, "add", ".")
	mustGit(t, enclosing, "commit", "-q", "-m", "track the workspace")
	pushEnclosing(t, enclosing)
	inspectWS := func(git gitx.Runner) []string {
		st, err := Inspect(ws, git, nil, nil)
		if err != nil {
			return []string{err.Error()}
		}
		return st.Blockers()
	}
	if b := inspectWS(gitx.Git{}); len(b) != 0 {
		t.Fatalf("the workspace is held before any probe fails: %v", b)
	}
	// submoduleStates reads the clone's own git directory only to skip it if
	// a submodule leads back to it; with no submodule, its failure judges
	// nothing less. The same call for a submodule holds (workTree).
	failEachCall(t, "workspace", func(args []string) bool {
		return strings.Join(args, " ") == "rev-parse --show-toplevel --absolute-git-dir"
	}, inspectWS)
}

// A squash-landed clone holds nothing only through the landing proof: a
// merged pull request had its commit, and every file it touched reads the
// same on the default branch. Any probe of that proof that fails must leave
// the commit counted as unpushed.
func TestLandingProofHoldsWhenAnyProbeFails(t *testing.T) {
	t.Parallel()
	ws, clone, _, pr := squashLandedWorkspace(t)
	gone := ws
	if b := heldBy(inspectClone(gitx.Git{}, "repo", clone, gone, "o/repo", pr)); len(b) != 0 {
		t.Fatalf("the squash-landed clone is held before any probe fails: %v", b)
	}
	// Three probes fail toward an answer that is true here, so the proof
	// still stands on the checks that remain: origin/HEAD unread falls back
	// to origin/main, which a second probe confirms is no symbolic ref; and
	// a squash-merged commit is no ancestor of main, so (a) fails anyway and
	// the merged pull request and the file comparison prove it.
	failEachCall(t, "squash-landed", func(args []string) bool {
		a := strings.Join(args, " ")
		return a == "symbolic-ref refs/remotes/origin/HEAD" || a == "symbolic-ref -q refs/remotes/origin/main" ||
			strings.HasPrefix(a, "merge-base --is-ancestor ")
	}, func(git gitx.Runner) []string {
		return heldBy(inspectClone(git, "repo", clone, gone, "o/repo", pr))
	})
}

// With origin's default branch unresolved, nothing is proven landed, not even
// a leftover branch's commit a merged pull request had: (b) alone is proof
// only beside a default branch the other checks could read.
func TestProofLandedNeedsADefaultBranch(t *testing.T) {
	t.Parallel()
	_, clone, _, pr := squashLandedWorkspace(t)
	sha := strings.TrimSpace(gitOut(t, clone, "rev-parse", "HEAD"))
	if !pr.merged[sha] {
		t.Fatalf("setup: %s is not the merged commit", sha)
	}
	for _, isHead := range []bool{true, false} {
		if proofLanded(gitx.Git{}, clone, sha, "o/repo", "", pr, isHead) {
			t.Errorf("isHead=%v: landed with no default branch to prove it on", isHead)
		}
	}
}
