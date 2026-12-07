package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/mergehold"
)

// maxMergeRefusals is how many times GitHub may refuse the same head before
// the queue stops trying that pull request.
const maxMergeRefusals = 5

// maxMergeBackoff is the longest wait between refused merges. The wait
// starts at the queue's wait and doubles each refusal, and it does not
// grow past this.
const maxMergeBackoff = time.Hour

// land brings a green queue pull request in without a model run: one
// behind its base is updated by merging the base into it, and one up to
// date is merged with the repository's own method. Neither takes a slot or
// runs the gate. Each pull request gets at most one of them per listing, so
// a refusal is tried again on the next listing, not every tick. It reports
// a conflict on the update, which the caller sends to the fix path.
//
// Every queue merge goes through the update-and-wait path whatever the
// repository's branch protection requires: if the base moved past the head
// commit that checks ran on, the base is merged in and checks run again.
// At most one pull request per repository is merged per round. When
// serialize is configured, at most one open queue pull request touching a
// shared file lands at a time per repository, oldest first.
//
// While the latest finished CI run on the base branch is red, nothing
// lands and nothing is updated in that repository, except a pull request
// whose issue carries the fixes-main label.
//
// With manualMerge, a pull request that changes one of its paths, or whose
// changed files cannot all be listed, is never merged here.
//
// A draft is not landed, and neither is a pull request with no checks: no
// checks cannot tell a pull request without CI from one whose checks have
// not been listed yet.
func (r *queueRunner) land(ctx context.Context, iss queuedIssue, pr ghx.OpenPR, got prListing, mergedRepo map[string]bool) bool {
	if pr.IsDraft || len(pr.Checks) == 0 {
		return false
	}
	if why := r.landBlockReason(iss.Repo, pr); why != "" {
		return false
	}
	status := strings.ToUpper(pr.MergeStateStatus)
	switch status {
	case "", "UNKNOWN", "DRAFT", "DIRTY":
		return false
	}
	// Nothing in a repository merges or updates while its base is red,
	// unless the issue says its pull request fixes the base.
	if r.baseHold(iss.Repo, pr.BaseRefName) != "" && !r.mayLandOnRedBase(iss) {
		return false
	}
	key := landKey(iss.Repo, pr.Number)
	// A refused merge waits on its own clock. Skip the base check until
	// that wait is over: the pull request was up to date when the merge
	// was refused. A head GitHub now calls BEHIND is updated anyway.
	if status != "BEHIND" && !r.mayMerge(pr, key) {
		r.stopMerging(ctx, iss, pr)
		return false
	}
	if r.actedOnListing(key, got.at) {
		return false
	}
	// A pull request left to a person is said once and not merged. It is
	// still updated when it is behind its base.
	byItself := true
	if r.cfg.Manual != nil {
		if r.touchStop(iss) != "" {
			return false
		}
		byItself = r.mayMergeByItself(iss, pr, got.at)
		// With auto-merge on, an update could be what lets GitHub merge it;
		// stopAutoMerge turns that off first.
		if !byItself && pr.AutoMergeRequest != nil {
			r.markLanded(key, got.at)
			return false
		}
	}
	if byItself && r.cfg.Serialize != nil {
		waiting, err := r.waitSerialized(iss, pr, got)
		if err != nil {
			r.markLanded(key, got.at)
			r.logf("queue: %s PR #%d: %v; trying again on the next listing", iss.key(), pr.Number, err)
			return false
		}
		if waiting {
			return false
		}
	}
	// An update or a merge acts on the pull request: read the issue again
	// first.
	if r.touchStop(iss) != "" {
		return false
	}
	behind, err := r.isBehindBase(iss.Repo, pr, status)
	if err != nil {
		r.markLanded(key, got.at)
		r.logf("queue: check base of %s PR #%d: %v; trying again on the next listing", iss.key(), pr.Number, err)
		return false
	}
	if behind {
		r.markLanded(key, got.at)
		if !r.mayRetry(r.updateHolds, key, pr.HeadRefOid) {
			return false
		}
		return r.updatePR(iss, pr)
	}
	if !byItself {
		r.markLanded(key, got.at)
		return false
	}
	if mergedRepo[iss.Repo] {
		return false
	}
	if r.mergePR(ctx, iss, pr, got.at) {
		mergedRepo[iss.Repo] = true
		r.clearWaited(key)
	}
	return false
}

