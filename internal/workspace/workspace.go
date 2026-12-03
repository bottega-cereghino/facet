// Package workspace implements the operations on a workspace directory: sync,
// list, create, and the add/remove of links and clones.
package workspace

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bottega-cereghino/facet/internal/config"
	"github.com/bottega-cereghino/facet/internal/fslink"
	"github.com/bottega-cereghino/facet/internal/gitx"
	"github.com/bottega-cereghino/facet/internal/lockfile"
	"github.com/bottega-cereghino/facet/internal/manifest"
)

// syncLockName is the per-workspace lockfile that serialises Sync across
// processes.
const syncLockName = ".facet-sync.lock"

// Reporter receives progress. The symbols mirror the tool this replaced, so the
// output stays familiar: "=" unchanged, "+" created, "v" fetching, "-" pruned,
// "!" warning, "~" manifest touched.
type Reporter struct{ W io.Writer }

func (r Reporter) line(sym, format string, a ...any) {
	if r.W == nil {
		return
	}
	_, _ = fmt.Fprintf(r.W, "  %s %s\n", sym, fmt.Sprintf(format, a...))
}

// The reporting verbs below each prefix one line with a symbol, so a sync's
// output can be skimmed for what actually changed. They are separate methods
// rather than one taking a symbol because the call sites read as sentences and
// the symbol vocabulary stays in one place.

// Unchanged reports an entry that was already correct.
func (r Reporter) Unchanged(f string, a ...any) { r.line("=", f, a...) }

// Created reports an entry brought into existence.
func (r Reporter) Created(f string, a ...any) { r.line("+", f, a...) }

// Working reports an entry that is being acted on.
func (r Reporter) Working(f string, a ...any) { r.line("v", f, a...) }

// Pruned reports an entry removed because the manifest no longer names it.
func (r Reporter) Pruned(f string, a ...any) { r.line("-", f, a...) }

// Warn reports something the operator should look at, without failing.
func (r Reporter) Warn(f string, a ...any) { r.line("!", f, a...) }

// Note reports incidental detail.
func (r Reporter) Note(f string, a ...any) { r.line("~", f, a...) }

// Header writes an unindented, unprefixed line introducing a group.
func (r Reporter) Header(f string, a ...any) {
	if r.W != nil {
		_, _ = fmt.Fprintf(r.W, "%s\n", fmt.Sprintf(f, a...))
	}
}

// SourceResolver decides where a clone's objects come from. The direct resolver
// clones straight from the canonical URL; the mirror resolver clones from a
// local bare mirror and repoints origin afterwards.
type SourceResolver interface {
	// Resolve maps a canonical URL to the location to clone from, plus the URL
	// origin should be reset to afterwards ("" means leave it alone).
	Resolve(url string) (src, setOriginTo string, err error)
}

// DirectSource clones straight from the canonical URL.
type DirectSource struct{}

// Resolve returns the canonical URL unchanged: a direct clone needs no
// rewriting of origin afterwards.
func (DirectSource) Resolve(url string) (string, string, error) { return url, "", nil }

// SyncOptions controls Sync.
type SyncOptions struct {
	// Prune removes links present on disk but absent from the manifest. It only
	// ever deletes a link; a clone is never at risk.
	Prune bool
	// Bootstrap clones a link's missing target under ProjectsRoot from its
	// recorded origin. Irrelevant to clones.
	Bootstrap bool
	// Source decides where clones are fetched from. Nil means DirectSource.
	Source SourceResolver
	// Worktrees makes a missing clone a linked worktree of the checkout of the
	// same repository under the projects root, when there is one (see
	// projectCheckout). Without one, the clone is made from Source.
	Worktrees bool
	// NoHardlinks makes each clone copy its objects from the source rather than
	// hardlink them, so no file is shared with a mirror.
	NoHardlinks bool
}

// SyncResult reports what Sync could not finish, so callers such as spawn can
// tell an incomplete workspace from a ready one without re-probing disk.
type SyncResult struct {
	// FailedClones names the declared clones Sync failed to make or found
	// blocked by a non-repository entry on disk, sorted.
	FailedClones []string
}

