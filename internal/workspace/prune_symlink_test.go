package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
)

// A workspace or clone swapped for a symlink after the listing must not be
// followed.
func TestRemoveInCloneRefusesASwappedCloneOrWorkspace(t *testing.T) {
	t.Parallel()
	for _, swap := range []string{"clone", "workspace"} {
		t.Run(swap, func(t *testing.T) {
			outside := t.TempDir()
			victim := filepath.Join(outside, "c", "node_modules")
			if swap == "clone" {
				victim = filepath.Join(outside, "node_modules")
			}
			if err := os.MkdirAll(victim, 0o777); err != nil {
				t.Fatal(err)
			}
			base := t.TempDir()
			ws := filepath.Join(base, "ws")
			if swap == "workspace" {
				if err := os.Symlink(outside, ws); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.MkdirAll(ws, 0o777); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(ws, "c")); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := removeInClone(ws, "c", "node_modules"); err == nil {
				t.Error("a symlinked " + swap + " was followed")
			}
			if _, err := os.Stat(victim); err != nil {
				t.Errorf("the target of the link was deleted: %v", err)
			}
		})
	}
}

// A path with an empty, "." or ".." step is refused before anything is
// deleted: a ".." would lead the delete out of the clone, to a sibling of the
// workspace.
func TestRemoveInCloneRefusesAPathThatStepsOut(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ clone, rel string }{
		{"..", "victim"},
		{"c", "../../victim"},
		{"c", "./node_modules"},
		{"c", "node_modules//x"},
	} {
		base := t.TempDir()
		ws := filepath.Join(base, "ws")
		victim := filepath.Join(base, "victim")
		for _, d := range []string{filepath.Join(ws, "c", "node_modules", "x"), victim} {
			if err := os.MkdirAll(d, 0o777); err != nil {
				t.Fatal(err)
			}
		}
		gone, err := removeInClone(ws, tc.clone, tc.rel)
		if err == nil || gone {
			t.Errorf("removeInClone(%q, %q) = %v, %v; want a refusal", tc.clone, tc.rel, gone, err)
		}
		for _, d := range []string{victim, filepath.Join(ws, "c", "node_modules", "x")} {
			if _, err := os.Stat(d); err != nil {
				t.Errorf("removeInClone(%q, %q) deleted %s: %v", tc.clone, tc.rel, d, err)
			}
		}
	}
}

// What is no longer a directory, or no longer there, is not what was listed:
// it is left alone and not reported as removed, so prune never logs a delete
// that did not happen.
func TestRemoveInCloneReportsNothingRemovedForAFileOrAMissingPath(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	if err := os.MkdirAll(filepath.Join(ws, "c"), 0o777); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(ws, "c", "node_modules")
	if err := os.WriteFile(file, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ dir, clone, rel string }{
		{ws, "c", "node_modules"},
		{ws, "c", "missing"},
		{filepath.Join(base, "nows"), "c", "node_modules"},
	} {
		gone, err := removeInClone(tc.dir, tc.clone, tc.rel)
		if err != nil || gone {
			t.Errorf("removeInClone(%s, %q, %q) = %v, %v; want not removed, no error", tc.dir, tc.clone, tc.rel, gone, err)
		}
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the file was deleted: %v", err)
	}
}

// A worktree clone whose path leads out of the workspace through a symlinked
// parent is refused, not removed through its checkout: git would remove the
// worktree the link points at, outside the workspace. The clone entry itself
// is a directory, so only the resolved path tells.
func TestReapRefusesAWorktreeCloneThatLeadsOutside(t *testing.T) {
	t.Parallel()
	_, _, _, checkout := worktreeSetup(t)
	outside := plainWorktree(t, checkout, "topic")
	writeTestFile(t, filepath.Join(outside, "notes.md"), "work outside the workspace\n")
	ws := filepath.Join(t.TempDir(), "ws")
	mkdirs(t, ws)
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(ws, "link")); err != nil {
		t.Fatal(err)
	}
	st := &IssueState{Dir: ws, Clone: []CloneState{{Dir: filepath.Join("link", filepath.Base(outside)), WorktreeOf: checkout}}}
	if err := Reap(st, gitx.Git{}); err == nil || !strings.Contains(err.Error(), "outside the workspace") {
		t.Errorf("Reap = %v; want a refusal naming the path outside", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "notes.md")); err != nil {
		t.Fatalf("the worktree outside the workspace was removed: %v", err)
	}
}
