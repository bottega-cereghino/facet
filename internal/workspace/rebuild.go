package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bottega-cereghino/facet/internal/gitx"
)

// regenNames are the directories Prune deletes, each with what rebuilds it and
// the tracked files it is rebuilt from. Deleting one costs a reinstall, never
// work, but only when its rebuild exists: a hand-built .venv in a clone with no
// pyproject.toml would be gone for good. So a directory is named only when the
// clone tracks one of its files beside it, in the same directory of the clone,
// since that is where each of these tools writes it: an install fills the
// node_modules or .venv next to the manifest it reads, and a cache lands in
// the project directory the tool ran in. A rebuild file further up is not
// enough: a .venv in api/ beside nothing is not what the root's pyproject.toml
// installs. Each `from` entry is a path.Match pattern on a base name.
//
// Build output (build/, dist/, out/) is left off on purpose: the same names
// hold hand-made renders and release artefacts, and nothing in the tree says
// which is which. .terraform is left off too: it keeps the selected
// `terraform workspace` and the backend settings given at init, and after a
// fresh init a plan would quietly target "default".
var regenNames = map[string]regenDir{
	// Every package manager (npm, pnpm, yarn, bun) installs from package.json.
	// A lockfile pins the versions but always sits beside it, and installs
	// nothing alone. In a monorepo, each package's node_modules sits beside
	// that package's package.json, and the root install fills it.
	"node_modules": {"the package manager's install", []string{"package.json"}, true},
	// uv sync, pip install . and poetry install read pyproject.toml, older
	// projects setup.py or setup.cfg, pipenv a Pipfile, and pip install -r a
	// requirements file (requirements.txt, requirements-dev.txt). uv.lock and
	// poetry.lock are left out: they always sit beside a pyproject.toml, and
	// neither installs anything without it.
	".venv": {"uv sync, or a new venv and pip install", pythonProject, true},
	// The three caches hold nothing but what their tool computes again from the
	// code. They are named beside a Python project's files or the tool's own
	// configuration, which is where each tool writes its cache: mypy in the
	// directory it ran from, pytest in its rootdir, ruff in its project root. A
	// pyproject.toml or setup.cfg holding only the tool's settings counts here,
	// since that is the file the tool reads.
	".mypy_cache":   {"mypy, on its next run", append([]string{"mypy.ini", ".mypy.ini"}, pythonProject...), false},
	".pytest_cache": {"pytest, on its next run", append([]string{"pytest.ini", "conftest.py"}, pythonProject...), false},
	".ruff_cache":   {"ruff, on its next run", append([]string{"ruff.toml", ".ruff.toml"}, pythonProject...), false},
	// next build, turbo and parcel run as a package's scripts, from the
	// directory of its package.json; turbo.json, next.config.* and .parcelrc,
	// when there is one, sit beside it. What they write is computed from the
	// code, never installed into by hand.
	".next":         {"next build", []string{"package.json"}, false},
	".turbo":        {"turbo, on its next run", []string{"package.json"}, false},
	".parcel-cache": {"parcel, on its next run", []string{"package.json"}, false},
}

// pythonProject is the files that make a directory a Python project's root.
var pythonProject = []string{"pyproject.toml", "setup.py", "setup.cfg", "Pipfile", "requirements*.txt"}

// regenDir is what rebuilds one name in regenNames, and from which files.
type regenDir struct {
	rebuild string
	from    []string // base-name patterns; any one tracked beside it will do
	// installs marks a directory of installed packages. Packages go into one
	// by hand too (pip install, npm install --no-save), and recorded nowhere
	// they are lost with it. A file in from can also sit in a repository
	// without declaring a package: a pyproject.toml holding only ruff's
	// settings, a package.json only marking ES modules. So beside one of these
	// a file counts only when declaresPackage says it declares one.
	installs bool
}