// Sync makes the workspace directory match its manifest, idempotently.
//
// Its central guarantee: an existing clone is never touched. Sync creates a
// missing clone and otherwise leaves it entirely alone -- no pull, no reset, no
// clean -- because it may hold the only copy of unpushed work.
func Sync(roots config.Roots, ws string, git gitx.Runner, rep Reporter, opt SyncOptions) (SyncResult, error) {
	// Serialise the whole read-modify-write across processes. Without this, two
	// agents syncing the same workspace can both find a clone dir missing and race
	// into it, or capture-and-write the manifest last-writer-wins and lose one
	// process's origin capture. Same lock discipline as the mirror.
	var res SyncResult
	err := lockfile.With(filepath.Join(ws, syncLockName), lockfile.Options{Warn: rep.Warn}, func() error {
		var syncErr error
		res, syncErr = syncLocked(roots, ws, git, rep, opt)
		return syncErr
	})
	return res, err
}

func syncLocked(roots config.Roots, ws string, git gitx.Runner, rep Reporter, opt SyncOptions) (SyncResult, error) {
	var res SyncResult
	m, err := manifest.Read(ws)
	if err != nil {
		return res, err
	}
	if opt.Source == nil {
		opt.Source = DirectSource{}
	}
	rep.Header("Syncing %s (%s)", m.Name, ws)

	var errs []error
	dirty := false
	for _, name := range sortedKeys(m.Links) {
		changed, err := syncLink(roots, ws, m, name, git, rep, opt)
		dirty = dirty || changed
		if err != nil {
			errs = append(errs, err)
		}
	}
	for _, name := range sortedKeys(m.Clones) {
		ok, err := syncClone(roots, ws, m, name, git, rep, opt)
		if err != nil {
			errs = append(errs, err)
		}
		if !ok {
			res.FailedClones = append(res.FailedClones, name)
		}
	}
	if opt.Prune {
		if err := prune(ws, m, rep); err != nil {
			errs = append(errs, err)
		}
	}
	if dirty {
		if err := m.Write(ws); err != nil {
			errs = append(errs, err)
		} else {
			rep.Note("captured origin(s) into manifest")
		}
	}
	return res, errors.Join(errs...)
}

func syncLink(roots config.Roots, ws string, m *manifest.Manifest, name string, git gitx.Runner, rep Reporter, opt SyncOptions) (dirty bool, err error) {
	projectName := m.Links[name]
	target := filepath.Join(roots.Projects, projectName)
	linkPath := filepath.Join(ws, name)

	if _, statErr := os.Stat(target); os.IsNotExist(statErr) {
		origin := m.Origins[projectName]
		switch {
		case opt.Bootstrap && origin != "":
			// The manifest check is lexical, so a target such as
			// "victim/escape/new" is local even when escape is a symlink,
			// committed in a checkout, that points outside the projects root.
			// git clone creates the missing suffix under that resolved parent.
			if err := bootstrapStaysInProjects(roots.Projects, target); err != nil {
				return false, fmt.Errorf("bootstrap %s: %w\nfix: point the link at a folder under the projects root, such as \"infra-core\"", projectName, err)
			}
			rep.Working("%s : cloning %s -> %s", name, origin, projectName)
			// Route through gitx.Clone so link bootstrap shares the hardened clone
			// logic (--no-checkout + reset, LFS handling) that syncClone uses,
			// instead of a raw `git clone` that fails on LFS-hooked repos.
			if err := gitx.Clone(git, origin, target, gitx.CloneOptions{}); err != nil {
				rep.Warn("%s -> %s (clone failed: %v)", name, projectName, err)
				return false, nil
			}
		case opt.Bootstrap:
			rep.Warn("%s -> %s (target missing, no origin recorded -- cannot bootstrap)", name, projectName)
			return false, nil
		default:
			rep.Warn("%s -> %s (target missing under Projects; pass --bootstrap to clone from origin)", name, projectName)
			return false, nil
		}
	}

	// Refresh the recorded origin from the live repo.
	if live := gitx.Origin(git, target); live != "" && m.Origins[projectName] != live {
		m.Origins[projectName] = live
		dirty = true
	}

	current, isLink, err := fslink.Read(linkPath)
	if err != nil {
		return dirty, err
	}
	if isLink && samePath(current, target) {
		rep.Unchanged("%s", name)
		return dirty, nil
	}
	if _, statErr := os.Lstat(linkPath); statErr == nil {
		if err := fslink.Remove(linkPath); err != nil {
			return dirty, err
		}
	}
	if err := fslink.Create(linkPath, target); err != nil {
		return dirty, err
	}
	rep.Created("%s -> %s", name, projectName)
	return dirty, nil
}

