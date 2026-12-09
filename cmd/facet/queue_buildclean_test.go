package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/gitx"
	"github.com/bottega-cereghino/facet/internal/workspace"
)

func initFakeStackWorkspace(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	g := gitx.Git{}
	initRepo := func(name string, files map[string]string) string {
		dir := filepath.Join(ws, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Run(dir, nil, "init", "-q"); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Run(dir, nil, "config", "user.email", "test@example.com"); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Run(dir, nil, "config", "user.name", "Test"); err != nil {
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
		if _, err := g.Run(dir, nil, "add", "."); err != nil {
			t.Fatal(err)
		}
		if _, err := g.Run(dir, nil, "commit", "-q", "-m", "init"); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	blob := bytes.Repeat([]byte("artifact\n"), 1024)
	write := func(p string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rust := initRepo("rust-svc", map[string]string{
		".gitignore":  "target/\n",
		"Cargo.toml":  "[package]\nname = \"svc\"\n",
		"src/main.rs": "fn main() {}\n",
	})
	write(filepath.Join(rust, "target", "debug", "svc"), blob)
	write(filepath.Join(rust, "notes.txt"), []byte("untracked note\n"))

	web := initRepo("web-ui", map[string]string{
		".gitignore":   "node_modules/\ndist/\nbuild/\n",
		"package.json": `{"name":"web","scripts":{"build":"vite build"}}`,
		"src/app.ts":   "export const ok = true;\n",
	})
	write(filepath.Join(web, "node_modules", "dep", "index.js"), blob)
	write(filepath.Join(web, "dist", "app.js"), blob)
	write(filepath.Join(web, "build", "app.js"), blob)
	write(filepath.Join(web, "scratch.txt"), []byte("keep me\n"))

	py := initRepo("py-job", map[string]string{
		".gitignore":     ".venv*\n",
		"pyproject.toml": "[project]\nname = \"job\"\n",
		"job.py":         "print('ok')\n",
	})
	write(filepath.Join(py, ".venv", "pyvenv.cfg"), []byte("home = /usr/bin\n"))
	write(filepath.Join(py, ".venv", "lib", "mod.py"), blob)
	write(filepath.Join(py, "todo.txt"), []byte("keep me\n"))

	return ws
}

type testBusyLive struct {
	roots []string
}

func (testBusyLive) Live(string, string) bool { return false }

func (b testBusyLive) LiveRoots(string) ([]string, error) { return b.roots, nil }

func TestQueueDropsBuildOutputAfterRunEnds(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail bool
	}{
		{name: "exit 0", fail: false},
		{name: "exit 1", fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := initFakeStackWorkspace(t)
			var buf bytes.Buffer
			cfg := queueConfig{
				Repos:  []string{"acme/widgets"},
				Label:  "next",
				Agents: []queueAgent{{Command: []string{"fake-agent"}}},
				Max:    1,
				Wait:   1,
			}
			r, err := newQueueRunner(cfg, queueEnv{
				spawn: func(string, int) (string, error) { return ws, nil },
				run: func(context.Context, string, []string) error {
					if tc.fail {
						return exec.Command("sh", "-c", "exit 1").Run()
					}
					return nil
				},
				cleanBuild: func(dir string) (workspace.BuildCleanResult, error) {
					return workspace.CleanBuildOutput(dir, gitx.Git{}, nil)
				},
				out: &buf,
			}, false)
			if err != nil {
				t.Fatal(err)
			}
			iss := queuedIssue{Repo: "acme/widgets", Issue: openIssue(7, "2026-01-02T00:00:00Z")}
			r.runOne(context.Background(), []queuedIssue{iss}, resolvedAgent{agent: r.cfg.Agents[0]}, "")

			for _, gone := range []string{
				filepath.Join(ws, "rust-svc", "target"),
				filepath.Join(ws, "web-ui", "node_modules"),
				filepath.Join(ws, "web-ui", "dist"),
				filepath.Join(ws, "web-ui", "build"),
				filepath.Join(ws, "py-job", ".venv"),
			} {
				if _, err := os.Lstat(gone); !os.IsNotExist(err) {
					t.Errorf("expected %s to be deleted after run, err=%v", gone, err)
				}
			}
			for _, kept := range []string{
				filepath.Join(ws, "rust-svc", "src", "main.rs"),
				filepath.Join(ws, "rust-svc", "notes.txt"),
				filepath.Join(ws, "web-ui", "src", "app.ts"),
				filepath.Join(ws, "web-ui", "scratch.txt"),
				filepath.Join(ws, "py-job", "job.py"),
				filepath.Join(ws, "py-job", "todo.txt"),
			} {
				if _, err := os.Lstat(kept); err != nil {
					t.Errorf("expected %s to be kept after run, err=%v", kept, err)
				}
			}
			logOut := buf.String()
			if !strings.Contains(logOut, "acme/widgets#7: dropped 5 build folders (") {
				t.Errorf("expected log to report freed build folders, got:\n%s", logOut)
			}
		})
	}
}

func TestQueueDropsBuildOutputAfterFixRunEnds(t *testing.T) {
	ws := initFakeStackWorkspace(t)
	var buf bytes.Buffer
	cfg := queueConfig{
		Repos:  []string{"acme/widgets"},
		Label:  "next",
		Agents: []queueAgent{{Command: []string{"fake-agent"}}},
		Fix: &queueFix{
			Command: []string{"fake-fix"},
			Tries:   2,
		},
		Max:  1,
		Wait: 1,
	}
	r, err := newQueueRunner(cfg, queueEnv{
		spawn: func(string, int) (string, error) { return ws, nil },
		run:   func(context.Context, string, []string) error { return nil },
		cleanBuild: func(dir string) (workspace.BuildCleanResult, error) {
			return workspace.CleanBuildOutput(dir, gitx.Git{}, nil)
		},
		out: &buf,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	job := &fixJob{
		iss:    queuedIssue{Repo: "acme/widgets", Issue: openIssue(9, "2026-01-02T00:00:00Z")},
		pr:     redPR(12, "feature/9-fix"),
		reason: "ci red",
		try:    1,
	}
	if !r.runFix(context.Background(), job) {
		t.Fatal("expected runFix to report started")
	}
	if _, err := os.Lstat(filepath.Join(ws, "rust-svc", "target")); !os.IsNotExist(err) {
		t.Errorf("expected rust-svc/target to be deleted after fix run, err=%v", err)
	}
	if _, err := os.Lstat(filepath.Join(ws, "rust-svc", "notes.txt")); err != nil {
		t.Errorf("expected untracked non-build file to stay, err=%v", err)
	}
	if got := buf.String(); !strings.Contains(got, "acme/widgets#9: dropped 5 build folders (") {
		t.Errorf("expected log to report freed build folders, got:\n%s", got)
	}
}

func TestQueueSkipsBuildCleanupWhenWorkspaceInUse(t *testing.T) {
	ws := initFakeStackWorkspace(t)
	var buf bytes.Buffer
	cfg := queueConfig{
		Repos:  []string{"acme/widgets"},
		Label:  "next",
		Agents: []queueAgent{{Command: []string{"fake-agent"}}},
		Max:    1,
		Wait:   1,
	}
	r, err := newQueueRunner(cfg, queueEnv{
		spawn: func(string, int) (string, error) { return ws, nil },
		run:   func(context.Context, string, []string) error { return nil },
		cleanBuild: func(dir string) (workspace.BuildCleanResult, error) {
			return workspace.CleanBuildOutput(dir, gitx.Git{}, testBusyLive{
				roots: []string{"process node (pid 42) at " + dir},
			})
		},
		out: &buf,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	iss := queuedIssue{Repo: "acme/widgets", Issue: openIssue(11, "2026-01-02T00:00:00Z")}
	r.runOne(context.Background(), []queuedIssue{iss}, resolvedAgent{agent: r.cfg.Agents[0]}, "")

	if _, err := os.Lstat(filepath.Join(ws, "rust-svc", "target")); err != nil {
		t.Errorf("expected target to stay while workspace is in use, err=%v", err)
	}
	if got := buf.String(); !strings.Contains(got, "acme/widgets#11: kept build output (in use:") {
		t.Errorf("expected log to report skipped cleanup, got:\n%s", got)
	}
}
