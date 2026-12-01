package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

func authoredIssue(number int, login, association string) ghx.Issue {
	iss := openIssue(number, fmt.Sprintf("2026-01-%02dT00:00:00Z", number))
	iss.Author = ghx.User{Login: login}
	iss.AuthorAssociation = association
	return iss
}

func loadAuthors(t *testing.T, block string) (*queueAuthors, error) {
	t.Helper()
	body := `{"repos":["acme/widgets"],"agents":[{"command":["agent","{prompt}"]}]`
	if block != "" {
		body += `,"authors":` + block
	}
	cfg, err := loadTempConfig(t, body+`}`)
	return cfg.Authors, err
}

func TestQueueAuthorsDefaultToOwnerMembersAndCollaborators(t *testing.T) {
	a, err := loadAuthors(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		iss  ghx.Issue
		want bool
	}{
		{authoredIssue(1, "o", "OWNER"), true},
		{authoredIssue(2, "m", "MEMBER"), true},
		{authoredIssue(3, "c", "COLLABORATOR"), true},
		{authoredIssue(4, "x", "CONTRIBUTOR"), false},
		{authoredIssue(5, "y", "NONE"), false},
		{authoredIssue(6, "helper[bot]", "NONE"), false},
		{authoredIssue(7, "", ""), false},
	} {
		if got, why := a.allows(c.iss); got != c.want {
			t.Errorf("%s (%s): allowed = %v (%s), want %v", c.iss.Author.Login, c.iss.AuthorAssociation, got, why, c.want)
		}
	}
}

func TestQueueAuthorsTakeLoginsAssociationsOrAny(t *testing.T) {
	a, err := loadAuthors(t, `{"associations":["owner"],"logins":["Helper[bot]"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.allows(authoredIssue(1, "helper[bot]", "NONE")); !ok {
		t.Error("a login named in authors.logins is not allowed")
	}
	if ok, _ := a.allows(authoredIssue(2, "m", "MEMBER")); ok {
		t.Error("MEMBER is allowed although associations names only OWNER")
	}
	a, err = loadAuthors(t, `{"any":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := a.allows(authoredIssue(3, "y", "NONE")); !ok {
		t.Error("any: true does not allow every author")
	}
	for _, bad := range []string{`{"any":true,"logins":["x"]}`, `{"associations":["ADMIN"]}`, `{"logins":[" "]}`} {
		if _, err := loadAuthors(t, bad); err == nil || !strings.Contains(err.Error(), "fix:") {
			t.Errorf("authors %s: error = %v, want a refusal with the fix", bad, err)
		}
	}
}

// An issue whose author the config does not allow is passed over, and the
// queue says so in its log, its decision log and its census.
func TestQueueSkipsAnIssueWhoseAuthorIsNotAllowed(t *testing.T) {
	dir := t.TempDir()
	cfg := oneAgentConfig(nil)
	authors, err := normalizeAuthors(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Authors = authors
	cfg.Decisions = filepath.Join(dir, "decisions.jsonl")
	cfg.Census = filepath.Join(dir, "census.json")
	out := &syncBuffer{}
	r, err := newQueueRunner(cfg, queueEnv{
		out: out,
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{
				authoredIssue(1, "stranger", "NONE"),
				authoredIssue(2, "owner", "OWNER"),
			}, nil
		},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		run, err := r.candidate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(run) != 1 || run[0].Issue.Number != 2 {
			t.Fatalf("pick = %v, want only acme/widgets#2", keys(run))
		}
	}
	want := "not starting acme/widgets#1: author stranger (NONE) is not in authors"
	if got := strings.Count(out.String(), want); got != 1 {
		t.Errorf("log has %d lines %q, want 1:\n%s", got, want, out.String())
	}
	b, err := os.ReadFile(cfg.Decisions)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"issue":"1"`) || !strings.Contains(string(b), "author stranger (NONE) is not in authors") {
		t.Errorf("decision log has no skip row with the reason:\n%s", b)
	}
	b, err = os.ReadFile(cfg.Census)
	if err != nil {
		t.Fatal(err)
	}
	var c queueCensus
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.ByReason[censusAuthor] != 1 {
		t.Errorf("census by_reason = %v, want one %s", c.ByReason, censusAuthor)
	}
}

// A title is placed in the prompt on one line, so its own line breaks do not
// start new lines of the agent's task.
func TestQueuePromptPutsEachTitleOnOneLine(t *testing.T) {
	cfg := oneAgentConfig(nil)
	cfg.Prompt = "Do this: {title}. Also: {issues} Done."
	r := &queueRunner{cfg: cfg}
	iss := ghx.Issue{Number: 5, Title: "fix typo\n\nsecond line\r\n\tthird", Labels: []ghx.Label{{Name: "a\nb"}}}
	argv, _, _, _, err := r.argvFor([]queuedIssue{{Repo: "acme/widgets", Issue: iss}}, "/ws", "medium", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "Do this: fix typo second line third. Also: acme/widgets#5: fix typo second line third Done."
	if argv[1] != want {
		t.Errorf("prompt = %q, want %q", argv[1], want)
	}
	if got := queueVars(cfg, []queuedIssue{{Repo: "acme/widgets", Issue: iss}}, "", "medium")["labels"]; got != "a b" {
		t.Errorf("labels = %q, want %q", got, "a b")
	}
}