func landKey(repo string, pr int) string {
	return repo + "#" + strconv.Itoa(pr)
}

func (r *queueRunner) actedOnListing(key string, listed time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	last, acted := r.landed[key]
	return acted && !listed.After(last)
}

func (r *queueRunner) markLanded(key string, listed time.Time) {
	r.mu.Lock()
	r.landed[key] = listed
	r.mu.Unlock()
}

func (r *queueRunner) isBehindBase(repo string, pr ghx.OpenPR, status string) (bool, error) {
	if status == "BEHIND" {
		return true, nil
	}
	if r.env.behindBase == nil || pr.HeadRefOid == "" {
		return false, nil
	}
	return r.env.behindBase(repo, baseName(pr), pr.HeadRefOid)
}

// updatePR merges the base into a green pull request that is behind it.
// A failure other than a conflict keeps the listing and backs the pull
// request off with the merge backoff, logged once per step, so a failing
// update is not tried on every tick.
func (r *queueRunner) updatePR(iss queuedIssue, pr ghx.OpenPR) bool {
	k := iss.key()
	if r.dry {
		r.logf("dry-run: would update %s PR #%d: merge %s into it", k, pr.Number, baseName(pr))
		return false
	}
	if r.env.updateBranch == nil {
		return false
	}
	key := landKey(iss.Repo, pr.Number)
	err := r.env.updateBranch(iss.Repo, pr.Number)
	if err != nil && !errors.Is(err, ghx.ErrUpdateConflict) {
		wait := r.noteFailure(r.updateHolds, key, pr.HeadRefOid)
		r.logf("queue: update %s PR #%d: %v; trying again after %s", k, pr.Number, err, wait)
		return false
	}
	r.clearFailure(r.updateHolds, key)
	r.forgetListing(iss.Repo)
	if err != nil {
		r.logf("queue: update %s PR #%d: %s does not merge cleanly; fixing it as a conflict", k, pr.Number, baseName(pr))
		return true
	}
	r.logf("queue: updated %s PR #%d: merged %s into it", k, pr.Number, baseName(pr))
	return false
}

// retryHold is one pull request's failed reads or updates of one kind, for
// this process. A new head starts the count again.
type retryHold struct {
	head  string
	count int
	next  time.Time
}

// mayRetry reports whether the step that failed for key at head may be
// tried again now.
func (r *queueRunner) mayRetry(holds map[string]*retryHold, key, head string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := holds[key]
	if h == nil || h.head != head {
		return true
	}
	return !r.env.now().Before(h.next)
}

// noteFailure counts one failure of the step for key at head and returns
// how long it now waits: the queue's wait, doubling up to an hour, as a
// refused merge does.
func (r *queueRunner) noteFailure(holds map[string]*retryHold, key, head string) time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := holds[key]
	if h == nil || h.head != head {
		h = &retryHold{head: head}
		holds[key] = h
	}
	h.count++
	wait := mergeBackoff(r.cfg.Wait, h.count)
	h.next = r.env.now().Add(wait)
	return wait
}

func (r *queueRunner) clearFailure(holds map[string]*retryHold, key string) {
	r.mu.Lock()
	delete(holds, key)
	r.mu.Unlock()
}

// decisionManual is the decision log row for a pull request the queue
// leaves for a person to merge.
const decisionManual = "manual"

// mayMergeByItself reports whether the queue may merge pr: none of its
// changed files matches manualMerge. It fails closed: a list that cannot be
// read, or is not complete, is not a yes. A pull request it holds gets one
// comment that says why and who merges it.
func (r *queueRunner) mayMergeByItself(iss queuedIssue, pr ghx.OpenPR, listed time.Time) bool {
	if r.cfg.Manual == nil {
		return true
	}
	v, ok := r.manualVerdictFor(iss, pr, listed)
	if !ok {
		return false
	}
	if !v.Holds() {
		return true
	}
	r.sayManual(iss, pr, v)
	return false
}

