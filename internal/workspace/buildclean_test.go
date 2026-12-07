package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
)

func initTestRepo(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git := gitx.Git{}
	if _, err := git.Run(dir, nil, "init", "-q"); err != nil {
		t.Fatalf("git init %s: %v", dir, err)
	}
	if _, err := git.Run(dir, nil, "config", "user.email", "test@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Run(dir, nil, "config", "user.name", "Test"); err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := git.Run(dir, nil, "add", "."); err != nil {
		t.Fatalf("git add %s: %v", dir, err)
	}
	if _, err := git.Run(dir, nil, "commit", "-q", "-m", "init"); err != nil {
		t.Fatalf("git commit %s: %v", dir, err)
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("expected %s to exist, got: %v", path, err)
	}
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("expected %s to be deleted, got err=%v", path, err)
	}
}

type busyLive struct {
	roots []string
	err   error
}

func (busyLive) Live(string, string) bool { return false }

func (b busyLive) LiveRoots(string) ([]string, error) { return b.roots, b.err }

// CleanBuildOutput removes rebuildable, git-ignored build output for Rust,
// Node (dependencies and dist/build), and Python (.venv*) stacks while keeping
// source files, .git, and untracked non-build files.
func TestCleanBuildOutputPerStack(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	blob := bytes.Repeat([]byte("build-artifact\n"), 2048)

	// Rust clone
	rustDir := filepath.Join(ws, "rust-app")
	initTestRepo(t, rustDir, map[string]string{
		".gitignore":  "target/\n.env\n",
		"Cargo.toml":  "[package]\nname = \"demo\"\n",
		"src/main.rs": "fn main() {}\n",
	})
	writeFile(t, filepath.Join(rustDir, "target", "debug", "demo"), blob)
	writeFile(t, filepath.Join(rustDir, "notes.txt"), []byte("untracked non-build\n"))
	writeFile(t, filepath.Join(rustDir, ".env"), []byte("SECRET=keep\n"))

	// Node clone (root + nested workspace package)
	nodeDir := filepath.Join(ws, "web-app")
	initTestRepo(t, nodeDir, map[string]string{
		".gitignore":               "node_modules/\ndist/\nbuild/\n",
		"package.json":             `{"name":"web","scripts":{"build":"vite build"}}`,
		"src/index.ts":             "export const x = 1;\n",
		"packages/ui/package.json": `{"name":"ui","scripts":{"build":"tsc"}}`,
	})
	writeFile(t, filepath.Join(nodeDir, "node_modules", "pkg", "index.js"), blob)
	writeFile(t, filepath.Join(nodeDir, "dist", "bundle.js"), blob)
	writeFile(t, filepath.Join(nodeDir, "build", "out.js"), blob)
	writeFile(t, filepath.Join(nodeDir, "packages", "ui", "dist", "ui.js"), blob)
	writeFile(t, filepath.Join(nodeDir, "scratch.md"), []byte("keep me\n"))

	// Python clone (.venv and .venv-test)
	pyDir := filepath.Join(ws, "py-app")
	initTestRepo(t, pyDir, map[string]string{
		".gitignore":     ".venv*\n",
		"pyproject.toml": "[project]\nname = \"pyapp\"\n",
		"app.py":         "print('hi')\n",
	})
	writeFile(t, filepath.Join(pyDir, ".venv", "pyvenv.cfg"), []byte("home = /usr/bin\n"))
	writeFile(t, filepath.Join(pyDir, ".venv", "lib", "pkg.py"), blob)
	writeFile(t, filepath.Join(pyDir, ".venv-types", "pyvenv.cfg"), []byte("home = /usr/bin\n"))
	writeFile(t, filepath.Join(pyDir, ".venv-types", "lib", "stub.pyi"), blob)
	writeFile(t, filepath.Join(pyDir, "local.notes"), []byte("keep\n"))

	res, err := CleanBuildOutput(ws, gitx.Git{}, nil)
	if err != nil {
		t.Fatalf("CleanBuildOutput: %v", err)
	}
	if len(res.Skipped) != 0 {
		t.Fatalf("unexpected skipped: %v", res.Skipped)
	}

	gotRels := make([]string, 0, len(res.Removed))
	for _, r := range res.Removed {
		gotRels = append(gotRels, r.Rel)
	}
	slices.Sort(gotRels)
	wantRels := []string{
		"py-app/.venv",
		"py-app/.venv-types",
		"rust-app/target",
		"web-app/build",
		"web-app/dist",
		"web-app/node_modules",
		"web-app/packages/ui/dist",
	}
	if !slices.Equal(gotRels, wantRels) {
		t.Errorf("removed = %v, want %v", gotRels, wantRels)
	}
	if res.Bytes <= 0 {
		t.Errorf("freed bytes = %d, want > 0", res.Bytes)
	}

	// Build output is gone.
	assertGone(t, filepath.Join(rustDir, "target"))
	assertGone(t, filepath.Join(nodeDir, "node_modules"))
	assertGone(t, filepath.Join(nodeDir, "dist"))
	assertGone(t, filepath.Join(nodeDir, "build"))
	assertGone(t, filepath.Join(nodeDir, "packages", "ui", "dist"))
	assertGone(t, filepath.Join(pyDir, ".venv"))
	assertGone(t, filepath.Join(pyDir, ".venv-types"))

	// Source, git, and untracked/ignored non-build files are kept.
	assertExists(t, filepath.Join(rustDir, ".git"))
	assertExists(t, filepath.Join(rustDir, "Cargo.toml"))
	assertExists(t, filepath.Join(rustDir, "src", "main.rs"))
	assertExists(t, filepath.Join(rustDir, "notes.txt"))
	assertExists(t, filepath.Join(rustDir, ".env"))
	assertExists(t, filepath.Join(nodeDir, "src", "index.ts"))
	assertExists(t, filepath.Join(nodeDir, "scratch.md"))
	assertExists(t, filepath.Join(pyDir, "app.py"))
	assertExists(t, filepath.Join(pyDir, "local.notes"))
}

