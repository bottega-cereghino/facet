//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
)

var (
	memTotalRe = regexp.MustCompile(`The system has (\d+) `)
	memFreeRe  = regexp.MustCompile(`free percentage: (\d+)%`)
)

// freeMemoryBytes is the free memory the system reports: the free
// percentage of memory_pressure times the installed memory.
func freeMemoryBytes() (int64, error) {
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
