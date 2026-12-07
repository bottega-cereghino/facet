package mergehold

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	repos := []string{"acme/widgets", "acme/other"}
	if m, err := Normalize(nil, repos); m != nil || err != nil {
		t.Fatalf("omitted = %+v, %v", m, err)
	}
	m, err := Normalize(&File{
		Paths: []string{"AGENTS.md"},
		Repos: map[string]RepoFile{"Acme/Widgets": {Who: "the widgets lead", Paths: []string{"scripts/hook.sh"}}},
	}, repos)
	if err != nil {
		t.Fatal(err)
	}
	if r := m.Rule("acme/widgets"); r.Who != "the widgets lead" || strings.Join(r.Paths, ",") != "AGENTS.md,scripts/hook.sh" {
		t.Fatalf("widgets = %+v", r)
	}
	if r := m.Rule("acme/other"); r.Who != DefaultWho || strings.Join(r.Paths, ",") != "AGENTS.md" {
		t.Fatalf("other = %+v", r)
	}
	for name, raw := range map[string]File{
		"no paths":      {},
		"blank path":    {Paths: []string{" "}},
		"bad glob":      {Paths: []string{"a[/b"}},
		"unknown repo":  {Paths: []string{"a"}, Repos: map[string]RepoFile{"acme/gone": {}}},
		"bad repo glob": {Paths: []string{"a"}, Repos: map[string]RepoFile{"acme/other": {Paths: []string{"dir/"}}}},
		"twice":         {Paths: []string{"a"}, Repos: map[string]RepoFile{"acme/other": {}, "Acme/Other": {}}},
	} {
		if _, err := Normalize(&raw, repos); err == nil || !strings.Contains(err.Error(), "fix:") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestCommentKeepsFileNamesInsideCode(t *testing.T) {
	got := Comment(Verdict{Files: []string{"skills/a`\n@someone.md"}}, "the widgets lead")
	if !strings.Contains(got, "- `skills/a??@someone.md`\n") {
		t.Fatalf("comment =\n%s", got)
	}
}
