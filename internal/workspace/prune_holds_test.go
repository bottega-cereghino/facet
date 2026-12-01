package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A directory prune would delete that cannot be walked in full may hide a
// repository, so it counts as holding one.
func TestHoldsRepositoryCountsATreeItCannotWalk(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "node_modules")
	locked := filepath.Join(dir, "dep")
	mkdirs(t, filepath.Join(locked, "x"))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if where, held := holdsRepository(dir); !held || !strings.Contains(where, "could not walk") {
		t.Errorf("holdsRepository = %q, %v; want held, naming the walk that failed", where, held)
	}
}

// failingJobs is a multiplexer that runs nothing whose launchd job list
// cannot be read.
type failingJobs struct{}

func (failingJobs) Live(string, string) bool { return false }

func (failingJobs) JobsUnder(string) ([]string, error) {
	return nil, errors.New("launchctl failed")
}

// What runs from a workspace holds prune, and so does a job list that
// cannot be read: prune holds what it cannot check.
func TestLiveHoldersHoldWhenTheJobListCannotBeRead(t *testing.T) {
	t.Parallel()
	if held := liveHolders(t.TempDir(), failingJobs{}); len(held) == 0 {
		t.Error("an unreadable launchd job list holds nothing")
	}
}
