package ghx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGhByArg answers each gh call with the file whose key is a substring of
// the call's arguments, and fails with stderr when none matches.
func fakeGhByArg(t *testing.T, routes map[string]string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in\n"
	i := 0
	for key, resp := range routes {
		i++
		file := filepath.Join(dir, "r"+string(rune('a'+i)))
		if err := os.WriteFile(file, []byte(resp), 0o600); err != nil {
			t.Fatal(err)
		}
		script += "*'" + key + "'*) /bin/cat '" + file + "' ;;\n"
	}
	script += "*) echo 'HTTP 500' >&2; exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/bin:/usr/bin")
}

func TestWaitingJobsCountsQueuedJobsOfQueuedAndRunningRuns(t *testing.T) {
	fakeGhByArg(t, map[string]string{
		"status=queued":      `{"total_count":1,"workflow_runs":[{"id":1}]}`,
		"status=in_progress": `{"total_count":1,"workflow_runs":[{"id":2}]}`,
		"runs/1/jobs":        `{"total_count":2,"jobs":[{"status":"queued"},{"status":"queued"}]}`,
		"runs/2/jobs":        `{"total_count":3,"jobs":[{"status":"queued"},{"status":"in_progress"},{"status":"completed"}]}`,
	})
	got, err := (CLI{}).WaitingJobs("acme/widgets")
	if err != nil || got != 3 {
		t.Fatalf("WaitingJobs = %d, %v; want 3", got, err)
	}
}

func TestWaitingJobsFailsWhenGhFails(t *testing.T) {
	fakeGhByArg(t, nil)
	if n, err := (CLI{}).WaitingJobs("acme/widgets"); err == nil {
		t.Fatalf("WaitingJobs = %d, nil; want an error", n)
	}
}

func TestWaitingJobsFailsWhenAListIsTruncated(t *testing.T) {
	fakeGhByArg(t, map[string]string{
		"status=queued":      `{"total_count":150,"workflow_runs":[{"id":1}]}`,
		"status=in_progress": `{"total_count":0,"workflow_runs":[]}`,
	})
	if _, err := (CLI{}).WaitingJobs("acme/widgets"); err == nil || !strings.Contains(err.Error(), "short") {
		t.Fatalf("error = %v; want a short-count error", err)
	}
}
