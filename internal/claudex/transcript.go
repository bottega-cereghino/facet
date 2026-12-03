package claudex

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// transcriptTail is how many bytes at the end of a transcript are read.
const transcriptTail = 4 << 20

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// TranscriptDir is where Claude Code writes the transcripts of sessions
// started in dir: the path with every character outside [A-Za-z0-9] as "-".
func TranscriptDir(projects, dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	return filepath.Join(projects, nonAlnum.ReplaceAllString(dir, "-"))
}

// ContextOf is the context size of the newest assistant message of the
// newest transcript in tdir written at or after since: input, cache read and
// cache creation tokens. It is 0 when there is none.
func ContextOf(tdir string, since time.Time) (int, error) {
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
	n, _, err := LastUsage(best)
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

// LastUsage reads the end of a transcript and returns the context size of its
// last assistant message with usage, and that message's text.
func LastUsage(path string) (int, string, error) {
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

// LatestUsage is LastUsage for the newest transcript in tdir.
func LatestUsage(tdir string) (int, string, error) {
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
	return LastUsage(best)
}
