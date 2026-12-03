// Package config resolves the two roots facet operates between: the workspaces
// directory, and the projects directory that symlink-backed workspaces point
// into. Both are overridable by environment variable, which is what lets the
// tests run hermetically against a temp dir.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bottega-cereghino/facet/internal/manifest"
)

// Roots are the directories facet works within.
type Roots struct {
	// Workspaces holds one directory per workspace, each with a .workspace.json.
	Workspaces string
	// Projects holds the real repos that `links` point into.
	Projects string
	// Mirrors holds bare mirrors that clones are hardlinked from.
	Mirrors string
	// Routing is the project-specific map from issue labels and bodies to repos.
	// facet ships no knowledge of any organisation; this file supplies it.
	Routing string
	// Knowledge holds the area-*.md hazard fragments inlined into spawned
	// workspaces.
	Knowledge string
	// Warnings holds non-fatal notices from resolving the roots, such as a
	// fallback to a legacy default path.
	Warnings []string
}

// Load resolves the roots from the environment, falling back to ~/Workspaces,
// ~/Projects, and $XDG_CONFIG_HOME/facet (default ~/.config/facet) for routing
// and knowledge.
func Load() (Roots, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Roots{}, fmt.Errorf("resolve home directory: %w", err)
	}
	r := Roots{
		Workspaces: envOr("FACET_WORKSPACES", filepath.Join(home, "Workspaces")),
		Projects:   envOr("FACET_PROJECTS", filepath.Join(home, "Projects")),
	}
	r.Mirrors = envOr("FACET_MIRRORS", filepath.Join(r.Projects, ".mirrors"))
	cfgDir := filepath.Join(envOr("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "facet")

	var warn string
	r.Routing, warn = resolveWithLegacy(
		"FACET_ROUTING",
		"routing table",
		filepath.Join(cfgDir, "routing.json"),
		filepath.Join(r.Workspaces, ".tools", "routing.json"),
	)
	if warn != "" {
		r.Warnings = append(r.Warnings, warn)
	}
	r.Knowledge, warn = resolveWithLegacy(
		"FACET_KNOWLEDGE",
		"knowledge notes",
		filepath.Join(cfgDir, "knowledge"),
		filepath.Join(r.Workspaces, ".knowledge"),
	)
	if warn != "" {
		r.Warnings = append(r.Warnings, warn)
	}
	return r, nil
}

// resolveWithLegacy honours envKey when set; otherwise it prefers target under
// facet's config directory, falling back to legacy under the workspaces root
// when target does not exist yet and legacy does.
//
// Temporary fallback for the move out of <workspaces>/.tools/routing.json and
// <workspaces>/.knowledge; remove after a release with this fallback has been
// installed.
func resolveWithLegacy(envKey, kind, target, legacy string) (path, warning string) {
	if v := os.Getenv(envKey); v != "" {
		return v, ""
	}
	if _, err := os.Stat(target); err == nil {
		return target, ""
	} else if errors.Is(err, os.ErrNotExist) {
		if _, lerr := os.Stat(legacy); lerr == nil {
			msg := fmt.Sprintf(
				"reading %s from %s (old default); new default is %s\nfix: mkdir -p %s && mv %s %s",
				kind, legacy, target,
				shellQuote(filepath.Dir(target)),
				shellQuote(legacy),
				shellQuote(target),
			)
			return legacy, msg
		}
	}
	return target, ""
}

func shellQuote(s string) string {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '/', r == '.', r == '-', r == '_', r == '+':
		default:
			return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
	}
	if s == "" {
		return "''"
	}
	return s
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// IssuePrefix marks an ephemeral, issue-scoped workspace. Such workspaces are
// gitignored and skipped by `facet restore`.
const IssuePrefix = "iss-"

// ResolveWorkspace turns a possibly-empty path into an absolute workspace
// directory, defaulting to the working directory.
func ResolveWorkspace(path string) (string, error) {
	if path == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = wd
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(abs); err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("workspace path not found: %s", abs)
		}
		// A path that exists but is unreadable (EACCES) is a different problem;
		// reporting it as "not found" sends the user to debug the wrong thing.
		return "", fmt.Errorf("workspace path %s: %w", abs, err)
	} else if !fi.IsDir() {
		return "", fmt.Errorf("not a directory: %s", abs)
	}
	return abs, nil
}

// FindWorkspace resolves the workspace *containing* a path, by walking up to the
// nearest directory holding a manifest.
//
// It is separate from ResolveWorkspace, which reads the given directory and no
// other, because the two answer different questions and the existing callers
// want the strict one: `facet sync` acting on a parent directory because the one
// you named has no manifest would be a surprise with consequences.
//
// Walking up is what `facet scope` needs. Work happens inside a workspace's repo
// subdirectory, so a command run from there must still find the workspace, and
// the leaf of the working directory is not the answer -- it is the repository's
// name, and two workspaces can hold repositories of the same name.
func FindWorkspace(start string) (string, error) {
	from, err := ResolveWorkspace(start)
	if err != nil {
		return "", err
	}
	dir := from
	for {
		if _, err := os.Stat(filepath.Join(dir, manifest.FileName)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s in %s or any parent directory, so there is no workspace here\n"+
				"fix: run this from inside a workspace, or pass --path", manifest.FileName, from)
		}
		dir = parent
	}
}
