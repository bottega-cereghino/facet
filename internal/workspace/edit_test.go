package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/config"
	"github.com/bottega-cereghino/facet/internal/fslink"
	"github.com/bottega-cereghino/facet/internal/gitx"
	"github.com/bottega-cereghino/facet/internal/lockfile"
	"github.com/bottega-cereghino/facet/internal/manifest"
)

func TestNewAddRemove(t *testing.T) {
	t.Parallel()
	roots, _, origin := setup(t)
	rep := quiet()

	ws, err := New(roots, gitx.Git{}, rep, NewOptions{Name: "demo", Description: "d"}, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddClone(roots, ws, gitx.Git{}, rep, "repo", origin, nil, nil, false, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws, "repo", "README")); err != nil {
		t.Fatalf("clone not created: %v", err)
	}

	// A clone's checkout survives removal from the manifest: it may hold the only
	// copy of unpushed work.
	res, err := Remove(ws, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if !res.WasClone || res.CheckoutLeft == "" {
		t.Errorf("Remove(clone) = %+v; the checkout must be reported as left behind", res)
	}
	if _, err := os.Stat(filepath.Join(ws, "repo", "README")); err != nil {
		t.Error("!!! Remove deleted a clone's checkout")
	}
	m, err := manifest.Read(ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, still := m.Clones["repo"]; still {
		t.Error("manifest entry survived")
	}
}

func TestNewRefusesExisting(t *testing.T) {
	t.Parallel()
	roots, _, _ := setup(t)
	if _, err := New(roots, gitx.Git{}, quiet(), NewOptions{Name: "demo"}, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(roots, gitx.Git{}, quiet(), NewOptions{Name: "demo"}, SyncOptions{}); err == nil {
		t.Error("New overwrote an existing workspace")
	}
}

func TestAddCloneRefusesNameUsedByALink(t *testing.T) {
	t.Parallel()
	roots, ws, origin := setup(t)
	m := &manifest.Manifest{Name: "w", Links: map[string]string{"x": "proj"}}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	err := AddClone(roots, ws, gitx.Git{}, quiet(), "x", origin, nil, nil, false, SyncOptions{})
	if err == nil {
		t.Error("AddClone accepted a name already used by a link")
	}
}

func TestRemoveUnknownEntry(t *testing.T) {
	t.Parallel()
	_, ws, _ := setup(t)
	m := &manifest.Manifest{Name: "w"}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	if _, err := Remove(ws, "nope"); err == nil {
		t.Error("Remove accepted an unknown entry")
	}
}

// `facet rm app` leaves the checkout on disk; `facet add link app ...` must not
// then declare a link over it, or the checkout, unpushed work and all, is
// judged by nothing. The refusal comes before the manifest is written.
func TestAddLinkRefusesARealDirectoryAtItsName(t *testing.T) {
	t.Parallel()
	roots, ws, origin := setup(t)
	if err := os.MkdirAll(filepath.Join(roots.Projects, "app"), 0o777); err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{Name: "w", Clones: map[string]string{"app": origin}}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(roots, ws, gitx.Git{}, quiet(), SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Remove(ws, "app"); err != nil {
		t.Fatal(err)
	}
	if err := AddLink(roots, ws, gitx.Git{}, quiet(), "app", "app", "", false, SyncOptions{}); err == nil {
		t.Fatal("AddLink accepted a name a real directory holds")
	}
	m, err := manifest.Read(ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Links["app"]; ok {
		t.Error("the refused link was written to the manifest")
	}
}

// A symlink at a name is a link; AddClone must not declare a clone there.
func TestAddCloneRefusesASymlinkAtItsName(t *testing.T) {
	t.Parallel()
	roots, ws, origin := setup(t)
	m := &manifest.Manifest{Name: "w"}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(ws, "x")); err != nil {
		t.Fatal(err)
	}
	if err := AddClone(roots, ws, gitx.Git{}, quiet(), "x", origin, nil, nil, false, SyncOptions{}); err == nil {
		t.Fatal("AddClone accepted a name a symlink holds")
	}
	m, err := manifest.Read(ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Clones["x"]; ok {
		t.Error("the refused clone was written to the manifest")
	}
}

// A hand edit can still declare a link where a real directory sits. Reap
// judges that directory like any file beside the clones, since only a symlink
// is a link.
func TestReapHoldsARealDirectoryAtALinkName(t *testing.T) {
	t.Parallel()
	_, ws, _ := setup(t)
	m := &manifest.Manifest{Name: "w", Links: map[string]string{"app": "app"}}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "app"), 0o777); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(ws, "app", "notes.txt"), "only copy\n")
	st, err := Inspect(ws, gitx.Git{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasBlocker(st, "app") {
		t.Errorf("reap would delete app/notes.txt, a real directory where a link was declared: %v", st.Blockers())
	}
}

// AddClone, AddLink, and Remove must serialise manifest rewrites with
// .facet-sync.lock so a concurrent sync cannot overwrite their edits.
func TestAddAndRemoveWaitForSyncLock(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(t *testing.T, roots config.Roots, ws, origin string)
		op    func(roots config.Roots, ws, origin string) error
		check func(t *testing.T, m *manifest.Manifest)
	}{
		{
			name: "AddClone",
			setup: func(t *testing.T, _ config.Roots, ws, _ string) {
				if err := (&manifest.Manifest{Name: "w"}).Write(ws); err != nil {
					t.Fatal(err)
				}
			},
			op: func(roots config.Roots, ws, origin string) error {
				return AddClone(roots, ws, gitx.Git{}, quiet(), "app", origin, nil, nil, false, SyncOptions{})
			},
			check: func(t *testing.T, m *manifest.Manifest) {
				if _, ok := m.Clones["app"]; !ok {
					t.Error("AddClone entry missing")
				}
			},
		},
		{
			name: "AddLink",
			setup: func(t *testing.T, roots config.Roots, ws, _ string) {
				if err := os.MkdirAll(filepath.Join(roots.Projects, "proj"), 0o777); err != nil {
					t.Fatal(err)
				}
				if err := (&manifest.Manifest{Name: "w"}).Write(ws); err != nil {
					t.Fatal(err)
				}
			},
			op: func(roots config.Roots, ws, _ string) error {
				return AddLink(roots, ws, gitx.Git{}, quiet(), "p", "proj", "", false, SyncOptions{})
			},
			check: func(t *testing.T, m *manifest.Manifest) {
				if _, ok := m.Links["p"]; !ok {
					t.Error("AddLink entry missing")
				}
			},
		},
		{
			name: "Remove",
			setup: func(t *testing.T, _ config.Roots, ws, origin string) {
				m := &manifest.Manifest{Name: "w", Clones: map[string]string{"app": origin}}
				if err := m.Write(ws); err != nil {
					t.Fatal(err)
				}
			},
			op: func(_ config.Roots, ws, _ string) error {
				_, err := Remove(ws, "app")
				return err
			},
			check: func(t *testing.T, m *manifest.Manifest) {
				if _, ok := m.Clones["app"]; ok {
					t.Error("Remove entry survived")
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			roots, ws, origin := setup(t)
			tc.setup(t, roots, ws, origin)

			lockPath := filepath.Join(ws, syncLockName)
			locked := make(chan struct{})
			release := make(chan struct{})
			lockDone := make(chan error, 1)
			go func() {
				lockDone <- lockfile.With(lockPath, lockfile.Options{Poll: 10 * time.Millisecond}, func() error {
					// Read before releasing, as a running Sync does at start,
					// then write back before releasing: any unlocked edit in
					// between is undone.
					m, err := manifest.Read(ws)
					if err != nil {
						return err
					}
					close(locked)
					<-release
					m.Origins["captured"] = "https://example.com/captured.git"
					return m.Write(ws)
				})
			}()
			<-locked

			opDone := make(chan error, 1)
			go func() {
				opDone <- tc.op(roots, ws, origin)
			}()

			select {
			case err := <-opDone:
				close(release)
				<-lockDone
				t.Fatalf("%s returned while .facet-sync.lock was held (err=%v)", tc.name, err)
			case <-time.After(150 * time.Millisecond):
			}

			close(release)
			if err := <-lockDone; err != nil {
				t.Fatalf("lock holder: %v", err)
			}
			if err := <-opDone; err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			m, err := manifest.Read(ws)
			if err != nil {
				t.Fatal(err)
			}
			if m.Origins["captured"] != "https://example.com/captured.git" {
				t.Errorf("%s overwrote the lock holder's manifest update: origins=%v", tc.name, m.Origins)
			}
			tc.check(t, m)
		})
	}
}

// One bad link (a plain directory where a link is declared) must not abort the
// workspace before its clones are synced.
func TestSyncContinuesToClonesAfterBadLink(t *testing.T) {
	t.Parallel()
	roots, ws, origin := setup(t)
	if err := os.MkdirAll(filepath.Join(roots.Projects, "proj"), 0o777); err != nil {
		t.Fatal(err)
	}
	// Plain directory at link name "bad" causes fslink.Remove to fail with ErrNotALink.
	if err := os.MkdirAll(filepath.Join(ws, "bad"), 0o777); err != nil {
		t.Fatal(err)
	}
	m := &manifest.Manifest{
		Name:   "w",
		Links:  map[string]string{"bad": "proj"},
		Clones: map[string]string{"app": origin},
	}
	if err := m.Write(ws); err != nil {
		t.Fatal(err)
	}

	_, err := Sync(roots, ws, gitx.Git{}, quiet(), SyncOptions{})
	var notLink *fslink.ErrNotALink
	if !errors.As(err, &notLink) {
		t.Fatalf("Sync = %v; want ErrNotALink", err)
	}
	if _, statErr := os.Stat(filepath.Join(ws, "app", "README")); statErr != nil {
		t.Errorf("clone was not created after a bad link: %v", statErr)
	}
}

// New must refuse names that escape the workspaces root or use the iss-*
// prefix that restore skips, and must never leave an empty directory behind
// when manifest validation refuses.
func TestNewRefusesInvalidNamesAndLeavesNoEmptyDir(t *testing.T) {
	t.Parallel()
	roots, _, origin := setup(t)

	for _, bad := range []string{"../escape", ".", "..", "a/b", "/abs", "iss-123"} {
		if ws, err := New(roots, gitx.Git{}, quiet(), NewOptions{Name: bad}, SyncOptions{}); err == nil {
			t.Errorf("New(%q) succeeded (%s); want refusal", bad, ws)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(roots.Workspaces), "escape")); !os.IsNotExist(err) {
		t.Errorf("New(../escape) created a directory outside the workspaces root")
	}
	if _, err := os.Stat(filepath.Join(roots.Workspaces, "iss-123")); !os.IsNotExist(err) {
		t.Errorf("New(iss-123) created a directory")
	}

	// Same name as both clone and link fails manifest.Validate; must leave no empty dir.
	if _, err := New(roots, gitx.Git{}, quiet(), NewOptions{
		Name:   "broken",
		Clones: map[string]string{"app": origin},
		Links:  map[string]string{"app": "proj"},
	}, SyncOptions{}); err == nil {
		t.Fatal("New accepted a manifest with app as both clone and link")
	}
	if _, err := os.Stat(filepath.Join(roots.Workspaces, "broken")); !os.IsNotExist(err) {
		t.Errorf("New left an empty directory behind when refused")
	}
}
