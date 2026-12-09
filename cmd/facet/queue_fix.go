package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

// fixJob is one fix run about to start.
type fixJob struct {
	iss    queuedIssue
	pr     ghx.OpenPR
	reason string
	try    int
}

// branchPR is the open pull request from iss's spawn branch, from anyone.
// New work uses it: an issue with such a pull request is not started again,
// whoever opened it.
func branchPR(iss queuedIssue, prs []ghx.OpenPR) (ghx.OpenPR, bool) {
	prefix := issueBranchName(iss.Issue.Number, "")
	for _, pr := range prs {
		if strings.HasPrefix(pr.HeadRefName, prefix) {
			return pr, true
		}
	}
	return ghx.OpenPR{}, false
}

// prClockSkew is how much earlier than the start a queue pull request may
// say it was opened, for a clock that is behind GitHub's.
const prClockSkew = time.Minute

// queuePR is the queue's own pull request for iss: one its own run
// opened, never a person's. It comes from this repository (not a fork), on
// the spawn branch, opened after the start by the account the queue runs
// as or an App in fix.apps, and its description carries the start's trailer line (ownsPR). The
// first such pull request's number is recorded, and from then on only that
// pull request is the queue's, and only while it still passes ownsPR. An
// error means the account could not be read: the caller must not take it
// as "no pull request" and forget the start.
func (r *queueRunner) queuePR(iss queuedIssue, prs []ghx.OpenPR) (ghx.OpenPR, bool, error) {
	k := iss.key()
	r.mu.Lock()
	s := r.state.Started[k]
	r.mu.Unlock()
	if s.PR != 0 {
		for _, pr := range prs {
			if pr.Number != s.PR {
				continue
			}
			ok, err := r.ownsPR(s, pr)
			if err != nil || !ok {
				return ghx.OpenPR{}, false, err
			}
			return pr, true, nil
		}
		return ghx.OpenPR{}, false, nil
	}
	prefix := issueBranchName(iss.Issue.Number, "")
	for _, pr := range prs {
		if !strings.HasPrefix(pr.HeadRefName, prefix) || openedBefore(pr, s.At) {
			continue
		}
		ok, err := r.ownsPR(s, pr)
		if err != nil {
			return ghx.OpenPR{}, false, err
		}
		if !ok {
			continue
		}
		if !r.dry {
			r.mu.Lock()
			s.PR = pr.Number
			r.state.Started[k] = s
			r.mu.Unlock()
			r.saveState()
		}
		return pr, true, nil
	}
	return ghx.OpenPR{}, false, nil
}

func openedBefore(pr ghx.OpenPR, start time.Time) bool {
	created, err := time.Parse(time.RFC3339, pr.CreatedAt)
	return err == nil && created.Before(start.Add(-prClockSkew))
}

// startedQueued is the state's started issues in the config's repositories,
// as queued issues, so they sort like new work. A repository taken out of
// the config is left alone.
func (r *queueRunner) startedQueued() []queuedIssue {
	repos := map[string]bool{}
	for _, repo := range r.cfg.Repos {
		repos[repo] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]queuedIssue, 0, len(r.state.Started))
	for _, s := range r.state.Started {
		if !repos[s.Repo] {
			continue
		}
		iss := ghx.Issue{Number: s.Number, Title: s.Title, URL: s.URL, CreatedAt: s.CreatedAt, State: "OPEN"}
		for _, l := range s.Labels {
			iss.Labels = append(iss.Labels, ghx.Label{Name: l})
		}
		out = append(out, queuedIssue{Repo: s.Repo, Issue: iss})
	}
	return out
}

// scanQueuePRs looks at every queue pull request once, in the order new
// issues are taken, and returns those that need a fix run. On the way it
// lands a green one (fix.land), forgets one that is merged or closed, and
// blocks an issue that used up its tries.
// A repository is listed only when one of its started issues can act.
func (r *queueRunner) scanQueuePRs(ctx context.Context) []*fixJob {
	if r.cfg.Fix == nil || r.state == nil || r.env.prs == nil {
		return nil
	}
	projects, err := r.projectOrder()
	if err != nil {
		r.logf("queue: %v", err)
		return nil
	}
	issues := orderQueued(r.startedQueued(), projects)
	need := r.listingNeeds(issues)
	failed := map[string]bool{}
	mergedRepo := map[string]bool{}
	var jobs []*fixJob
	for _, iss := range issues {
		if act, _ := r.canAct(iss); !act {
			r.forgetIfGone(iss)
			continue
		}
		got := r.fixListing(iss.Repo, need[iss.Repo])
		if got.err != nil {
			if !failed[iss.Repo] {
				failed[iss.Repo] = true
				r.logf("queue: list open pull requests in %s: %v; starting no fix there this round", iss.Repo, got.err)
			}
			continue
		}
		r.noteIgnoredPRs(iss, got.prs)
		pr, ok, err := r.queuePR(iss, got.prs)
		if err != nil {
			r.noteOnce(iss.key()+" owner", err.Error(), func() {
				r.logf("queue: %s: %v; touching nothing of it this round", iss.key(), err)
			})
			continue
		}
		if !ok {
			r.watchUnowned(ctx, iss, got.prs)
			r.forgetStarted(iss)
			continue
		}
		r.stopAutoMerge(iss, pr, got.at)
		r.watchStall(ctx, iss, pr, r.stallReason(iss.Repo, pr, r.alreadyReported(iss, pr)))
		if job := r.judgeQueuePR(ctx, iss, pr, got, mergedRepo); job != nil {
			jobs = append(jobs, job)
		}
	}
	r.relistIgnored()
	return jobs
}