// manualVerdictFor reads pr's changed files and matches them. A holding
// answer is kept for as long as the head and the base are the same, and
// one that holds nothing for the listing it was read for. ok is false when
// the files cannot be read; they are read again after a growing wait.
func (r *queueRunner) manualVerdictFor(iss queuedIssue, pr ghx.OpenPR, listed time.Time) (mergehold.Verdict, bool) {
	key := landKey(iss.Repo, pr.Number)
	r.mu.Lock()
	v, cached := r.manualSeen[key]
	r.mu.Unlock()
	if cached && v.Head == pr.HeadRefOid && v.Base == pr.BaseRefName && (v.Holds() || v.Listed.Equal(listed)) {
		return v, true
	}
	if r.env.changedFiles == nil {
		r.noteOnce(key+" manual", "missing", func() {
			r.logf("queue: %s PR #%d: cannot list changed files; not merging", iss.key(), pr.Number)
		})
		return mergehold.Verdict{}, false
	}
	if !r.mayRetry(r.manualReadHolds, key, pr.HeadRefOid) {
		return mergehold.Verdict{}, false
	}
	v = mergehold.Verdict{Head: pr.HeadRefOid, Base: pr.BaseRefName, Listed: listed}
	files, err := r.env.changedFiles(iss.Repo, pr.Number, pr.BaseRefName, pr.HeadRefOid)
	switch {
	case errors.Is(err, ghx.ErrFilesIncomplete):
		v.Incomplete = true
	case err != nil:
		wait := r.noteFailure(r.manualReadHolds, key, pr.HeadRefOid)
		r.logf("queue: %s PR #%d: list changed files: %v; not merging, reading again after %s", iss.key(), pr.Number, err, wait)
		return mergehold.Verdict{}, false
	}
	// An incomplete list still names what it does show.
	v.Files = r.cfg.Manual.Rule(iss.Repo).Matches(files)
	r.clearFailure(r.manualReadHolds, key)
	r.mu.Lock()
	r.manualSeen[key] = v
	r.mu.Unlock()
	return v, true
}

// heldForManual reports whether the queue already found that pr, at this
// head, waits for a person.
func (r *queueRunner) heldForManual(repo string, pr ghx.OpenPR) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.manualSeen[landKey(repo, pr.Number)]
	return ok && v.Head == pr.HeadRefOid && v.Base == pr.BaseRefName && v.Holds()
}

// manualHolds reports whether pr, whose listed files are files, waits for a
// person.
func (r *queueRunner) manualHolds(repo string, pr ghx.OpenPR, files []string) bool {
	if r.cfg.Manual == nil {
		return false
	}
	return r.heldForManual(repo, pr) || len(r.cfg.Manual.Rule(repo).Matches(files)) > 0
}

// sayManual comments on the pull request, once, which files hold it and who
// merges it. It comments again only for a file it has not named. It adds no
// label and starts nothing. A comment that fails is tried again after a
// growing wait.
func (r *queueRunner) sayManual(iss queuedIssue, pr ghx.OpenPR, v mergehold.Verdict) {
	key := landKey(iss.Repo, pr.Number)
	r.mu.Lock()
	said := r.state != nil && r.state.Manual[key] != nil && r.state.Manual[key].Covers(v)
	r.mu.Unlock()
	if said {
		return
	}
	who := r.cfg.Manual.Rule(iss.Repo).Who
	why := v.Why()
	if r.dry {
		r.noteOnce(key+" manual", pr.HeadRefOid, func() {
			r.logf("dry-run: would leave %s PR #%d for %s to merge: %s", iss.key(), pr.Number, who, why)
		})
		return
	}
	if r.env.comment == nil || r.state == nil {
		r.noteOnce(key+" manual", pr.HeadRefOid, func() {
			r.logf("queue: %s PR #%d: left for %s to merge: %s", iss.key(), pr.Number, who, why)
		})
		return
	}
	if !r.mayRetry(r.manualSayHolds, key, pr.HeadRefOid) {
		return
	}
	if err := r.env.comment(iss.Repo, pr.Number, mergehold.Comment(v, who)); err != nil {
		wait := r.noteFailure(r.manualSayHolds, key, pr.HeadRefOid)
		r.logf("queue: %s PR #%d: left for %s to merge; comment: %v; trying again after %s", iss.key(), pr.Number, who, err, wait)
		return
	}
	r.clearFailure(r.manualSayHolds, key)
	r.mu.Lock()
	rec := r.state.Manual[key]
	if rec == nil {
		rec = &mergehold.Record{}
		r.state.Manual[key] = rec
	}
	rec.Add(v)
	r.mu.Unlock()
	r.saveState()
	r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), "land", decisionManual, fmt.Sprintf("PR #%d waits for %s: %s", pr.Number, who, why))
	r.logf("queue: %s PR #%d: left for %s to merge: %s", iss.key(), pr.Number, who, why)
}

