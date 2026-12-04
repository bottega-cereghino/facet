package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/mergehold"
)

// exampleManual is the manualMerge block of the example config, for the
// repository the queue tests use.
func exampleManual(t *testing.T) *mergehold.Policy {
	t.Helper()
	cfg, err := loadQueueConfig(filepath.Join("..", "..", "docs", "queue.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Manual == nil {
		t.Fatal("the example has no manualMerge")
	}
	return cfg.Manual
}

func TestManualPathsOfTheExample(t *testing.T) {
	rule := exampleManual(t).Rule("acme/other")
	for _, held := range []string{
		"AGENTS.md", "agents.md", "sub/dir/Claude.MD", "CLAUDE.local.md", "GEMINI.md",
		"fleet/rules.md", "Fleet/Lead.md",
		".claude/settings.json", ".Claude/hooks/pre.sh", "web/.claude/skills/x/SKILL.md", ".claude",
		"skills/land/SKILL.md", "plugin/hooks/hooks.json", ".claude-plugin/plugin.json",
		".mcp.json", "tools/worker-mcp.json",
		".githooks/pre-commit", "hooks/pre-push", ".husky/pre-commit", "lefthook.yml", ".pre-commit-config.yaml",
		".github/workflows/ci.yml", ".GitHub/Workflows/x.yml", ".github/actions/setup/action.yml",
		".codex/config.toml", ".gemini/settings.json",
		"AGENTS.override.md", ".github/copilot-instructions.md", "plugin/agents/review.md", "commands/ship.md",
		"action.yml", "tools/x/action.yaml", "mise.toml", "web/.mise.toml", ".envrc", "renovate.json", ".github/CODEOWNERS",
		"\u017fkills/x.md",
	} {
		if len(rule.Matches([]string{held})) != 1 {
			t.Errorf("%q is not held", held)
		}
	}
	free := []string{"README.md", "cmd/main.go", "src/hooks/useZoom.ts", "docs/rules.md", "fleet/rules.md.go", ".github/dependabot.yml"}
	if got := rule.Matches(free); len(got) != 0 {
		t.Errorf("held %q, want none", got)
	}
}

// manualCalls records the comments and the auto-merge switches of a test
// queue.
type manualCalls struct {
	mu       sync.Mutex
	comments []string
	disabled []int
	reads    atomic.Int32
}

func (m *manualCalls) env(e queueEnv, files func(n int) ([]string, error)) queueEnv {
	e.changedFiles = func(_ string, n int, base, head string) ([]string, error) {
		m.reads.Add(1)
		if base != "main" || head != fmt.Sprintf("head%d", n) {
			return nil, fmt.Errorf("asked for %s...%s", base, head)
		}
		return files(n)
	}
	e.comment = func(repo string, n int, body string) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.comments = append(m.comments, fmt.Sprintf("%s#%d %s", repo, n, body))
		return nil
	}
	e.disableAutoMerge = func(_ string, n int) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.disabled = append(m.disabled, n)
		return nil
	}
	return e
}

func (m *manualCalls) said() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.comments...)
}

func (m *manualCalls) off() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]int(nil), m.disabled...)
}

// manualQueue is a fix queue that started issue 1 of acme/widgets, with a
// clock the test moves past the listing's lifetime to get new listings.
type manualQueue struct {
	cfg      queueConfig
	log      string
	land     *landCalls
	calls    *manualCalls
	labels   *labelCalls
	listings *countCalls
	clock    atomic.Int64
}

func newManualQueue(t *testing.T) *manualQueue {
	t.Helper()
	q := &manualQueue{log: filepath.Join(t.TempDir(), "log"), land: &landCalls{}, calls: &manualCalls{}, labels: &labelCalls{}, listings: &countCalls{}}
	q.cfg = fixQueue(t, q.log)
	q.cfg.Manual = &mergehold.Policy{Paths: []string{"AGENTS.md", ".github/workflows/**"}, Who: "the widgets lead"}
	seedState(t, q.cfg.State, []int{1}, nil)
	q.clock.Store(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixNano())
	return q
}

func (q *manualQueue) env(files func(int) ([]string, error), prs ...ghx.OpenPR) queueEnv {
	return q.calls.env(q.land.env(queueEnv{
		list:     noIssues,
		addLabel: q.labels.add,
		prs: func(repo string) ([]ghx.OpenPR, error) {
			q.listings.add(repo)
			return prs, nil
		},
		now: func() time.Time { return time.Unix(0, q.clock.Load()).UTC() },
	}), files)
}

// listAgain waits for n listings, moving the clock past each one's life.
func (q *manualQueue) listAgain(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		before := q.listings.get("acme/widgets")
		q.clock.Add(int64(2 * time.Hour))
		waitFor(t, "another listing", func() bool { return q.listings.get("acme/widgets") > before })
	}
	time.Sleep(100 * time.Millisecond)
}