func syncClone(roots config.Roots, ws string, m *manifest.Manifest, name string, git gitx.Runner, rep Reporter, opt SyncOptions) (ok bool, err error) {
	dir := filepath.Join(ws, name)

	if _, err := os.Lstat(dir); err == nil {
		isLink, err := fslink.IsLink(dir)
		if err != nil {
			return false, err
		}
		if isLink {
			rep.Warn("%s is a symlink, but the manifest declares it a clone. Remove it, then re-run.", name)
			return false, nil
		}
		own, err := ownWorkTree(git, dir)
		if err != nil {
			return false, fmt.Errorf("%s: %w", name, err)
		}
		if !own {
			// Present on disk, but not a repository of its own. Cloning would
			// replace whatever is there, and any git command would walk up
			// into the enclosing repository. Leave it.
			rep.Warn("%s exists but is not the top level of its own repository, so sync left it alone: a git command here would use the enclosing repository. Remove it, then re-run, to clone it.", name)
			return false, nil
		}
		// Present. Never touch it: it may hold the only copy of unpushed work.
		rep.Unchanged("%s (clone)", name)
	} else if made, err := createClone(roots, dir, m, name, git, rep, opt); err != nil {
		return false, err
	} else if !made {
		return false, nil
	}

	of, err := worktreeOf(git, dir)
	if err != nil {
		return false, fmt.Errorf("%s: cannot tell whether it is a worktree: %w\nfix: run `git -C %s rev-parse --git-dir --git-common-dir`", name, err, dir)
	}
	if of != "" {
		// A linked worktree shares the checkout's config. `git remote add`
		// here would write that checkout, outside the workspace.
		for _, rn := range sortedKeys(m.Remotes[name]) {
			rep.Warn("remote %s on %s skipped: a worktree shares its checkout's git config, so the remote would be added there", rn, name)
		}
		return true, nil
	}
	if err := addExtraRemotes(git, dir, m, name, rep); err != nil {
		return false, err
	}
	return true, nil
}

// addExtraRemotes adds manifest remotes that the clone does not have yet. A
// URL that disagrees with the manifest is reported, never silently rewritten.
func addExtraRemotes(git gitx.Runner, dir string, m *manifest.Manifest, name string, rep Reporter) error {
	for _, rn := range sortedKeys(m.Remotes[name]) {
		want := m.Remotes[name][rn]
		have, exists := gitx.RemoteURL(git, dir, rn)
		switch {
		case !exists:
			if _, err := git.Run(dir, nil, "remote", "add", "--", rn, want); err != nil {
				return err
			}
			rep.Created("  remote %s -> %s", rn, want)
		case have != want:
			rep.Warn("  remote %q on %s is %s, manifest says %s (left as-is)", rn, name, have, want)
		}
	}
	return nil
}

// createClone brings a missing clone into existence: a worktree of the
// checkout under the projects root when opt.Worktrees and there is one, a clone
// from opt.Source otherwise. made is false when it could not, which has been
// reported as a warning, so the rest of the workspace still syncs.
func createClone(roots config.Roots, dir string, m *manifest.Manifest, name string, git gitx.Runner, rep Reporter, opt SyncOptions) (made bool, err error) {
	url := m.Clones[name]
	skipLFS := false
	if v, ok := m.LFS[name]; ok && !v {
		skipLFS = true
	}
	note := ""
	if skipLFS {
		note = " (LFS pointers only)"
	}
	if opt.Worktrees {
		if checkout := projectCheckout(git, roots.Projects, name, url); checkout != "" {
			rep.Working("%s : adding a worktree of %s%s", name, checkout, note)
			ok, err := addWorktree(git, checkout, dir, skipLFS, rep)
			switch {
			case ok:
				rep.Created("%s (worktree of %s)", name, checkout)
				return true, nil
			case err != nil:
				rep.Warn("%s (worktree failed: %v)", name, err)
				if _, statErr := os.Lstat(dir); statErr == nil {
					return false, nil
				}
				rep.Note("%s : cloning instead", name)
			}
		}
	}
	src, setOrigin, err := opt.Source.Resolve(url)
	if err != nil {
		return false, err
	}
	tmpRoot, err := os.MkdirTemp(filepath.Dir(dir), ".facet-clone-*")
	if err != nil {
		return false, err
	}
	defer func() { _ = os.RemoveAll(tmpRoot) }()
	stage := filepath.Join(tmpRoot, filepath.Base(dir))

	rep.Working("%s : cloning %s%s", name, src, note)
	if err := gitx.Clone(git, src, stage, gitx.CloneOptions{SkipLFS: skipLFS, SetOriginTo: setOrigin, NoHardlinks: opt.NoHardlinks}); err != nil {
		rep.Warn("%s (clone failed: %v)", name, err)
		// A clone whose final checkout failed (an origin whose HEAD names no
		// branch) still holds fetched objects. Keep it in place, as a clone made
		// directly at dir would have been kept.
		if _, statErr := os.Lstat(filepath.Join(stage, ".git")); statErr == nil {
			if placeErr := placeStaged(stage, dir); placeErr != nil {
				rep.Warn("%s (clone not kept: %v)", name, placeErr)
			}
		}
		return false, nil
	}
	if err := placeStaged(stage, dir); err != nil {
		rep.Warn("%s (clone failed: %v)", name, err)
		return false, nil
	}
	rep.Created("%s (cloned)", name)
	return true, nil
}

