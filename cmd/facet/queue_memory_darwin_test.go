//go:build darwin

package main

import "testing"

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