// stopAutoMerge turns GitHub's auto-merge off on a queue pull request the
// queue may not merge: left on, GitHub would merge it once its checks pass.
// A list of files that cannot be read counts as may not.
func (r *queueRunner) stopAutoMerge(iss queuedIssue, pr ghx.OpenPR, listed time.Time) {
	if r.cfg.Manual == nil || pr.AutoMergeRequest == nil || r.touchStop(iss) != "" {
		return
	}
	if r.mayMergeByItself(iss, pr, listed) {
		return
	}
	key := landKey(iss.Repo, pr.Number)
	if r.dry {
		r.noteOnce(key+" automerge", pr.HeadRefOid, func() {
			r.logf("dry-run: would turn auto-merge off on %s PR #%d", iss.key(), pr.Number)
		})
		return
	}
	if r.env.disableAutoMerge == nil || !r.mayRetry(r.autoMergeHolds, key, pr.HeadRefOid) {
		return
	}
	if err := r.env.disableAutoMerge(iss.Repo, pr.Number); err != nil {
		wait := r.noteFailure(r.autoMergeHolds, key, pr.HeadRefOid)
		r.logf("queue: %s PR #%d: turn auto-merge off: %v\nfix: turn it off on the pull request; trying again after %s", iss.key(), pr.Number, err, wait)
		return
	}
	r.clearFailure(r.autoMergeHolds, key)
	r.forgetListing(iss.Repo)
	r.logf("queue: %s PR #%d: turned auto-merge off", iss.key(), pr.Number)
}

// mergePR merges a green, up to date pull request with the repository's
// own method. A merge GitHub refuses is logged, never forced, and retried
// with a growing wait. It reports whether the pull request was merged (or
// would be merged in dry-run).
func (r *queueRunner) mergePR(ctx context.Context, iss queuedIssue, pr ghx.OpenPR, listed time.Time) bool {
	k := iss.key()
	if r.dry {
		r.logf("dry-run: would merge %s PR #%d", k, pr.Number)
		return true
	}
	if r.env.mergePR == nil || r.env.mergeMethod == nil {
		return false
	}
	key := landKey(iss.Repo, pr.Number)
	method, err := r.mergeMethodFor(iss.Repo, pr.BaseRefName)
	if err != nil {
		if !r.actedOnListing(key, listed) {
			r.markLanded(key, listed)
			r.logf("queue: merge %s PR #%d: %v; trying again on the next listing", k, pr.Number, err)
		}
		return false
	}
	if err := r.env.mergePR(iss.Repo, pr.Number, method, pr.HeadRefOid); err != nil {
		r.noteMergeRefusal(iss, pr, err)
		r.stopMerging(ctx, iss, pr)
		return false
	}
	r.forgetListing(iss.Repo)
	r.mu.Lock()
	delete(r.state.Fixes, k)
	delete(r.state.Merges, key)
	delete(r.state.Manual, key)
	delete(r.stalls, key)
	r.mu.Unlock()
	r.saveState()
	r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), "land", decisionLanded, fmt.Sprintf("PR #%d (%s)", pr.Number, method))
	r.logf("queue: merged %s PR #%d (%s)", k, pr.Number, method)
	if r.env.reap != nil {
		if err := r.env.reap(iss.Repo, iss.Issue.Number, pr.HeadRefOid); err != nil {
			r.logf("queue: reap workspace for %s: %v; reap it manually", k, err)
		}
	}
	return true
}

// mergeBackoff is the wait after refusal n (1 is the queue's wait, 2 is
// twice that) capped at maxMergeBackoff.
func mergeBackoff(base time.Duration, n int) time.Duration {
	if n < 1 || base <= 0 {
		return 0
	}
	d := base
	for i := 1; i < n; i++ {
		if d > maxMergeBackoff/2 {
			return maxMergeBackoff
		}
		d *= 2
	}
	if d > maxMergeBackoff {
		return maxMergeBackoff
	}
	return d
}