// CleanBuildOutput keeps anything that fails any safety check: not ignored,
// tracked file inside, inner .git, missing manifest, dist/build without a
// package.json "build" script, or a symlink pointing outside the workspace.
func TestCleanBuildOutputSafetyGuards(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	outside := t.TempDir()

	// 1. Not ignored by git
	notIgnored := filepath.Join(ws, "not-ignored")
	initTestRepo(t, notIgnored, map[string]string{
		"Cargo.toml": "[package]\nname = \"x\"\n",
	})
	writeFile(t, filepath.Join(notIgnored, "target", "a"), []byte("keep"))

	// 2. Ignored, but tracks a file inside it
	trackedInside := filepath.Join(ws, "tracked-inside")
	initTestRepo(t, trackedInside, map[string]string{
		".gitignore": "target/\n",
		"Cargo.toml": "[package]\nname = \"x\"\n",
	})
	writeFile(t, filepath.Join(trackedInside, "target", "tracked.txt"), []byte("keep"))
	git := gitx.Git{}
	if _, err := git.Run(trackedInside, nil, "add", "-f", "target/tracked.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Run(trackedInside, nil, "commit", "-q", "-m", "track file in target"); err != nil {
		t.Fatal(err)
	}

	// 3. Holds an inner .git repository
	innerGit := filepath.Join(ws, "inner-git")
	initTestRepo(t, innerGit, map[string]string{
		".gitignore":     ".venv/\n",
		"pyproject.toml": "[project]\nname = \"x\"\n",
	})
	writeFile(t, filepath.Join(innerGit, ".venv", "pyvenv.cfg"), []byte("home = /usr/bin\n"))
	writeFile(t, filepath.Join(innerGit, ".venv", "src", "editable", ".git", "HEAD"), []byte("ref: refs/heads/main\n"))

	// 4. Missing manifest or missing pyvenv.cfg
	noManifest := filepath.Join(ws, "no-manifest")
	initTestRepo(t, noManifest, map[string]string{
		".gitignore": "target/\nnode_modules/\n.venv/\n",
	})
	writeFile(t, filepath.Join(noManifest, "target", "a"), []byte("keep"))
	writeFile(t, filepath.Join(noManifest, "node_modules", "a"), []byte("keep"))
	writeFile(t, filepath.Join(noManifest, ".venv", "pyvenv.cfg"), []byte("home = /usr/bin\n"))

	noPyvenv := filepath.Join(ws, "no-pyvenv")
	initTestRepo(t, noPyvenv, map[string]string{
		".gitignore":     ".venv/\n",
		"pyproject.toml": "[project]\nname = \"x\"\n",
	})
	writeFile(t, filepath.Join(noPyvenv, ".venv", "data.txt"), []byte("not a venv"))

	// 5. dist/ and build/ beside package.json WITHOUT a "build" script
	noBuildScript := filepath.Join(ws, "no-build-script")
	initTestRepo(t, noBuildScript, map[string]string{
		".gitignore":   "dist/\nbuild/\n",
		"package.json": `{"name":"x","description":"build: hand-made","scripts":{"test":"vitest"}}`,
	})
	writeFile(t, filepath.Join(noBuildScript, "dist", "artifact"), []byte("keep"))
	writeFile(t, filepath.Join(noBuildScript, "build", "artifact"), []byte("keep"))

	// 6. Symlinked directory pointing outside the workspace
	extRepo := filepath.Join(outside, "ext-rust")
	initTestRepo(t, extRepo, map[string]string{
		".gitignore": "target/\n",
		"Cargo.toml": "[package]\nname = \"ext\"\n",
	})
	writeFile(t, filepath.Join(extRepo, "target", "keep"), []byte("outside"))
	if err := os.Symlink(extRepo, filepath.Join(ws, "linked-repo")); err != nil {
		t.Fatal(err)
	}

	res, err := CleanBuildOutput(ws, git, nil)
	if err != nil {
		t.Fatalf("CleanBuildOutput: %v", err)
	}
	if len(res.Removed) != 0 {
		t.Errorf("removed = %v, want nothing removed", res.Removed)
	}

	assertExists(t, filepath.Join(notIgnored, "target", "a"))
	assertExists(t, filepath.Join(trackedInside, "target", "tracked.txt"))
	assertExists(t, filepath.Join(innerGit, ".venv", "pyvenv.cfg"))
	assertExists(t, filepath.Join(noManifest, "target", "a"))
	assertExists(t, filepath.Join(noManifest, "node_modules", "a"))
	assertExists(t, filepath.Join(noManifest, ".venv", "pyvenv.cfg"))
	assertExists(t, filepath.Join(noPyvenv, ".venv", "data.txt"))
	assertExists(t, filepath.Join(noBuildScript, "dist", "artifact"))
	assertExists(t, filepath.Join(noBuildScript, "build", "artifact"))
	assertExists(t, filepath.Join(extRepo, "target", "keep"))
}

// CleanBuildOutput leaves build output untouched when any process uses the
// workspace.
func TestCleanBuildOutputSkipsWhenWorkspaceInUse(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	rustDir := filepath.Join(ws, "rust-app")
	initTestRepo(t, rustDir, map[string]string{
		".gitignore": "target/\n",
		"Cargo.toml": "[package]\nname = \"demo\"\n",
	})
	writeFile(t, filepath.Join(rustDir, "target", "debug", "demo"), []byte("bin"))

	res, err := CleanBuildOutput(ws, gitx.Git{}, busyLive{roots: []string{"process cargo (pid 99) at " + rustDir}})
	if err != nil {
		t.Fatalf("CleanBuildOutput: %v", err)
	}
	if len(res.Removed) != 0 {
		t.Errorf("removed = %v, want nothing removed while busy", res.Removed)
	}
	if len(res.Skipped) == 0 {
		t.Error("expected Skipped to report the live process")
	}
	assertExists(t, filepath.Join(rustDir, "target", "debug", "demo"))
}