// listingNeeds is, per repository, the time its listing must be no older
// than: the latest settling of the issues there that can act.
func (r *queueRunner) listingNeeds(issues []queuedIssue) map[string]time.Time {
	need := map[string]time.Time{}
	for _, iss := range issues {
		if act, after := r.canAct(iss); act && after.After(need[iss.Repo]) {
			need[iss.Repo] = after
		}
	}
	return need
}

// canAct reports whether the fix stage could do anything for iss now, and
// the time a listing must be no older than to judge it: the end of its
// last fix run's settling. An issue that is running, waiting, settling or
// blocked cannot act, so its repository is not listed for it.
func (r *queueRunner) canAct(iss queuedIssue) (bool, time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := iss.key()
	now := r.env.now()
	if r.inflight[k] || r.fixing[k] {
		return false, time.Time{}
	}
	if _, alive := r.activeAgentAliveLocked(k); alive {
		return false, time.Time{}
	}
	for _, until := range []time.Time{r.repoWait[iss.Repo], r.fixRetry[k], r.labelRetry[k]} {
		if now.Before(until) {
			return false, time.Time{}
		}
	}
	rec := r.state.Fixes[k]
	if rec == nil {
		return true, time.Time{}
	}
	if rec.Blocked && !rec.Cleared {
		// Listed to see whether its checks turned green (clearBlockedFix).
		return true, time.Time{}
	}
	settled := rec.Last.Add(r.cfg.Wait)
	if rec.Blocked || now.Before(settled) {
		return false, time.Time{}
	}
	return true, settled
}

// forgetIfGone forgets a blocked issue whose pull request is gone from a
// listing already in hand. A blocked issue never makes the queue list.
func (r *queueRunner) forgetIfGone(iss queuedIssue) {
	r.mu.Lock()
	rec := r.state.Fixes[iss.key()]
	r.mu.Unlock()
	if rec == nil || !rec.Blocked {
		return
	}
	got, ok := r.heldListing(iss.Repo)
	if !ok {
		return
	}
	if _, open, err := r.queuePR(iss, got.prs); err == nil && !open {
		r.forgetStarted(iss)
	}
}

