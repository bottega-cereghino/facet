package routing

import (
	"fmt"
	"regexp"
	"strings"
)

// scopeHeading is the section `facet spawn` writes the confirmed repo set into.
const scopeHeading = "Repos in scope"

// UpsertScope records repos in the issue body's "Repos in scope" section and
// reports whether the body changed.
//
// `facet spawn` prints its inference and waits for a human. That decision is
// worth keeping: written back, the next spawn reads it as a scope-field rather
// than guessing from labels again, and the board's "Repos involved" fills in for
// issues that were never filed through the form.
//
// It rewrites part of someone's issue body, so it is deliberately timid. The
// neighbouring sections come back byte for byte, an existing heading keeps
// whatever level the author used, an empty repo set is never written, a body
// that already says the right thing is left alone -- so spawning twice does not
// churn the issue's edit history -- and an existing section containing prose or
// checkboxes is refused rather than overwritten so nothing the author wrote is
// lost.
func UpsertScope(body string, repos []string) (out string, changed bool, err error) {
	if len(repos) == 0 {
		return body, false, nil
	}
	want := strings.Join(repos, ", ")

	s, ok := findScopeSection(body)
	if !ok {
		// No such section: append one. `##` matches the hand-written issues; the
		// parser accepts any level from `##` to `######`.
		sep := "\n\n"
		switch {
		case strings.TrimSpace(body) == "":
			body, sep = "", ""
		case strings.HasSuffix(body, "\n"):
			sep = "\n"
		}
		return body + sep + "## " + scopeHeading + "\n\n" + want + "\n", true, nil
	}

	existing := strings.TrimSpace(body[s.contentStart:s.end])
	if existing == want {
		return body, false, nil
	}
	if !isPlainScopeSection(existing) {
		return body, false, fmt.Errorf("existing %q section contains prose or checkboxes; leaving it untouched so nothing is lost\n"+
			"fix: update the %q section by hand", s.name, s.name)
	}

	// The author's own heading text is kept exactly, alongside its level
	// (already preserved below): "Repos involved" is just as authoritative
	// to READ as "Repos in scope" (facet#69), and silently renaming it on a
	// content-only rewrite would be the same defect writeback exists to
	// avoid -- an edit to text the author chose, with nothing framing it as
	// a write. Only a BRAND NEW section (the no-match branch above) uses the
	// canonical name, since there is no existing author choice to preserve.
	head := strings.Repeat("#", s.level) + " " + s.name
	rest := body[s.end:] // begins at the next heading, or is empty
	if rest == "" {
		return body[:s.headStart] + head + "\n\n" + want + "\n", true, nil
	}
	return body[:s.headStart] + head + "\n\n" + want + "\n\n" + rest, true, nil
}

// plainScopeToken matches one bare repo key, owner/repo, or GitHub URL token.
var plainScopeToken = regexp.MustCompile(`^(?:https?://)?[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// isPlainScopeSection reports whether content is empty, a form placeholder, or
// a plain list of repo tokens (comma- or newline-separated, optionally
// backticked) with no checkboxes or prose. Only plain sections may be replaced
// wholesale without losing what the author wrote.
func isPlainScopeSection(content string) bool {
	if content == "" ||
		strings.EqualFold(content, "_No response_") ||
		strings.EqualFold(content, "none") ||
		strings.EqualFold(content, "unsure") {
		return true
	}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if taskListItem.MatchString(line) {
			return false
		}
		for _, part := range strings.Split(line, ",") {
			tok := strings.TrimSpace(part)
			if strings.HasPrefix(tok, "`") && strings.HasSuffix(tok, "`") && len(tok) >= 2 {
				tok = tok[1 : len(tok)-1]
			}
			if !plainScopeToken.MatchString(tok) {
				return false
			}
		}
	}
	return true
}

// anyHeading matches the start of a heading line of any level, `#` to
// `######`, an empty one included. The scope section ends at the first of
// them: an author's `# Notes` after it is theirs, not scope content, and a
// rewrite must hand it back untouched.
var anyHeading = regexp.MustCompile(`(?m)^#{1,6}(?:[ \t\r]|$)`)

// section locates one markdown section of a body.
type section struct {
	headStart    int    // offset of the '#' that opens the heading
	contentStart int    // offset just past the heading text
	end          int    // offset of the next heading of any level, or len(body)
	level        int    // how many '#' the author used
	name         string // the heading text exactly as the author wrote it
}

// findScopeSection locates the repo-scope section (any name in scopeHeadings,
// case-insensitively), at whatever heading level. Content bounds are kept
// apart from the heading: comparing the heading itself against the desired
// content is how an "idempotent" rewrite ends up rewriting on every run.
//
// Headings inside a fenced code block are skipped: a quoted example is not the
// author's answer, so it is neither read nor rewritten. The offsets still index
// body, because stripFences keeps every byte where it was.
func findScopeSection(body string) (section, bool) {
	stripped := stripFences(body)
	locs := sectionHeading.FindAllStringSubmatchIndex(stripped, -1)
	for _, loc := range locs {
		heading := strings.TrimSpace(body[loc[2]:loc[3]])
		matched := false
		for _, name := range scopeHeadings {
			if strings.EqualFold(heading, name) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		s := section{headStart: loc[0], contentStart: loc[1], end: len(body), name: heading}
		for _, h := range anyHeading.FindAllStringIndex(stripped, -1) {
			if h[0] >= s.contentStart {
				s.end = h[0]
				break
			}
		}
		for _, c := range body[s.headStart:] {
			if c != '#' {
				break
			}
			s.level++
		}
		return s, true
	}
	return section{}, false
}
