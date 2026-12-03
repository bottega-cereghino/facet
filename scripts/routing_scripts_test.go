package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenOwnerMapAndCheckRoutingParity(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatalf("python3 is required: %v", err)
	}

	tmp := t.TempDir()
	routingPath := filepath.Join(tmp, "routing.json")
	initial := `{
  "version": 1,
  "repos": {
    "platform": { "dir": "platform", "url": "git@github.com:acme/platform.git" },
    "infra": { "dir": "infra", "url": "git@github.com:acme/infra-core.git" },
    "gateway": { "dir": "gateway", "url": "https://github.com/other-org/Gateway.git" }
  },
  "ownerRepoToKey": {
    "old-org/platform": "platform"
  },
  "areaMap": {
    "area/core": ["platform", "infra"],
    "area/edge": ["gateway"]
  }
}
`
	if err := os.WriteFile(routingPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	// Parity check fails before regenerating ownerRepoToKey and prints the fix command.
	out, err := exec.Command("./check-routing-parity.sh", routingPath).CombinedOutput()
	if err == nil {
		t.Fatalf("expected parity check to fail before gen-owner-map, got ok:\n%s", out)
	}
	if !strings.Contains(string(out), "STALE") || !strings.Contains(string(out), "fix: scripts/gen-owner-map.py") {
		t.Fatalf("unexpected parity failure output:\n%s", out)
	}

	// Regenerate ownerRepoToKey from repos[].url.
	out, err = exec.Command("python3", "./gen-owner-map.py", routingPath).CombinedOutput()
	if err != nil {
		t.Fatalf("gen-owner-map.py failed: %v\n%s", err, out)
	}

	var parsed struct {
		OwnerRepoToKey map[string]string `json:"ownerRepoToKey"`
	}
	data, err := os.ReadFile(routingPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"acme/platform":     "platform",
		"acme/infra-core":   "infra",
		"other-org/Gateway": "gateway",
	}
	if len(parsed.OwnerRepoToKey) != len(want) {
		t.Fatalf("ownerRepoToKey = %v, want %v", parsed.OwnerRepoToKey, want)
	}
	for k, v := range want {
		if parsed.OwnerRepoToKey[k] != v {
			t.Errorf("ownerRepoToKey[%q] = %q, want %q", k, parsed.OwnerRepoToKey[k], v)
		}
	}

	// Re-running gen-owner-map.py is a no-op.
	out, err = exec.Command("python3", "./gen-owner-map.py", routingPath).CombinedOutput()
	if err != nil {
		t.Fatalf("second gen-owner-map.py failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "unchanged") {
		t.Errorf("expected unchanged on second run, got:\n%s", out)
	}

	// Parity check now passes.
	out, err = exec.Command("./check-routing-parity.sh", routingPath).CombinedOutput()
	if err != nil {
		t.Fatalf("check-routing-parity.sh failed after regeneration: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "routing parity ok") {
		t.Errorf("unexpected parity ok output:\n%s", out)
	}
}

func TestCheckRoutingParityReportsUnmappedAndUnknown(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatalf("python3 is required: %v", err)
	}

	tmp := t.TempDir()
	routingPath := filepath.Join(tmp, "routing.json")
	content := `{
  "version": 1,
  "repos": {
    "platform": { "dir": "platform", "url": "git@github.com:acme/platform.git" },
    "orphan": { "dir": "orphan", "url": "git@github.com:acme/orphan.git" }
  },
  "ownerRepoToKey": {
    "acme/platform": "platform",
    "acme/orphan": "orphan"
  },
  "areaMap": {
    "area/core": ["platform", "ghost"]
  }
}
`
	if err := os.WriteFile(routingPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("./check-routing-parity.sh", routingPath).CombinedOutput()
	if err == nil {
		t.Fatalf("expected parity check to fail, got ok:\n%s", out)
	}
	if !strings.Contains(string(out), "UNMAPPED  orphan") {
		t.Errorf("missing UNMAPPED orphan in output:\n%s", out)
	}
	if !strings.Contains(string(out), "UNKNOWN   ghost") {
		t.Errorf("missing UNKNOWN ghost in output:\n%s", out)
	}
}

func TestGenOwnerMapRefusesUnparseableURL(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatalf("python3 is required: %v", err)
	}

	tmp := t.TempDir()
	routingPath := filepath.Join(tmp, "routing.json")
	content := `{
  "version": 1,
  "repos": {
    "bad": { "dir": "bad", "url": "not-a-github-url" }
  }
}
`
	if err := os.WriteFile(routingPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := exec.Command("python3", "./gen-owner-map.py", routingPath).CombinedOutput()
	if err == nil {
		t.Fatalf("expected gen-owner-map.py to refuse unparseable URL, got ok:\n%s", out)
	}
	if !strings.Contains(string(out), "unparseable") {
		t.Errorf("unexpected error output:\n%s", out)
	}
}
