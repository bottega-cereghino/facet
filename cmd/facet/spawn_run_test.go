package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/config"
	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/knowledge"
	"github.com/bottega-cereghino/facet/internal/manifest"
)

// A clone that failed leaves no repository behind, and Sync only warns about
// it. missingClones is what stops spawn announcing that workspace as ready
// (facet#170): it names every declared clone that is not a repository on disk,
// and nothing else.
func TestMissingClonesNamesWhatSyncCouldNotClone(t *testing.T) {
	ws := t.TempDir()
	m := &manifest.Manifest{Name: "w", Clones: map[string]string{
		"home":   "git@example.com:o/home.git",
		"absent": "git@example.com:o/absent.git",
		"empty":  "git@example.com:o/empty.git",
	}}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	if _, err := git.Run(ws, nil, "init", "-q", filepath.Join(ws, "home")); err != nil {
		t.Fatal(err)
	}
	// A directory left behind that is not a repository counts as missing too.
	if err := os.MkdirAll(filepath.Join(ws, "empty"), 0o777); err != nil {
		t.Fatal(err)
	}

	got, err := missingClones(ws)
	if err != nil {
		t.Fatalf("missingClones: %v", err)
	}
	if want := []string{"absent", "empty"}; !reflect.DeepEqual(got, want) {
		t.Errorf("missingClones = %v, want %v", got, want)
	}
}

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
