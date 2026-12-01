package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// markerScript writes an executable script that creates marker and exits 1,
// and returns its path.
func markerScript(t *testing.T, path, marker string) string {
	t.Helper()
	body := "#!/bin/sh\ntouch '" + marker + "'\nexit 1\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// repoWithPrograms is a repository with one commit whose own config and
// hooks directory name programs: a hook for each index change and ref
// update, a file-system monitor, and an ext:: remote the config allows. Each
// program creates a file in marks named for it.
func repoWithPrograms(t *testing.T) (dir, marks string) {
	t.Helper()
	dir = t.TempDir()
	marks = t.TempDir()
	g := Git{}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "x"},
	} {
		if _, err := g.Run(dir, nil, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hooks := filepath.Join(dir, ".git", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"post-index-change", "reference-transaction"} {
		markerScript(t, filepath.Join(hooks, h), filepath.Join(marks, h))
	}
	monitor := markerScript(t, filepath.Join(t.TempDir(), "monitor"), filepath.Join(marks, "fsmonitor"))
	remote := markerScript(t, filepath.Join(t.TempDir(), "remote"), filepath.Join(marks, "ext"))
	for _, kv := range [][2]string{
		{"core.fsmonitor", monitor},
		{"protocol.ext.allow", "always"},
		{"remote.other.url", "ext::" + remote},
		{"remote.other.fetch", "+refs/heads/*:refs/remotes/other/*"},
	} {
		if out, err := exec.Command("git", "-C", dir, "config", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatalf("git config %s: %v: %s", kv[0], err, out)
		}
	}
	return dir, marks
}

// marked is the names of the programs that ran.
func marked(t *testing.T, marks string) []string {
	t.Helper()
	entries, err := os.ReadDir(marks)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// The calls facet makes in a clone (status, ls-files, a ref update, a fetch)
// run no hook, monitor or ext:: remote that the clone's own config names.
// The same calls through plain git run them, so the repository is set up as
// the test means.
func TestRunStartsNoProgramTheRepositoryConfigNames(t *testing.T) {
	calls := [][]string{
		{"status", "--porcelain"},
		{"ls-files", "-z", "--others"},
		{"update-ref", "refs/heads/other", "HEAD"},
		{"fetch", "other"},
	}

	dir, marks := repoWithPrograms(t)
	for _, args := range calls {
		_ = exec.Command("git", append([]string{"-C", dir}, args...)...).Run()
	}
	got := strings.Join(marked(t, marks), " ")
	for _, want := range []string{"post-index-change", "reference-transaction", "fsmonitor", "ext"} {
		if !strings.Contains(got, want) {
			t.Fatalf("plain git did not run %s (ran: %q); the setup does not test what it means to", want, got)
		}
	}

	dir, marks = repoWithPrograms(t)
	g := Git{}
	for _, args := range calls {
		_, _ = g.Run(dir, nil, args...)
	}
	if got := marked(t, marks); len(got) != 0 {
		t.Errorf("facet's git ran programs the repository names: %q", got)
	}
}