// judgeQueuePR returns a fix job for pr, or nil when it is pending, green,
// blocked, or just used its last try. got.at is when pr was listed: a
// listing from before a fix run settled says nothing about that run.
func (r *queueRunner) judgeQueuePR(ctx context.Context, iss queuedIssue, pr ghx.OpenPR, got prListing, mergedRepo map[string]bool) *fixJob {
	verdict, reason := judgePR(pr)
	k := iss.key()
	r.mu.Lock()
	rec := r.state.Fixes[k]
	var runs int
	var settling, blocked bool
	if rec != nil {
		runs, blocked = rec.Runs, rec.Blocked
		// A fix run that just pushed may not have its checks listed yet.
		settling = got.at.Before(rec.Last.Add(r.cfg.Wait))
	}
	r.mu.Unlock()
	if blocked && verdict == prGreen && r.landBlockReason(iss.Repo, pr) == "" && r.clearBlockedFix(iss, pr) {
		// The checks turned green after the block: the record starts again,
		// once. The next round judges the pull request without it.
		return nil
	}
	// Blocked stays blocked: the issue is a person's now.
	if !blocked && r.draftUnqueued(iss, pr, verdict) {
		return nil
	}
	if blocked || verdict == prPending || settling {
		return nil
	}
	if verdict == prNeedsFix {
		if why := outsideCause(pr); why != "" {
			// A job that timed out or never got a runner says nothing about
			// the diff: a fix run would spend a try on it. Name the check
			// once and wait for a re-run.
			r.noteOnce(k+" outside "+pr.HeadRefOid, why, func() {
				r.logf("queue: %s PR #%d: %s; not a fix try, waiting for a re-run", k, pr.Number, why)
			})
			return nil
		}
		if strings.HasPrefix(reason, "conflicts with ") && r.env.updateBranch != nil && r.mayRetry(r.updateHolds, landKey(iss.Repo, pr.Number), pr.HeadRefOid) {
			// A plain merge of the base first, with no model run. Only a
			// conflict the merge cannot resolve goes on to a fix run.
			if r.touchStop(iss) != "" || !r.updatePR(iss, pr) {
				return nil
			}
		}
	}
	if verdict == prGreen {
		if why := r.landBlockReason(iss.Repo, pr); why != "" {
			// A cancelled, skipped or missing required check is not a pass,
			// and it is not a red result for a fix run either: the pull
			// request stays as it is until the check really passed.
			r.noteOnce(k+" land "+pr.HeadRefOid, why, func() {
				r.logf("queue: %s PR #%d: not landing: %s", k, pr.Number, why)
			})
			return nil
		}
		if !r.mayRetry(r.forbidHolds, k, pr.HeadRefOid) {
			// The diff of this head could not be read; it is read again
			// after its wait, not every tick.
			return nil
		}
		pattern, file, bad, err := r.suppression(iss, pr)
		if err == nil {
			r.clearFailure(r.forbidHolds, k)
		}
		switch {
		case errors.As(err, new(*ghx.UnreadableError)):
			// Reading it again will not help: a person reads the diff.
			r.blockUnreadable(ctx, iss, pr, runs, err)
			return nil
		case err != nil:
			// A diff that cannot be read is not a pass: landing it could
			// merge a suppression the check did not see.
			wait := r.noteFailure(r.forbidHolds, k, pr.HeadRefOid)
			r.logf("queue: %s PR #%d: %v; not landing, reading it again after %s", k, pr.Number, err, wait)
			return nil
		case bad:
			reason = fmt.Sprintf("the fix suppresses instead of fixing: %s in %s", pattern, file)
			r.noteOnce(k+" suppress "+pr.HeadRefOid, reason, func() {
				r.logf("queue: %s PR #%d: %s; not landing", k, pr.Number, reason)
			})
		default:
			// Keep the fix record across a green: tries are bounded per pull
			// request, not per red streak. mergePR and forgetStarted drop it
			// once the pull request is merged or closed.
			if !r.cfg.Fix.Land || !r.land(ctx, iss, pr, got, mergedRepo) {
				return nil
			}
			reason = "conflicts with " + baseName(pr)
		}
	}
	// A fix run and a block label act on the pull request and the issue:
	// read the issue again first.
	if r.touchStop(iss) != "" {
		return nil
	}
	if runs >= r.cfg.Fix.Tries {
		r.block(ctx, iss, pr, reason, runs)
		return nil
	}
	return &fixJob{iss: iss, pr: pr, reason: reason, try: runs + 1}
}

// outsideCause names the checks of a red pull request that failed for a
// reason outside it: a job cancelled at its timeout, or one that never got a
// runner. It is "" when any red check may be the pull request's own.
func outsideCause(pr ghx.OpenPR) string {
	var names []string
	for _, c := range latestChecks(pr.Checks) {
		res := strings.ToUpper(checkResult(c))
		if !isRed(res) {
			continue
		}
		if res != "TIMED_OUT" && res != "STARTUP_FAILURE" {
			return ""
		}
		names = append(names, fmt.Sprintf("%s is %s", checkName(c), res))
	}
	return strings.Join(names, ", ")
}

// clearBlockedFix drops the fix record of a blocked pull request whose
// checks are green, once: Cleared stays on the new record, so a pull
// request that blocks again stays blocked. It reports whether it cleared.
func (r *queueRunner) clearBlockedFix(iss queuedIssue, pr ghx.OpenPR) bool {
	if r.dry {
		return false
	}
	k := iss.key()
	r.mu.Lock()
	rec := r.state.Fixes[k]
	if rec == nil || !rec.Blocked || rec.Cleared {
		r.mu.Unlock()
		return false
	}
	r.state.Fixes[k] = &fixRecord{PR: pr.Number, Cleared: true}
	r.mu.Unlock()
	r.saveState()
	r.logf("queue: %s PR #%d: green again after the block; fix record cleared", k, pr.Number)
	return true
}

// blockUnreadable stops the retries of a green pull request whose diff has a
// file that cannot be read, labels the issue and notifies once.
func (r *queueRunner) blockUnreadable(ctx context.Context, iss queuedIssue, pr ghx.OpenPR, runs int, err error) {
	if r.touchStop(iss) != "" {
		return
	}
	var u *ghx.UnreadableError
	file := ""
	if errors.As(err, &u) {
		file = u.File
	}
	r.block(ctx, iss, pr, fmt.Sprintf("green, but the queue cannot read the diff of %s: read the diff and merge by hand", file), runs)
}

func baseName(pr ghx.OpenPR) string {
	if pr.BaseRefName == "" {
		return "its base"
	}
	return pr.BaseRefName
}

