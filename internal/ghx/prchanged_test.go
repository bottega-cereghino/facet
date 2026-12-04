package ghx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePRFilesGh puts a gh on PATH that answers the files endpoint with files
// and any other call with pr.
func fakePRFilesGh(t *testing.T, files, pr string) {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range map[string]string{"files": files, "pr": pr} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	q := "'" + dir + "'"
	script := "#!/bin/sh\ncase \"$*\" in\n*/files*) /bin/cat " + q + "/files ;;\n*) /bin/cat " + q + "/pr ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestPRChangedFiles(t *testing.T) {
	const two = `[{"filename":"a.go","status":"modified"}][{"filename":"b.md","previous_filename":"AGENTS.md","status":"renamed"}]`
	pr := func(count, head, base string) string {
		return `{"changed_files":` + count + `,"head":{"sha":"` + head + `"},"base":{"ref":"` + base + `"}}`
	}
	for _, tc := range []struct {
		name, files, pr string
		want            string
		wantErr         string
		incomplete      bool
	}{
		{name: "whole, with the old name of a rename", files: two, pr: pr("2", "abc", "main"), want: "a.go|b.md|AGENTS.md"},
		{name: "head moved", files: two, pr: pr("2", "def", "main"), wantErr: "changed since"},
		{name: "base moved", files: two, pr: pr("2", "abc", "other"), wantErr: "changed since"},
		{name: "fewer listed", files: two, pr: pr("3", "abc", "main"), wantErr: "listed 2 of 3"},
		{name: "a repeat does not count twice", files: `[{"filename":"a"},{"filename":"a"}]`, pr: pr("2", "abc", "main"), wantErr: "listed 1 of 2"},
		{name: "past the limit", files: two, pr: pr("3001", "abc", "main"), want: "a.go|b.md|AGENTS.md", wantErr: "3001", incomplete: true},
		{name: "no count", files: two, pr: `{"head":{"sha":"abc"},"base":{"ref":"main"}}`, wantErr: "how many files"},
		{name: "rename without the old name", files: `[{"filename":"b","status":"renamed"}]`, pr: pr("1", "abc", "main"), wantErr: "no previous name"},
		{name: "empty answer", files: ``, pr: pr("0", "abc", "main"), wantErr: "no answer"},
		{name: "not a list", files: `{"message":"x"}`, pr: pr("0", "abc", "main"), wantErr: "parse files"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakePRFilesGh(t, tc.files, tc.pr)
			got, err := (CLI{}).PRChangedFiles("acme/widgets", 4, "main", "abc")
			if tc.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if errors.Is(err, ErrFilesIncomplete) != tc.incomplete {
				t.Fatalf("incomplete = %v: %v", !tc.incomplete, err)
			}
			if strings.Join(got, "|") != tc.want {
				t.Fatalf("files = %q, want %q", got, tc.want)
			}
		})
	}
	fakeGh(t, "", "HTTP 502", 1)
	if _, err := (CLI{}).PRChangedFiles("acme/widgets", 4, "main", "abc"); err == nil {
		t.Fatal("a failed listing returned no error")
	}
	if _, err := (CLI{}).PRChangedFiles("acme/widgets", 4, "main", ""); err == nil {
		t.Fatal("a listing without a head was taken")
	}
}

func TestDisableAutoMerge(t *testing.T) {
	args := fakeGh(t, "", "", 0)
	if err := (CLI{}).DisableAutoMerge("acme/widgets", 4); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(args(), " "); got != "pr merge 4 --repo acme/widgets --disable-auto" {
		t.Fatalf("gh args = %q", got)
	}
}
