package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// lanesTimeout is how long the lanes command may take. A slow answer must
// not hold the tick: the queue then keeps each lane label's own agent,
// which is the same choice it makes when the command cannot be read.
const lanesTimeout = 3 * time.Second

// queueLanesFile is the JSON shape of the lanes block, before checks.
type queueLanesFile struct {
	Command []string `json:"command"`
	Log     string   `json:"log"`
}

// queueLanes is a validated lanes block. Command prints which plans have
// room. Log is the ledger a fallback row is appended to, or empty.
type queueLanes struct {
	Command []string
	Log     string
}

// fallbackRow is one line of the lanes log. fallback_from is the lane the
// issue was labelled with; the run itself uses the default agent.
type fallbackRow struct {
	At           string `json:"at"`
	Repo         string `json:"repo"`
	Issue        int    `json:"issue"`
	FallbackFrom string `json:"fallback_from"`
	Agent        string `json:"agent"`
}

func normalizeLanes(configPath string, raw *queueLanesFile) (*queueLanes, error) {
	if raw == nil {
		return nil, nil
	}
	if len(raw.Command) == 0 || strings.TrimSpace(raw.Command[0]) == "" {
		return nil, fmt.Errorf("queue config: lanes.command is empty\nfix: set command to the program that prints which lanes have room")
	}
	cmd := append([]string(nil), raw.Command...)
	cmd[0] = strings.TrimSpace(cmd[0])
	logPath := strings.TrimSpace(raw.Log)
	if logPath != "" && !filepath.IsAbs(logPath) {
		logPath = filepath.Join(filepath.Dir(configPath), logPath)
	}
	return &queueLanes{Command: cmd, Log: logPath}, nil
}

// lanePreference is the lane a label names, when the label is lane:NAME.
// A model: label is not a preference: that issue keeps its agent.
// The match ignores case. The name is folded to lower case.
func lanePreference(label string) string {
	const prefix = "lane:"
	label = strings.TrimSpace(label)
	if len(label) <= len(prefix) || !strings.EqualFold(label[:len(prefix)], prefix) {
		return ""
	}
	name := strings.ToLower(strings.TrimSpace(label[len(prefix):]))
	if name == "" || strings.Contains(name, ":") {
		return ""
	}
	return name
}

// resolveAgent is agentFor, then the default agent when the matched entry
// is a lane preference and rooms says that lane has no room. rooms nil
// means the lanes command is not configured, or it could not be read:
// the labelled agent stays. Any room other than "no" stays too.
// The returned name is the lane that was given up, or "".
func (c queueConfig) resolveAgent(labels []string, rooms map[string]string) (queueAgent, string, error) {
	a, err := c.agentFor(labels)
	if err != nil {
		return queueAgent{}, "", err
	}
	if a.Lane != "" {
		open, ok := c.openLane(rooms)
		if !ok {
			return queueAgent{}, "", errNoLaneRoom
		}
		return open, "", nil
	}
	from := lanePreference(a.Label)
	if from == "" || rooms == nil || !strings.EqualFold(rooms[from], "no") {
		return a, "", nil
	}
	fb, err := c.defaultAgent()
	if err != nil {
		return queueAgent{}, "", fmt.Errorf("lane %s has no room and there is no default agent\nfix: add an agents entry with an empty label; that command runs when a lane preference has no room", from)
	}
	return fb, from, nil
}

// errNoLaneRoom is the answer when every model lane is closed or full. The
// queue starts nothing then and looks again next tick: it is no failed try.
var errNoLaneRoom = errors.New("no model lane has room")

// hasLanes reports that the agents include model lanes.
func (c queueConfig) hasLanes() bool {
	for _, a := range c.Agents {
		if a.Lane != "" {
			return true
		}
	}
	return false
}