// forgetStarted drops an issue whose pull request is no longer open and
// that is not running: merged or closed. Its fix record goes with it. A
// dry run forgets nothing.
func (r *queueRunner) forgetStarted(iss queuedIssue) {
	if r.dry {
		return
	}
	k := iss.key()
	r.mu.Lock()
	s, ok := r.state.Started[k]
	// An agent that exited a moment ago may not have its pull request listed
	// yet. One whose pull request was seen has opened it, and one that exited
	// longer ago has had its pull request closed (#691). Without a done mark
	// the start itself is the clock.
	now := r.env.now()
	grace := s.At.Add(startedKeep)
	if doneAt, exited := r.state.Done[k]; exited {
		grace = doneAt.Add(prGrace)
	}
	recent := ok && s.PR == 0 && now.Before(grace)
	_, fixed := r.state.Fixes[k]
	if !ok || (recent && !fixed) {
		r.mu.Unlock()
		return
	}
	delete(r.state.Fixes, k)
	delete(r.stalls, landKey(iss.Repo, s.PR))
	if s.PR != 0 {
		// A pull request was seen, so the exits without one are history.
		// With none, the count stays while the issue stays listed: noteNoPR
		// clears it when a pull request opens or the issue closes.
		delete(r.state.NoPR, k)
		delete(r.state.Merges, landKey(iss.Repo, s.PR))
		delete(r.state.Manual, landKey(iss.Repo, s.PR))
	}
	if !recent {
		// The pull request is gone. The cap still counts the run.
		if r.cfg.Cap != nil {
			r.state.noteStart(s)
		}
		delete(r.state.Started, k)
		delete(r.state.Done, k)
		delete(r.done, k)
	}
	r.mu.Unlock()
	r.saveState()
}

// releaseUnblocked makes an issue startable again when its run left no pull
// request, the queue added the block label, and a person removed that label
// since: the listed issue no longer carries it. Its done mark and started
// record go, and its no-pull-request count begins again (#600).
func (r *queueRunner) releaseUnblocked(issues []queuedIssue) {
	fix := r.cfg.Fix
	if r.dry || r.state == nil || fix == nil || fix.BlockLabel == "" {
		return
	}
	changed := len(r.releaseBlockedFix(issues)) > 0
	var released []string
	r.mu.Lock()
	for _, iss := range issues {
		k := iss.key()
		rec := r.state.NoPR[k]
		if rec == nil || !rec.Blocked || r.inflight[k] || hasLabel(&iss.Issue, fix.BlockLabel) {
			continue
		}
		delete(r.state.NoPR, k)
		delete(r.state.Started, k)
		delete(r.state.Done, k)
		delete(r.done, k)
		delete(r.retryAt, k)
		released = append(released, k)
	}
	r.mu.Unlock()
	for _, k := range released {
		r.logf("queue: %s: the %s label was removed; starting it again", k, fix.BlockLabel)
	}
	if changed || len(released) > 0 {
		r.saveState()
	}
}

// releaseBlockedFix frees issues whose fix tries ran out and whose block
// label a person removed. With a pull request still open the fix record
// starts again and the started record stays, so the pull request is not
// orphaned; with none, every mark of the run goes and the issue starts at
// once. A listing that fails releases nothing this tick. It returns one
// entry per issue released.
func (r *queueRunner) releaseBlockedFix(issues []queuedIssue) []string {
	fix := r.cfg.Fix
	var cands []queuedIssue
	r.mu.Lock()
	for _, iss := range issues {
		k := iss.key()
		if rec := r.state.Fixes[k]; rec != nil && rec.Blocked && !r.inflight[k] && !hasLabel(&iss.Issue, fix.BlockLabel) {
			cands = append(cands, iss)
		}
	}
	r.mu.Unlock()
	var released []string
	for _, iss := range cands {
		open := false
		if r.env.prs != nil {
			_, ok, err := r.openPRForErr(iss)
			if err != nil {
				continue
			}
			open = ok
		}
		k := iss.key()
		r.mu.Lock()
		rec := r.state.Fixes[k]
		if rec == nil || !rec.Blocked || r.inflight[k] {
			r.mu.Unlock()
			continue
		}
		if open {
			rec.Blocked = false
			rec.Runs = 0
			r.mu.Unlock()
			r.logf("queue: %s: the %s label was removed; fixing its pull request again", k, fix.BlockLabel)
			released = append(released, "")
			continue
		}
		lk := landKey(iss.Repo, r.state.Started[k].PR)
		delete(r.state.Fixes, k)
		delete(r.state.Started, k)
		delete(r.state.Done, k)
		delete(r.done, k)
		delete(r.retryAt, k)
		delete(r.stalls, lk)
		delete(r.state.Merges, lk)
		r.mu.Unlock()
		r.logf("queue: %s: the %s label was removed; starting it again", k, fix.BlockLabel)
		released = append(released, k)
	}
	return released
}

// startedKeep is how long a started issue with no open pull request stays
// in the state. Its agent may still be about to open one.
const startedKeep = 24 * time.Hour

// prGrace is how long after an agent exits its pull request may still be
// missing from a listing.
const prGrace = 10 * time.Minute

