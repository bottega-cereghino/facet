package ghx

import "testing"

// The REST API's `url` is the API address. Issue.URL is the page: the spawn
// plan prints it, the manifest records it, and the board move hands it to
// `gh project item-add`, which wants the page.
func TestParseRESTIssueTakesThePageURL(t *testing.T) {
	body := []byte(`{
		"number": 67,
		"title": "Rehearse a restore",
		"state": "open",
		"url": "https://api.github.com/repos/acme/platform/issues/67",
		"html_url": "https://github.com/acme/platform/issues/67",
		"labels": [{"name": "area/backups"}],
		"user": {"login": "alice"}
	}`)
	iss, err := parseRESTIssue(body)
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://github.com/acme/platform/issues/67"; iss.URL != want {
		t.Errorf("URL = %q, want %q", iss.URL, want)
	}
	// The REST API calls the author `user`; spawn names it in CLAUDE.md and
	// warns when it is not the signed-in account.
	if iss.Author.Login != "alice" {
		t.Errorf("Author = %q, want %q", iss.Author.Login, "alice")
	}
	if iss.Number != 67 || iss.State != "OPEN" || len(iss.Labels) != 1 {
		t.Errorf("parsed %+v", iss)
	}
}

func TestParseCanonicalRepoTakesFullName(t *testing.T) {
	got, err := parseCanonicalRepo([]byte(`{"name":"platform","full_name":"new-org/platform"}`))
	if err != nil || got != "new-org/platform" {
		t.Fatalf("got %q, %v; want new-org/platform", got, err)
	}
	for _, body := range []string{`{}`, `{"full_name":"noslash"}`, `not json`} {
		if _, err := parseCanonicalRepo([]byte(body)); err == nil {
			t.Errorf("body %q: want an error", body)
		}
	}
}
