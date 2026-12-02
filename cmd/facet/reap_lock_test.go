package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// A lock git put on a worktree holds it: --reapable leaves it and names the
// reason (#605).
func TestReapReapableLeavesALockedWorktree(t *testing.T) {
	checkout, wt := worktreeRoots(t)
	gitIn(t, checkout, "worktree", "lock", "--reason", "on a usb stick", wt)
	var out bytes.Buffer
	if err := reapReapable(&out, []string{wt}, true, false, func(string) bool { return true }); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !exists(t, wt) {
		t.Fatalf("a locked worktree was reaped:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "locked") || !strings.Contains(out.String(), "on a usb stick") {
		t.Errorf("the output does not name the lock and its reason:\n%s", out.String())
	}
}

// Naming the worktree with --force is the one way past a lock.
func TestReapForceRemovesALockedWorktreeByName(t *testing.T) {
	checkout, wt := worktreeRoots(t)
	gitIn(t, checkout, "worktree", "lock", "--reason", "on a usb stick", wt)
	if err := runReap(t, nil, "--path", wt, "--yes", "--force"); err != nil {
		t.Fatal(err)
	}
	if exists(t, wt) {
		t.Fatalf("reap --force left the locked worktree %s", wt)
	}
}

// Without --force a named reap refuses a locked worktree and prints why.
func TestReapNamedRefusesALockedWorktree(t *testing.T) {
	checkout, wt := worktreeRoots(t)
	gitIn(t, checkout, "worktree", "lock", "--reason", "on a usb stick", wt)
	if err := runReap(t, func(string) bool { return true }, "--path", wt, "--yes"); err == nil {
		t.Fatal("reap of a locked worktree succeeded without --force")
	}
	if !exists(t, wt) {
		t.Fatal("the locked worktree was deleted")
	}
}

// A sweep finishes what an interrupted delete left behind (#605).
func TestReapSafeFinishesAnInterruptedDelete(t *testing.T) {
	root, _, _ := reapableRoot(t)
	left := filepath.Join(root, ".facet-reaping-facet-test-gone")
	putFile(t, filepath.Join(left, "clone", "file"), "half deleted\n")
	out, err := runReapCmd(t, "--safe")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if exists(t, left) {
		t.Fatalf("%s is still there after a sweep:\n%s", left, out)
	}
}
