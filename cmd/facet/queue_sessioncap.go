package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// defaultSessionCapLimit is the context size, in tokens, at which the
	// queue ends a run (the fleet's cap for every session).
	defaultSessionCapLimit = 300000
	// defaultSessionCapInterval is how often the queue reads the transcript.
	defaultSessionCapInterval = 30 * time.Second
	// transcriptTail is how many bytes at the end of a transcript are read.
	transcriptTail = 4 << 20
)

// queueSessionCap ends an agent run whose context grows past Limit. Nil means
// the queue never ends a run for its size.
type queueSessionCap struct {
	Limit int
	// Projects is the directory where Claude Code keeps one folder of
	// transcripts per working directory.
	Projects string
	Interval time.Duration
	// Notify is the command that tells the shadow. {repo}, {number},
	// {context} and {reason} are replaced.
	Notify []string
}

// queueSessionCapFile is the JSON shape of sessionCap, before defaults.
type queueSessionCapFile struct {
	Limit    *int     `json:"limit"`
	Projects string   `json:"projects"`
	Interval string   `json:"interval"`
	Notify   []string `json:"notify"`
}

func normalizeSessionCap(raw *queueSessionCapFile) (*queueSessionCap, error) {
	if raw == nil {
		return nil, nil
	}
	c := &queueSessionCap{Limit: defaultSessionCapLimit, Interval: defaultSessionCapInterval, Notify: raw.Notify}
	if raw.Limit != nil {
		if *raw.Limit < 1 {
			return nil, fmt.Errorf("queue config: sessionCap.limit is %d\nfix: set limit to a number of tokens, such as 300000, or omit it", *raw.Limit)
		}
		c.Limit = *raw.Limit
	}
	if s := strings.TrimSpace(raw.Interval); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("queue config: sessionCap.interval %q is not a duration\nfix: use a Go duration such as 30s", raw.Interval)
		}
		c.Interval = d
	}
	c.Projects = strings.TrimSpace(raw.Projects)
	if c.Projects == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("queue config: sessionCap.projects is not set and the home directory is unknown: %w\nfix: set sessionCap.projects to Claude Code's projects directory", err)
		}
		c.Projects = filepath.Join(home, ".claude", "projects")
	}
	if len(c.Notify) > 0 && strings.TrimSpace(c.Notify[0]) == "" {
		return nil, fmt.Errorf("queue config: sessionCap.notify has an empty command\nfix: set sessionCap.notify to an argument list, or omit it")
	}
	return c, nil
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// transcriptDir is where Claude Code writes the transcripts of sessions
// started in dir: the path with every character outside [A-Za-z0-9] as "-".
func transcriptDir(projects, dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return filepath.Join(projects, nonAlnum.ReplaceAllString(dir, "-"))
}

// contextOf is the context size of the newest assistant message of the
// newest transcript in tdir written at or after since: input, cache read and
// cache creation tokens. It is 0 when there is none.
func contextOf(tdir string, since time.Time) (int, error) {
	entries, err := os.ReadDir(tdir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	var best string
	var bestTime time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().Before(since) {
			continue
		}
		if best == "" || info.ModTime().After(bestTime) {
			best, bestTime = filepath.Join(tdir, e.Name()), info.ModTime()
		}
	}
	if best == "" {
		return 0, nil
	}
	n, _, err := lastUsage(best)
	return n, err
}

