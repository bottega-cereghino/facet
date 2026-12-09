package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runGuard makes a temporary git repository, commits base, applies change, commits
// head, and runs test-change.sh on the two with PR_BODY set to body.
func runGuard(t *testing.T, base, change map[string]string, deleted []string, body string) (string, error) {
	t.Helper()
	script, err := filepath.Abs("test-change.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(files map[string]string) {
		for name, content := range files {
			p := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	git("init", "-q")
	write(base)
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	baseSHA := git("rev-parse", "HEAD")
	write(change)
	for _, d := range deleted {
		if err := os.Remove(filepath.Join(dir, d)); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "-A")
	git("commit", "-q", "-m", "head", "--allow-empty")
	headSHA := git("rev-parse", "HEAD")

	cmd := exec.Command("bash", script, baseSHA, headSHA)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PR_BODY="+body)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const goTests = "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Fatal(\"a\")\n}\n\nfunc BenchmarkB(b *testing.B) {\n\tb.Fail()\n}\n"

func TestGuardRedRuns(t *testing.T) {
	base := map[string]string{"a_test.go": goTests, "a.go": "package x\n", "s.sh": "echo hi\n", ".golangci.yml": "version: \"2\"\n"}
	cases := []struct {
		name   string
		change map[string]string
		del    []string
		body   string
	}{
		{"deleted test file", nil, []string{"a_test.go"}, ""},
		{"benchmark removed", map[string]string{"a_test.go": strings.Replace(goTests, "func BenchmarkB(b *testing.B) {\n\tb.Fail()\n}\n", "", 1)}, nil, ""},
		{"added skip", map[string]string{"a_test.go": goTests + "\nfunc TestC(t *testing.T) {\n\tt.Skip(\"x\")\n}\n"}, nil, ""},
		{"added nolint", map[string]string{"a.go": "package x\n\nvar _ = 1 //nolint:unused\n"}, nil, ""},
		{"added build ignore", map[string]string{"a.go": "//go:build ignore\n\npackage x\n"}, nil, ""},
		{"added shellcheck disable", map[string]string{"s.sh": "# shellcheck disable=SC2086\necho hi\n"}, nil, ""},
		{"golangci exclusion", map[string]string{".golangci.yml": "version: \"2\"\nexclusions:\n  paths: [x]\n"}, nil, ""},
		{"filler test reason", nil, []string{"a_test.go"}, "Test-change: fix."},
		{"filler lint reason", map[string]string{"a.go": "package x\n\nvar _ = 1 //nolint:unused\n"}, nil, "Lint-change: N/A"},
		{"test reason does not cover lint", map[string]string{"a.go": "package x\n\nvar _ = 1 //nolint:unused\n"}, nil, "Test-change: a real reason here"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := runGuard(t, base, c.change, c.del, c.body)
			if err == nil {
				t.Fatalf("must fail:\n%s", out)
			}
			if !strings.HasPrefix(out, "Fix the root cause") {
				t.Fatalf("output does not lead with root-cause guidance:\n%s", out)
			}
		})
	}
}

func TestGuardGreenRuns(t *testing.T) {
	base := map[string]string{"a_test.go": goTests, "a.go": "package x\n"}
	nolint := map[string]string{"a.go": "package x\n\nvar _ = 1 //nolint:unused\n"}
	if out, err := runGuard(t, base, nil, []string{"a_test.go"}, "Test-change: the file moved into package y"); err != nil {
		t.Fatalf("real Test-change must pass: %v\n%s", err, out)
	}
	if out, err := runGuard(t, base, nolint, nil, "Lint-change: generated code trips unused"); err != nil {
		t.Fatalf("real Lint-change must pass: %v\n%s", err, out)
	}
	if out, err := runGuard(t, base, map[string]string{"a.go": "package x\n\nvar B = 1\n"}, nil, ""); err != nil {
		t.Fatalf("clean change must pass: %v\n%s", err, out)
	}
}

// A suppression marker near the top of a large diff must still fail the guard: grep -q
// exits at the first match, and the upstream writer must not die of SIGPIPE under pipefail.
func TestGuardLargeDiffStillRed(t *testing.T) {
	var b strings.Builder
	b.WriteString("package x\n\nvar _ = 1 //nolint:unused\n")
	for i := 0; i < 20000; i++ {
		b.WriteString("var _ = 2\n")
	}
	base := map[string]string{"a.go": "package x\n"}
	out, err := runGuard(t, base, map[string]string{"a.go": b.String()}, nil, "")
	if err == nil {
		t.Fatalf("must fail:\n%s", out)
	}
	if !strings.HasPrefix(out, "Fix the root cause") {
		t.Fatalf("output does not lead with root-cause guidance:\n%s", out)
	}
}
