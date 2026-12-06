package main

import (
	"fmt"
	"strings"
)

// defaultMaxWaitingCI is how many CI jobs may wait for a runner before the
// queue starts nothing new. The owner chose 8 on 5 Dec, from a CI post-mortem.
const defaultMaxWaitingCI = 8

// ciWaitView is one tick's look at the CI backlog. block is set when the
// queue must start nothing; line says why.
type ciWaitView struct {
	block bool
	line  string
}

// noteCIWait counts the CI jobs waiting for a runner, summed over the
// queue's repositories, and holds new work above cfg.MaxWaitingCI. A count
// that cannot be read holds too, and says so: not knowing and an empty
// backlog must not look the same. The log line and the decision row are
// written once per change, as the disk check does. A nil env.waitingCI means
// the caller has no probe (a test), and nothing is counted.
func (r *queueRunner) noteCIWait() ciWaitView {
	if r.env.waitingCI == nil {
		return ciWaitView{}
	}
	view := r.measureCIWait()
	r.mu.Lock()
	last := r.ciWaitLine
	r.ciWaitLine = view.line
	r.mu.Unlock()
	switch {
	case view.line == last:
	case view.block:
		r.logf("%s", view.line)
		r.recordDecision("", "", "", "ci_wait", view.line)
	case last != "":
		r.logf("ci: clear")
		r.recordDecision("", "", "", "ci_clear", "ci: clear")
	}
	return view
}

func (r *queueRunner) measureCIWait() ciWaitView {
	total := 0
	var failed []string
	for _, repo := range r.cfg.Repos {
		n, err := r.env.waitingCI(repo)
		if err != nil {
			failed = append(failed, repo+": "+firstErrorLine(err.Error()))
			continue
		}
		total += n
	}
	if len(failed) > 0 {
		return ciWaitView{block: true, line: "ci: cannot count waiting jobs (" + strings.Join(failed, "; ") + "): starting no new work"}
	}
	if total > r.cfg.MaxWaitingCI {
		return ciWaitView{block: true, line: fmt.Sprintf("ci: %d jobs waiting for a runner, more than %d: starting no new work", total, r.cfg.MaxWaitingCI)}
	}
	return ciWaitView{}
}