// mayMerge reports whether a refused merge may be tried now. A different
// head or a different check result clears the refusal. The state is saved
// when it is cleared, so a restart does not keep a count for a head that
// has already changed.
func (r *queueRunner) mayMerge(pr ghx.OpenPR, key string) bool {
	if r.state == nil {
		return true
	}
	fp := checksFingerprint(pr.Checks)
	r.mu.Lock()
	h := r.state.Merges[key]
	if h == nil {
		r.mu.Unlock()
		return true
	}
	if h.Head != pr.HeadRefOid || h.Checks != fp {
		delete(r.state.Merges, key)
		r.mu.Unlock()
		r.saveState()
		return true
	}
	if h.Stopped || r.env.now().Before(h.Next) {
		r.mu.Unlock()
		return false
	}
	r.mu.Unlock()
	return true
}

// noteMergeRefusal records one refusal of this head and logs it once for
// this step. The wait doubles each time, up to an hour.
func (r *queueRunner) noteMergeRefusal(iss queuedIssue, pr ghx.OpenPR, cause error) {
	if r.state == nil {
		r.logf("queue: merge %s PR #%d: %v", iss.key(), pr.Number, cause)
		return
	}
	key := landKey(iss.Repo, pr.Number)
	fp := checksFingerprint(pr.Checks)
	now := r.env.now()
	r.mu.Lock()
	if r.state.Merges == nil {
		r.state.Merges = map[string]*mergeHold{}
	}
	h := r.state.Merges[key]
	if h == nil || h.Head != pr.HeadRefOid || h.Checks != fp {
		h = &mergeHold{Issue: iss.key(), Head: pr.HeadRefOid, Checks: fp}
		r.state.Merges[key] = h
	} else if h.Issue == "" {
		h.Issue = iss.key()
	}
	if h.Stopped {
		r.mu.Unlock()
		return
	}
	h.Count++
	h.Reason = cause.Error()
	count := h.Count
	var wait time.Duration
	if count >= maxMergeRefusals {
		h.Stopped = true
		h.Next = now
	} else {
		wait = mergeBackoff(r.cfg.Wait, count)
		h.Next = now.Add(wait)
	}
	r.mu.Unlock()
	r.saveState()
	if count >= maxMergeRefusals {
		r.logf("queue: merge %s PR #%d: %s; refusal %d of %d, not trying again", iss.key(), pr.Number, cause, count, maxMergeRefusals)
		return
	}
	r.logf("queue: merge %s PR #%d: %s; refusal %d of %d, trying again after %s", iss.key(), pr.Number, cause, count, maxMergeRefusals, wait)
}

