package ghx

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ViewIssue fetches one issue, conditionally.
//
// It moved off `gh issue view` -- which is GraphQL, and so is billed in full
// every time -- onto the REST endpoint carrying the same fields, which can be
// asked conditionally and costs nothing when the issue has not changed.
func (CLI) ViewIssue(repo string, number int) (*Issue, error) {
	body, err := condGet(fmt.Sprintf("repos/%s/issues/%d", repo, number))
	if err != nil {
		return nil, err
	}
	iss, err := parseRESTIssue(body)
	if err != nil {
		return nil, fmt.Errorf("parse issue %s#%d: %w", repo, number, err)
	}
	return iss, nil
}

// parseRESTIssue decodes an issue from the REST API. There, `url` is the API
// address (https://api.github.com/repos/...) and the page a person opens is
// `html_url`. Issue.URL means the page everywhere else in facet (gh's own
// `--json url` is the page, and `gh project item-add --url` wants the page),
// so the REST field is mapped onto it here. The author is `user` there and
// `author` in gh's JSON, and is mapped the same way.
func parseRESTIssue(body []byte) (*Issue, error) {
	var raw struct {
		Issue
		HTMLURL string `json:"html_url"`
		User    User   `json:"user"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	iss := raw.Issue
	iss.URL = raw.HTMLURL
	iss.Author = raw.User
	iss.State = strings.ToUpper(iss.State)
	return &iss, nil
}

// CanonicalRepo is the name GitHub knows repo by now, as "owner/name". A repo
// that was transferred or renamed still answers at its old name, and the
// answer carries the current one, so a caller can key its records by the
// canonical name and not be orphaned by the next move.
func (CLI) CanonicalRepo(repo string) (string, error) {
	if _, _, err := splitRepo("CanonicalRepo", repo); err != nil {
		return "", err
	}
	body, err := condGet("repos/" + repo)
	if err != nil {
		return "", err
	}
	return parseCanonicalRepo(body)
}

// parseCanonicalRepo reads full_name from a REST repository.
func parseCanonicalRepo(body []byte) (string, error) {
	var raw struct {
		FullName string `json:"full_name"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", fmt.Errorf("parse repository: %w", err)
	}
	if raw.FullName == "" || strings.Count(raw.FullName, "/") != 1 {
		return "", fmt.Errorf("parse repository: no owner/name in full_name %q", raw.FullName)
	}
	return raw.FullName, nil
}
