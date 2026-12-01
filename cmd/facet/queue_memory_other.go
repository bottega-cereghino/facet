//go:build !darwin

package main

import "fmt"

// freeMemoryBytes has no probe on this system. The queue adds no run.
func freeMemoryBytes() (int64, error) {
	return 0, fmt.Errorf("free memory is not available on this system\nfix: run the queue on the Mac, or omit slots.memory")
}
