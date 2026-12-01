package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

func TestSlotsEffectiveMaxIsTheSmallest(t *testing.T) {
	cases := []struct{ max, pace, mem, want int }{
		{6, -1, -1, 6},
		{6, 3, -1, 3},
		{6, -1, 2, 2},
		{6, 4, 2, 2},
		{2, 5, 5, 2},
		{6, 0, 5, 0},
	}
	for _, c := range cases {
		if got := effectiveMax(c.max, c.pace, c.mem); got != c.want {
			t.Errorf("effectiveMax(%d,%d,%d) = %d, want %d", c.max, c.pace, c.mem, got, c.want)
		}
	}
}

func TestSlotsPaceRampsOneAtATime(t *testing.T) {
	if got := paceSlots(true, 2); got != 3 {
		t.Fatalf("on pace with 2 running: %d, want 3", got)
	}
	if got := paceSlots(false, 2); got != 2 {
		t.Fatalf("over pace with 2 running: %d, want 2", got)
	}
}

func TestSlotsMemoryCountsRoomAboveTheReserve(t *testing.T) {
	m := queueMemory{ReserveMB: 1000, PerRunMB: 400}
	cases := []struct {
		freeMB  int64
		running int
		want    int
	}{
		{3000, 0, 5}, // 2000 above the reserve, 5 runs
		{3000, 2, 7}, // the two running already hold theirs
		{1000, 1, 1}, // at the reserve: no more
		{500, 3, 3},  // under the reserve: no more, never fewer than running
		{1399, 0, 0}, // just short of one run
		{1400, 0, 1}, // exactly one run
	}
	for _, c := range cases {
		if got := memorySlots(c.freeMB*slotsMB, m, c.running); got != c.want {
			t.Errorf("memorySlots(%d MB, running %d) = %d, want %d", c.freeMB, c.running, got, c.want)
		}
	}
}

func TestSlotsConfigDefaultsAndRefusals(t *testing.T) {
	s, err := normalizeSlots(&queueSlotsFile{Memory: &queueMemoryFile{}})
	if err != nil || s.Memory.ReserveMB != defaultSlotsReserveMB || s.Memory.PerRunMB != defaultSlotsPerRunMB {
		t.Fatalf("defaults: %+v, %v", s, err)
	}
	if s, err := normalizeSlots(nil); s != nil || err != nil {
		t.Fatalf("nil block: %+v, %v", s, err)
	}
	zero := 0
	if _, err := normalizeSlots(&queueSlotsFile{Memory: &queueMemoryFile{PerRunMB: &zero}}); err == nil {
		t.Fatal("perRunMB 0 was accepted")
	}
	if _, err := normalizeSlots(&queueSlotsFile{Pace: []string{}}); err == nil {
		t.Fatal("an empty pace command was accepted")
	}
}

func slotsQueue(t *testing.T, slots *queueSlots, freeMB int64) (*queueRun, string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "ran")
	cfg := oneAgentConfig([]string{"acme/widgets"})
	cfg.Agents = []queueAgent{{Command: []string{appendScript(t), log, "{number}"}}}
	cfg.Slots = slots
	s := startQueue(t, cfg, queueEnv{
		list: func(string, string) ([]ghx.Issue, error) {
			return []ghx.Issue{openIssue(3, "2026-01-01T00:00:00Z")}, nil
		},
		spawn:      func(string, int) (string, error) { return os.MkdirTemp(dir, "ws") },
		freeMemory: func() (int64, error) { return freeMB * slotsMB, nil },
	})
	return s, log
}

func TestSlotsOverPaceStartsNothingAndLogsTheNumber(t *testing.T) {
	over := writeExe(t, "pace-over", "#!/bin/sh\nexit 3\n")
	s, log := slotsQueue(t, &queueSlots{Pace: []string{over}}, 8000)
	waitFor(t, "the slots line", func() bool { return strings.Contains(s.buf.String(), "slots: 0 (max 1, pace 0, memory unused)") })
	time.Sleep(100 * time.Millisecond)
	s.stop(t)
	if len(readLines(t, log)) != 0 {
		t.Fatalf("a run started over pace:\n%s", s.buf.String())
	}
}

func TestSlotsLowMemoryStartsNothing(t *testing.T) {
	s, log := slotsQueue(t, &queueSlots{Memory: &queueMemory{ReserveMB: 2048, PerRunMB: 400}}, 2100)
	waitFor(t, "the slots line", func() bool { return strings.Contains(s.buf.String(), "slots: 0 (max 1, pace unused, memory 0)") })
	time.Sleep(100 * time.Millisecond)
	s.stop(t)
	if len(readLines(t, log)) != 0 {
		t.Fatalf("a run started with no memory:\n%s", s.buf.String())
	}
}

// The control: the same queue on pace and with room does start, so the two
// tests above would fail if the limit were ignored.
func TestSlotsOnPaceWithRoomStarts(t *testing.T) {
	ok := writeExe(t, "pace-ok", "#!/bin/sh\nexit 0\n")
	s, log := slotsQueue(t, &queueSlots{Pace: []string{ok}, Memory: &queueMemory{ReserveMB: 2048, PerRunMB: 400}}, 8000)
	waitFor(t, "a start", func() bool { return len(readLines(t, log)) >= 1 })
	if !strings.Contains(s.buf.String(), "slots: 1 (max 1, pace 1, memory 14)") {
		t.Fatalf("no slots line:\n%s", s.buf.String())
	}
	s.stop(t)
}

func TestParseMemoryPressure(t *testing.T) {
	out := "The system has 17179869184 (1048576 pages with a page size of 16384).\n\nStats:\nSystem-wide memory free percentage: 50%\n"
	got, err := parseMemoryPressure(out)
	if err != nil || got != 17179869184/100*50 {
		t.Fatalf("got %d, %v", got, err)
	}
	if _, err := parseMemoryPressure("nothing useful"); err == nil {
		t.Fatal("unparseable output was accepted")
	}
}
