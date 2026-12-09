package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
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

func roundRobinLanes(strategy string) queueConfig {
	cfg := modelLanes()
	cfg.Lanes = &queueLanes{Command: []string{"lanes"}, Strategy: strategy}
	return cfg
}

// startOne picks a lane the way the queue does, then records the start.
func startOne(t *testing.T, cfg queueConfig, rooms map[string]string) string {
	t.Helper()
	a, err := cfg.resolveAgent([]string{"next"}, rooms)
	if err != nil {
		t.Fatal(err)
	}
	cfg.advanceLane(a.Lane)
	return a.name()
}

func TestLaneStrategyFirstKeepsFirstOpenLane(t *testing.T) {
	for _, strategy := range []string{"", "first"} {
		cfg := roundRobinLanes(strategy)
		for i := 0; i < 3; i++ {
			if got := startOne(t, cfg, nil); got != "gemini" {
				t.Fatalf("strategy %q start %d: %q", strategy, i, got)
			}
		}
	}
}

func TestLaneStrategyRoundRobinCycles(t *testing.T) {
	cfg := roundRobinLanes("round-robin")
	for i, want := range []string{"gemini", "codex", "claude", "gemini", "codex"} {
		if got := startOne(t, cfg, nil); got != want {
			t.Fatalf("start %d: %q, want %s", i, got, want)
		}
	}
}

func TestLaneStrategyRoundRobinSkipsClosedAndFull(t *testing.T) {
	cfg := roundRobinLanes("round-robin")
	if got := startOne(t, cfg, nil); got != "gemini" {
		t.Fatalf("first: %q", got)
	}
	// codex is full (max 1, one running): the cursor moves on to claude.
	rooms := cfg.roomsWithCapacity(nil, map[string]int{"codex": 1})
	if got := startOne(t, cfg, rooms); got != "claude" {
		t.Fatalf("codex full: %q", got)
	}
	// gemini is closed: the cursor wraps past it to codex.
	if got := startOne(t, cfg, map[string]string{"gemini": "no"}); got != "codex" {
		t.Fatalf("gemini closed: %q", got)
	}
	if got := startOne(t, cfg, nil); got != "claude" {
		t.Fatalf("order kept: %q", got)
	}
}

func TestLaneStrategyUnknownIsRefused(t *testing.T) {
	_, err := loadTempConfig(t, `{
		"repos": ["acme/widgets"],
		"agents": [{"lane": "gemini", "command": ["g", "{prompt}"]}],
		"lanes": {"command": ["lanes"], "strategy": "random"}
	}`)
	if err == nil || !strings.Contains(err.Error(), "fix:") || !strings.Contains(err.Error(), "strategy") {
		t.Fatalf("err = %v", err)
	}
}
