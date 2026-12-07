// Package mergehold decides which pull requests the queue leaves for a
// person to merge, by the paths they change (the queue's manualMerge block),
// and says so.
package mergehold

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/bottega-cereghino/facet/internal/pathglob"
)

// DefaultWho is who is named when the configuration sets no who.
const DefaultWho = "a maintainer of the repository"

// maxFilesNamed is how many files one comment names. The rest are
// counted.
const maxFilesNamed = 30

// File is the JSON shape of manualMerge, before checks.
type File struct {
	Paths []string            `json:"paths"`
	Who   string              `json:"who"`
	Repos map[string]RepoFile `json:"repos"`
}

// RepoFile is one repository's part of manualMerge. Its paths
// are added to the common ones, so a repository can only hold more.
type RepoFile struct {
	Paths []string `json:"paths"`
	Who   string   `json:"who"`
}

// Policy holds the paths that are not merged without a person. A nil Policy
// holds nothing.
type Policy struct {
	Paths []string
	Who   string
	// Repos is keyed by the repository's name in lower case.
	Repos map[string]Rule
}

// Rule is the paths and the merger of one repository.
type Rule struct {
	Paths []string
	Who   string
}

// Normalize checks the manualMerge block against the queued repositories. A
// nil block is a nil Policy.
func Normalize(raw *File, repos []string) (*Policy, error) {
	if raw == nil {
		return nil, nil
	}
	paths, err := checkPaths("manualMerge.paths", raw.Paths)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("queue config: manualMerge.paths is empty\nfix: set manualMerge.paths to a list of globs, or omit manualMerge")
	}
	m := &Policy{Paths: paths, Who: strings.TrimSpace(raw.Who), Repos: map[string]Rule{}}
	if m.Who == "" {
		m.Who = DefaultWho
	}
	queued := map[string]bool{}
	for _, repo := range repos {
		queued[strings.ToLower(repo)] = true
	}
	for name, entry := range raw.Repos {
		key := strings.ToLower(strings.TrimSpace(name))
		if !queued[key] {
			return nil, fmt.Errorf("queue config: manualMerge.repos names %q, which is not in repos\nfix: name a repository listed in repos, or remove the entry", name)
		}
		if _, ok := m.Repos[key]; ok {
			return nil, fmt.Errorf("queue config: manualMerge.repos names %s twice\nfix: keep one entry per repository", key)
		}
		more, err := checkPaths("manualMerge.repos."+name+".paths", entry.Paths)
		if err != nil {
			return nil, err
		}
		rule := Rule{Paths: slices.Concat(paths, more), Who: strings.TrimSpace(entry.Who)}
		if rule.Who == "" {
			rule.Who = m.Who
		}
		m.Repos[key] = rule
	}
	return m, nil
}

func checkPaths(field string, raw []string) ([]string, error) {
	var out []string
	for _, p := range raw {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("queue config: %s has an empty entry\nfix: remove the blank entry", field)
		}
		if err := pathglob.Validate(p); err != nil {
			return nil, fmt.Errorf("queue config: %s %q: %w\nfix: use a valid glob pattern such as **/AGENTS.md or .github/workflows/**", field, p, err)
		}
		out = append(out, p)
	}
	return out, nil
}

// Rule is the paths and the merger of repo.
func (m *Policy) Rule(repo string) Rule {
	if r, ok := m.Repos[strings.ToLower(repo)]; ok {
		return r
	}
	return Rule{Paths: m.Paths, Who: m.Who}
}

// foldCase makes two spellings that differ only by case equal. It goes
// through upper case first, so a letter such as the long s, whose upper
// case is S, folds with s.
func foldCase(s string) string {
	return strings.ToLower(strings.ToUpper(s))
}

// Matches is every path in files that matches one of the rule's globs,
// without regard to case, sorted and without repeats.
func (r Rule) Matches(files []string) []string {
	folded := make([]string, len(r.Paths))
	for i, p := range r.Paths {
		folded[i] = foldCase(p)
	}
	var out []string
	for _, f := range files {
		name := foldCase(f)
		if slices.ContainsFunc(folded, func(p string) bool { return pathglob.Match(p, name) }) {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// PromptNote is added to what an agent of repo is told, since an agent can
// merge a pull request without the queue. It is advice to the agent; the
// queue's own refusal does not depend on it. A nil Policy adds nothing.
func (m *Policy) PromptNote(repo string) string {
	if m == nil {
		return ""
	}
	rule := m.Rule(repo)
	return " Do not merge, and do not enable auto-merge on, a pull request that changes any of these paths: " +
		strings.Join(rule.Paths, ", ") + ". Leave it open for " + rule.Who + " to merge."
}

// Verdict is what was found in one pull request's changed files.
type Verdict struct {
	Head, Base string
	// Listed is the listing the files were read for.
	Listed time.Time
	// Files is the changed paths that match.
	Files []string
	// Incomplete means GitHub does not give the whole list of changed
	// files, so no one can say that none matches.
	Incomplete bool
}

// Holds reports whether the pull request waits for a person.
func (v Verdict) Holds() bool {
	return v.Incomplete || len(v.Files) > 0
}

// Record is what the queue has said on one pull request, so it says
// it once, across restarts too.
type Record struct {
	Files      []string `json:"files,omitempty"`
	Incomplete bool     `json:"incomplete,omitempty"`
}

// Covers reports whether everything v holds the pull request for has been
// said.
func (m *Record) Covers(v Verdict) bool {
	if v.Incomplete && !m.Incomplete {
		return false
	}
	for _, f := range v.Files {
		if !slices.Contains(m.Files, f) {
			return false
		}
	}
	return true
}

// Add records that v has been said.
func (m *Record) Add(v Verdict) {
	m.Incomplete = m.Incomplete || v.Incomplete
	m.Files = slices.Concat(m.Files, v.Files)
	slices.Sort(m.Files)
	m.Files = slices.Compact(m.Files)
}

// Why is the reason in one line, for a log.
func (v Verdict) Why() string {
	if v.Incomplete {
		return "GitHub does not give the complete list of its changed files"
	}
	why := "it changes " + plainPath(v.Files[0])
	if n := len(v.Files) - 1; n > 0 {
		why += fmt.Sprintf(" and %d more", n)
	}
	return why
}

// Comment is the comment on a pull request the queue does not merge.
// A file name is the pull request author's text: it is shown as code, with
// nothing in it that could end the code span.
func Comment(v Verdict, who string) string {
	var b strings.Builder
	b.WriteString("The queue does not merge this pull request by itself. ")
	if v.Incomplete {
		b.WriteString("GitHub does not give the complete list of its changed files, so the queue cannot tell that it leaves the configured paths alone.\n")
	} else {
		b.WriteString("It changes paths the queue leaves to a person:\n")
	}
	if len(v.Files) > 0 {
		b.WriteString("\n")
		for i, f := range v.Files {
			if i == maxFilesNamed {
				fmt.Fprintf(&b, "- and %d more\n", len(v.Files)-i)
				break
			}
			fmt.Fprintf(&b, "- `%s`\n", plainPath(f))
		}
	}
	fmt.Fprintf(&b, "\nWho merges it: %s. The queue may still update the branch from its base.\n", who)
	return b.String()
}

func plainPath(p string) string {
	return strings.Map(func(c rune) rune {
		if c == '`' || !unicode.IsPrint(c) {
			return '?'
		}
		return c
	}, p)
}