// block labels the issue and stops fixing it. A label that cannot be added
// is tried again after wait, not every tick, so the issue is not left
// looking free and a missing label does not cost a call per tick.
func (r *queueRunner) block(ctx context.Context, iss queuedIssue, pr ghx.OpenPR, reason string, runs int) {
	fix := r.cfg.Fix
	k := iss.key()
	if r.dry {
		r.logf("dry-run: would label %s#%d %s: PR #%d is %s after %d fix run(s)", iss.Repo, iss.Issue.Number, fix.BlockLabel, pr.Number, reason, runs)
		return
	}
	if r.env.addLabel == nil {
		r.logf("queue: %s#%d: cannot add the %s label: no label seam", iss.Repo, iss.Issue.Number, fix.BlockLabel)
		return
	}
	if err := r.env.addLabel(iss.Repo, iss.Issue.Number, fix.BlockLabel); err != nil {
		r.mu.Lock()
		r.labelRetry[k] = r.env.now().Add(r.cfg.Wait)
		r.mu.Unlock()
		r.logf("queue: %s#%d: add label %s: %v\nfix: create the label %s in %s, or set fix.blockLabel to a label that exists; trying again after %s",
			iss.Repo, iss.Issue.Number, fix.BlockLabel, err, fix.BlockLabel, iss.Repo, r.cfg.Wait)
		return
	}
	r.mu.Lock()
	rec := r.state.Fixes[k]
	if rec == nil {
		rec = &fixRecord{PR: pr.Number, Runs: runs}
		r.state.Fixes[k] = rec
	}
	rec.Blocked = true
	r.mu.Unlock()
	r.saveState()
	r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), "fix", decisionBlocked, fmt.Sprintf("PR #%d still %s after %d fix run(s)", pr.Number, reason, runs))
	r.logf("queue: %s#%d PR #%d is still %s after %d fix run(s); labelled %s, no more fixes", iss.Repo, iss.Issue.Number, pr.Number, reason, runs, fix.BlockLabel)
	if len(fix.Notify) == 0 {
		return
	}
	vars := map[string]string{"repo": iss.Repo, "number": strconv.Itoa(iss.Issue.Number), "pr": strconv.Itoa(pr.Number), "reason": reason}
	if err := r.runBounded(ctx, expandArgv(fix.Notify, vars)); err != nil {
		r.logf("queue: %s#%d notify: %v", iss.Repo, iss.Issue.Number, err)
	}
}

func expandArgv(argv []string, vars map[string]string) []string {
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = expand(a, vars)
	}
	return out
}

// fixVars is a start's placeholders plus the fix's own. {prompt} is the fix
// prompt, expanded first and then dropped in as one value.
func (r *queueRunner) fixVars(job *fixJob, ws string) map[string]string {
	effort, err := r.cfg.effortFor(job.iss.Issue.LabelNames())
	if err != nil {
		effort = r.cfg.Effort
	}
	vars := queueVars(r.cfg, []queuedIssue{job.iss}, ws, effort)
	vars["pr"] = strconv.Itoa(job.pr.Number)
	vars["branch"] = job.pr.HeadRefName
	vars["base"] = baseName(job.pr)
	vars["reason"] = job.reason
	vars["try"] = strconv.Itoa(job.try)
	vars["prompt"] = expand(r.cfg.Fix.Prompt, vars) + r.cfg.Manual.PromptNote(job.iss.Repo)
	return vars
}

// fixGate runs fix.gate, or the main gate when fix.gate is omitted.
func (r *queueRunner) fixGate(ctx context.Context, job *fixJob) error {
	gate := r.cfg.Fix.Gate
	if len(gate) == 0 {
		gate = r.cfg.Gate
	}
	if len(gate) == 0 {
		return nil
	}
	vars := r.fixVars(job, "")
	delete(vars, "prompt")
	stop := r.pulseHeartbeat(ctx)
	defer stop()
	return r.runBounded(ctx, expandArgv(gate, vars))
}

// tryFix gates and starts one fix run. It answers like tick.
func (r *queueRunner) tryFix(ctx context.Context, job *fixJob) (bool, error) {
	k := job.iss.key()
	if err := r.fixGate(ctx, job); err != nil {
		if ctx.Err() != nil {
			r.logf("queue: stopping")
			return true, nil
		}
		switch {
		case gateSkipsRepo(err):
			r.logf("queue: fix %s PR #%d: gate skips the repository: %s; %s again after %s", k, job.pr.Number, err.Error(), job.iss.Repo, r.cfg.Wait)
			r.deferRepo(job.iss.Repo)
		case gateSkips(err):
			r.logf("queue: fix %s PR #%d: gate skips it: %s; again after %s", k, job.pr.Number, err.Error(), r.cfg.Wait)
			r.mu.Lock()
			r.fixRetry[k] = r.env.now().Add(r.cfg.Wait)
			r.mu.Unlock()
		default:
			r.logf("queue: fix %s PR #%d: gate: %s; waiting %s", k, job.pr.Number, err.Error(), r.cfg.Wait)
			r.pause(ctx)
		}
		return false, nil
	}
	if next, err := r.nextStep(ctx); next != queueGoesOn {
		return next == queueStops, err
	}
	r.startFix(ctx, job)
	return false, nil
}