// stopMerging adds the block label and notifies once, after five refusals
// of the same head. It does not mark the fix record blocked: a new head
// clears the refusal and the merge is tried again. The label stays.
func (r *queueRunner) stopMerging(ctx context.Context, iss queuedIssue, pr ghx.OpenPR) {
	if r.state == nil || r.cfg.Fix == nil {
		return
	}
	key := landKey(iss.Repo, pr.Number)
	r.mu.Lock()
	h := r.state.Merges[key]
	if h == nil || !h.Stopped || h.Labeled {
		r.mu.Unlock()
		return
	}
	reason := h.Reason
	if now := r.env.now(); now.Before(r.labelRetry[iss.key()]) {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()
	fix := r.cfg.Fix
	if r.dry {
		r.logf("dry-run: would label %s#%d %s: merge refused %d times (%s)", iss.Repo, iss.Issue.Number, fix.BlockLabel, maxMergeRefusals, reason)
		return
	}
	if r.env.addLabel == nil {
		r.noteOnce(key+" label", "missing", func() {
			r.logf("queue: %s#%d: cannot add the %s label: no label seam", iss.Repo, iss.Issue.Number, fix.BlockLabel)
		})
		return
	}
	if err := r.env.addLabel(iss.Repo, iss.Issue.Number, fix.BlockLabel); err != nil {
		r.mu.Lock()
		r.labelRetry[iss.key()] = r.env.now().Add(r.cfg.Wait)
		r.mu.Unlock()
		r.logf("queue: %s#%d: add label %s: %v\nfix: create the label %s in %s, or set fix.blockLabel to a label that exists; trying again after %s",
			iss.Repo, iss.Issue.Number, fix.BlockLabel, err, fix.BlockLabel, iss.Repo, r.cfg.Wait)
		return
	}
	r.mu.Lock()
	if h := r.state.Merges[key]; h != nil {
		h.Labeled = true
	}
	r.mu.Unlock()
	r.saveState()
	r.logf("queue: %s#%d PR #%d: merge refused %d times (%s); labelled %s", iss.Repo, iss.Issue.Number, pr.Number, maxMergeRefusals, reason, fix.BlockLabel)
	if len(fix.Notify) == 0 {
		return
	}
	vars := map[string]string{"repo": iss.Repo, "number": strconv.Itoa(iss.Issue.Number), "pr": strconv.Itoa(pr.Number), "reason": reason}
	if err := r.runBounded(ctx, expandArgv(fix.Notify, vars)); err != nil {
		r.logf("queue: %s#%d notify: %v", iss.Repo, iss.Issue.Number, err)
	}
}

// checksFingerprint is the latest check results, so a new run or a new
// conclusion resets a merge refusal. The names are already sorted.
func checksFingerprint(checks []ghx.CheckRun) string {
	latest := latestChecks(checks)
	var b strings.Builder
	for _, c := range latest {
		fmt.Fprintf(&b, "%s %s %s %s %s\n", checkName(c), c.Status, c.Conclusion, c.State, c.StartedAt)
	}
	return b.String()
}

// ruleCacheTTL is how long required checks and merge methods stay cached
// before the queue re-reads them from GitHub.
const ruleCacheTTL = time.Hour

// checkRules is one base branch's required checks, cached for ruleCacheTTL.
type checkRules struct {
	names []string
	known bool
	at    time.Time
}

// cachedMergeMethod is one base branch's allowed merge method, cached for
// ruleCacheTTL.
type cachedMergeMethod struct {
	method string
	at     time.Time
}

// landBlockReason is why pr is not green enough to land. Empty means it is.
// Every latest check must have passed: success, or neutral or skipped for a
// check the base branch does not require. Required checks come from the
// base branch; when they cannot be read, every check is held to that rule
// and none is known to be required.
func (r *queueRunner) landBlockReason(repo string, pr ghx.OpenPR) string {
	names, known := r.requiredNames(repo, pr.BaseRefName)
	if ok, why := landableChecks(pr, names, known); !ok {
		return why
	}
	return ""
}

func (r *queueRunner) requiredNames(repo, branch string) ([]string, bool) {
	branch = strings.TrimSpace(branch)
	if branch == "" || r.env.requiredChecks == nil {
		return nil, false
	}
	key := repo + "\n" + branch
	now := r.env.now()
	r.mu.Lock()
	if got, ok := r.rules[key]; ok && now.Sub(got.at) < ruleCacheTTL {
		r.mu.Unlock()
		return got.names, got.known
	}
	r.mu.Unlock()
	names, known, err := r.env.requiredChecks(repo, branch)
	if err != nil {
		r.logf("queue: required checks on %s %s: %v; a non-success check is not green", repo, branch, err)
		names, known = nil, false
	}
	r.mu.Lock()
	r.rules[key] = checkRules{names: names, known: known, at: now}
	r.mu.Unlock()
	return names, known
}

// landableChecks reports whether the checks allow a merge. Every latest
// check must be complete and a success or skipped, or neutral when it is not
// required: a cancelled, stale, failed or unset check never passes, whether
// or not the base branch requires it. A skipped check passes even when
// required, as it does on GitHub (a path-filtered job). When known is true,
// every required name must also be present, and a neutral one must be a
// success: a missing required check does not pass. An empty required list that is known checks every
// check the same way.
func landableChecks(pr ghx.OpenPR, required []string, known bool) (bool, string) {
	latest := latestChecks(pr.Checks)
	isRequired := map[string]bool{}
	if known {
		for _, name := range required {
			isRequired[name] = true
		}
	}
	byName := map[string]ghx.CheckRun{}
	for _, c := range latest {
		name := checkName(c)
		byName[name] = c
		if checkPending(c) {
			return false, name + " is pending"
		}
		res := strings.ToUpper(checkResult(c))
		switch {
		case res == "SUCCESS", res == "SKIPPED":
		case res == "NEUTRAL" && !isRequired[name]:
		default:
			if res == "" {
				res = "UNSET"
			}
			return false, fmt.Sprintf("%s is %s", name, res)
		}
	}
	for _, name := range required {
		if !known {
			break
		}
		if _, ok := byName[name]; !ok {
			return false, name + " is missing"
		}
	}
	return true, ""
}

// mergeMethodFor reads the allowed merge method for repo and branch, cached
// for ruleCacheTTL.
func (r *queueRunner) mergeMethodFor(repo, branch string) (string, error) {
	branch = strings.TrimSpace(branch)
	key := repo + "\n" + branch
	now := r.env.now()
	r.mu.Lock()
	got, ok := r.mergeMethods[key]
	r.mu.Unlock()
	if ok && now.Sub(got.at) < ruleCacheTTL {
		return got.method, nil
	}
	m, err := r.env.mergeMethod(repo, branch)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	r.mergeMethods[key] = cachedMergeMethod{method: m, at: now}
	r.mu.Unlock()
	return m, nil
}

// mainFixLabel on an issue lets its pull request land while the base branch
// is red, so a fix for a broken main can recover it.
const mainFixLabel = "fixes-main"

// baseRunTTL is how long the runs of a base branch stay cached.
const baseRunTTL = time.Minute

// cachedBaseHold is one base branch's red reason, cached for baseRunTTL.
type cachedBaseHold struct {
	why string
	at  time.Time
}

// baseRedReason is why the base branch is red, or empty. Each workflow is
// judged by its latest finished run. A run still in progress or queued does
// not clear an earlier failure. A cancelled, skipped, neutral or stale run
// was superseded and is passed over for the run before it. A workflow with
// no finished run says nothing.
func baseRedReason(runs []ghx.BranchRun) string {
	sorted := append([]ghx.BranchRun(nil), runs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt > sorted[j].CreatedAt })
	seen := map[string]bool{}
	var red []string
	for _, run := range sorted {
		if seen[run.WorkflowName] || !strings.EqualFold(run.Status, "completed") {
			continue
		}
		switch strings.ToLower(run.Conclusion) {
		case "cancelled", "skipped", "neutral", "stale", "":
			continue
		case "success":
		default:
			red = append(red, fmt.Sprintf("%s run %d is %s", run.WorkflowName, run.ID, strings.ToLower(run.Conclusion)))
		}
		seen[run.WorkflowName] = true
	}
	sort.Strings(red)
	return strings.Join(red, "; ")
}