// besideFiles is what a declaresPackage check may look at next to the file it
// reads: the names tracked in the same directory, and their text.
type besideFiles struct {
	names []string
	text  func(name string) (string, bool)
}

func (b besideFiles) has(name string) bool { return slices.Contains(b.names, name) }

func (b besideFiles) read(name string) (string, bool) {
	if !b.has(name) {
		return "", false
	}
	return b.text(name)
}

// trackedBeside returns a check of whether the clone's index holds a file in
// dir ("" for the clone's root) that rebuilds r: one matching a pattern in
// r.from, which for a directory of installed packages must also declare one.
// The index is listed once, on the first check, so a clone with nothing to
// prune costs no listing.
func trackedBeside(git gitx.Runner, clone string) func(dir string, r regenDir) (bool, error) {
	var byDir map[string][]string
	return func(dir string, r regenDir) (bool, error) {
		if byDir == nil {
			out, err := git.Run(clone, nil, "ls-files", "-z", "--cached")
			if err != nil {
				return false, err
			}
			byDir = map[string][]string{}
			for _, f := range strings.Split(out, "\x00") {
				if f != "" {
					byDir[pathDir(f)] = append(byDir[pathDir(f)], path.Base(f))
				}
			}
		}
		beside := besideFiles{names: byDir[dir], text: func(name string) (string, bool) {
			return readTracked(git, clone, path.Join(dir, name))
		}}
		for _, base := range beside.names {
			for _, p := range r.from {
				if ok, _ := path.Match(p, base); !ok {
					continue
				}
				declares, check := declaresPackage[p]
				if !r.installs || !check {
					return true, nil
				}
				if text, ok := beside.read(base); ok && declares(text, beside) {
					return true, nil
				}
			}
		}
		return false, nil
	}
}

// keptUnbuilt is the kept: line for a directory nothing tracked beside it
// rebuilds.
func keptUnbuilt(clone, rel string, r regenDir) string {
	if r.installs {
		return fmt.Sprintf("%s/%s has no %s tracked beside it that declares a package to install, so nothing rebuilds it",
			clone, rel, orList(r.from))
	}
	return fmt.Sprintf("%s/%s has no %s tracked beside it, so nothing rebuilds it", clone, rel, orList(r.from))
}

// BuildDir is one rebuildable build-output directory removed by
// CleanBuildOutput.
type BuildDir struct {
	Rel   string // slash-separated path relative to the workspace
	Path  string // absolute path that was removed
	Bytes int64  // disk bytes freed by removing it
}

// BuildCleanResult reports what CleanBuildOutput removed or why it skipped
// cleaning the workspace.
type BuildCleanResult struct {
	Removed []BuildDir
	Bytes   int64
	Skipped []string // non-empty when something still uses the workspace
}

// CleanBuildOutput deletes rebuildable, git-ignored build output inside ws
// after an agent run ends, keeping source, git, and anything the workspace is
// the only copy of. A folder goes only if:
//   - it is target/ beside Cargo.toml, node_modules/ beside package.json,
//     .venv*/ with pyvenv.cfg beside a Python manifest, or dist/ or build/
//     beside a package.json with a "build" script;
//   - git ignores it, tracks nothing in it, and it holds no repository (.git);
//   - no process, tmux session/pane, or launchd job uses ws.
//
// Symlinks are never followed.
func CleanBuildOutput(ws string, git gitx.Runner, live LiveChecker) (BuildCleanResult, error) {
	if ws == "" {
		return BuildCleanResult{}, nil
	}
	fi, err := os.Lstat(ws)
	if err != nil {
		if os.IsNotExist(err) {
			return BuildCleanResult{}, nil
		}
		return BuildCleanResult{}, err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return BuildCleanResult{}, nil
	}
	candidates := findRebuildableBuildDirs(ws, git)
	if len(candidates) == 0 {
		return BuildCleanResult{}, nil
	}
	if held := liveHolders(ws, live); len(held) > 0 {
		return BuildCleanResult{Skipped: held}, nil
	}
	var res BuildCleanResult
	var errs []error
	for _, rel := range candidates {
		full := filepath.Join(ws, filepath.FromSlash(rel))
		n := freedBytes(full)
		gone, err := removeUnderWorkspace(ws, rel)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", rel, err))
			continue
		}
		if gone {
			res.Removed = append(res.Removed, BuildDir{Rel: rel, Path: full, Bytes: n})
			res.Bytes += n
		}
	}
	return res, errors.Join(errs...)
}