// openLane is the first model lane, in config order, whose room is not
// "no". A lane the lanes command does not name is open: not knowing is not
// a closed lane.
func (c queueConfig) openLane(rooms map[string]string) (queueAgent, bool) {
	for _, a := range c.Agents {
		if a.Lane != "" && !strings.EqualFold(rooms[a.Lane], "no") {
			return a, true
		}
	}
	return queueAgent{}, false
}

// roomsWithCapacity is rooms plus a "no" for each model lane that already
// has Max runs going. running is the number of runs per agent name. The
// result is a new map, so the pick and the run it starts share one answer.
func (c queueConfig) roomsWithCapacity(rooms map[string]string, running map[string]int) map[string]string {
	if !c.hasLanes() {
		return rooms
	}
	out := make(map[string]string, len(rooms)+len(c.Agents))
	for k, v := range rooms {
		out[k] = v
	}
	for _, a := range c.Agents {
		if a.Lane != "" && a.Max > 0 && running[a.Lane] >= a.Max {
			out[a.Lane] = "no"
		}
	}
	return out
}

func (c queueConfig) defaultAgent() (queueAgent, error) {
	for i := range c.Agents {
		if strings.TrimSpace(c.Agents[i].Label) == "" && c.Agents[i].Lane == "" {
			return c.Agents[i], nil
		}
	}
	return queueAgent{}, fmt.Errorf("no default agent\nfix: add an agents entry with an empty label")
}

// refreshRooms runs the lanes command once for this tick. A failure leaves
// rooms nil, so a lane label keeps its agent: a missing answer is not "no".
func (r *queueRunner) refreshRooms(ctx context.Context) {
	r.rooms = nil
	if r.cfg.Lanes == nil || len(r.cfg.Lanes.Command) == 0 {
		return
	}
	fn := r.env.lanes
	if fn == nil {
		fn = runLanes
	}
	out, err := fn(ctx, r.cfg.Lanes.Command)
	if err != nil {
		r.logf("queue: lanes: %s; a lane label keeps its agent", err.Error())
		return
	}
	rooms, err := parseLaneRooms(out)
	if err != nil {
		r.logf("queue: %s; a lane label keeps its agent", err.Error())
		return
	}
	r.rooms = rooms
}

// runLanes runs the lanes command and returns its standard output.
// It does not use a shell. The command has lanesTimeout.
func runLanes(ctx context.Context, argv []string) ([]byte, error) {
	if len(argv) == 0 || argv[0] == "" {
		return nil, fmt.Errorf("lanes command is empty\nfix: set lanes.command in the queue config")
	}
	ctx, cancel := context.WithTimeout(ctx, lanesTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		return nil, fmt.Errorf("%s\nfix: the command must print the lanes JSON and exit 0; the queue keeps each lane label's agent until it does", msg)
	}
	return stdout.Bytes(), nil
}