func changes(files ...string) func(int) ([]string, error) {
	return func(int) ([]string, error) { return files, nil }
}

func TestQueueLeavesAHeldPRForAPerson(t *testing.T) {
	q := newManualQueue(t)
	env := q.env(changes("main.go", "docs/Agents.md"), landPR(11, "feature/1-bell", "CLEAN"))
	s := startQueue(t, q.cfg, env)
	waitFor(t, "the comment", func() bool { return len(q.calls.said()) >= 1 })
	q.listAgain(t, 3)
	s.stop(t)
	// A restarted queue reads the state and does not say it again.
	s = startQueue(t, q.cfg, env)
	q.listAgain(t, 2)
	s.stop(t)
	said := q.calls.said()
	if len(said) != 1 {
		t.Fatalf("comments = %d, want one:\n%s", len(said), strings.Join(said, "\n---\n"))
	}
	for _, want := range []string{"acme/widgets#11 ", "`docs/Agents.md`", "Who merges it: the widgets lead."} {
		if !strings.Contains(said[0], want) {
			t.Errorf("comment lacks %q:\n%s", want, said[0])
		}
	}
	if strings.Contains(said[0], "main.go") {
		t.Errorf("comment names a file that does not hold:\n%s", said[0])
	}
	if got := q.land.list(); len(got) != 0 {
		t.Fatalf("landed = %q, want nothing", got)
	}
	if got := q.labels.list(); len(got) != 0 {
		t.Fatalf("labelled = %q", got)
	}
	if got := readLines(t, q.log); len(got) != 0 {
		t.Fatalf("an agent ran: %q", got)
	}
}

func TestQueueStillUpdatesAHeldPRBehindItsBase(t *testing.T) {
	q := newManualQueue(t)
	s := startQueue(t, q.cfg, q.env(changes("AGENTS.md"), landPR(11, "feature/1-bell", "BEHIND")))
	waitFor(t, "the update", func() bool { return len(q.land.list()) >= 1 })
	s.stop(t)
	if got := strings.Join(q.land.list(), "|"); got != "update acme/widgets#11" {
		t.Fatalf("landed = %q", got)
	}
	if got := q.calls.said(); len(got) != 1 {
		t.Fatalf("comments = %q", got)
	}
}

func TestQueueMergesAPRThatTouchesNoHeldPath(t *testing.T) {
	q := newManualQueue(t)
	s := startQueue(t, q.cfg, q.env(changes("main.go"), landPR(11, "feature/1-bell", "CLEAN")))
	waitFor(t, "the merge", func() bool { return len(q.land.list()) >= 1 })
	s.stop(t)
	if got := q.land.list()[0]; got != "merge acme/widgets#11 squash head11" {
		t.Fatalf("landed = %q", got)
	}
	if got := q.calls.said(); len(got) != 0 {
		t.Fatalf("comments = %q", got)
	}
}

func TestQueueDoesNotMergeWhenTheFilesCannotBeRead(t *testing.T) {
	q := newManualQueue(t)
	var broken atomic.Bool
	broken.Store(true)
	files := func(int) ([]string, error) {
		if broken.Load() {
			return nil, errors.New("HTTP 502")
		}
		return []string{"main.go"}, nil
	}
	s := startQueue(t, q.cfg, q.env(files, landPR(11, "feature/1-bell", "CLEAN")))
	waitFor(t, "a read", func() bool { return q.calls.reads.Load() >= 1 })
	q.listAgain(t, 2)
	if got := q.land.list(); len(got) != 0 {
		t.Fatalf("landed = %q while the files cannot be read", got)
	}
	if got := q.calls.said(); len(got) != 0 {
		t.Fatalf("comments = %q for a read that failed", got)
	}
	broken.Store(false)
	q.listAgain(t, 2)
	waitFor(t, "the merge", func() bool { return len(q.land.list()) >= 1 })
	s.stop(t)
}

func TestQueueDoesNotMergeAnIncompleteFileList(t *testing.T) {
	q := newManualQueue(t)
	files := func(int) ([]string, error) {
		return []string{"main.go"}, fmt.Errorf("%w: 4000", ghx.ErrFilesIncomplete)
	}
	s := startQueue(t, q.cfg, q.env(files, landPR(11, "feature/1-bell", "CLEAN")))
	waitFor(t, "the comment", func() bool { return len(q.calls.said()) >= 1 })
	q.listAgain(t, 2)
	s.stop(t)
	if got := q.land.list(); len(got) != 0 {
		t.Fatalf("landed = %q", got)
	}
	if got := q.calls.said(); len(got) != 1 || !strings.Contains(got[0], "complete list") {
		t.Fatalf("comments = %q", got)
	}
}

