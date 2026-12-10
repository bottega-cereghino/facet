package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

func TestParseLaneRooms(t *testing.T) {
	rooms, err := parseLaneRooms([]byte(`{"lanes":[{"key":"gemini","lane":"gemini","room":"No"},{"lane":"API","room":"yes"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if rooms["gemini"] != "no" || rooms["api"] != "yes" {
		t.Fatalf("rooms = %#v", rooms)
	}
	if _, err := parseLaneRooms([]byte(`not json`)); err == nil || !strings.Contains(err.Error(), "fix:") {
		t.Fatalf("bad JSON: %v", err)
	}
}

func TestQueueConfigReadsLanes(t *testing.T) {
	cfg, err := loadTempConfig(t, `{
		"repos": ["acme/widgets"],
		"agents": [{"label": "plan-first", "command": ["g", "{prompt}"]}, {"command": ["d", "{prompt}"]}],
		"lanes": {"command": ["lanes", "--json"]}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Lanes == nil || len(cfg.Lanes.Command) != 2 {
		t.Fatalf("lanes = %+v", cfg.Lanes)
	}
	if _, err := loadTempConfig(t, `{
		"repos": ["acme/widgets"],
		"agents": [{"command": ["d", "{prompt}"]}],
		"lanes": {}
	}`); err == nil || !strings.Contains(err.Error(), "lanes.command") {
		t.Fatalf("empty lanes: %v", err)
	}
}

func TestQueueLeavesEveryLaneOpenWhenTheLanesCommandFails(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := appendScript(t)
	cfg := oneAgentConfig([]string{"acme/widgets"})
	cfg.Lanes = &queueLanes{Command: []string{"lanes"}}
	cfg.Agents = []queueAgent{
		{Lane: "grok", Command: []string{script, out, "grok"}},
		{Lane: "codex", Command: []string{script, out, "codex"}},
	}
	s := startQueue(t, cfg, queueEnv{
		lanes: func(context.Context, []string) ([]byte, error) {
			return nil, errLanes
		},
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{labelled(7, "2026-01-01T00:00:00Z", "Grok", "next")}, nil
		},
	})
	waitFor(t, "the agent", func() bool { return len(readLines(t, out)) >= 1 })
	s.stop(t)
	if got := readLines(t, out); len(got) != 1 || got[0] != "grok" {
		t.Fatalf("started %v, want the first lane", got)
	}
	if !strings.Contains(s.buf.String(), "every lane stays open") {
		t.Fatalf("log = %q", s.buf.String())
	}
}

// errLanes is the failure a lanes command returns in the failed-read test.
var errLanes = lanesFail("lanes down")

type lanesFail string

func (e lanesFail) Error() string { return string(e) }

func modelLanes() queueConfig {
	return queueConfig{Agents: []queueAgent{
		{Label: "plan-first", Command: []string{"plan", "{prompt}"}},
		{Lane: "gemini", Command: []string{"gemini", "{prompt}"}},
		{Lane: "codex", Max: 1, Command: []string{"codex", "{prompt}"}},
		{Lane: "claude", Command: []string{"claude", "{prompt}"}},
	}}
}

func TestResolveAgentTakesTheFirstModelLaneWithRoom(t *testing.T) {
	cfg := modelLanes()
	for _, tc := range []struct {
		name   string
		labels []string
		rooms  map[string]string
		want   string
	}{
		{"first lane when all are open", []string{"next"}, map[string]string{"gemini": "yes"}, "gemini"},
		{"a closed lane is skipped", []string{"next"}, map[string]string{"gemini": "no"}, "codex"},
		{"a lane the command does not name is open", []string{"next"}, nil, "gemini"},
		{"unknown is open", []string{"next"}, map[string]string{"gemini": "unknown"}, "gemini"},
		{"a model label no longer picks the lane", []string{"next", "lane:claude", "model:opus"}, map[string]string{"gemini": "no", "codex": "no"}, "claude"},
		{"a label that names an agent still does", []string{"next", "plan-first"}, map[string]string{"gemini": "no"}, "plan-first"},
	} {
		a, err := cfg.resolveAgent(tc.labels, tc.rooms)
		if err != nil || a.name() != tc.want {
			t.Errorf("%s: agent %q err %v, want %s", tc.name, a.name(), err, tc.want)
		}
	}
	_, err := cfg.resolveAgent([]string{"next"}, map[string]string{"gemini": "no", "codex": "no", "claude": "no"})
	if !errors.Is(err, errNoLaneRoom) {
		t.Fatalf("every lane closed: %v", err)
	}
}

func TestRoomsWithCapacityClosesAFullLane(t *testing.T) {
	cfg := modelLanes()
	in := map[string]string{"gemini": "yes"}
	got := cfg.roomsWithCapacity(in, map[string]int{"codex": 1, "gemini": 5})
	if got["codex"] != "no" || got["gemini"] != "yes" {
		t.Fatalf("rooms = %v", got)
	}
	if _, set := in["codex"]; set {
		t.Fatal("the input map was changed")
	}
	if a, _ := cfg.resolveAgent([]string{"next"}, cfg.roomsWithCapacity(map[string]string{"gemini": "no"}, map[string]int{"codex": 1})); a.name() != "claude" {
		t.Fatalf("gemini closed and codex full: %q", a.name())
	}
}

func TestQueueConfigReadsModelLanes(t *testing.T) {
	cfg, err := loadTempConfig(t, `{
		"repos": ["acme/widgets"],
		"agents": [
			{"lane": "Gemini", "command": ["g", "{prompt}"]},
			{"lane": "codex", "max": 2, "command": ["c", "{prompt}"]}
		]
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Agents) != 2 || cfg.Agents[0].Lane != "gemini" || cfg.Agents[1].Max != 2 {
		t.Fatalf("agents = %+v", cfg.Agents)
	}
	for body, want := range map[string]string{
		`{"lane":"a","command":["x","{prompt}"]},{"command":["d","{prompt}"]}`:            "both set",
		`{"lane":"a","command":["x","{prompt}"]},{"lane":"A","command":["y","{prompt}"]}`: "twice",
		`{"lane":"a","label":"b","command":["x","{prompt}"]}`:                             "no label",
		`{"lane":"a","max":-1,"command":["x","{prompt}"]}`:                                "max -1",
		`{"lane":"a","command":["x"]}`:                                                    "{prompt}",
	} {
		_, err := loadTempConfig(t, `{"repos":["acme/widgets"],"agents":[`+body+`]}`)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "fix:") {
			t.Errorf("%s: error %v, want %q and a fix", body, err, want)
		}
	}
}

func TestQueueSpreadsRunsOverModelLanes(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := blockScript(t)
	cfg := oneAgentConfig([]string{"acme/widgets"})
	cfg.Max = 4
	cfg.PerRepo = 4
	cfg.Lanes = &queueLanes{Command: []string{"lanes"}}
	cfg.Agents = []queueAgent{
		{Lane: "gemini", Max: 2, Command: []string{script, out, "{number}", "gemini"}},
		{Lane: "codex", Max: 1, Command: []string{script, out, "{number}", "codex"}},
		{Lane: "claude", Command: []string{script, out, "{number}", "claude"}},
	}
	s := startQueue(t, cfg, queueEnv{
		lanes: func(context.Context, []string) ([]byte, error) {
			return []byte(`{"lanes":[{"lane":"codex","room":"no"}]}`), nil
		},
		list: func(string, string) ([]ghx.Issue, error) {
			var is []ghx.Issue
			for n := 1; n <= 6; n++ {
				is = append(is, labelled(n, fmt.Sprintf("2026-01-0%dT00:00:00Z", n), "t", "next", "lane:codex"))
			}
			return is, nil
		},
	})
	waitFor(t, "four runs", func() bool { return len(readLines(t, out)) >= 4 })
	time.Sleep(200 * time.Millisecond)
	s.stop(t)
	if strings.Contains(s.buf.String(), "agent codex") {
		t.Fatalf("a closed lane started a run:\n%s", s.buf.String())
	}
	if got := strings.Count(s.buf.String(), "agent gemini"); got != 2 {
		t.Fatalf("gemini runs = %d, want its max 2:\n%s", got, s.buf.String())
	}
	if got := strings.Count(s.buf.String(), "agent claude"); got != 2 {
		t.Fatalf("claude runs = %d, want the rest 2:\n%s", got, s.buf.String())
	}
}

func roundRobinConfig(strategy string) queueConfig {
	cfg := modelLanes()
	cfg.Agents = cfg.Agents[1:]
	cfg.Agents[1].Max = 0
	cfg.Lanes = &queueLanes{Command: []string{"lanes"}, Strategy: strategy}
	return cfg
}

// pick resolves and advances like start does.
func pick(t *testing.T, cfg queueConfig, rooms map[string]string) string {
	t.Helper()
	a, err := cfg.resolveAgent([]string{"next"}, rooms)
	if err != nil {
		t.Fatal(err)
	}
	cfg.advanceLane(a)
	return a.name()
}

func TestLaneStrategyFirstKeepsTheFirstOpenLane(t *testing.T) {
	for _, strategy := range []string{"", "first"} {
		cfg := roundRobinConfig(strategy)
		for i := 0; i < 3; i++ {
			if got := pick(t, cfg, nil); got != "gemini" {
				t.Fatalf("strategy %q start %d: %s, want gemini", strategy, i, got)
			}
		}
	}
}

func TestLaneStrategyRoundRobinCyclesOpenLanes(t *testing.T) {
	cfg := roundRobinConfig("round-robin")
	var got []string
	for i := 0; i < 4; i++ {
		got = append(got, pick(t, cfg, nil))
	}
	if strings.Join(got, ",") != "gemini,codex,claude,gemini" {
		t.Fatalf("order = %v", got)
	}
}

func TestLaneStrategyRoundRobinSkipsClosedAndFullLanes(t *testing.T) {
	cfg := roundRobinConfig("round-robin")
	cfg.Agents[1].Max = 1
	if got := pick(t, cfg, nil); got != "gemini" {
		t.Fatalf("first = %s", got)
	}
	// codex is closed: the cursor sits on it, and claude is next.
	closed := map[string]string{"codex": "no"}
	if got := pick(t, cfg, closed); got != "claude" {
		t.Fatalf("closed codex: %s, want claude", got)
	}
	if got := pick(t, cfg, closed); got != "gemini" {
		t.Fatalf("after claude: %s, want gemini", got)
	}
	// codex is full: the same, and it returns once it has room.
	full := cfg.roomsWithCapacity(nil, map[string]int{"codex": 1})
	if got := pick(t, cfg, full); got != "claude" {
		t.Fatalf("full codex: %s, want claude", got)
	}
	if got := pick(t, cfg, nil); got != "gemini" {
		t.Fatalf("after claude: %s, want gemini", got)
	}
	if got := pick(t, cfg, nil); got != "codex" {
		t.Fatalf("codex has room again: %s, want codex", got)
	}
}

func TestQueueConfigValidatesLaneStrategy(t *testing.T) {
	base := `{"repos": ["acme/widgets"], "agents": [{"lane": "a", "command": ["a", "{prompt}"]}], "lanes": {"command": ["lanes"], "strategy": %q}}`
	for _, v := range []string{"", "first", "round-robin"} {
		if _, err := loadTempConfig(t, fmt.Sprintf(base, v)); err != nil {
			t.Fatalf("strategy %q: %v", v, err)
		}
	}
	_, err := loadTempConfig(t, fmt.Sprintf(base, "random"))
	if err == nil || !strings.Contains(err.Error(), "lanes.strategy") || !strings.Contains(err.Error(), "fix:") {
		t.Fatalf("unknown strategy: %v", err)
	}
}

func TestQueueRoundRobinRunsMatchHeartbeatAgents(t *testing.T) {
	dir := t.TempDir()
	hbPath := filepath.Join(dir, "heartbeat.json")
	cfg := oneAgentConfig([]string{"acme/widgets"})
	cfg.Max = 3
	cfg.PerRepo = 3
	cfg.Heartbeat = hbPath
	cfg.Lanes = &queueLanes{Command: []string{"lanes"}, Strategy: "round-robin"}
	cfg.Agents = []queueAgent{
		{Lane: "gemini", Command: []string{"gemini", "{number}"}},
		{Lane: "codex", Command: []string{"codex", "{number}"}},
		{Lane: "claude", Command: []string{"claude", "{number}"}},
	}
	var mu sync.Mutex
	ran := map[string]string{}
	var order []string
	release := make(chan struct{})
	s := startQueue(t, cfg, queueEnv{
		lanes: func(context.Context, []string) ([]byte, error) { return []byte(`{"lanes":[]}`), nil },
		list: func(string, string) ([]ghx.Issue, error) {
			var is []ghx.Issue
			for n := 1; n <= 3; n++ {
				is = append(is, labelled(n, fmt.Sprintf("2026-01-0%dT00:00:00Z", n), "t", "next"))
			}
			return is, nil
		},
		run: func(_ context.Context, _ string, argv []string) error {
			mu.Lock()
			ran["acme/widgets#"+argv[1]] = argv[0]
			order = append(order, argv[0])
			mu.Unlock()
			<-release
			return nil
		},
	})
	waitFor(t, "three runs", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(ran) == 3
	})
	hb, found, err := readHeartbeatFile(hbPath)
	if err != nil || !found {
		t.Fatalf("heartbeat: found=%v err=%v", found, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(hb.Running) != 3 {
		t.Fatalf("running = %+v", hb.Running)
	}
	for _, r := range hb.Running {
		if ran[r.Issue] != r.Agent {
			t.Errorf("%s: heartbeat says %s, the command run was %s", r.Issue, r.Agent, ran[r.Issue])
		}
	}
	if strings.Join(order, ",") != "gemini,codex,claude" {
		t.Errorf("order = %v", order)
	}
	close(release)
	s.stop(t)
}

func cursorRunner(t *testing.T, statePath string) *queueRunner {
	t.Helper()
	cfg := roundRobinConfig("round-robin")
	cfg.State = statePath
	r, err := newQueueRunner(cfg, queueEnv{}, false)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRoundRobinCursorSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	run := []queuedIssue{{Repo: "acme/widgets", Issue: labelled(1, "2026-01-01T00:00:00Z", "t", "next")}}
	first := cursorRunner(t, path)
	a := first.resolveStart(run, nil)
	if a.err != nil {
		t.Fatal(a.err)
	}
	st, err := loadQueueState(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.LaneCursor == "" || st.LaneCursor == a.agent.Lane {
		t.Fatalf("saved cursor = %q after starting %q, want the next lane", st.LaneCursor, a.agent.Lane)
	}
	second := cursorRunner(t, path)
	b := second.resolveStart(run, nil)
	if b.err != nil {
		t.Fatal(b.err)
	}
	if b.agent.Lane != st.LaneCursor || b.agent.Lane == a.agent.Lane {
		t.Fatalf("after restart picked %q, want %q", b.agent.Lane, st.LaneCursor)
	}
}

func TestRoundRobinUnknownSavedLaneFallsBackToFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := &queueState{LaneCursor: "retired"}
	if err := st.save(path); err != nil {
		t.Fatal(err)
	}
	r := cursorRunner(t, path)
	if r.cfg.Lanes.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", r.cfg.Lanes.cursor)
	}
	run := []queuedIssue{{Repo: "acme/widgets", Issue: labelled(1, "2026-01-01T00:00:00Z", "t", "next")}}
	if got := r.resolveStart(run, nil).agent.Lane; got != r.cfg.Agents[0].Lane {
		t.Fatalf("picked %q, want %q", got, r.cfg.Agents[0].Lane)
	}
}

func TestQueueRoundRobinContinuesAfterRestartEndToEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	runOnce := func(number int) string {
		cfg := oneAgentConfig([]string{"acme/widgets"})
		cfg.State = path
		cfg.Lanes = &queueLanes{Command: []string{"lanes"}, Strategy: "round-robin"}
		cfg.Agents = []queueAgent{
			{Lane: "gemini", Command: []string{"gemini", "{number}"}},
			{Lane: "codex", Command: []string{"codex", "{number}"}},
		}
		var mu sync.Mutex
		var lane string
		s := startQueue(t, cfg, queueEnv{
			lanes: func(context.Context, []string) ([]byte, error) { return []byte(`{"lanes":[]}`), nil },
			list: func(string, string) ([]ghx.Issue, error) {
				return []ghx.Issue{labelled(number, "2026-01-01T00:00:00Z", "t", "next")}, nil
			},
			run: func(_ context.Context, _ string, argv []string) error {
				mu.Lock()
				lane = argv[0]
				mu.Unlock()
				return nil
			},
		})
		waitFor(t, "a run", func() bool {
			mu.Lock()
			defer mu.Unlock()
			return lane != ""
		})
		s.stop(t)
		mu.Lock()
		defer mu.Unlock()
		return lane
	}
	if got := runOnce(1); got != "gemini" {
		t.Fatalf("first start = %s, want gemini", got)
	}
	if got := runOnce(2); got != "codex" {
		t.Fatalf("start after restart = %s, want codex", got)
	}
}