// startFix counts the run before it starts, so a crash mid-run still counts
// as a try. A run that never started is taken back.
func (r *queueRunner) startFix(ctx context.Context, job *fixJob) {
	k := job.iss.key()
	r.mu.Lock()
	r.running++
	r.fixing[k] = true
	now := r.env.now()
	r.active[k] = heartbeatRun{Issue: k, Agent: "fix", Since: now.UTC()}
	rec := r.state.Fixes[k]
	if rec == nil || rec.PR != job.pr.Number {
		rec = &fixRecord{PR: job.pr.Number}
		r.state.Fixes[k] = rec
	}
	rec.Runs++
	rec.Last = now
	// The first try's head stays. A later try is judged on the diff from
	// that head, so a suppression the first try pushed is still visible.
	if rec.Head == "" {
		rec.Head = job.pr.HeadRefOid
	}
	r.mu.Unlock()
	r.writeHeartbeat()
	r.saveState()
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer r.poke()
		defer func() {
			r.mu.Lock()
			r.running--
			delete(r.fixing, k)
			delete(r.active, k)
			r.mu.Unlock()
			r.writeHeartbeat()
		}()
		started := r.runFix(ctx, job)
		r.mu.Lock()
		if rec := r.state.Fixes[k]; rec != nil {
			if !started {
				rec.Runs--
				r.fixRetry[k] = r.env.now().Add(r.cfg.Wait)
			}
			rec.Last = r.env.now()
		}
		r.mu.Unlock()
		r.saveState()
	}()
}