// placeStaged moves a freshly built clone or worktree from stage to dir without
// following a symlink at dir. Checking Lstat right before Rename closes the
// window for a directory appearing at dir; Rename itself refuses a symlink at
// dir (ENOTDIR) without following it.
func placeStaged(stage, dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("%s already exists", dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(stage, dir)
}

// prune deletes links on disk that the manifest no longer declares. It only ever
// deletes a link, so a clone -- which may hold unpushed work -- is never at risk.
func prune(ws string, m *manifest.Manifest, rep Reporter) error {
	entries, err := os.ReadDir(ws)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if _, declared := m.Links[e.Name()]; declared {
			continue
		}
		p := filepath.Join(ws, e.Name())
		if declaredOnDisk(ws, p, m) {
			continue
		}
		isLink, err := fslink.IsLink(p)
		if err != nil || !isLink {
			continue
		}
		if err := fslink.Remove(p); err != nil {
			return err
		}
		rep.Pruned("%s (pruned, not in manifest)", e.Name())
	}
	return nil
}

// declaredOnDisk reports whether p is a declared link under another spelling of
// its name: on a case-insensitive filesystem `docs` on disk is the declared
// `Docs`, and prune must not delete it.
func declaredOnDisk(ws, p string, m *manifest.Manifest) bool {
	fi, err := os.Lstat(p)
	if err != nil {
		return false
	}
	for name := range m.Links {
		if d, err := os.Lstat(filepath.Join(ws, name)); err == nil && os.SameFile(fi, d) {
			return true
		}
	}
	return false
}

// Dirs lists the workspace directories under root. Issue workspaces are
// ephemeral and gitignored, so callers that rebuild a machine skip them.
func Dirs(root string, includeIssue bool) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !includeIssue && strings.HasPrefix(e.Name(), config.IssuePrefix) {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if _, err := os.Stat(manifest.Path(dir)); err != nil {
			continue
		}
		out = append(out, dir)
	}
	return out, nil
}

// bootstrapParent is the directory a bootstrap clone is created in, with
// symlinks resolved. dest may not exist yet: the nearest existing ancestor
// is resolved and the missing suffix is joined back on, which is where git
// creates those directories. A symlink in that ancestor, one committed
// inside a checkout under the projects root, therefore shows up here as a
// parent outside it.
func bootstrapParent(dest string) (string, error) {
	cur := filepath.Dir(dest)
	var missing []string
	for {
		_, err := os.Lstat(cur)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", fmt.Errorf("resolve %s: %w", cur, err)
			}
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		next := filepath.Dir(cur)
		if next == cur {
			return "", fmt.Errorf("%s does not exist", filepath.Dir(dest))
		}
		missing = append(missing, filepath.Base(cur))
		cur = next
	}
}

// bootstrapStaysInProjects refuses a clone whose resolved parent is outside
// the projects root, or whose parent cannot be resolved.
func bootstrapStaysInProjects(projects, dest string) error {
	parent, err := bootstrapParent(dest)
	if err != nil {
		return err
	}
	return parentWithin(projects, parent)
}

// parentWithin reports whether parent is root or a directory beneath it.
// root is resolved first: on macOS a temp directory is reached through a
// symlink, and the parent already is the resolved form.
func parentWithin(root, parent string) error {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("projects root %s: %w", root, err)
	}
	rel, err := filepath.Rel(resolved, parent)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("would clone into %s, outside the projects root %s", parent, resolved)
	}
	return nil
}

// samePath compares two filesystem paths after cleaning them.
func samePath(a, b string) bool {
	a = strings.TrimRight(filepath.Clean(a), string(os.PathSeparator))
	b = strings.TrimRight(filepath.Clean(b), string(os.PathSeparator))
	return a == b
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
