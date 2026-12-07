package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/config"
	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/knowledge"
	"github.com/bottega-cereghino/facet/internal/manifest"
)

// A fragment with no review date is stale and says so, instead of printing
// "reviewed " followed by nothing.
func TestStaleNoteNamesWhyAFragmentIsStale(t *testing.T) {
	now := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	for reviewed, want := range map[string]string{
		"2026-10-01": "",
		"2026-01-01": "  (STALE -- reviewed 2026-01-01)",
		"":           "  (STALE -- never reviewed: no last_reviewed date)",
		"last week":  "  (STALE -- last_reviewed last week is not a YYYY-MM-DD date)",
	} {
		f := knowledge.Fragment{Meta: knowledge.Meta{LastReviewed: reviewed}}
		if got := staleNote(f, now); got != want {
			t.Errorf("staleNote(%q) = %q, want %q", reviewed, got, want)
		}
	}
}

type spawnTestGH struct {
	fakeGH
	issue      *ghx.Issue
	boardMoved bool
}

func (s *spawnTestGH) ViewIssue(_ string, _ int) (*ghx.Issue, error) {
	return s.issue, nil
}

func (s *spawnTestGH) SetIssueStatus(_ ghx.ProjectTarget, _ string) error {
	s.boardMoved = true
	return nil
}

