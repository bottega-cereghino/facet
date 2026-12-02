package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
	"github.com/bottega-cereghino/facet/internal/manifest"
)

// Reap renames the workspace before it deletes anything, so a delete that stops
// partway leaves a name a sweep finds, never a directory with no manifest.
func TestReapRenamesBeforeDeleting(t *testing.T) {
	root := t.TempDir()
	ws := filepath.Join(root, "w")
	if err := os.MkdirAll(filepath.Join(ws, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (&manifest.Manifest{Name: "w"}).Write(ws); err != nil {
		t.Fatal(err)
	}
	var seen []string
	hook := func(dir string) {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			seen = append(seen, e.Name())
		}
	}
	reapHook = hook
	t.Cleanup(func() { reapHook = nil })
	if err := Reap(&IssueState{Dir: ws, Name: "w"}, gitx.Git{}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || !strings.HasPrefix(seen[0], ReapingPrefix) {
		t.Fatalf("before the delete the root held %v; want one %s* directory", seen, ReapingPrefix)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("the root still holds %v", entries)
	}
}

func TestFinishReapingDeletesLeftoversOnly(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, ReapingPrefix+"w")
	keep := filepath.Join(root, "keep")
	for _, d := range []string{left, keep} {
		if err := os.MkdirAll(filepath.Join(d, "x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got, err := FinishReaping(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != left {
		t.Errorf("FinishReaping = %v, want [%s]", got, left)
	}
	if _, err := os.Lstat(left); err == nil {
		t.Error("the leftover is still there")
	}
	if _, err := os.Lstat(keep); err != nil {
		t.Error("a normal directory was deleted")
	}
}
