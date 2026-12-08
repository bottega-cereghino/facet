package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/mergehold"
)

// fakeCanon maps the old owner to the new one and knows one rename.
func fakeCanon(repo string) (string, error) {
	switch {
	case strings.HasPrefix(repo, "old-owner/"):
		return "new-org/" + strings.TrimPrefix(repo, "old-owner/"), nil
	case repo == "new-org/was-called":
		return "new-org/is-called", nil
	case strings.HasPrefix(repo, "new-org/"):
		return repo, nil
	}
	return "", errors.New("not found")
}

func movedState() *queueState {
	st := newQueueState()
	st.Started["old-owner/hosting#548"] = startedIssue{Repo: "old-owner/hosting", Number: 548, Marker: "m"}
	st.Started["new-org/hosting#1"] = startedIssue{Repo: "new-org/hosting", Number: 1}
	st.Fixes["old-owner/rito#226"] = &fixRecord{PR: 9, Runs: 2}
	st.Done["new-org/was-called#3"] = time.Unix(1, 0)
	st.Starts = []startedIssue{{Repo: "old-owner/hosting", Number: 548}}
	return st
}

func TestCanonicalizeQueueStateMovesEveryKey(t *testing.T) {
	st := movedState()
	n, err := canonicalizeQueueState(st, fakeCanon)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("moved %d keys, want 3", n)
	}
	if s, ok := st.Started["new-org/hosting#548"]; !ok || s.Repo != "new-org/hosting" || s.Marker != "m" {
		t.Errorf("started not moved intact: %+v", st.Started)
	}
	if _, ok := st.Started["old-owner/hosting#548"]; ok {
		t.Error("old started key kept")
	}
	if r := st.Fixes["new-org/rito#226"]; r == nil || r.Runs != 2 {
		t.Errorf("fixes not moved: %+v", st.Fixes)
	}
	if _, ok := st.Done["new-org/is-called#3"]; !ok {
		t.Errorf("a renamed repo's key not moved: %+v", st.Done)
	}
	if st.Starts[0].Repo != "new-org/hosting" {
		t.Errorf("starts repo %q", st.Starts[0].Repo)
	}
}

func TestCanonicalizeQueueStateRefusesACollision(t *testing.T) {
	st := newQueueState()
	st.Fixes["old-owner/a#1"] = &fixRecord{Runs: 1}
	st.Fixes["new-org/a#1"] = &fixRecord{Runs: 2}
	if _, err := canonicalizeQueueState(st, fakeCanon); err == nil || !strings.Contains(err.Error(), "new-org/a#1") {
		t.Fatalf("want a collision error, got %v", err)
	}
	if st.Fixes["old-owner/a#1"] == nil {
		t.Error("state changed despite the error")
	}
}

func TestCanonicalizeQueueStateLeavesStateWhenARepoCannotBeResolved(t *testing.T) {
	st := movedState()
	st.Done["gone/x#1"] = time.Unix(2, 0)
	if _, err := canonicalizeQueueState(st, fakeCanon); err == nil {
		t.Fatal("want an error")
	}
	if _, ok := st.Started["old-owner/hosting#548"]; !ok {
		t.Error("state changed despite the error")
	}
}

func TestMigrateQueueStateFileBacksUpFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := movedState().save(path); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	backup, n, err := migrateQueueStateFile(path, fakeCanon, time.Date(2026, 12, 7, 1, 2, 3, 0, time.UTC))
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !strings.HasSuffix(backup, ".bak-20261207T010203Z") {
		t.Errorf("backup %q", backup)
	}
	if got, _ := os.ReadFile(backup); string(got) != string(before) {
		t.Error("backup differs from the original file")
	}
	st, err := loadQueueState(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Fixes["new-org/rito#226"]; !ok {
		t.Errorf("file not migrated: %+v", st.Fixes)
	}
	// A second run finds nothing to move and writes no backup.
	backup, n, err = migrateQueueStateFile(path, fakeCanon, time.Now())
	if err != nil || n != 0 || backup != "" {
		t.Errorf("second run: %q %d %v", backup, n, err)
	}
}

func TestMigrateQueueStateFileRefusesWhileTheQueueRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := movedState().save(path); err != nil {
		t.Fatal(err)
	}
	release, err := lockQueueState(path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, _, err := migrateQueueStateFile(path, fakeCanon, time.Now()); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("want an in-use refusal, got %v", err)
	}
}

func startEnv() queueEnv {
	return queueEnv{
		canonical: fakeCanon,
		now:       func() time.Time { return time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) },
	}
}

func TestCanonicalizeQueueStartRenamesReposAndState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := movedState().save(path); err != nil {
		t.Fatal(err)
	}
	cfg := queueConfig{
		State: path,
		Repos: []string{"old-owner/hosting", "new-org/hosting", "new-org/was-called"},
		Manual: &mergehold.Policy{
			Paths: []string{"x"},
			Repos: map[string]mergehold.Rule{"old-owner/hosting": {}},
		},
	}
	got, notes, err := canonicalizeQueueStart(cfg, startEnv())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"new-org/hosting", "new-org/is-called"}; strings.Join(got.Repos, ",") != strings.Join(want, ",") {
		t.Errorf("repos %v, want %v", got.Repos, want)
	}
	if _, ok := got.Manual.Repos["new-org/hosting"]; !ok || len(got.Manual.Repos) != 1 {
		t.Errorf("manual repos not moved: %v", got.Manual.Repos)
	}
	if _, ok := cfg.Manual.Repos["old-owner/hosting"]; !ok {
		t.Error("the caller's policy was changed")
	}
	if len(notes) == 0 {
		t.Error("no note about the move")
	}
	st, err := loadQueueState(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Started["new-org/hosting#548"]; !ok {
		t.Errorf("state not re-keyed: %+v", st.Started)
	}
	if m, _ := filepath.Glob(path + ".bak-*"); len(m) != 1 {
		t.Errorf("backups %v, want one", m)
	}
}

func TestCanonicalizeQueueStartKeepsNamesWhenGitHubFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := movedState().save(path); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	cfg := queueConfig{State: path, Repos: []string{"old-owner/hosting", "unknown/repo"}}
	got, notes, err := canonicalizeQueueStart(cfg, startEnv())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Repos, ",") != "old-owner/hosting,unknown/repo" || len(notes) != 1 {
		t.Errorf("repos %v notes %v", got.Repos, notes)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("state changed")
	}
}

func TestCanonicalizeQueueStartStopsOnACollision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := newQueueState()
	st.Started["old-owner/hosting#1"] = startedIssue{Repo: "old-owner/hosting", Number: 1}
	st.Started["new-org/hosting#1"] = startedIssue{Repo: "new-org/hosting", Number: 1}
	if err := st.save(path); err != nil {
		t.Fatal(err)
	}
	cfg := queueConfig{State: path, Repos: []string{"new-org/hosting"}}
	if _, _, err := canonicalizeQueueStart(cfg, startEnv()); err == nil {
		t.Fatal("want an error for two records on one key")
	}
}