type transcriptLine struct {
	Type    string `json:"type"`
	Message struct {
		Content json.RawMessage `json:"content"`
		Usage   *struct {
			Input         int `json:"input_tokens"`
			CacheRead     int `json:"cache_read_input_tokens"`
			CacheCreation int `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// lastUsage reads the end of a transcript and returns the context size of its
// last assistant message with usage, and that message's text.
func lastUsage(path string) (int, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return 0, "", err
	}
	skipFirst := false
	if info.Size() > transcriptTail {
		if _, err := f.Seek(info.Size()-transcriptTail, 0); err != nil {
			return 0, "", err
		}
		skipFirst = true
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	ctxTokens, text := 0, ""
	for first := true; sc.Scan(); first = false {
		if first && skipFirst {
			continue
		}
		var l transcriptLine
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.Type != "assistant" || l.Message.Usage == nil {
			continue
		}
		u := l.Message.Usage
		ctxTokens = u.Input + u.CacheRead + u.CacheCreation
		if t := assistantText(l.Message.Content); t != "" {
			text = t
		}
	}
	return ctxTokens, text, sc.Err()
}

func assistantText(raw json.RawMessage) string {
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var out []string
	for _, p := range parts {
		if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
			out = append(out, strings.TrimSpace(p.Text))
		}
	}
	return strings.Join(out, "\n")
}

// watchSessionCap reads the run's transcript every Interval. When the context
// passes Limit it calls stop once and returns the size it saw. It returns 0
// when ctx ends first.
func watchSessionCap(ctx context.Context, c *queueSessionCap, tdir string, since time.Time, stop func()) int {
	t := time.NewTicker(c.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case <-t.C:
			n, err := contextOf(tdir, since)
			if err == nil && n >= c.Limit {
				stop()
				return n
			}
		}
	}
}

// gitLines runs git in dir and returns its output lines, at most max.
func gitLines(dir string, limit int, args ...string) []string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	if len(lines) > limit {
		lines = append(lines[:limit], fmt.Sprintf("... and %d more", len(lines)-limit))
	}
	return lines
}

// handoverBody is the issue comment the queue writes for a run it ended: what
// the run left in each clone of the workspace, read from git, and its last
// words from the transcript.
func handoverBody(ws string, tokens, limit int, last string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The queue ended this agent run: its context reached %d tokens, past the cap of %d. "+
		"The run did not write a handover, so this one comes from the workspace. The next run starts fresh in the same workspace.\n\n", tokens, limit)
	entries, _ := os.ReadDir(ws)
	for _, e := range entries {
		dir := filepath.Join(ws, e.Name())
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		branch := gitLines(dir, 1, "rev-parse", "--abbrev-ref", "HEAD")
		fmt.Fprintf(&b, "**%s**", e.Name())
		if len(branch) > 0 {
			fmt.Fprintf(&b, " on `%s`", branch[0])
		}
		b.WriteString("\n")
		writeList(&b, "Commits not on origin/main", gitLines(dir, 20, "log", "--oneline", "origin/main..HEAD"))
		writeList(&b, "Commits not pushed", gitLines(dir, 20, "log", "--oneline", "@{upstream}..HEAD"))
		writeList(&b, "Uncommitted changes (unfinished)", gitLines(dir, 30, "status", "--short"))
		b.WriteString("\n")
	}
	if last = strings.TrimSpace(last); last != "" {
		if len(last) > 1500 {
			last = last[:1500] + "..."
		}
		fmt.Fprintf(&b, "The run's last message:\n\n> %s\n", strings.ReplaceAll(last, "\n", "\n> "))
	}
	return b.String()
}

func writeList(b *strings.Builder, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n", title)
	for _, l := range lines {
		fmt.Fprintf(b, "- `%s`\n", l)
	}
}

// handOver comments the handover on the run's first issue and tells the
// shadow. A failure of either is logged; the run is over either way.
func (r *queueRunner) handOver(ctx context.Context, iss queuedIssue, ws string, tokens int, tdir string) {
	c := r.cfg.SessionCap
	_, last, _ := latestUsage(tdir)
	if r.env.comment != nil {
		if err := r.env.comment(iss.Repo, iss.Issue.Number, handoverBody(ws, tokens, c.Limit, last)); err != nil {
			r.logf("queue: %s#%d: comment the handover: %v", iss.Repo, iss.Issue.Number, err)
		}
	}
	if len(c.Notify) == 0 {
		return
	}
	reason := fmt.Sprintf("run ended at %d tokens (cap %d); handover is on the issue", tokens, c.Limit)
	vars := map[string]string{"repo": iss.Repo, "number": strconv.Itoa(iss.Issue.Number), "context": strconv.Itoa(tokens), "reason": reason}
	if err := r.runCmd(ctx, "", expandArgv(c.Notify, vars), nil); err != nil {
		r.logf("queue: %s#%d: notify the cap: %v", iss.Repo, iss.Issue.Number, err)
	}
}

// latestUsage is lastUsage for the newest transcript in tdir.
func latestUsage(tdir string) (int, string, error) {
	entries, err := os.ReadDir(tdir)
	if err != nil {
		return 0, "", err
	}
	var best string
	var bestTime time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		if info, err := e.Info(); err == nil && (best == "" || info.ModTime().After(bestTime)) {
			best, bestTime = filepath.Join(tdir, e.Name()), info.ModTime()
		}
	}
	if best == "" {
		return 0, "", nil
	}
	return lastUsage(best)
}
