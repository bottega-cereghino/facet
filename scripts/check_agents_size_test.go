package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runAgentsSize(t *testing.T, size int) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "AGENTS.md")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", size)), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", "check-agents-size.sh", path).CombinedOutput()
	return string(out), err
}

func TestAgentsSizeCap(t *testing.T) {
	if out, err := runAgentsSize(t, 6144); err != nil {
		t.Fatalf("6144 bytes must pass: %v\n%s", err, out)
	}
	out, err := runAgentsSize(t, 6145)
	if err == nil {
		t.Fatalf("6145 bytes must fail:\n%s", out)
	}
	if !strings.Contains(out, "over the 6144-byte cap") {
		t.Fatalf("refusal does not name the cap: %s", out)
	}
}

func TestRepositoryAgentsFileUnderCap(t *testing.T) {
	out, err := exec.Command("bash", "check-agents-size.sh", filepath.Join("..", "AGENTS.md")).CombinedOutput()
	if err != nil {
		t.Fatalf("AGENTS.md over cap: %v\n%s", err, out)
	}
}