func findRebuildableBuildDirs(ws string, git gitx.Runner) []string {
	var found []string
	_ = filepath.WalkDir(ws, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == ws {
			return nil
		}
		name := d.Name()
		if strings.EqualFold(name, ".git") {
			return filepath.SkipDir
		}
		if !isBuildCandidateName(name) {
			return nil
		}
		if isRebuildableBuildDir(git, p) {
			if rel, err := filepath.Rel(ws, p); err == nil {
				found = append(found, filepath.ToSlash(rel))
			}
		}
		return filepath.SkipDir
	})
	return found
}

func isBuildCandidateName(name string) bool {
	switch name {
	case "target", "node_modules", "dist", "build":
		return true
	default:
		return strings.HasPrefix(name, ".venv")
	}
}

func isRebuildableBuildDir(git gitx.Runner, dir string) bool {
	parent := filepath.Dir(dir)
	name := filepath.Base(dir)
	if !hasBuildManifest(dir, parent, name) {
		return false
	}
	ignored, err := git.Run(parent, nil, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory", "--", name)
	if err != nil || !slices.Contains(strings.Split(ignored, "\x00"), name+"/") {
		return false
	}
	tracked, err := git.Run(parent, nil, "ls-files", "-z", "--", name)
	if err != nil || tracked != "" {
		return false
	}
	if _, held := holdsRepository(dir); held {
		return false
	}
	return true
}

func hasBuildManifest(dir, parent, name string) bool {
	switch {
	case name == "target":
		return isRegularFile(filepath.Join(parent, "Cargo.toml"))
	case name == "node_modules":
		return isRegularFile(filepath.Join(parent, "package.json"))
	case strings.HasPrefix(name, ".venv"):
		return isRegularFile(filepath.Join(dir, "pyvenv.cfg")) && hasPythonManifest(parent)
	case name == "dist" || name == "build":
		return hasPackageBuildScript(filepath.Join(parent, "package.json"))
	default:
		return false
	}
}

func hasPythonManifest(dir string) bool {
	for _, name := range []string{"pyproject.toml", "uv.lock", "requirements.txt", "setup.py", "setup.cfg", "Pipfile"} {
		if isRegularFile(filepath.Join(dir, name)) {
			return true
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if ok, _ := path.Match("requirements*.txt", e.Name()); ok && isRegularFile(filepath.Join(dir, e.Name())) {
			return true
		}
	}
	return false
}

func hasPackageBuildScript(pkgPath string) bool {
	data, err := os.ReadFile(pkgPath)
	if err != nil {
		return false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return false
	}
	return strings.TrimSpace(pkg.Scripts["build"]) != ""
}

func isRegularFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// removeUnderWorkspace deletes rel inside ws after verifying no step from ws
// down is a symlink and the target is still a directory.
func removeUnderWorkspace(ws, rel string) (bool, error) {
	p := ws
	if fi, err := os.Lstat(p); err != nil {
		return false, nil
	} else if fi.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("%s is now a symlink; left alone", p)
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false, fmt.Errorf("refusing the path %q", rel)
		}
		p = filepath.Join(p, seg)
		fi, err := os.Lstat(p)
		if err != nil {
			return false, nil
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("%s is now a symlink; left alone", p)
		}
		if !fi.IsDir() {
			return false, nil
		}
	}
	if err := os.RemoveAll(p); err != nil {
		return false, err
	}
	return true, nil
}