// parseLaneRooms reads {"lanes":[{"lane":"name","room":"yes|no|unknown"}]}.
// key is accepted as well as lane. Names are folded to lower case.
// A later lane field wins over key on the same row.
func parseLaneRooms(b []byte) (map[string]string, error) {
	var raw struct {
		Lanes []struct {
			Lane string `json:"lane"`
			Key  string `json:"key"`
			Room string `json:"room"`
		} `json:"lanes"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("lanes output is not JSON\nfix: the command must print {\"lanes\":[{\"lane\":\"name\",\"room\":\"no\"}]}")
	}
	rooms := map[string]string{}
	for _, row := range raw.Lanes {
		room := strings.ToLower(strings.TrimSpace(row.Room))
		if k := strings.ToLower(strings.TrimSpace(row.Key)); k != "" {
			rooms[k] = room
		}
		if k := strings.ToLower(strings.TrimSpace(row.Lane)); k != "" {
			rooms[k] = room
		}
	}
	return rooms, nil
}

// noteFallback appends one ledger row for a run that left its lane.
// A dry run prints the decision and writes nothing. A write that fails
// is logged; the run still starts.
func (r *queueRunner) noteFallback(iss queuedIssue, from string) {
	if from == "" || r.cfg.Lanes == nil || r.cfg.Lanes.Log == "" || r.dry {
		return
	}
	row := fallbackRow{
		At:           r.env.now().UTC().Format(time.RFC3339),
		Repo:         iss.Repo,
		Issue:        iss.Issue.Number,
		FallbackFrom: from,
		Agent:        "default",
	}
	b, err := json.Marshal(row)
	if err != nil {
		r.logf("queue: %s#%d fallback log: %v", iss.Repo, iss.Issue.Number, err)
		return
	}
	r.fallbackMu.Lock()
	defer r.fallbackMu.Unlock()
	f, err := os.OpenFile(r.cfg.Lanes.Log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		r.logf("queue: %s#%d fallback log: %v\nfix: lanes.log must be a file the queue can append to", iss.Repo, iss.Issue.Number, err)
		return
	}
	_, werr := f.Write(append(b, '\n'))
	cerr := f.Close()
	if werr != nil {
		r.logf("queue: %s#%d fallback log: %v", iss.Repo, iss.Issue.Number, werr)
		return
	}
	if cerr != nil {
		r.logf("queue: %s#%d fallback log: %v", iss.Repo, iss.Issue.Number, cerr)
	}
}

const (
	// defaultSlotsReserveMB is the free memory the queue leaves alone when
	// slots.memory omits reserveMB.
	defaultSlotsReserveMB = 2048
	// defaultSlotsPerRunMB is what one more agent run is expected to need
	// when slots.memory omits perRunMB.
	defaultSlotsPerRunMB = 400
	slotsMB              = int64(1024 * 1024)
)

// queueSlotsFile is the JSON shape of slots, before defaults.
type queueSlotsFile struct {
	Pace   []string         `json:"pace"`
	Memory *queueMemoryFile `json:"memory"`
}

type queueMemoryFile struct {
	ReserveMB *int `json:"reserveMB"`
	PerRunMB  *int `json:"perRunMB"`
}

// queueSlots is a validated slots block. Nil means max is the limit, as
// before. Pace is a command: exit 0 means the week has room for one more
// run; any other exit means no new run. Memory nil means memory is not
// looked at.
type queueSlots struct {
	Pace   []string
	Memory *queueMemory
}

type queueMemory struct {
	ReserveMB int
	PerRunMB  int
}

func normalizeSlots(raw *queueSlotsFile) (*queueSlots, error) {
	if raw == nil {
		return nil, nil
	}
	s := &queueSlots{Pace: raw.Pace}
	if raw.Pace != nil && (len(raw.Pace) == 0 || strings.TrimSpace(raw.Pace[0]) == "") {
		return nil, fmt.Errorf("queue config: slots.pace is empty\nfix: give the pace command as an argument list, or omit pace")
	}
	if m := raw.Memory; m != nil {
		mem := &queueMemory{ReserveMB: defaultSlotsReserveMB, PerRunMB: defaultSlotsPerRunMB}
		if m.ReserveMB != nil {
			mem.ReserveMB = *m.ReserveMB
		}
		if m.PerRunMB != nil {
			mem.PerRunMB = *m.PerRunMB
		}
		if mem.ReserveMB < 0 || mem.PerRunMB < 1 {
			return nil, fmt.Errorf("queue config: slots.memory has reserveMB %d and perRunMB %d\nfix: set reserveMB to 0 or more and perRunMB to 1 or more", mem.ReserveMB, mem.PerRunMB)
		}
		s.Memory = mem
	}
	return s, nil
}

// memorySlots is how many runs the queue may hold in all, given free memory
// and the runs already going. The runs that go already use their memory, so
// free memory above the reserve is room for more runs on top of them.
func memorySlots(free int64, m queueMemory, running int) int {
	room := free/slotsMB - int64(m.ReserveMB)
	if room < 0 {
		room = 0
	}
	return running + int(room/int64(m.PerRunMB))
}

// paceSlots is how many runs the week's pace allows in all. On pace, one
// more than now: the limit ramps one run per pass and never bursts. Over
// pace, or when the pace cannot be judged, no run is added.
func paceSlots(onPace bool, running int) int {
	if onPace {
		return running + 1
	}
	return running
}

// effectiveMax is min(max, pace, memory). A negative pace or memory value
// means that input is not in use.
func effectiveMax(maxRuns, pace, memory int) int {
	n := maxRuns
	if pace >= 0 && pace < n {
		n = pace
	}
	if memory >= 0 && memory < n {
		n = memory
	}
	return n
}

// slotLimit is the number of runs that may go at once: max, or the number
// the last tick chose. The caller holds r.mu.
func (r *queueRunner) slotLimit() int {
	if r.cfg.Slots == nil || !r.limitSet {
		return r.cfg.Max
	}
	return r.limit
}

// chooseSlots computes the limit for this tick and logs it when it changes.
func (r *queueRunner) chooseSlots(ctx context.Context) {
	s := r.cfg.Slots
	if s == nil || r.dry {
		return
	}
	r.mu.Lock()
	running := r.running
	r.mu.Unlock()
	pace, memory := -1, -1
	var why []string
	if s.Pace != nil {
		err := r.runCmd(ctx, "", s.Pace, nil)
		pace = paceSlots(err == nil, running)
		if err != nil {
			why = append(why, "pace: "+firstErrorLine(err.Error()))
		}
	}
	if s.Memory != nil {
		fn := r.env.freeMemory
		if fn == nil {
			fn = freeMemoryBytes
		}
		free, err := fn()
		if err != nil {
			// Not knowing is not room: add no run.
			memory = running
			why = append(why, "memory: "+firstErrorLine(err.Error()))
		} else {
			memory = memorySlots(free, *s.Memory, running)
		}
	}
	n := effectiveMax(r.cfg.Max, pace, memory)
	line := fmt.Sprintf("slots: %d (max %d, pace %s, memory %s)", n, r.cfg.Max, slotWord(pace), slotWord(memory))
	if len(why) > 0 {
		line += "; " + strings.Join(why, "; ")
	}
	r.mu.Lock()
	changed := !r.limitSet || r.limit != n
	r.limit, r.limitSet = n, true
	r.mu.Unlock()
	if changed {
		r.logf("queue: %s", line)
	}
}

func slotWord(n int) string {
	if n < 0 {
		return "unused"
	}
	return fmt.Sprint(n)
}

var (
	memTotalRe = regexp.MustCompile(`The system has (\d+) `)
	memFreeRe  = regexp.MustCompile(`free percentage: (\d+)%`)
)

// freeMemoryBytes is the free memory the system reports: the free
// percentage of memory_pressure times the installed memory.
func freeMemoryBytes() (int64, error) {
	if runtime.GOOS != "darwin" {
		return 0, fmt.Errorf("free memory is not available on this system\nfix: run the queue on the Mac, or omit slots.memory")
	}
	out, err := exec.Command("memory_pressure").Output()
	if err != nil {
		return 0, fmt.Errorf("memory_pressure: %w\nfix: run the queue on the Mac whose memory it watches, or omit slots.memory", err)
	}
	return parseMemoryPressure(string(out))
}

func parseMemoryPressure(out string) (int64, error) {
	t := memTotalRe.FindStringSubmatch(out)
	f := memFreeRe.FindStringSubmatch(out)
	if t == nil || f == nil {
		return 0, fmt.Errorf("memory_pressure output has no total or free percentage\nfix: omit slots.memory until the output is understood")
	}
	total, err := strconv.ParseInt(t[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("memory total %q: %w", t[1], err)
	}
	pct, err := strconv.ParseInt(f[1], 10, 64)
	if err != nil || pct > 100 {
		return 0, fmt.Errorf("memory free percentage %q is not 0 to 100", f[1])
	}
	return total / 100 * pct, nil
}
