package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/manifest"
)

// workspaceWithRepo builds a workspace holding one repository subdirectory. That
// shape is the whole reason FindWorkspace exists: the work is done in the
// subdirectory, not at the workspace root.
func workspaceWithRepo(t *testing.T) (ws, repoDir string) {
	t.Helper()
	ws = t.TempDir()
	m := &manifest.Manifest{Name: "example", Clones: map[string]string{"repo": "git@example.com:owner/repo.git"}}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	repoDir = filepath.Join(ws, "repo")
	if err := os.MkdirAll(repoDir, 0o777); err != nil {
		t.Fatal(err)
	}
	return ws, repoDir
}

// It walks UP. The leaf of the working directory is not the answer -- it is the
// repository's name, and two workspaces can hold repositories called the same
// thing -- and neither is the working directory itself, which is wherever the
// work happens to be.
func TestFindWorkspaceWalksUpFromTheRepoSubdirectory(t *testing.T) {
	ws, repoDir := workspaceWithRepo(t)
	deep := filepath.Join(repoDir, "internal", "somewhere")
	if err := os.MkdirAll(deep, 0o777); err != nil {
		t.Fatal(err)
	}

	// t.TempDir can hand back a path through a symlink, so compare against the
	// resolver's own answer for the root rather than against the raw string.
	want, err := FindWorkspace(ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, start := range []string{ws, repoDir, deep} {
		got, err := FindWorkspace(start)
		if err != nil {
			t.Fatalf("FindWorkspace(%s): %v", start, err)
		}
		if got != want {
			t.Errorf("FindWorkspace(%s) = %s, want %s", start, got, want)
		}
	}
}

func TestFindWorkspaceRefusesOutsideAnyWorkspace(t *testing.T) {
	// A bare temp directory has no manifest above it, up to the filesystem root.
	_, err := FindWorkspace(t.TempDir())
	if err == nil {
		t.Fatal("FindWorkspace found a workspace where there is none")
	}
	if !strings.Contains(err.Error(), manifest.FileName) || !strings.Contains(err.Error(), "fix:") {
		t.Errorf("error %q does not name the file it looked for and the fix", err)
	}
}

// ResolveWorkspace is the strict one and must stay strict: `facet sync` acting
// on a parent directory because the one it was given has no manifest would be a
// surprise with consequences. This is the guard on the two not converging.
func TestResolveWorkspaceDoesNotWalkUp(t *testing.T) {
	_, repoDir := workspaceWithRepo(t)
	got, err := ResolveWorkspace(repoDir)
	if err != nil {
		t.Fatalf("ResolveWorkspace(%s): %v", repoDir, err)
	}
	if filepath.Base(got) != "repo" {
		t.Errorf("ResolveWorkspace(%s) = %s; it resolved somewhere other than the directory it was given", repoDir, got)
	}
}

func isolateConfigEnv(t *testing.T) (home, xdg, workspaces string) {
	t.Helper()
	tmp := t.TempDir()
	home = filepath.Join(tmp, "home")
	xdg = filepath.Join(tmp, "xdg")
	workspaces = filepath.Join(tmp, "workspaces")
	for _, d := range []string{home, xdg, workspaces} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("FACET_WORKSPACES", workspaces)
	t.Setenv("FACET_PROJECTS", filepath.Join(tmp, "projects"))
	t.Setenv("FACET_MIRRORS", "")
	t.Setenv("FACET_ROUTING", "")
	t.Setenv("FACET_KNOWLEDGE", "")
	return home, xdg, workspaces
}

func TestLoadDefaultsToXDGConfigHome(t *testing.T) {
	_, xdg, _ := isolateConfigEnv(t)

	r, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	wantRouting := filepath.Join(xdg, "facet", "routing.json")
	wantKnowledge := filepath.Join(xdg, "facet", "knowledge")
	if r.Routing != wantRouting {
		t.Errorf("Routing = %q, want %q", r.Routing, wantRouting)
	}
	if r.Knowledge != wantKnowledge {
		t.Errorf("Knowledge = %q, want %q", r.Knowledge, wantKnowledge)
	}
}

func TestLoadDefaultsToHomeDotConfigWithoutXDG(t *testing.T) {
	home, _, _ := isolateConfigEnv(t)
	t.Setenv("XDG_CONFIG_HOME", "")

	r, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	wantRouting := filepath.Join(home, ".config", "facet", "routing.json")
	wantKnowledge := filepath.Join(home, ".config", "facet", "knowledge")
	if r.Routing != wantRouting {
		t.Errorf("Routing = %q, want %q", r.Routing, wantRouting)
	}
	if r.Knowledge != wantKnowledge {
		t.Errorf("Knowledge = %q, want %q", r.Knowledge, wantKnowledge)
	}
}

func TestLoadIgnoresOldWorkspacesRootLocations(t *testing.T) {
	_, xdg, workspaces := isolateConfigEnv(t)

	// A routing table and knowledge dir left under the workspaces root are not read.
	oldRouting := filepath.Join(workspaces, ".tools", "routing.json")
	if err := os.MkdirAll(filepath.Dir(oldRouting), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldRouting, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspaces, ".knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}

	r, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	wantRouting := filepath.Join(xdg, "facet", "routing.json")
	wantKnowledge := filepath.Join(xdg, "facet", "knowledge")
	if r.Routing != wantRouting || r.Knowledge != wantKnowledge {
		t.Errorf("got (%q, %q), want (%q, %q)", r.Routing, r.Knowledge, wantRouting, wantKnowledge)
	}

	// Explicit env vars override the defaults.
	customRouting := filepath.Join(t.TempDir(), "custom-routing.json")
	customKnowledge := filepath.Join(t.TempDir(), "custom-knowledge")
	t.Setenv("FACET_ROUTING", customRouting)
	t.Setenv("FACET_KNOWLEDGE", customKnowledge)
	r, err = Load()
	if err != nil {
		t.Fatalf("Load with overrides: %v", err)
	}
	if r.Routing != customRouting || r.Knowledge != customKnowledge {
		t.Errorf("got (%q, %q), want overrides (%q, %q)", r.Routing, r.Knowledge, customRouting, customKnowledge)
	}
}
