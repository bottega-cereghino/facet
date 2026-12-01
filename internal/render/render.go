// Package render produces the CLAUDE.md that greets whoever -- human or agent --
// opens a spawned workspace.
package render

import (
	"bytes"
	"embed"
	"fmt"
	"regexp"
	"strings"
	"text/template"
	"time"
	"unicode"

	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/knowledge"
	"github.com/bottega-cereghino/facet/internal/routing"
)

//go:embed templates/*.tmpl
var templates embed.FS

// Selection is one repo row in the generated file.
type Selection struct {
	Key  string
	Dir  string
	Home bool
	Why  string
}

// Fragment wraps a knowledge fragment with its staleness, computed once.
type Fragment struct {
	knowledge.Fragment
	Stale bool
}

// IssueData is everything the issue template needs.
type IssueData struct {
	Workspace string
	Repo      string
	Issue     *ghx.Issue
	// Title is Issue.Title with control characters stripped, safe to print on one line
	// inside the quote. Issue.Title itself is left untouched for callers
	// that want the raw value.
	Title string
	// Author is the login of whoever opened the issue, with control characters
	// stripped, or "" when the forge did not say.
	Author string
	// OwnIssue is set by the caller when the author is the signed-in account.
	// The body is quoted either way; only a stranger's issue (or one whose
	// author is unknown) gets the line telling the agent to stop and ask
	// before doing what the text says.
	OwnIssue bool
	// Body is the issue body as a blockquote (QuoteBody), its headings demoted
	// first. It is untrusted text, and the template frames it as data.
	Body           string
	Labels         []string
	Assignees      []string
	Branch         string
	HomeDir        string
	Selections     []Selection
	Hints          []routing.Hint
	Fragments      []Fragment
	FragmentErrors []string
}

// atxHeading matches a markdown heading line.
var atxHeading = regexp.MustCompile(`^(#{1,6})(\s+\S)`)

// fenceInfo parses a code-fence line into its marker byte and run length. ok is
// false when the line is not a fence: fewer than three leading ` or ~ after up
// to three spaces of indent. rest is whatever follows the run, used to reject a
// closing fence that carries an info string.
func fenceInfo(line string) (marker byte, runLen int, rest string, ok bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, "", false
	}
	marker = line[i]
	j := i
	for j < len(line) && line[j] == marker {
		j++
	}
	if j-i < 3 {
		return 0, 0, "", false
	}
	return marker, j - i, line[j:], true
}

// DemoteHeadings pushes every heading in md down by n levels, so an issue body
// that opens with "## Task" does not collide with the surrounding document's own
// "## Task". Headings inside fenced code blocks are left alone -- a YAML comment
// is not a heading -- and nothing is pushed past h6.
//
// Fence tracking follows CommonMark: a block opened by ``` closes only on a
// backtick fence at least as long, and one opened by ~~~ only on a tilde fence.
// A mismatched marker inside a block is content, not a toggle -- otherwise a
// crafted issue body could desync the state and slip a heading out of (or into)
// a code block, letting untrusted text pose as one of this document's own
// sections.
func DemoteHeadings(md string, n int) string {
	if n <= 0 {
		return md
	}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var fenceChar byte
	var fenceLen int
	inFence := false
	for i, line := range lines {
		marker, runLen, rest, isFence := fenceInfo(line)
		if inFence {
			// Only a fence of the same marker, at least as long, with no trailing
			// info string closes the block.
			if isFence && marker == fenceChar && runLen >= fenceLen && strings.TrimSpace(rest) == "" {
				inFence = false
			}
			continue
		}
		if isFence {
			inFence, fenceChar, fenceLen = true, marker, runLen
			continue
		}
		m := atxHeading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		level := len(m[1]) + n
		if level > 6 {
			level = 6
		}
		lines[i] = strings.Repeat("#", level) + line[len(m[1]):]
	}
	return strings.Join(lines, "\n")
}

// lineBreaks turns every sequence a renderer or a reader might take for a line
// break into "\n". CommonMark ends a line at "\r" alone as well as "\r\n", and
// U+0085, U+2028 and U+2029 are line breaks to Unicode, as are U+000B and U+000C
// (UAX #14 class BK), and Python's splitlines also splits at U+001C to U+001E; QuoteBody must see every
// one of them, or the text after it would start a line without the quote marker.
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n",
	"\v", "\n", "\f", "\n", "\x1c", "\n", "\x1d", "\n", "\x1e", "\n")