// baseHold is why nothing lands in repo now: its base branch is red, or its
// runs cannot be read. Empty means nothing is held. It logs the reason once
// per repo state and logs again when the state changes or the hold ends.
func (r *queueRunner) baseHold(repo, branch string) string {
	if r.env.baseRuns == nil {
		return ""
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return ""
	}
	key := repo + "\n" + branch
	now := r.env.now()
	r.mu.Lock()
	got, ok := r.baseHolds[key]
	r.mu.Unlock()
	if !ok || now.Sub(got.at) >= baseRunTTL {
		runs, err := r.env.baseRuns(repo, branch)
		why := ""
		if err != nil {
			why = fmt.Sprintf("cannot read the runs of %s: %v", branch, err)
		} else {
			why = baseRedReason(runs)
		}
		got = cachedBaseHold{why: why, at: now}
		r.mu.Lock()
		r.baseHolds[key] = got
		r.mu.Unlock()
	}
	if got.why == "" {
		r.mu.Lock()
		delete(r.noted, key+" base red")
		r.mu.Unlock()
		return ""
	}
	r.noteOnce(key+" base red", got.why, func() {
		r.logf("queue: %s: %s is red (%s); landing nothing there until it is green; a pull request whose issue has the %s label may land", repo, branch, got.why, mainFixLabel)
	})
	return got.why
}

// mayLandOnRedBase reports whether the issue carries the fixes-main label
// now. It reads the issue again; an issue that cannot be read does not ask.
func (r *queueRunner) mayLandOnRedBase(iss queuedIssue) bool {
	if r.env.issue == nil {
		return false
	}
	got, err := r.env.issue(iss.Repo, iss.Issue.Number)
	if err != nil || got == nil {
		return false
	}
	return hasLabel(got, mainFixLabel)
}