func TestQueueDoesNotMergeWithoutAWayToListFiles(t *testing.T) {
	q := newManualQueue(t)
	env := q.env(changes(), landPR(11, "feature/1-bell", "CLEAN"))
	env.changedFiles = nil
	s := startQueue(t, q.cfg, env)
	q.listAgain(t, 2)
	s.stop(t)
	if got := q.land.list(); len(got) != 0 {
		t.Fatalf("landed = %q", got)
	}
}

func TestQueueTurnsAutoMergeOffOnAHeldPR(t *testing.T) {
	q := newManualQueue(t)
	pr := landPR(11, "feature/1-bell", "BEHIND")
	pr.Checks[0].Status = "IN_PROGRESS"
	pr.AutoMergeRequest = &ghx.AutoMergeRequest{EnabledAt: "2026-01-01T00:00:00Z"}
	s := startQueue(t, q.cfg, q.env(changes(".github/workflows/ci.yml"), pr))
	waitFor(t, "auto-merge off", func() bool { return len(q.calls.off()) >= 1 })
	s.stop(t)
	if got := q.calls.off()[0]; got != 11 {
		t.Fatalf("turned off on #%d", got)
	}
	if got := q.land.list(); len(got) != 0 {
		t.Fatalf("landed = %q", got)
	}
}

// While auto-merge could not be turned off, an update could be what lets
// GitHub merge, so there is none.
func TestQueueDoesNotUpdateAHeldPRWhoseAutoMergeStaysOn(t *testing.T) {
	q := newManualQueue(t)
	pr := landPR(11, "feature/1-bell", "BEHIND")
	pr.AutoMergeRequest = &ghx.AutoMergeRequest{}
	env := q.env(changes("AGENTS.md"), pr)
	var tries atomic.Int32
	env.disableAutoMerge = func(string, int) error { tries.Add(1); return errors.New("HTTP 502") }
	s := startQueue(t, q.cfg, env)
	waitFor(t, "a try", func() bool { return tries.Load() >= 1 })
	q.listAgain(t, 2)
	s.stop(t)
	if got := q.land.list(); len(got) != 0 {
		t.Fatalf("landed = %q", got)
	}
}

func TestQueueSerializeDoesNotWaitForAHeldPR(t *testing.T) {
	q := newManualQueue(t)
	q.cfg.Serialize = &queueSerialize{Paths: []string{"go.sum"}}
	seedState(t, q.cfg.State, []int{1, 2}, nil)
	older, younger := landPR(11, "feature/1-bell", "CLEAN"), landPR(12, "feature/2-bell", "CLEAN")
	older.CreatedAt, younger.CreatedAt = recentRFC3339(2*time.Hour), recentRFC3339(time.Hour)
	env := q.env(func(n int) ([]string, error) {
		if n == 11 {
			return []string{"go.sum", "AGENTS.md"}, nil
		}
		return []string{"go.sum"}, nil
	}, older, younger)
	env.prFiles = func(repo string, n int) ([]string, error) {
		return env.changedFiles(repo, n, "main", fmt.Sprintf("head%d", n))
	}
	s := startQueue(t, q.cfg, env)
	waitFor(t, "the younger merge", func() bool { return len(q.land.list()) >= 1 })
	s.stop(t)
	if got := q.land.list()[0]; got != "merge acme/widgets#12 squash head12" {
		t.Fatalf("landed = %q", got)
	}
}

func TestQueuePromptsSayWhatNotToMerge(t *testing.T) {
	cfg := oneAgentConfig(nil)
	cfg.Manual = &mergehold.Policy{Paths: []string{"AGENTS.md"}, Who: "the widgets lead"}
	r := &queueRunner{cfg: cfg}
	iss := queuedIssue{Repo: "acme/widgets", Issue: ghx.Issue{Number: 1}}
	argv, _, _, _, err := r.argvFor([]queuedIssue{iss}, "/w", "low", nil, "abc")
	if err != nil {
		t.Fatal(err)
	}
	want := "any of these paths: AGENTS.md. Leave it open for the widgets lead to merge."
	if !strings.Contains(argv[1], want) || !strings.HasSuffix(argv[1], markerLine("abc")) {
		t.Fatalf("prompt = %q", argv[1])
	}
	r.cfg.Fix = &queueFix{Prompt: defaultFixPrompt}
	if got := r.fixVars(&fixJob{iss: iss, pr: landPR(11, "feature/1-bell", "CLEAN")}, "/w")["prompt"]; !strings.Contains(got, want) {
		t.Fatalf("fix prompt = %q", got)
	}
}