// runFix runs the fix command in the issue's workspace and reports whether
// it ran at all.
func (r *queueRunner) runFix(ctx context.Context, job *fixJob) bool {
	k := job.iss.key()
	ws, err := r.env.spawn(job.iss.Repo, job.iss.Issue.Number)
	if err != nil {
		r.logf("queue: fix %s: spawn: %v", k, err)
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	vars := r.fixVars(job, ws)
	argv := expandArgv(r.cfg.Fix.Command, vars)
	r.logf("queue: fix %s PR #%d: %s, try %d of %d, in %s", k, job.pr.Number, job.reason, job.try, r.cfg.Fix.Tries, ws)
	why := fmt.Sprintf("PR #%d (%s, try %d): %s", job.pr.Number, job.reason, job.try, commandSummary(r.cfg.Fix.Command, argv))
	startedAt := r.env.now()
	stopped := false
	defer func() {
		if !stopped {
			r.clearActive([]queuedIssue{job.iss})
		}
	}()
	defer r.forgetRunListings([]queuedIssue{job.iss})
	defer r.cleanBuildOutput(ws, k)
	err = r.runAgent(ctx, ws, argv, func(pid int) {
		r.recordActive([]queuedIssue{job.iss}, pid)
	})
	stopped = err != nil && ctx.Err() != nil
	var exitErr *exec.ExitError
	switch {
	case err != nil && ctx.Err() != nil:
		// Stopped with the queue: the run did not get to finish, so it
		// is not a try.
		r.logf("queue: fix %s PR #%d stopped with the queue; not counted as a try", k, job.pr.Number)
		return false
	case err == nil:
		r.recordDecisionAt(startedAt, job.iss.Repo, strconv.Itoa(job.iss.Issue.Number), "fix", "fix_start", why)
		r.logf("queue: fix %s PR #%d exited", k, job.pr.Number)
		r.recordDecision(job.iss.Repo, strconv.Itoa(job.iss.Issue.Number), "fix", decisionExitOK, "exit 0")
	case agentNotRun(err):
		r.logf("queue: fix %s PR #%d not run (exit %d); no try used, tried again after %s", k, job.pr.Number, agentNotRunExit, r.cfg.Wait)
		r.recordDecision(job.iss.Repo, strconv.Itoa(job.iss.Issue.Number), "fix", "skip", fmt.Sprintf("fix not run (exit %d)", agentNotRunExit))
		return false
	case errors.As(err, &exitErr):
		r.recordDecisionAt(startedAt, job.iss.Repo, strconv.Itoa(job.iss.Issue.Number), "fix", "fix_start", why)
		r.logf("queue: fix %s PR #%d exited: %v", k, job.pr.Number, err)
		r.recordDecision(job.iss.Repo, strconv.Itoa(job.iss.Issue.Number), "fix", decisionExitFail, firstErrorLine(err.Error()))
	default:
		r.logf("queue: fix %s PR #%d did not start: %v", k, job.pr.Number, err)
		return false
	}
	return true
}

// recordStarted remembers the issues of a run, so their pull requests are
// the queue's own after a restart, and so the cap window counts them.
// marker is the run's trailer token, empty when the fix stage is off.
func (r *queueRunner) recordStarted(run []queuedIssue, marker string) {
	if r.state == nil {
		return
	}
	r.mu.Lock()
	for _, iss := range run {
		rec := startedIssue{
			Repo: iss.Repo, Number: iss.Issue.Number, At: r.env.now(),
			Title: iss.Issue.Title, URL: iss.Issue.URL, CreatedAt: iss.Issue.CreatedAt,
			Labels: iss.Issue.LabelNames(), Marker: marker,
		}
		r.state.Started[iss.key()] = rec
		// An issue started again with a block record had its label removed
		// by a person: count from zero.
		if n := r.state.NoPR[iss.key()]; n != nil && n.Blocked {
			delete(r.state.NoPR, iss.key())
		}
		delete(r.state.Failed, iss.key())
		if r.cfg.Cap != nil {
			r.state.noteStart(rec)
		}
	}
	r.mu.Unlock()
	r.saveState()
}

// saveState writes the state file. A dry run writes nothing.
func (r *queueRunner) saveState() {
	if r.dry || r.cfg.State == "" || r.state == nil {
		return
	}
	r.mu.Lock()
	err := r.state.save(r.cfg.State)
	r.mu.Unlock()
	if err != nil {
		r.setLastError(err.Error())
		r.logf("queue: %v", err)
	}
}

// maxAgentFailures is how many non-zero exits of an issue's agent, or spawn
// failures that cannot pass by themselves, this process accepts before it labels the issue and notifies.
const maxAgentFailures = 3

// failRun handles an agent that ran and exited non-zero. That is a failed
// try, not a finished issue: each issue waits and is started again. The
// third failed try in this process labels it with fix.blockLabel and runs
// fix.notify, as a refused fix does. Nothing is written to state.Done: only
// a zero exit is a done issue.
func (r *queueRunner) failRun(ctx context.Context, run []queuedIssue, reason string) {
	for _, iss := range run {
		k := iss.key()
		r.mu.Lock()
		r.failTries[k]++
		tries := r.failTries[k]
		r.mu.Unlock()
		if tries < maxAgentFailures {
			r.deferRetry(iss)
			continue
		}
		r.blockFailed(ctx, iss, tries, reason)
	}
}

func (r *queueRunner) blockFailed(ctx context.Context, iss queuedIssue, tries int, reason string) {
	fix := r.cfg.Fix
	if fix == nil || r.env.addLabel == nil {
		// Nothing can label it. Park it in this process only, as before.
		r.logf("queue: %s#%d: agent failed %d times and no block label can be added; not started again in this process", iss.Repo, iss.Issue.Number, tries)
		r.mu.Lock()
		r.done[iss.key()] = true
		r.mu.Unlock()
		return
	}
	// The label keeps the issue out of the list. If it is removed later, the
	// issue is tried again after wait.
	r.deferRetry(iss)
	if err := r.env.addLabel(iss.Repo, iss.Issue.Number, fix.BlockLabel); err != nil {
		r.logf("queue: %s#%d: add label %s: %v\nfix: create the label %s in %s, or set fix.blockLabel to a label that exists; trying again after %s",
			iss.Repo, iss.Issue.Number, fix.BlockLabel, err, fix.BlockLabel, iss.Repo, r.cfg.Wait)
		return
	}
	r.logf("queue: %s#%d agent failed %d times (%s); labelled %s", iss.Repo, iss.Issue.Number, tries, reason, fix.BlockLabel)
	r.mu.Lock()
	r.failTries[iss.key()] = 0
	if r.state != nil {
		if r.state.Failed == nil {
			r.state.Failed = map[string]bool{}
		}
		r.state.Failed[iss.key()] = true
	}
	r.mu.Unlock()
	r.saveState()
	r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), "queue", decisionBlocked, reason)
	if len(fix.Notify) == 0 {
		return
	}
	vars := map[string]string{"repo": iss.Repo, "number": strconv.Itoa(iss.Issue.Number), "pr": "", "reason": reason}
	if err := r.runBounded(ctx, expandArgv(fix.Notify, vars)); err != nil {
		r.logf("queue: %s#%d notify: %v", iss.Repo, iss.Issue.Number, err)
	}
}

// maxNoPRExits is how many exits with status zero, with no pull request and
// the queue label kept, the queue accepts for one issue before it blocks it.
const maxNoPRExits = 2

