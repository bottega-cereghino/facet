package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
)

// The reap tests on nested repositories ask only whether something holds, and
// a repository's files often hold on their own (ignored, untracked), so a walk
// that stopped naming the repository would still pass them. These name the
// exact repositories and stray submodule directories unjudgedRepos returns.
func TestUnjudgedReposNamesEachRepositoryExactly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		submodule bool
		build     func(t *testing.T, clone string) (known []string)
		repos     []string
		stray     []string
	}{
		{name: "a clean clone holds none", build: func(*testing.T, string) []string { return nil }},
		{name: "jujutsu colocated at the root", build: func(t *testing.T, clone string) []string {
			mkdirs(t, filepath.Join(clone, ".jj", "repo", "store"))
			writeTestFile(t, filepath.Join(clone, ".jj", "repo", "store", "git_target"), "../../../.git")
			return nil
		}, repos: []string{".jj"}},
		{name: "a git repository in an ignored directory, and one beside it", build: func(t *testing.T, clone string) []string {
			excludeIn(t, clone, "vendor/")
			for _, d := range []string{"vendor/a", "vendor/b"} {
				gitOut(t, "", "init", "-q", filepath.Join(clone, d))
				writeTestFile(t, filepath.Join(clone, d, "f"), "x\n")
			}
			return nil
		}, repos: []string{"vendor/a", "vendor/b"}},
		{name: "a bare repository by its HEAD file, nothing under it walked", build: func(t *testing.T, clone string) []string {
			excludeIn(t, clone, "backup.git/")
			bare := filepath.Join(clone, "backup.git")
			gitOut(t, "", "init", "-q", "--bare", bare)
			gitOut(t, "", "init", "-q", filepath.Join(bare, "inner"))
			return nil
		}, repos: []string{"backup.git"}},
		{name: "a repository a known worktree holds is left out", build: func(t *testing.T, clone string) []string {
			excludeIn(t, clone, "wt/")
			gitOut(t, "", "init", "-q", filepath.Join(clone, "wt", "inner"))
			return []string{filepath.Join(clone, "wt")}
		}},
		{name: "another VCS beside a submodule's .git", submodule: true, build: func(t *testing.T, clone string) []string {
			gitOut(t, clone, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
			mkdirs(t, filepath.Join(clone, "sub", ".hg", "store"))
			return nil
		}, repos: []string{"sub/.hg"}},
		{name: "a checked-out submodule is judged, not held", submodule: true, build: func(t *testing.T, clone string) []string {
			gitOut(t, clone, "-c", "protocol.file.allow=always", "submodule", "update", "-q", "--init")
			return nil
		}},
		{name: "files in a submodule directory that is not checked out", submodule: true, build: func(t *testing.T, clone string) []string {
			writeTestFile(t, filepath.Join(clone, "sub", "patch.diff"), "x\n")
			return nil
		}, stray: []string{"sub"}},
		{name: "an empty submodule directory and a tracked marker", submodule: true, build: func(t *testing.T, clone string) []string {
			mkdirs(t, filepath.Join(clone, "testdata", "CVS"))
			commitFile(t, clone, filepath.Join("testdata", "CVS", "Entries"), "a fixture\n", "fixture")
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var clone string
			if tc.submodule {
				_, clone = superWithSubmodule(t, false)
			} else {
				_, clone = longLivedWorkspace(t, t.TempDir())
			}
			known := tc.build(t, clone)
			repos, stray, err := unjudgedRepos(gitx.Git{}, clone, known)
			if err != nil {
				t.Fatal(err)
			}
			var gotRepos []string
			for _, r := range repos {
				rel, err := filepath.Rel(realPath(clone), realPath(r))
				if err != nil {
					t.Fatal(err)
				}
				gotRepos = append(gotRepos, filepath.ToSlash(rel))
			}
			slices.Sort(gotRepos)
			if !slices.Equal(gotRepos, tc.repos) {
				t.Errorf("repos = %v, want %v", gotRepos, tc.repos)
			}
			if !slices.Equal(stray, tc.stray) {
				t.Errorf("stray = %v, want %v", stray, tc.stray)
			}
		})
	}
}

// A tree that cannot be walked is an error, never "none found".
func TestUnjudgedReposFailsOnATreeItCannotRead(t *testing.T) {
	t.Parallel()
	_, clone := longLivedWorkspace(t, t.TempDir())
	excludeIn(t, clone, "locked/")
	locked := filepath.Join(clone, "locked")
	gitOut(t, "", "init", "-q", filepath.Join(locked, "inner"))
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if _, _, err := unjudgedRepos(gitx.Git{}, clone, nil); err == nil {
		t.Error("an unreadable directory was walked as empty")
	}
}
