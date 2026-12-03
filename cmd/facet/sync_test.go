package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/config"
	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/manifest"
)

// withUnsoundCredential points gh at a logged-out status and stubs the
// SSH-key half of preflight, so a refusal is attributable to the credential
// check alone and not to the CI runner's absent SSH key.
func withUnsoundCredential(t *testing.T) {
	t.Helper()
	prevGH := gh
	gh = &fakeGH{auth: &ghx.AuthStatus{State: ghx.StateAbsent}}
	t.Cleanup(func() { gh = prevGH })

	prevCheck := checkSSHKey
	checkSSHKey = func(string) []ghx.Problem { return nil }
	t.Cleanup(func() { checkSSHKey = prevCheck })
}

// The workspace core works on plain git repositories and needs no forge, so
// sync and restore must not consult the GitHub credential at all. Until this
// was reversed they refused outright on any credential `facet preflight`
// disliked -- including a default `gh auth login` token -- even for a manifest
// naming only local repositories. A bad credential still surfaces, from git,
// at the clone that needs it.
func TestSyncIgnoresTheCredential(t *testing.T) {
	withUnsoundCredential(t)

	err := runSync(t.TempDir()+"/does-not-exist", false, false, false, false)
	if err == nil {
		t.Fatal("sync succeeded against a path that does not exist")
	}
	if !strings.Contains(err.Error(), "workspace path not found") {
		t.Errorf("sync must fail on the missing path, not on the credential: %v", err)
	}
}

func TestRestoreIgnoresTheCredential(t *testing.T) {
	withUnsoundCredential(t)
	prev := roots
	roots = config.Roots{Workspaces: t.TempDir()}
	t.Cleanup(func() { roots = prev })

	if err := runRestore(false); err != nil {
		t.Fatalf("restore over an empty root must succeed whatever the credential: %v", err)
	}
}

// restore must not stop at the first workspace whose sync errors: remaining
// workspaces still sync, and the error reports what failed.
func TestRestoreContinuesPastFailingWorkspace(t *testing.T) {
	tmp := t.TempDir()
	wsRoot := filepath.Join(tmp, "workspaces")
	projRoot := filepath.Join(tmp, "projects")
	if err := os.MkdirAll(filepath.Join(projRoot, "proj"), 0o777); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(wsRoot, "a-broken")
	good := filepath.Join(wsRoot, "b-good")
	for _, d := range []string{broken, good} {
		if err := os.MkdirAll(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	// Plain dir at link name makes a-broken fail sync with ErrNotALink.
	if err := os.MkdirAll(filepath.Join(broken, "link"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := (&manifest.Manifest{Name: "a-broken", Links: map[string]string{"link": "proj"}}).Write(broken); err != nil {
		t.Fatal(err)
	}
	if err := (&manifest.Manifest{Name: "b-good", Links: map[string]string{"link": "proj"}}).Write(good); err != nil {
		t.Fatal(err)
	}

	prev := roots
	roots = config.Roots{Workspaces: wsRoot, Projects: projRoot}
	t.Cleanup(func() { roots = prev })

	err := runRestore(false)
	if err == nil {
		t.Fatal("restore succeeded despite a-broken failing")
	}
	if !strings.Contains(err.Error(), "a-broken") {
		t.Errorf("error %q does not name the failing workspace", err)
	}
	if _, statErr := os.Lstat(filepath.Join(good, "link")); statErr != nil {
		t.Errorf("b-good was not synced after a-broken failed: %v", statErr)
	}
}