// noteNoPR runs after an agent exited with status zero. It counts the exit
// when the issue is still open, still carries the queue label and has no open
// pull request on its branch. The second such exit adds fix.blockLabel,
// comments why and runs fix.notify. Only the run's first issue is judged: a
// bundle's other issues have no branch of their own in this run, and the
// agent may have covered them in one pull request. When the issue or the
// pull requests cannot be read, nothing is counted: a count needs evidence.
func (r *queueRunner) noteNoPR(ctx context.Context, iss queuedIssue) {
	fix := r.cfg.Fix
	if r.dry || r.state == nil || fix == nil || r.env.issue == nil || r.env.prs == nil {
		return
	}
	k := iss.key()
	cur, err := r.env.issue(iss.Repo, iss.Issue.Number)
	if err != nil || cur == nil {
		r.logf("queue: %s: cannot read the issue to count the exit without a pull request: %v", k, err)
		return
	}
	prs, err := r.env.prs(iss.Repo)
	if err != nil {
		r.logf("queue: %s: cannot list pull requests to count the exit without a pull request: %v", k, err)
		return
	}
	prefix := issueBranchName(iss.Issue.Number, "")
	hasPR := false
	for _, pr := range prs {
		if strings.HasPrefix(pr.HeadRefName, prefix) {
			hasPR = true
		}
	}
	open := strings.EqualFold(cur.State, "open") || cur.State == ""
	if hasPR || !open || !hasLabel(cur, r.cfg.Label) {
		r.mu.Lock()
		delete(r.state.NoPR, k)
		r.mu.Unlock()
		r.saveState()
		return
	}
	r.mu.Lock()
	rec := r.state.NoPR[k]
	if rec == nil {
		rec = &noPRRecord{}
		r.state.NoPR[k] = rec
	}
	rec.Count++
	count := rec.Count
	r.mu.Unlock()
	r.saveState()
	if count < maxNoPRExits {
		r.logf("queue: %s: agent exited without a pull request (%d of %d)", k, count, maxNoPRExits)
		return
	}
	r.blockNoPR(ctx, iss, count)
}

func hasLabel(iss *ghx.Issue, label string) bool {
	for _, l := range iss.LabelNames() {
		if strings.EqualFold(l, label) {
			return true
		}
	}
	return false
}

// blockNoPR labels the issue, comments why and what to do, and notifies. A
// label that cannot be added parks the issue: it is not started again, and
// retryNoPRLabels tries only the label after wait.
func (r *queueRunner) blockNoPR(ctx context.Context, iss queuedIssue, count int) {
	fix := r.cfg.Fix
	k := iss.key()
	if r.env.addLabel == nil {
		r.logf("queue: %s: cannot add the %s label: no label seam", k, fix.BlockLabel)
		return
	}
	if err := r.env.addLabel(iss.Repo, iss.Issue.Number, fix.BlockLabel); err != nil {
		r.mu.Lock()
		if rec := r.state.NoPR[k]; rec != nil {
			rec.Unlabeled = true
		}
		r.labelRetry[k] = r.env.now().Add(r.cfg.Wait)
		r.mu.Unlock()
		r.saveState()
		r.logf("queue: %s: add label %s: %v\nfix: create the label %s in %s, or set fix.blockLabel to a label that exists; the issue is parked, trying the label again after %s",
			k, fix.BlockLabel, err, fix.BlockLabel, iss.Repo, r.cfg.Wait)
		return
	}
	r.mu.Lock()
	if rec := r.state.NoPR[k]; rec != nil {
		rec.Blocked = true
		rec.Unlabeled = false
	}
	r.mu.Unlock()
	r.saveState()
	reason := fmt.Sprintf("the agent exited %d times without opening a pull request", count)
	r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), "queue", decisionBlocked, reason)
	r.logf("queue: %s: %s; labelled %s", k, reason, fix.BlockLabel)
	if r.env.comment != nil {
		body := fmt.Sprintf("The queue started an agent for this issue %d times. Each time it exited with no error and opened no pull request, and the `%s` label stayed. The queue added `%s` and starts no more runs.\n\nWhat to do: read the agent's log for the last run and decide whether the issue is clear enough, or does the work another way. Then remove the `%s` label to let the queue start it again; that also resets the count.",
			count, r.cfg.Label, fix.BlockLabel, fix.BlockLabel)
		if err := r.env.comment(iss.Repo, iss.Issue.Number, body); err != nil {
			r.logf("queue: %s: comment: %v", k, err)
		}
	}
	if len(fix.Notify) == 0 {
		return
	}
	vars := map[string]string{"repo": iss.Repo, "number": strconv.Itoa(iss.Issue.Number), "pr": "", "reason": reason}
	if err := r.runBounded(ctx, expandArgv(fix.Notify, vars)); err != nil {
		r.logf("queue: %s notify: %v", k, err)
	}
}

// retryNoPRLabels adds the block label to each parked issue whose wait is
// over. It runs nothing else: the agent is not started again.
func (r *queueRunner) retryNoPRLabels(ctx context.Context) {
	if r.dry || r.state == nil || r.cfg.Fix == nil {
		return
	}
	now := r.env.now()
	r.mu.Lock()
	var due []string
	for k, rec := range r.state.NoPR {
		if rec.Unlabeled && !now.Before(r.labelRetry[k]) {
			due = append(due, k)
		}
	}
	counts := map[string]int{}
	for _, k := range due {
		counts[k] = r.state.NoPR[k].Count
	}
	r.mu.Unlock()
	for _, iss := range r.startedQueued() {
		if n, ok := counts[iss.key()]; ok {
			r.blockNoPR(ctx, iss, n)
		}
	}
}
