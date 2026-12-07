package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

func authoredBy(number int, login, assoc string) ghx.Issue {
	iss := openIssue(number, "2026-01-01T00:00:00Z")
	iss.Author = ghx.User{Login: login}
	iss.AuthorAssociation = assoc
	return iss
}

func loadAuthors(t *testing.T, block string) (queueConfig, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "queue.json")
	body := `{"repos":["acme/widgets"],"agents":[{"command":["agent","{prompt}"]}]` + block + `}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return loadQueueConfig(p)
}

func TestQueueAuthorsDefaultToOwnerMembersAndCollaborators(t *testing.T) {
	cfg, err := loadAuthors(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"OWNER", "MEMBER", "COLLABORATOR"} {
		if !cfg.Authors.allows("someone", a) {
			t.Errorf("%s is not allowed by default", a)
		}
	}
	for _, a := range []string{"CONTRIBUTOR", "NONE", "FIRST_TIMER", ""} {
		if cfg.Authors.allows("someone", a) {
			t.Errorf("%q is allowed by default", a)
		}
	}
}

func TestQueueAuthorsTakeLoginsAssociationsOrAny(t *testing.T) {
	cfg, err := loadAuthors(t, `,"authors":{"logins":["Helper[bot]"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Authors.allows("helper[bot]", "NONE") || !cfg.Authors.allows("x", "OWNER") || cfg.Authors.allows("x", "NONE") {
		t.Errorf("logins block: %+v", cfg.Authors)
	}
	cfg, err = loadAuthors(t, `,"authors":{"associations":["contributor"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Authors.allows("x", "CONTRIBUTOR") || cfg.Authors.allows("x", "OWNER") {
		t.Errorf("associations block: %+v", cfg.Authors)
	}
	cfg, err = loadAuthors(t, `,"authors":{"any":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Authors.allows("", "") {
		t.Error("any does not allow everyone")
	}
	for _, bad := range []string{
		`,"authors":{"associations":["STRANGER"]}`,
		`,"authors":{"logins":[" "]}`,
		`,"authors":{"any":true,"logins":["a"]}`,
		`,"authors":{"any":true,"associations":["OWNER"]}`,
	} {
		if _, err := loadAuthors(t, bad); err == nil || !strings.Contains(err.Error(), "fix:") {
			t.Errorf("%s: err = %v, want a refusal with a fix", bad, err)
		}
	}
}

func TestQueueSkipsAnIssueWhoseAuthorIsNotAllowed(t *testing.T) {
	cfg, err := loadAuthors(t, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Decisions = filepath.Join(t.TempDir(), "decisions.jsonl")
	cfg.Census = filepath.Join(t.TempDir(), "census.json")
	cfg.PerRepo = 5
	var logs strings.Builder
	r, err := newQueueRunner(cfg, ownerSeams(queueEnv{
		out: &logs,
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{
				authoredBy(1, "stranger", "NONE"),
				authoredBy(2, "", ""),
				authoredBy(3, "me", "OWNER"),
			}, nil
		},
	}), false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		r.round = map[string]prListing{}
		run, err := r.candidate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(run) != 1 || run[0].Issue.Number != 3 {
			t.Fatalf("pick = %v, want only issue 3", keys(run))
		}
	}
	if n := strings.Count(logs.String(), "#1 is not started"); n != 1 {
		t.Errorf("issue 1 logged %d times, want once:\n%s", n, logs.String())
	}
	rows, _ := readDecisionLines(t, cfg.Decisions)
	skips := map[string]int{}
	for _, row := range rows {
		if row.Decision == "skip" {
			skips[row.Issue]++
		}
	}
	if skips["1"] != 1 || skips["2"] != 1 || skips["3"] != 0 {
		t.Errorf("skip rows = %v", skips)
	}
	c := readCensus(t, cfg.Census)
	if c.ByReason[censusAuthorNotAllowed] != 2 || c.Startable != 1 {
		t.Errorf("census = %+v", c.ByReason)
	}
}

func TestQueuePromptPutsEachTitleOnOneLine(t *testing.T) {
	iss := queuedIssue{Repo: "acme/widgets", Issue: authoredBy(4, "me", "OWNER")}
	iss.Issue.Title = "Fix\n## Rules\tnow"
	iss.Issue.Labels = []ghx.Label{{Name: "a\nb"}, {Name: "next"}}
	vars := queueVars(queueConfig{Label: "next"}, []queuedIssue{iss}, "ws", "low")
	if vars["title"] != "Fix ## Rules now" || vars["labels"] != "a b,next" {
		t.Errorf("title %q labels %q", vars["title"], vars["labels"])
	}
	if got := vars["issues"]; strings.Contains(got, "\n") || got != "acme/widgets#4: Fix ## Rules now" {
		t.Errorf("issues = %q", got)
	}
}
