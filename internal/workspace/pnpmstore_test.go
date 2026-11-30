package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
)

// A workspace's .pnpm-store goes with it (#593); its near misses hold.
func TestReapReleasesAPnpmStore(t *testing.T) {
	t.Parallel()
	ws, _ := longLivedWorkspace(t, t.TempDir())
	mkdirs(t, filepath.Join(ws, ".pnpm-store", "v3", "files", "ab"))
	writeTestFile(t, filepath.Join(ws, ".pnpm-store", "v3", "files", "ab", "cd"), "blob\n")
	st, err := Inspect(ws, gitx.Git{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b := st.Blockers(); len(b) != 0 {
		t.Fatalf(".pnpm-store goes with the workspace: %v", b)
	}
}

func TestReapHoldsTheNearMissesOfAPnpmStore(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, ws string)
	}{
		{".pnpm-store: a file", func(t *testing.T, ws string) {
			writeTestFile(t, filepath.Join(ws, ".pnpm-store"), "mine\n")
		}},
		{".pnpm-store: a symlink to a directory", func(t *testing.T, ws string) {
			target := filepath.Join(t.TempDir(), "elsewhere")
			mkdirs(t, target)
			writeTestFile(t, filepath.Join(target, "a"), "mine\n")
			if err := os.Symlink(target, filepath.Join(ws, ".pnpm-store")); err != nil {
				t.Fatal(err)
			}
		}},
		{"sub/.pnpm-store/a", func(t *testing.T, ws string) {
			mkdirs(t, filepath.Join(ws, "sub", ".pnpm-store"))
			writeTestFile(t, filepath.Join(ws, "sub", ".pnpm-store", "a"), "mine\n")
		}},
		{".pnpm-store-old/a", func(t *testing.T, ws string) {
			mkdirs(t, filepath.Join(ws, ".pnpm-store-old"))
			writeTestFile(t, filepath.Join(ws, ".pnpm-store-old", "a"), "mine\n")
		}},
		{".pnpm-store/src: a repository inside", func(t *testing.T, ws string) {
			inner := filepath.Join(ws, ".pnpm-store", "src")
			mkdirs(t, inner)
			gitOut(t, inner, "init", "-q", "-b", "main")
			commitFile(t, inner, "work.txt", "only here\n", "inner work")
		}},
		{".pnpm-store/src: a bare repository inside", func(t *testing.T, ws string) {
			inner := filepath.Join(ws, ".pnpm-store", "src")
			mkdirs(t, inner)
			gitOut(t, inner, "init", "-q", "--bare", "-b", "main")
		}},
		{".pnpm-store/src/.hg: another VCS inside", func(t *testing.T, ws string) {
			mkdirs(t, filepath.Join(ws, ".pnpm-store", "src", ".hg"))
		}},
		{".pnpm-store/src/.GIT: a .git in another case", func(t *testing.T, ws string) {
			mkdirs(t, filepath.Join(ws, ".pnpm-store", "src", ".GIT"))
		}},
		{".pnpm-store: a bare repository itself", func(t *testing.T, ws string) {
			store := filepath.Join(ws, ".pnpm-store")
			mkdirs(t, store)
			gitOut(t, store, "init", "-q", "--bare", "-b", "main")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ws, _ := longLivedWorkspace(t, t.TempDir())
			tc.setup(t, ws)
			st, err := Inspect(ws, gitx.Git{}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(st.Blockers()) == 0 {
				t.Fatalf("%s was released, and it holds work", tc.name)
			}
		})
	}
}
