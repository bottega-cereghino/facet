package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// The census is the last check, so each of these is also held by another
// check; the census must name it on its own, or a gap in the others deletes
// it.

// A symlink no commit has holds: its target is content too.
func TestCensusHoldsAnUntrackedSymlink(t *testing.T) {
	t.Parallel()
	ws, clone := issueWorkspace(t)
	if err := os.Symlink("somewhere/only/here", filepath.Join(clone, "link")); err != nil {
		t.Fatal(err)
	}
	if held := censusOf(t, ws); !censusNames(held, "repo/link") {
		t.Fatalf("the census lets an untracked symlink go: %v", held)
	}
}

// A directory the census cannot read holds: what is in it is unknown, never
// "nothing".
func TestCensusHoldsADirectoryItCannotRead(t *testing.T) {
	t.Parallel()
	ws, clone := issueWorkspace(t)
	locked := filepath.Join(clone, "locked")
	mkdirs(t, locked)
	writeTestFile(t, filepath.Join(locked, "notes.md"), "the only copy\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if held := censusOf(t, ws); !censusNames(held, "repo/locked") {
		t.Fatalf("the census lets a directory it cannot read go: %v", held)
	}
}

// A file with a filter attribute is never accounted for by writing it out
// again, since the filter is a command the census does not run: one whose
// bytes are not a pushed blob holds, even though the index names a pushed
// blob for its path.
func TestCensusHoldsAnEditedFileWithAFilter(t *testing.T) {
	t.Parallel()
	ws, clone := issueWorkspace(t)
	writeTestFile(t, filepath.Join(clone, ".gitattributes"), "*.dat filter=crypt\n")
	writeTestFile(t, filepath.Join(clone, "a.dat"), "pushed\n")
	gitOut(t, clone, "add", ".gitattributes", "a.dat")
	gitOut(t, clone, "commit", "-qm", "data")
	gitOut(t, clone, "push", "-q", "origin", "HEAD:refs/heads/data")
	writeTestFile(t, filepath.Join(clone, "a.dat"), "edited, the only copy\n")
	if held := censusOf(t, ws); !censusNames(held, "repo/a.dat") {
		t.Fatalf("the census lets an edited file with a filter go: %v", held)
	}
}
