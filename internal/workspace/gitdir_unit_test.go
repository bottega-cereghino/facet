package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
)

// writeAlternates makes objects/info/alternates in objects name each of alts.
func writeAlternates(t *testing.T, objects string, alts ...string) {
	t.Helper()
	mkdirs(t, filepath.Join(objects, "info"))
	writeTestFile(t, filepath.Join(objects, "info", "alternates"), strings.Join(alts, "\n")+"\n")
}

// Alternates that lead in a circle end the walk, as git's own depth limit
// does, and one that leads into gone is found past a step outside it.
func TestAlternateInsideFollowsAChainAndStopsOnACycle(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	gone := filepath.Join(base, "gone")
	a, b := filepath.Join(base, "a", "objects"), filepath.Join(base, "b", "objects")
	writeAlternates(t, a, b)
	writeAlternates(t, b, a)
	if got, err := alternateInside(a, gone); err != nil || got != "" {
		t.Errorf("a cycle outside gone: alternateInside = %q, %v; want none", got, err)
	}

	inside := filepath.Join(gone, "store", "objects")
	mkdirs(t, inside)
	writeAlternates(t, b, a, inside)
	if got, err := alternateInside(a, gone); err != nil || got != inside {
		t.Errorf("a chain into gone: alternateInside = %q, %v; want %s", got, err, inside)
	}
}

// A git directory whose info cannot be read is an error, never "no graft
// file there".
func TestGitDirHoldsFailsWhenItCannotLookForAGraftFile(t *testing.T) {
	t.Parallel()
	_, clone := issueWorkspace(t)
	info := filepath.Join(clone, ".git", "info")
	mkdirs(t, info)
	if err := os.Chmod(info, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(info, 0o755) })
	if _, err := gitDirHolds(gitx.Git{}, clone, filepath.Dir(clone)); err == nil {
		t.Error("gitDirHolds read an unreadable info directory as holding no graft file")
	}
}

// An alternates file or an object store that cannot be read is an error,
// never "nothing borrowed" or "nothing kept".
func TestGitDirHoldsFailsOnAnUnreadableAlternatesOrStore(t *testing.T) {
	t.Parallel()
	for _, locked := range []string{
		filepath.Join("objects", "info", "alternates"),
		filepath.Join("lfs", "objects"),
	} {
		_, clone := issueWorkspace(t)
		p := filepath.Join(clone, ".git", locked)
		if locked == filepath.Join("lfs", "objects") {
			mkdirs(t, filepath.Join(p, "ab"))
		} else {
			writeTestFile(t, p, filepath.Join(t.TempDir(), "objects")+"\n")
		}
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
		if _, err := gitDirHolds(gitx.Git{}, clone, filepath.Dir(clone)); err == nil {
			t.Errorf("gitDirHolds read an unreadable %s as holding nothing", locked)
		}
	}
}