// QuoteBody turns md into a markdown blockquote: every line, blank ones too,
// starts with ">". The issue body is someone else's text, and CLAUDE.md is read
// by an agent as instructions. Quoting is the framing that cannot be closed from
// inside: there is no end marker for the body to forge, a fence or a heading in
// it stays inside the quote, and the quote ends only at the template's own next
// line. Trailing blank lines are dropped, and a body with no text gives "".
func QuoteBody(md string) string {
	lines := strings.Split(lineBreaks.Replace(md), "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			lines[i] = ">"
			continue
		}
		lines[i] = "> " + l
	}
	return strings.Join(lines, "\n")
}

// IssueClaudeMD renders the workspace's CLAUDE.md.
func IssueClaudeMD(d IssueData) ([]byte, error) {
	t, err := template.ParseFS(templates, "templates/issue.md.tmpl")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, d); err != nil {
		return nil, err
	}
	// Collapse runs of blank lines the template's conditionals leave behind.
	out := squeezeBlankLines(buf.String())
	return []byte(out), nil
}

func squeezeBlankLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var out []string
	blank := 0
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, strings.TrimRight(l, " \t"))
	}
	return strings.TrimLeft(strings.Join(out, "\n"), "\n")
}

// BuildIssueData assembles the template input from the pieces spawn has gathered.
func BuildIssueData(workspace, repo, branch, homeDir string, iss *ghx.Issue,
	sel []routing.Selection, hints []routing.Hint, r *routing.Routing,
	frags []knowledge.Fragment, fragErrs []error, now time.Time) IssueData {

	d := IssueData{
		Workspace: workspace, Repo: repo, Issue: iss,
		Title:  InlineText(iss.Title),
		Author: InlineText(iss.Author.Login),
		// The body lands under an h2; demote by two so its own h2s become h4s.
		// Line breaks are made uniform first, so the demotion sees the same lines
		// the quote does.
		Body:   QuoteBody(DemoteHeadings(lineBreaks.Replace(iss.Body), 2)),
		Labels: safeLabels(iss.LabelNames()), Branch: branch, HomeDir: homeDir,
		Hints: hints,
	}
	for _, a := range iss.Assignees {
		d.Assignees = append(d.Assignees, a.Login)
	}
	for _, s := range sel {
		d.Selections = append(d.Selections, Selection{
			Key: s.Key, Dir: r.Repos[s.Key].Dir, Home: s.Home,
			Why: strings.Join(s.Reasons, "; "),
		})
	}
	for _, f := range frags {
		d.Fragments = append(d.Fragments, Fragment{Fragment: f, Stale: f.IsStale(now)})
	}
	for _, e := range fragErrs {
		d.FragmentErrors = append(d.FragmentErrors, e.Error())
	}
	return d
}

// InlineText collapses every control character -- newlines, tabs, and other
// C0/C1 codes a crafted forge API payload can smuggle into a title even where the
// web UI forbids them -- into single spaces. Without this a title carrying an
// embedded newline breaks out of the H1 line and injects extra markdown at the
// top of CLAUDE.md. The queue uses it for the titles and labels it places in
// an agent's prompt, which is read line by line too.
func InlineText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsControl(r) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// safeLabels makes each label name one line with no backtick, so it cannot add a
// line of its own or close the code span it is printed in. Anyone with triage
// rights can name a label.
func safeLabels(names []string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		n = strings.ReplaceAll(InlineText(n), "`", "'")
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}

// Slug turns an issue title into a short, filesystem-safe branch component.
func Slug(title string, limit int) string {
	var b strings.Builder
	lastDash := true // suppress a leading dash
	for _, r := range strings.ToLower(title) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if limit > 0 && len(s) > limit {
		s = s[:limit]
		// Do not end mid-word.
		if i := strings.LastIndexByte(s, '-'); i > limit/2 {
			s = s[:i]
		}
		s = strings.Trim(s, "-")
	}
	if s == "" {
		s = "issue"
	}
	return s
}

// WorkspaceName is the directory name for an issue workspace.
func WorkspaceName(prefix, homeKey string, number int, slug string) string {
	return fmt.Sprintf("%s%s-%d-%s", prefix, homeKey, number, slug)
}