func initTestRepo(t *testing.T, dir string, brokenHead bool) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	mustGit := func(args ...string) {
		t.Helper()
		if _, err := git.Run(dir, nil, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	mustGit("init", "-q", "-b", "main")
	mustGit("config", "user.email", "t@example.com")
	mustGit("config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("hello\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	mustGit("add", "-A")
	mustGit("commit", "-qm", "init")
	if brokenHead {
		// Point HEAD at a branch that does not exist: git clone --no-checkout
		// fetches objects and writes .git, then git reset --hard HEAD fails.
		mustGit("symbolic-ref", "HEAD", "refs/heads/no-such-branch")
	}
	return dir
}

func setupSpawnTestEnv(t *testing.T, homeURL, extraURL string) (wsRoot string, fake *spawnTestGH) {
	t.Helper()
	prevCheck := checkSSHKey
	checkSSHKey = func(string) []ghx.Problem { return nil }
	t.Cleanup(func() { checkSSHKey = prevCheck })

	root := t.TempDir()
	wsRoot = filepath.Join(root, "Workspaces")
	projects := filepath.Join(root, "Projects")
	mirrors := filepath.Join(projects, ".mirrors")
	knowledgeDir := filepath.Join(root, "Knowledge")
	for _, d := range []string{wsRoot, projects, mirrors, knowledgeDir} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}

	routingPath := filepath.Join(root, "routing.json")
	cfg := map[string]any{
		"version": 1,
		"repos": map[string]any{
			"home":  map[string]any{"dir": "home", "url": homeURL},
			"extra": map[string]any{"dir": "extra", "url": extraURL},
		},
		"ownerRepoToKey": map[string]string{
			"acme/home":  "home",
			"acme/extra": "extra",
		},
		"project": map[string]any{
			"owner":   "acme",
			"number":  1,
			"onSpawn": "In progress",
		},
		"aliases":         map[string]any{},
		"areaMap":         map[string]any{},
		"knowledgeByArea": map[string]any{},
		"pathHints":       map[string]any{},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(routingPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	prevRoots := roots
	roots = config.Roots{
		Workspaces: wsRoot,
		Projects:   projects,
		Mirrors:    mirrors,
		Routing:    routingPath,
		Knowledge:  knowledgeDir,
	}
	t.Cleanup(func() { roots = prevRoots })

	fake = &spawnTestGH{
		issue: &ghx.Issue{
			Number: 1,
			Title:  "test checkout failure",
			State:  "OPEN",
			URL:    "https://github.com/acme/home/issues/1",
		},
	}
	prevGH := gh
	gh = fake
	t.Cleanup(func() { gh = prevGH })

	return wsRoot, fake
}

// When a non-home clone's final checkout fails, createClone keeps the clone
// with its .git directory so fetched objects are not lost. Spawn must still
// treat that clone as failed: report Workspace INCOMPLETE, return an error,
// skip moving the board, and launch nothing (#604).
func TestSpawnReportsIncompleteWhenNonHomeCloneCheckoutFails(t *testing.T) {
	origins := t.TempDir()
	homeOrigin := initTestRepo(t, filepath.Join(origins, "home"), false)
	extraOrigin := initTestRepo(t, filepath.Join(origins, "extra"), true)
	wsRoot, fake := setupSpawnTestEnv(t, homeOrigin, extraOrigin)

	sentinel := filepath.Join(t.TempDir(), "launched")
	err := runSpawn(spawnOpts{
		Number:     1,
		Repo:       "acme/home",
		Add:        []string{"extra"},
		Yes:        true,
		NoBranch:   true,
		NoWorktree: true,
		Launch:     launch{Exec: "touch " + sentinel},
	})
	if err == nil {
		t.Fatal("runSpawn succeeded despite extra clone's checkout failing")
	}
	if !strings.Contains(err.Error(), "extra") {
		t.Errorf("error %q does not name the failed clone %q", err, "extra")
	}
	if fake.boardMoved {
		t.Error("board was moved even though a clone failed")
	}
	if _, statErr := os.Stat(sentinel); statErr == nil {
		t.Error("--exec launched even though the workspace is incomplete")
	}
	// Confirm the defect's precondition: the clone's .git was kept on disk.
	ws := filepath.Join(wsRoot, "iss-home-1-test-checkout-failure")
	if _, statErr := os.Stat(filepath.Join(ws, "extra", ".git")); statErr != nil {
		t.Errorf("expected failed clone's .git to be kept on disk: %v", statErr)
	}
}

// When the home clone's final checkout fails, spawn must refuse with the
// home-clone error instead of announcing the workspace as ready (#604).
func TestSpawnRefusesWhenHomeCloneCheckoutFails(t *testing.T) {
	origins := t.TempDir()
	homeOrigin := initTestRepo(t, filepath.Join(origins, "home"), true)
	extraOrigin := initTestRepo(t, filepath.Join(origins, "extra"), false)
	_, fake := setupSpawnTestEnv(t, homeOrigin, extraOrigin)

	sentinel := filepath.Join(t.TempDir(), "launched")
	err := runSpawn(spawnOpts{
		Number:     1,
		Repo:       "acme/home",
		Yes:        true,
		NoBranch:   true,
		NoWorktree: true,
		Launch:     launch{Exec: "touch " + sentinel},
	})
	if err == nil {
		t.Fatal("runSpawn succeeded despite home clone's checkout failing")
	}
	if !strings.Contains(err.Error(), "home") {
		t.Errorf("error %q does not name the home clone", err)
	}
	if fake.boardMoved {
		t.Error("board was moved even though the home clone failed")
	}
	if _, statErr := os.Stat(sentinel); statErr == nil {
		t.Error("--exec launched even though the home clone failed")
	}
}

// racingSpawnGH simulates a second spawn creating the workspace directory
// between runSpawn's early Stat check and its directory creation.
type racingSpawnGH struct {
	fakeGH
	wsDir string
	iss   *ghx.Issue
}

func (r *racingSpawnGH) ViewIssue(_ string, _ int) (*ghx.Issue, error) {
	return r.iss, nil
}

func (r *racingSpawnGH) DevelopBranch(_ string, _ int, _, branch string) (string, error) {
	if err := os.MkdirAll(r.wsDir, 0o777); err != nil {
		return "", err
	}
	return branch, nil
}

// Two spawns of the same issue must not build into the same directory: the
// second must fail when creating the directory exclusively.
func TestSpawnCreatesWorkspaceDirExclusively(t *testing.T) {
	tmp := t.TempDir()
	wsRoot := filepath.Join(tmp, "workspaces")
	routingPath := filepath.Join(tmp, "routing.json")
	if err := os.WriteFile(routingPath, []byte(`{
		"version": 1,
		"repos": {"app": {"dir": "app", "url": "`+filepath.ToSlash(filepath.Join(tmp, "absent.git"))+`"}},
		"ownerRepoToKey": {"acme/app": "app"}
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	wsDir := filepath.Join(wsRoot, "iss-app-7-hello")

	prevRoots := roots
	roots = config.Roots{Workspaces: wsRoot, Mirrors: filepath.Join(tmp, "mirrors"), Routing: routingPath}
	t.Cleanup(func() { roots = prevRoots })

	prevGH := gh
	gh = &racingSpawnGH{
		wsDir: wsDir,
		iss:   &ghx.Issue{Number: 7, Title: "hello", State: "OPEN", URL: "https://example.com/7"},
	}
	t.Cleanup(func() { gh = prevGH })

	err := runSpawn(spawnOpts{Number: 7, Repo: "acme/app", Slug: "hello", Yes: true})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("runSpawn = %v; want already exists refusal", err)
	}
	if _, statErr := os.Stat(manifest.Path(wsDir)); !os.IsNotExist(statErr) {
		t.Errorf("second spawn wrote .workspace.json into the existing directory")
	}
}
