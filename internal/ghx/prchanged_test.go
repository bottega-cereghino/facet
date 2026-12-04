package ghx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakePRFilesGh puts a gh on PATH that answers the comparison of
// main...abc with files and the pull request with pr. Any other comparison
// fails, so the list can only be the one of the commit asked about.
func fakePRFilesGh(t *testing.T, files, pr string) {
	t.Helper()
	dir := t.TempDir()
	for name, contents := range map[string]string{"files": files, "pr": pr} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	q := "'" + dir + "'"
	script := "#!/bin/sh\ncase \"$*\" in\n'api repos/acme/widgets/compare/main...abc?per_page=1') /bin/cat " + q + "/files ;;\n'api repos/acme/widgets/pulls/4') /bin/cat " + q + "/pr ;;\n*) exit 1 ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestPRChangedFiles(t *testing.T) {
	const two = `{"files":[{"filename":"a.go","status":"modified"},{"filename":"b.md","previous_filename":"AGENTS.md","status":"renamed"}]}`
	many := func(n int) string {
		return `{"files":[` + strings.TrimSuffix(strings.Repeat(`{"filename":"f"},`, n), ",") + `]}`
	}
	pr := func(head, base string) string {
		return `{"head":{"sha":"` + head + `"},"base":{"ref":"` + base + `"}}`
	}
	for _, tc := range []struct {
		name, files, pr string
		want            string
		wantErr         string
		incomplete      bool
	}{
		{name: "whole, with the old name of a rename", files: two, pr: pr("abc", "main"), want: "a.go|b.md|AGENTS.md"},
		{name: "no files", files: `{"files":[]}`, pr: pr("abc", "main")},
		{name: "head moved", files: two, pr: pr("def", "main"), wantErr: "changed since"},
		{name: "base moved", files: two, pr: pr("abc", "other"), wantErr: "changed since"},
		{name: "under the limit", files: many(299), pr: pr("abc", "main"), want: strings.TrimSuffix(strings.Repeat("f|", 299), "|")},
		{name: "at the limit", files: many(300), pr: pr("abc", "main"), want: strings.TrimSuffix(strings.Repeat("f|", 300), "|"), wantErr: "compare limit", incomplete: true},
		{name: "no file list", files: `{"status":"ahead"}`, pr: pr("abc", "main"), wantErr: "no file list"},
		{name: "rename without the old name", files: `{"files":[{"filename":"b","status":"renamed"}]}`, pr: pr("abc", "main"), wantErr: "no previous name"},
		{name: "a file without a name", files: `{"files":[{}]}`, pr: pr("abc", "main"), wantErr: "no name"},
		{name: "empty answer", files: ``, pr: pr("abc", "main"), wantErr: "parse files"},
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
