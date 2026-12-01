package main

import (
	"context"
	"fmt"
	"strings"
)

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
