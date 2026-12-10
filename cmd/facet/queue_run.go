package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bottega-cereghino/facet/internal/claudex"
	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/mergehold"
	"github.com/bottega-cereghino/facet/internal/workspace"
)

// queueEnv is the seams the loop needs. list and spawn are the only fakes a
// test has to supply: the agent and the gate are commands, run by runArgv.
type queueEnv struct {
	list func(repo, label string) ([]ghx.Issue, error)
	// prs lists a repository's open pull requests, with their checks. Nil
	// skips the open pull request check and finds nothing to fix.
	prs func(repo string) ([]ghx.OpenPR, error)
	// addLabel adds a label to an issue. The fix stage uses it to block an
	// issue that used up its tries.
	addLabel func(repo string, number int, label string) error
	// comment posts a comment on an issue. Nil posts none.
	comment func(repo string, number int, body string) error
	// draft turns a pull request into a draft. Nil leaves it open.
	draft func(repo string, number int) error
	// updateBranch, mergeMethod, mergePR, behindBase and prFiles land a
	// green queue pull request (fix.land) and serialize on shared files.
	// Nil skips that step.
	updateBranch func(repo string, number int) error
	mergeMethod  func(repo, branch string) (string, error)
	mergePR      func(repo string, number int, method, head string) error
	// reap removes the issue workspace after a queue pull request merges.
	// mergedHead is the head commit the pull request had when it merged.
	// Nil leaves reaping to the operator.
	reap func(repo string, number int, mergedHead string) error
	// cleanBuild drops rebuildable, git-ignored build output from a workspace
	// when its agent or fix run ends. Nil skips post-run cleanup.
	cleanBuild func(ws string) (workspace.BuildCleanResult, error)
	behindBase func(repo, base, head string) (bool, error)
	prFiles    func(repo string, number int) ([]string, error)
	// changedFiles is every path a pull request changes at head against
	// base, previous names included, or an error: ghx.ErrFilesIncomplete
	// when the whole list cannot be had. manualMerge reads it, and merges
	// nothing when it is nil.
	changedFiles func(repo string, number int, base, head string) ([]string, error)
	// disableAutoMerge turns GitHub's auto-merge off on a pull request.
	disableAutoMerge func(repo string, number int) error
	// compareFiles is the net diff from base to head, one entry per file.
	// The suppression check reads it. Nil when the caller has no compare,
	// which the check reports rather than treating as a clean diff.
	compareFiles func(repo, base, head string) ([]ghx.DiffFile, error)
	// requiredChecks lists the status checks the base branch requires.
	// known is false when the rules cannot be read. Nil uses that same
	// fallback: a non-success conclusion other than neutral or skipped
	// is not green.
	requiredChecks func(repo, branch string) (names []string, known bool, err error)
	// baseRuns lists the recent workflow runs on a base branch. The queue
	// lands nothing in a repository while the branch is red. Nil skips
	// that check.
	baseRuns func(repo, branch string) ([]ghx.BranchRun, error)
	// viewer is the login of the account the queue runs as. A pull request
	// is the queue's only when that account opened it. Nil means the
	// account cannot be read, and no pull request is the queue's.
	viewer func() (string, error)
	// issue reads one issue again before the queue fixes, updates or
	// merges its pull request. Nil means it cannot be read, and nothing is
	// touched.
	issue func(repo string, number int) (*ghx.Issue, error)
	spawn func(repo string, number int) (string, error)
	// route runs spawn's routing checks for a repository, without the
	// network. --dry-run and the census call it; nil skips it.
	route func(repo string) error
	// diskFree reports free bytes on the volume that holds path. Nil uses
	// diskFreeBytes. A test sets it so the floor does not depend on the machine.
	diskFree func(path string) (int64, error)
	// waitingCI counts the CI jobs of a repository that wait for a runner.
	// Nil skips the check; realQueueEnv sets it.
	waitingCI func(repo string) (int, error)
	// freeMemory reports free memory in bytes. Nil uses freeMemoryBytes. A
	// test sets it so the limit does not depend on the machine.
	freeMemory func() (int64, error)
	run        func(ctx context.Context, dir string, argv []string) error
	// pgidAlive reports whether any process in process group pgid is still
	// alive. Nil uses processGroupAlive.
	pgidAlive func(pgid int) bool
	// lanes runs the lanes command and returns its standard output. Nil
	// uses runLanes. A test sets it so the suite does not start a program.
	lanes func(ctx context.Context, argv []string) ([]byte, error)
	now   func() time.Time
	out   io.Writer
	// canonical gives a repository's current owner/name. Nil leaves the
	// configured names and the state keys as they are.
	canonical func(repo string) (string, error)
}

func realQueueEnv() queueEnv {
	return queueEnv{
		canonical: ghx.CLI{}.CanonicalRepo,
		list: func(repo, label string) ([]ghx.Issue, error) {
			return gh.OpenIssues(repo, label)
		},
		prs:      ghx.CLI{}.OpenPRs,
		addLabel: ghx.CLI{}.AddIssueLabel,
		comment: func(repo string, number int, body string) error {
			_, err := ghx.CLI{}.PostComment(repo, number, body)
			return err
		},
		draft:            ghx.CLI{}.MarkPRDraft,
		updateBranch:     ghx.CLI{}.UpdatePRBranch,
		mergeMethod:      ghx.CLI{}.MergeMethod,
		mergePR:          ghx.CLI{}.MergePR,
		reap:             reapQueueWorkspace,
		cleanBuild:       cleanQueueWorkspaceBuild,
		behindBase:       ghx.CLI{}.HeadBehindBase,
		prFiles:          ghx.CLI{}.PRFiles,
		changedFiles:     ghx.CLI{}.PRChangedFiles,
		disableAutoMerge: ghx.CLI{}.DisableAutoMerge,
		compareFiles:     ghx.CLI{}.CompareFiles,
		requiredChecks:   ghx.CLI{}.RequiredChecks,
		baseRuns:         ghx.CLI{}.BranchRuns,
		viewer:           ghx.CLI{}.Viewer,
		issue:            func(repo string, number int) (*ghx.Issue, error) { return gh.ViewIssue(repo, number) },
		spawn:            prepareWorkspace,
		route: func(repo string) error {
			_, _, err := spawnRoute(repo)
			return err
		},
		waitingCI: ghx.CLI{}.WaitingJobs,
		pgidAlive: processGroupAlive,
	}
}

func (e *queueEnv) fill() {
	if e.now == nil {
		e.now = time.Now
	}
	if e.out == nil {
		e.out = os.Stdout
	}
	if e.pgidAlive == nil {
		e.pgidAlive = processGroupAlive
	}
}

// processGroupAlive reports whether any process in process group pgid is
// still alive. EPERM means the group exists under another user.
func processGroupAlive(pgid int) bool {
	if pgid <= 0 {
		return false
	}
	err := syscall.Kill(-pgid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// runArgv starts argv[0] with the remaining arguments and waits for it.
// It does not use a shell. The issue title is substituted into the prompt
// before this is called, and a title is someone else's text: a shell would
// turn it into a command. An empty dir keeps the current working directory,
// which is what the gate wants; an agent is given its workspace.
//
// The command runs in a process group of its own. An agent, or something it
// starts, that signals its own group would otherwise stop the queue too:
// under launchd the queue then logged "stopping" after each agent and was
// restarted (#420). Stopping the queue still stops the command: the cancel
// sends SIGTERM to the whole group, and SIGKILL follows if it has not exited
// within queueStopGrace.
func runArgv(ctx context.Context, dir string, argv []string) error {
	return runArgvTracked(ctx, dir, argv, nil, nil)
}

// queueRunEnv is set in the environment of every agent run and fix run the
// queue starts. FACET_QUEUE_RUN lets a tool the agent starts tell it runs
// inside one: a watcher that would outlive the run ends with it instead. The
// pagers are cat because an agent may run its commands in a pseudo-terminal,
// where git or gh would open a pager that waits for a key nobody presses.
func queueRunEnv() []string {
	return []string{"FACET_QUEUE_RUN=1", "PAGER=cat", "GH_PAGER=cat", "GIT_PAGER=cat"}
}

// runArgvTracked is runArgv with env added to the queue's own environment,
// a later entry winning over an inherited one of the same name, and
// onStart called with the process ID once the command has started.
func runArgvTracked(ctx context.Context, dir string, argv, env []string, onStart func(pid int)) error {
	if len(argv) == 0 || argv[0] == "" {
		return fmt.Errorf("empty command\nfix: set the command in the queue config")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stoppedAt atomic.Int64
	cmd.Cancel = func() error {
		stoppedAt.Store(time.Now().UnixNano())
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
	cmd.WaitDelay = queueStopGrace
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	var saved chan struct{}
	if onStart != nil && cmd.Process != nil {
		pid := cmd.Process.Pid
		saved = make(chan struct{})
		go func() {
			defer close(saved)
			onStart(pid)
		}()
	}
	err := cmd.Wait()
	if at := stoppedAt.Load(); at != 0 {
		killGroupAfter(cmd.Process.Pid, time.Unix(0, at).Add(queueStopGrace))
	}
	if saved != nil {
		<-saved
	}
	return err
}

// killGroupAfter waits until the process group pgid has no process left or
// deadline has passed. If the group is still alive then, it sends SIGKILL to
// the whole group: WaitDelay kills the group leader only, and a child that
// ignores SIGTERM would survive it.
func killGroupAfter(pgid int, deadline time.Time) {
	for processGroupAlive(pgid) {
		if !time.Now().Before(deadline) {
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// runBounded is runCmd with queueCommandTimeout: for the gate, the fix gate,
// a cap pass and a notify command. The timeout stops only the command; ctx
// stays the queue's own, so a caller still tells a stop from a timeout.
func (r *queueRunner) runBounded(ctx context.Context, argv []string) error {
	cctx, cancel := context.WithTimeout(ctx, queueCommandTimeout)
	defer cancel()
	return r.runCmd(cctx, "", argv, nil)
}

func (r *queueRunner) runCmd(ctx context.Context, dir string, argv []string, onStart func(pid int)) error {
	if r.env.run != nil {
		return r.env.run(ctx, dir, argv)
	}
	return runArgvTracked(ctx, dir, argv, nil, onStart)
}

// runAgent starts an agent run or a fix run: runCmd, with queueRunEnv in
// its environment.
func (r *queueRunner) runAgent(ctx context.Context, dir string, argv []string, onStart func(pid int)) error {
	if r.env.run != nil {
		return r.env.run(ctx, dir, argv)
	}
	return runArgvTracked(ctx, dir, argv, queueRunEnv(), onStart)
}

// gateSkipExit is the gate's exit status for "not this run": a refusal about
// one repository or issue, such as a red pull request there. The queue
// defers that run for wait and moves on to the next. Any other non-zero
// status is about the whole queue, such as a spend cap, and the queue waits.
const gateSkipExit = 3

// gateSkipRepoExit is the gate's exit status for "not this repository": the
// queue defers every queued issue of the run's repository for wait, so the
// gate runs once per repository, not once per issue.
const gateSkipRepoExit = 4

// gateSkips reports that the gate exited with gateSkipExit.
func gateSkips(err error) bool {
	return gateExit(err) == gateSkipExit
}

// gateSkipsRepo reports that the gate exited with gateSkipRepoExit.
func gateSkipsRepo(err error) bool {
	return gateExit(err) == gateSkipRepoExit
}

// agentNotRunExit is the agent's exit status for "I ran nothing" (EX_TEMPFAIL:
// every lane busy, out of quota or capped). It is no failed try.
const agentNotRunExit = 75

// agentNotRun reports that the agent exited with agentNotRunExit.
func agentNotRun(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == agentNotRunExit
}

func gateExit(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 0
}

// queueStopGrace is how long a command has to exit after the queue stops
// it, before it is killed. A variable so a test can shorten it.
var queueStopGrace = 10 * time.Second

// queueCommandTimeout is how long the gate, the fix gate, a cap pass or a
// notify command may run before it is stopped. A hung one would otherwise
// block the queue for good while its heartbeat stays fresh. A variable so a
// test can shorten it.
var queueCommandTimeout = 10 * time.Minute

type queueRunner struct {
	cfg         queueConfig
	env         queueEnv
	mu          sync.Mutex
	inflight    map[string]bool
	running     int
	repoRunning map[string]int
	done        map[string]bool
	failTries   map[string]int
	retryAt     map[string]time.Time
	repoWait    map[string]time.Time
	wake        chan struct{}
	wg          sync.WaitGroup
	// round caches each repository's open pull requests for one tick, so
	// a round makes one listing call per repository.
	round map[string]prListing
	// The rest are the fix stage's; state is nil when the config has no
	// fix block. prCache keeps a listing for prListTTL. landed is the
	// listing each pull request was last updated or merged from, so one
	// listing lands it at most once. labelRetry holds a block label that
	// could not be added until wait has passed.
	state      *queueState
	fixing     map[string]bool
	fixRetry   map[string]time.Time
	labelRetry map[string]time.Time
	prCache    map[string]prListing
	landed     map[string]time.Time
	waited     map[string]string
	// updateHolds backs off a pull request whose update failed for a
	// reason other than a conflict, and forbidHolds one whose fix diff
	// could not be read.
	updateHolds map[string]*retryHold
	forbidHolds map[string]*retryHold
	// manualSeen is the last manualMerge answer per repo#number.
	// manualReadHolds, manualSayHolds and autoMergeHolds back off a failed
	// read of the changed files, a failed comment and a failed turning off
	// of auto-merge.
	manualSeen      map[string]mergehold.Verdict
	manualReadHolds map[string]*retryHold
	manualSayHolds  map[string]*retryHold
	autoMergeHolds  map[string]*retryHold
	// viewer is the account the queue runs as, once read. issueRound is
	// this round's reading of a started issue: why its pull request is
	// left alone, or "" when it may be touched.
	viewer     string
	issueRound map[string]string
	// ignored is the queue-run pull requests the ownership check turns
	// away, keyed by repo#number, for the heartbeat.
	ignored map[string]ignoredPR
	// noted remembers a line already logged for a key, so a refusal is
	// logged once per head rather than once per tick.
	noted map[string]string
	// stalls is the clock of each queue pull request that is not landing,
	// keyed by repo#number, guarded by mu.
	stalls       map[string]*stallWatch
	mergeMethods map[string]cachedMergeMethod
	// rules caches the required checks of a base branch for ruleCacheTTL.
	// A ruleset does not change between ticks, and reading it every tick
	// would spend the shared GitHub limit.
	rules map[string]checkRules
	// baseHolds caches the red reason of a base branch for baseRunTTL.
	baseHolds map[string]cachedBaseHold
	// dry is set by --dry-run: no label is added and no state is written.
	dry bool
	// capSeen and capPass are this round's passes results, one per
	// repository. cappedLog is the cap line already printed for an issue,
	// so a skip is logged once until the window changes.
	capSeen   map[string]bool
	capPass   map[string]bool
	cappedLog map[string]string
	// lastHeld is the hold file path last recorded in the decision log, so
	// held/released is emitted once per change rather than once per poll.
	lastHeld string
	// diskSeen is set after the first disk check. diskHeld is whether that
	// check was refusing, so the log and the decision line happen once per
	// change rather than once per tick.
	diskSeen bool
	// limit is the number of runs the last tick allowed (slots); limitSet
	// says a tick chose one.
	limit    int
	limitSet bool
	diskHeld bool
	// ciWaitLine is the CI backlog line last logged; empty when clear.
	ciWaitLine string
	decisionMu sync.Mutex
	// lastSkip is the reason of the last skip row written for each issue
	// (repo#number), so a skip is logged once per change of reason. Any other
	// row for the issue clears it, so a skip after a run writes again. It is
	// guarded by decisionMu and empty after a restart.
	lastSkip map[string]string
	// rooms is this tick's lanes answer. Nil means every lane is open. The
	// map is not mutated after refreshRooms returns.
	rooms map[string]string
	// pickRooms is rooms plus a "no" for each model lane at its max, as of
	// the last pick. The run that pick starts resolves its lane from it, so
	// the choice made at the pick is the one the run keeps. noLane is set
	// when the last pick found every model lane closed or full.
	pickRooms map[string]string
	noLane    bool
	// idleTotal and idleReasons are the last pick's listed issues and why
	// each could not start, for the idle log line.
	idleTotal   int
	idleReasons map[string]int
	// active, lastError and heartbeatMu back the heartbeat file.
	active      map[string]heartbeatRun
	lastError   string
	heartbeatMu sync.Mutex
	// listWaitUntil is the end of a GitHub rate-limit pause: no issue listing
	// call is made before it. listFailSince is when each repository began
	// failing to list. Both are guarded by mu.
	listWaitUntil time.Time
	listFailSince map[string]time.Time
	// censusLogged is when the last census.jsonl row was written, guarded
	// by mu.
	censusLogged time.Time
	// censusDiskLow is set while the census is written on a tick the disk
	// floor stopped, so a startable issue is given the disk as its reason.
	censusDiskLow bool
}

// newQueueRunner builds a runner and reads the state file when the config
// has a fix block or a cap. Both record the issues the queue started.
func newQueueRunner(cfg queueConfig, env queueEnv, dry bool) (*queueRunner, error) {
	env.fill()
	r := &queueRunner{
		cfg:             cfg,
		env:             env,
		inflight:        map[string]bool{},
		repoRunning:     map[string]int{},
		done:            map[string]bool{},
		failTries:       map[string]int{},
		retryAt:         map[string]time.Time{},
		repoWait:        map[string]time.Time{},
		wake:            make(chan struct{}, 1),
		round:           map[string]prListing{},
		fixing:          map[string]bool{},
		fixRetry:        map[string]time.Time{},
		labelRetry:      map[string]time.Time{},
		prCache:         map[string]prListing{},
		landed:          map[string]time.Time{},
		updateHolds:     map[string]*retryHold{},
		forbidHolds:     map[string]*retryHold{},
		manualSeen:      map[string]mergehold.Verdict{},
		manualReadHolds: map[string]*retryHold{},
		manualSayHolds:  map[string]*retryHold{},
		autoMergeHolds:  map[string]*retryHold{},
		issueRound:      map[string]string{},
		ignored:         map[string]ignoredPR{},
		waited:          map[string]string{},
		noted:           map[string]string{},
		stalls:          map[string]*stallWatch{},
		mergeMethods:    map[string]cachedMergeMethod{},
		rules:           map[string]checkRules{},
		baseHolds:       map[string]cachedBaseHold{},
		active:          map[string]heartbeatRun{},
		listFailSince:   map[string]time.Time{},
		dry:             dry,
	}
	if !dry && cfg.Decisions != "" {
		r.lastHeld = lastHoldPath(cfg.Decisions)
	}
	if cfg.State != "" {
		st, err := loadQueueState(cfg.State)
		if err != nil {
			return nil, err
		}
		r.state = st
		r.stalls = st.Stalls
		if cfg.roundRobin() && st.LaneCursor != "" {
			cfg.restoreLaneCursor(st.LaneCursor)
		}
		now := env.now()
		for k, at := range st.Done {
			if !now.Before(at.Add(startedKeep)) {
				delete(st.Done, k)
				continue
			}
			r.done[k] = true
		}
	}
	return r, nil
}

func runQueue(ctx context.Context, cfg queueConfig, env queueEnv) error {
	if cfg.State != "" {
		release, err := lockQueueState(cfg.State)
		if err != nil {
			return err
		}
		defer release()
	}
	return runQueueLocked(ctx, cfg, env)
}

func runQueueLocked(ctx context.Context, cfg queueConfig, env queueEnv) error {
	cfg, notes, err := canonicalizeQueueStart(cfg, env)
	if err != nil {
		return err
	}
	r, err := newQueueRunner(cfg, env, false)
	if err != nil {
		return err
	}
	for _, n := range notes {
		r.logf("%s", n)
	}
	if cfg.Priorities != "" {
		r.logf("queue: up to %d agent(s), at most %d per repository, label %s, projects from %s", cfg.Max, cfg.PerRepo, cfg.Label, cfg.Priorities)
	} else {
		r.logf("queue: up to %d agent(s), at most %d per repository, label %s, order p1 then p2 then p3 then oldest", cfg.Max, cfg.PerRepo, cfg.Label)
	}
	err = r.loop(ctx)
	r.wg.Wait()
	return err
}

func (r *queueRunner) loop(ctx context.Context) error {
	for {
		stop, err := r.tick(ctx)
		if err != nil || stop {
			return err
		}
	}
}

// tick starts at most one agent, or waits. stop means the queue should exit.
func (r *queueRunner) tick(ctx context.Context) (bool, error) {
	if next, err := r.nextStep(ctx); next != queueGoesOn {
		if next == queueWaits {
			r.pause(ctx)
			return false, nil
		}
		return true, err
	}
	r.writeHeartbeat()
	// Once per tick, before the new-work gate. Landing and a fix whose
	// workspace is already on disk still run: they add no workspace.
	disk := r.noteDisk()
	r.mu.Lock()
	r.round = map[string]prListing{}
	r.issueRound = map[string]string{}
	r.mu.Unlock()
	r.resetCapRound()
	// The fix stage looks even when every slot is taken: landing a green
	// pull request takes no slot. Red first: the queue's own broken pull
	// request before new work.
	r.retryNoPRLabels(ctx)
	jobs := r.scanQueuePRs(ctx)
	r.chooseSlots(ctx)
	if r.full() {
		r.pause(ctx)
		return false, nil
	}
	if job := r.nextFix(jobs, disk); job != nil {
		return r.tryFix(ctx, job)
	}
	if disk.block {
		r.writeDiskCensus()
		r.writeHeartbeat()
		r.pause(ctx)
		return false, nil
	}
	if ci := r.noteCIWait(); ci.block {
		r.writeHeartbeat()
		r.pause(ctx)
		return false, nil
	}
	r.refreshRooms(ctx)
	if ctx.Err() != nil {
		r.logf("queue: stopping")
		return true, nil
	}
	if until := r.listingPausedUntil(); !until.IsZero() {
		r.writeHeartbeat()
		r.logf("queue: GitHub rate limit; listing issues is paused until %s", until.Format(time.RFC3339))
		r.pause(ctx)
		return false, nil
	}
	run, err := r.candidate(ctx)
	if err != nil {
		if ctx.Err() != nil {
			r.logf("queue: stopping")
			return true, nil
		}
		r.setLastError(err.Error())
		r.writeHeartbeat()
		r.logf("queue: %s", err.Error())
		r.pause(ctx)
		return false, nil
	}
	r.setLastError(r.staleListError())
	if len(run) == 0 {
		r.writeHeartbeat()
		if r.noLane {
			r.logf("queue: no model lane has room; waiting %s", r.cfg.Wait)
		} else {
			r.logIdle()
		}
		r.pause(ctx)
		return false, nil
	}
	// Effort is resolved before the gate. A disagreement is not an issue to
	// start, and the gate would otherwise judge a run that never begins.
	effort, err := r.cfg.effortFor(run[0].Issue.LabelNames())
	if err != nil {
		r.setLastError(err.Error())
		r.writeHeartbeat()
		r.logf("queue: %s#%d: %v", run[0].Repo, run[0].Issue.Number, err)
		r.recordDecision(run[0].Repo, strconv.Itoa(run[0].Issue.Number), r.laneFor(run[0]), "skip", firstErrorLine(err.Error()))
		r.deferAll(run, r.deferRetry)
		r.pause(ctx)
		return false, nil
	}
	if err := r.gate(ctx, run, effort); err != nil {
		if ctx.Err() != nil {
			r.logf("queue: stopping")
			return true, nil
		}
		if gateSkipsRepo(err) {
			r.logf("queue: %s#%d gate skips the repository: %s; trying the next run, %s again after %s", run[0].Repo, run[0].Issue.Number, err.Error(), run[0].Repo, r.cfg.Wait)
			r.deferRepo(run[0].Repo)
			r.deferAll(run, r.deferRetry)
			return false, nil
		}
		if gateSkips(err) {
			r.logf("queue: %s#%d gate skips it: %s; trying the next run, this one again after %s", run[0].Repo, run[0].Issue.Number, err.Error(), r.cfg.Wait)
			r.deferGateSkipped(run, err)
			return false, nil
		}
		r.setLastError(err.Error())
		r.writeHeartbeat()
		r.logf("queue: %s#%d gate: %s; waiting %s", run[0].Repo, run[0].Issue.Number, err.Error(), r.cfg.Wait)
		r.pause(ctx)
		return false, nil
	}
	if next, err := r.nextStep(ctx); next != queueGoesOn {
		// A hold that appeared during the gate is waited out by the next tick.
		return next == queueStops, err
	}
	r.start(ctx, run, r.pickRooms)
	return false, nil
}

// queueStep is what a tick may do after looking at the context and the hold
// files.
type queueStep int

const (
	// queueGoesOn: nothing stops the queue.
	queueGoesOn queueStep = iota
	// queueWaits: start nothing, stay in the loop and look again.
	queueWaits
	// queueStops: leave the loop.
	queueStops
)

// nextStep reports what the queue may do now. A hold, or a hold file it
// cannot look at, stops the queue only once no run is going: leaving the
// loop waits for every run, and while it waits there is no heartbeat and a
// removed hold is not seen.
func (r *queueRunner) nextStep(ctx context.Context) (queueStep, error) {
	if ctx.Err() != nil {
		r.logf("queue: stopping")
		return queueStops, nil
	}
	held, err := holdFile(r.cfg.Hold)
	if err != nil {
		r.setLastError(err.Error())
		r.writeHeartbeat()
		if r.runsGoing() > 0 {
			r.logf("queue: %v; starting nothing while runs are going", err)
			return queueWaits, nil
		}
		return queueStops, err
	}
	r.recordHold(held)
	if held == "" {
		return queueGoesOn, nil
	}
	r.writeHeartbeat()
	if n := r.runsGoing(); n > 0 {
		r.logf("queue: hold file %s exists; starting nothing while %d run(s) finish", held, n)
		return queueWaits, nil
	}
	r.logf("queue: hold file %s exists; starting nothing", held)
	return queueStops, nil
}

// runsGoing is how many agent runs and fix runs have not ended.
func (r *queueRunner) runsGoing() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// holdFile returns the first of paths that exists, or "" when none does.
func holdFile(paths []string) (string, error) {
	for _, path := range paths {
		_, err := os.Stat(path)
		if err == nil {
			return path, nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("hold file %s: %w\nfix: the queue stops when it cannot tell whether the hold file exists", path, err)
		}
	}
	return "", nil
}

// full reports that max agents are already running. inflight counts issues,
// and one run can hold several, so the cap is the number of runs.
func (r *queueRunner) full() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running >= r.slotLimit()
}

// candidate returns the issues one run takes, or none when no queued issue
// is free to start. The priority file is read here, so an edit applies to
// the next pick.
//
// An issue with an open pull request from its branch is not started: its
// agent opened the pull request and exited, and the label stays until the
// merge. This process may not remember handing it out, after a restart
// (#421). Such an issue counts as not free, like one already running.
func (r *queueRunner) candidate(ctx context.Context) (run []queuedIssue, err error) {
	issues, err := r.collect()
	if err != nil {
		return nil, err
	}
	projects, err := r.projectOrder()
	if err != nil {
		return nil, err
	}
	r.releaseUnblocked(issues)
	ranked := orderQueued(issues, projects)
	r.recordBlockedSkips(ranked)
	r.recordAuthorSkips(ranked)
	skip := map[string]bool{}
	// The census is written after the pick, from what the pick read.
	defer func() {
		r.noteIdleSkips(ranked, skip)
		r.writeCensus(ranked, skip, projects)
	}()
	for {
		if err := r.skipCapped(ctx, ranked, skip); err != nil {
			return nil, err
		}
		r.mu.Lock()
		now := r.env.now()
		rooms := r.cfg.roomsWithCapacity(r.rooms, r.runningByAgent())
		r.pickRooms = rooms
		r.noLane = false
		if r.cfg.hasLanes() {
			if _, ok := r.cfg.openLane(rooms); !ok {
				r.noLane = true
				r.mu.Unlock()
				return nil, nil
			}
		}
		run := bundleFor(r.cfg, ranked, func(iss queuedIssue) bool {
			return skip[iss.key()] || r.blocked(iss, now)
		}, rooms)
		r.mu.Unlock()
		if len(run) == 0 {
			return nil, nil
		}
		hit, err := r.withOpenPR(run)
		if err != nil {
			return nil, err
		}
		if len(hit) == 0 {
			return run, nil
		}
		for _, iss := range hit {
			skip[iss.key()] = true
			pr, _ := r.openPRFor(iss)
			why := "open pull request from " + pr.HeadRefName
			if pr.Number != 0 {
				why = fmt.Sprintf("open pull request #%d from %s", pr.Number, pr.HeadRefName)
			}
			r.noteOnce(iss.key()+" openpr", why, func() {
				r.logf("queue: %s#%d has an open pull request from %s; not starting it again", iss.Repo, iss.Issue.Number, pr.HeadRefName)
			})
			r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), r.laneFor(iss), "skip", why)
		}
	}
}

// noteIdleSkips records how many issues the pick listed and the reason each
// one could not start.
func (r *queueRunner) noteIdleSkips(ranked []queuedIssue, skipped map[string]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.env.now()
	r.idleTotal = len(ranked)
	r.idleReasons = map[string]int{}
	for _, iss := range ranked {
		r.idleReasons[r.censusReason(iss, now, skipped)]++
	}
}

// logIdle says why a pick started nothing: no issue listed, or every listed
// issue skipped, with a sorted count per reason.
func (r *queueRunner) logIdle() {
	r.mu.Lock()
	total := r.idleTotal
	parts := make([]string, 0, len(r.idleReasons))
	for why, n := range r.idleReasons {
		parts = append(parts, fmt.Sprintf("%d %s", n, why))
	}
	r.mu.Unlock()
	if total == 0 {
		r.logf("queue: no open issue labelled %s to start; waiting %s", r.cfg.Label, r.cfg.Wait)
		return
	}
	sort.Slice(parts, func(i, j int) bool {
		ni, _ := strconv.Atoi(strings.Fields(parts[i])[0])
		nj, _ := strconv.Atoi(strings.Fields(parts[j])[0])
		if ni != nj {
			return ni > nj
		}
		return parts[i] < parts[j]
	})
	r.logf("queue: 0 of %d open issue(s) labelled %s can start (%s); waiting %s", total, r.cfg.Label, strings.Join(parts, ", "), r.cfg.Wait)
}

func (r *queueRunner) recordBlockedSkips(ranked []queuedIssue) {
	if r.dry || r.cfg.Decisions == "" {
		return
	}
	type skipEntry struct {
		iss queuedIssue
		why string
	}
	r.mu.Lock()
	var skipped []skipEntry
	for _, iss := range ranked {
		k := iss.key()
		if r.inflight[k] {
			continue
		}
		if r.done[k] {
			skipped = append(skipped, skipEntry{iss: iss, why: "already started in this process (mark kept in the state file for up to 24 h)"})
			continue
		}
		if pgid, alive := r.activeAgentAliveLocked(k); alive {
			skipped = append(skipped, skipEntry{iss: iss, why: fmt.Sprintf("agent still running (pgid %d)", pgid)})
			continue
		}
		if r.cfg.PerRepo > 0 && r.repoRunning[iss.Repo] >= r.cfg.PerRepo {
			skipped = append(skipped, skipEntry{
				iss: iss,
				why: fmt.Sprintf("per-repo cap (%d/%d running)", r.repoRunning[iss.Repo], r.cfg.PerRepo),
			})
		}
	}
	r.mu.Unlock()
	for _, s := range skipped {
		r.recordDecision(s.iss.Repo, strconv.Itoa(s.iss.Issue.Number), r.laneFor(s.iss), "skip", s.why)
	}
}

// withOpenPR returns the issues of run whose branch has an open pull
// request. The listing is the round's, shared with the fix stage. A
// listing that fails fails the pick: starting while it is unknown could run
// an issue twice.
func (r *queueRunner) withOpenPR(run []queuedIssue) ([]queuedIssue, error) {
	if r.env.prs == nil {
		return nil, nil
	}
	var hit []queuedIssue
	for _, iss := range run {
		_, ok, err := r.openPRForErr(iss)
		if err != nil {
			return nil, fmt.Errorf("list open pull requests in %s: %w\nfix: the queue will not start an issue while it cannot tell whether a pull request is open for it", iss.Repo, err)
		}
		if ok {
			hit = append(hit, iss)
		}
	}
	return hit, nil
}

func (r *queueRunner) openPRFor(iss queuedIssue) (ghx.OpenPR, bool) {
	pr, ok, _ := r.openPRForErr(iss)
	return pr, ok
}

// openPRForErr is the open pull request from iss's branch, as spawn names
// it (feature/<number>-<slug>).
func (r *queueRunner) openPRForErr(iss queuedIssue) (ghx.OpenPR, bool, error) {
	prs, err := r.listPRs(iss.Repo)
	if err != nil {
		return ghx.OpenPR{}, false, err
	}
	if pr, ok := branchPR(iss, prs); ok {
		return pr, true, nil
	}
	return r.bundlePR(iss, prs)
}

// bundlePR is the queue's open pull request whose description closes iss.
// A bundle's other issues have no branch of their own: the first issue's
// pull request closes them all. A person's pull request does not count.
func (r *queueRunner) bundlePR(iss queuedIssue, prs []ghx.OpenPR) (ghx.OpenPR, bool, error) {
	re := closesIssue(iss.Issue.Number)
	for _, pr := range prs {
		if !re.MatchString(pr.Body) {
			continue
		}
		why, err := r.ownershipFailure(pr)
		if err != nil {
			return ghx.OpenPR{}, false, err
		}
		if why == "" {
			return pr, true, nil
		}
	}
	return ghx.OpenPR{}, false, nil
}

// closesIssue matches a closing keyword followed by #n and not by a longer
// number.
func closesIssue(n int) *regexp.Regexp {
	return regexp.MustCompile(`(?im)(?:^|[^a-z])(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?):?\s+#` + strconv.Itoa(n) + `(?:[^0-9]|$)`)
}

func (r *queueRunner) projectOrder() ([]string, error) {
	if r.cfg.Priorities == "" {
		return nil, nil
	}
	return readPriorities(r.cfg.Priorities)
}

// listFailureAfter is how long a repository may fail to list before the
// heartbeat's last_error says so.
const listFailureAfter = time.Hour

// collect asks every repository. A repository that cannot be listed is logged
// and skipped for this tick, and the others are still ranked: one repository's
// failure (a 24 Nov rate limit stopped every tick, 95 times) must not stop
// work in the rest. The cost is a stated guarantee: the queue may start a
// newer issue while an older one in the unlisted repository waits. The log
// names the repository left unseen. When every repository fails, or the
// repository list is empty of answers, collect returns an error. A rate-limit
// answer pauses all listing until its reset (see pauseListing).
func (r *queueRunner) collect() ([]queuedIssue, error) {
	if until := r.listingPausedUntil(); !until.IsZero() {
		return nil, fmt.Errorf("listing issues is paused until %s: GitHub rate limit\nfix: wait; the queue lists again after that time", until.Format(time.RFC3339))
	}
	var (
		all    []queuedIssue
		errs   []error
		listed int
	)
	for _, repo := range r.cfg.Repos {
		got, err := r.env.list(repo, r.cfg.Label)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", repo, err))
			r.noteListFailure(repo)
			var rl *ghx.RateLimitError
			if errors.As(err, &rl) {
				// The budget is shared: the repositories after this one would
				// fail the same way.
				r.pauseListing(rl.Reset)
				break
			}
			r.logf("queue: %s cannot be listed this tick, so its issues are unseen: %s", repo, firstErrorLine(err.Error()))
			continue
		}
		listed++
		r.noteListed(repo)
		if len(got) == ghx.OpenIssueLimit {
			r.logf("queue: %s returned %d open issues labelled %s, the cap, so any beyond it are unseen", repo, len(got), r.cfg.Label)
		}
		for _, iss := range got {
			if !iss.IsOpen() {
				continue
			}
			all = append(all, queuedIssue{Repo: repo, Issue: iss})
		}
	}
	if len(errs) > 0 && listed == 0 {
		return nil, fmt.Errorf("list issues: %w\nfix: the queue will not start while no repository can be listed", errors.Join(errs...))
	}
	return all, nil
}

// noteListFailure records the first failure of repo in a row.
func (r *queueRunner) noteListFailure(repo string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.listFailSince[repo]; !ok {
		r.listFailSince[repo] = r.env.now()
	}
}

func (r *queueRunner) noteListed(repo string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.listFailSince, repo)
}

// staleListError names the repositories that have failed to list for an hour
// or more, for last_error. It is empty when there are none.
func (r *queueRunner) staleListError() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.env.now()
	var stale []string
	for repo, since := range r.listFailSince {
		if now.Sub(since) >= listFailureAfter {
			stale = append(stale, repo)
		}
	}
	if len(stale) == 0 {
		return ""
	}
	sort.Strings(stale)
	return fmt.Sprintf("cannot list issues in %s for over %s\nfix: read the queue log for the reason", strings.Join(stale, ", "), listFailureAfter)
}

// pauseListing makes no GitHub listing call before until, and logs it.
func (r *queueRunner) pauseListing(until time.Time) {
	r.mu.Lock()
	if until.After(r.listWaitUntil) {
		r.listWaitUntil = until
	}
	until = r.listWaitUntil
	r.mu.Unlock()
	r.logf("queue: GitHub rate limit reached; listing issues is paused until %s", until.Format(time.RFC3339))
}

// listingPausedUntil is the end of a rate-limit pause, or the zero time when
// listing is not paused.
func (r *queueRunner) listingPausedUntil() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.env.now().Before(r.listWaitUntil) {
		return r.listWaitUntil
	}
	return time.Time{}
}

// blocked reads the runner maps, and drops a done mark that has outlived
// startedKeep, as newQueueRunner does at start. The caller holds r.mu.
func (r *queueRunner) blocked(iss queuedIssue, now time.Time) bool {
	k := iss.key()
	if r.done[k] && r.state != nil {
		if at, ok := r.state.Done[k]; ok && !now.Before(at.Add(startedKeep)) {
			delete(r.done, k)
			delete(r.state.Done, k)
		}
		// A done mark with no started record is an orphan: nothing else
		// clears it before startedKeep. withOpenPR still guards a pull request
		// that is open (#691).
		if _, started := r.state.Started[k]; !started && !r.inflight[k] {
			delete(r.done, k)
			delete(r.state.Done, k)
		}
	}
	if r.authorWhy(iss) != "" {
		return true
	}
	if r.done[k] || r.inflight[k] {
		return true
	}
	if _, alive := r.activeAgentAliveLocked(k); alive {
		return true
	}
	if r.repoRunning[iss.Repo] >= r.cfg.PerRepo {
		return true
	}
	if until, ok := r.repoWait[iss.Repo]; ok && now.Before(until) {
		return true
	}
	// GitHub's listing for the queue label still returns an issue that also
	// carries the block label.
	if r.cfg.Fix != nil && r.cfg.Fix.BlockLabel != "" && hasLabelFold(iss.Issue.LabelNames(), r.cfg.Fix.BlockLabel) {
		return true
	}
	// A full no-PR count whose label could not be added: parked.
	if r.state != nil {
		if n := r.state.NoPR[k]; n != nil && n.Unlabeled {
			return true
		}
	}
	until, ok := r.retryAt[k]
	return ok && now.Before(until)
}

// activeAgentAliveLocked reports whether an agent started before a crash is
// still alive in its own process group. The caller holds r.mu.
func (r *queueRunner) activeAgentAliveLocked(k string) (int, bool) {
	if r.state == nil {
		return 0, false
	}
	pgid := r.state.Active[k]
	if pgid <= 0 {
		return 0, false
	}
	// An entry with no start time, or past activeKeep, is a process group
	// ID that may belong to another process by now.
	at, stamped := r.state.ActiveAt[k]
	if stamped && r.env.now().Before(at.Add(activeKeep)) && r.env.pgidAlive(pgid) {
		return pgid, true
	}
	delete(r.state.Active, k)
	delete(r.state.ActiveAt, k)
	return 0, false
}

func (r *queueRunner) recordActive(run []queuedIssue, pgid int) {
	if r.state == nil || pgid <= 0 {
		return
	}
	r.mu.Lock()
	if r.state.Active == nil {
		r.state.Active = map[string]int{}
	}
	if r.state.ActiveAt == nil {
		r.state.ActiveAt = map[string]time.Time{}
	}
	now := r.env.now()
	for _, iss := range run {
		r.state.Active[iss.key()] = pgid
		r.state.ActiveAt[iss.key()] = now
	}
	r.mu.Unlock()
	r.saveState()
}

func (r *queueRunner) clearActive(run []queuedIssue) {
	if r.state == nil {
		return
	}
	r.mu.Lock()
	changed := false
	for _, iss := range run {
		if _, ok := r.state.Active[iss.key()]; ok {
			delete(r.state.Active, iss.key())
			delete(r.state.ActiveAt, iss.key())
			changed = true
		}
	}
	r.mu.Unlock()
	if changed {
		r.saveState()
	}
}

func (r *queueRunner) deferRepo(repo string) {
	r.mu.Lock()
	r.repoWait[repo] = r.env.now().Add(r.cfg.Wait)
	r.mu.Unlock()
}

func (r *queueRunner) gate(ctx context.Context, run []queuedIssue, effort string) error {
	if len(r.cfg.Gate) == 0 {
		return nil
	}
	stop := r.pulseHeartbeat(ctx)
	defer stop()
	return r.runBounded(ctx, gateArgv(r.cfg, run, effort))
}

// resolvedAgent is the one answer to which agent a run uses.
type resolvedAgent struct {
	agent queueAgent
	err   error
}

// resolveStart resolves the run's agent under r.mu and then moves the
// round-robin cursor past it. Nothing after a start resolves the agent again.
func (r *queueRunner) resolveStart(run []queuedIssue, rooms map[string]string) resolvedAgent {
	r.mu.Lock()
	a, err := r.cfg.resolveAgent(run[0].Issue.LabelNames(), rooms)
	persist := false
	if err == nil {
		r.cfg.advanceLane(a)
		if r.cfg.roundRobin() && r.state != nil && a.Lane != "" {
			r.state.LaneCursor = r.cfg.cursorLane()
			persist = true
		}
	}
	r.mu.Unlock()
	if persist {
		r.saveState()
	}
	return resolvedAgent{agent: a, err: err}
}

func (r *queueRunner) start(ctx context.Context, run []queuedIssue, rooms map[string]string) {
	// Resolve the agent once. The run uses this answer, so the name in the
	// heartbeat and the command that runs cannot differ (#694).
	res := r.resolveStart(run, rooms)
	agent := "default"
	if res.err == nil {
		agent = res.agent.name()
	}
	key := run[0].key()
	r.mu.Lock()
	r.running++
	r.repoRunning[run[0].Repo]++
	for _, iss := range run {
		r.inflight[iss.key()] = true
	}
	r.active[key] = heartbeatRun{Issue: key, Agent: agent, Since: r.env.now().UTC()}
	r.mu.Unlock()
	r.writeHeartbeat()
	// A run whose pull request the fix stage may take as its own gets a
	// marker: its agent ends the pull request's description with it.
	marker := ""
	if r.state != nil && r.cfg.Fix != nil {
		marker = newRunMarker()
	}
	r.recordStarted(run, marker)
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer r.poke()
		defer func() {
			r.mu.Lock()
			r.running--
			r.repoRunning[run[0].Repo]--
			for _, iss := range run {
				delete(r.inflight, iss.key())
			}
			delete(r.active, key)
			r.mu.Unlock()
			r.writeHeartbeat()
		}()
		r.runOne(ctx, run, res, marker)
	}()
}

func (r *queueRunner) runOne(ctx context.Context, run []queuedIssue, res resolvedAgent, marker string) {
	if ctx.Err() != nil || len(run) == 0 {
		return
	}
	iss := run[0]
	// Resolve the effort before spawning. A disagreement between labels is
	// not an issue to start, and a workspace would only sit there.
	effort, err := r.cfg.effortFor(iss.Issue.LabelNames())
	if err != nil {
		r.setLastError(err.Error())
		r.logf("queue: %s#%d: %v", iss.Repo, iss.Issue.Number, err)
		r.deferAll(run, r.deferRetry)
		return
	}
	ws, err := r.env.spawn(iss.Repo, iss.Issue.Number)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		r.setLastError(err.Error())
		r.logf("queue: spawn %s#%d: %v", iss.Repo, iss.Issue.Number, err)
		if spawnErrorMayPass(err) {
			r.deferAll(run, r.deferRetry)
			return
		}
		r.failRun(ctx, run, "spawn failed: "+firstErrorLine(err.Error()))
		return
	}
	if ctx.Err() != nil {
		return
	}
	held, err := holdFile(r.cfg.Hold)
	if err != nil || held != "" {
		if held != "" {
			r.recordHold(held)
		}
		return
	}
	if res.err != nil {
		r.setLastError(res.err.Error())
		r.logf("queue: %s#%d: %v", iss.Repo, iss.Issue.Number, res.err)
		r.deferAll(run, r.deferRetry)
		return
	}
	argv, who, cmdSummary := r.argvFor(run, ws, effort, res.agent, marker)
	r.logf("queue: %s#%d agent %s effort %s bundle %d in %s", iss.Repo, iss.Issue.Number, who, effort, len(run), ws)
	startedAt := r.env.now()
	stopped := false
	defer func() {
		// A run stopped with the queue keeps its record for the next start to judge.
		if !stopped {
			r.clearActive(run)
		}
	}()
	defer r.forgetRunListings(run)
	defer r.cleanBuildOutput(ws, iss.key())
	runCtx, stopRun := context.WithCancel(ctx)
	capped := make(chan int, 1)
	tdir := ""
	if c := r.cfg.SessionCap; c != nil {
		tdir = claudex.TranscriptDir(c.Projects, ws)
		go func() { capped <- watchSessionCap(runCtx, c, tdir, r.env.now(), stopRun) }()
	} else {
		capped <- 0
	}
	err = r.runAgent(runCtx, ws, argv, func(pid int) {
		r.recordActive(run, pid)
	})
	stopRun()
	stopped = err != nil && ctx.Err() != nil
	if tokens := <-capped; tokens > 0 && ctx.Err() == nil {
		r.recordDecisionAt(startedAt, iss.Repo, strconv.Itoa(iss.Issue.Number), who, "start", cmdSummary)
		r.logf("queue: %s#%d agent ended at %d tokens, past the session cap", iss.Repo, iss.Issue.Number, tokens)
		r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), who, decisionSessionCap, fmt.Sprintf("%d tokens", tokens))
		r.handOver(ctx, iss, ws, tokens, tdir)
		r.deferAll(run, r.deferRetry)
		return
	}
	if err == nil {
		r.recordDecisionAt(startedAt, iss.Repo, strconv.Itoa(iss.Issue.Number), who, "start", cmdSummary)
		r.logf("queue: %s#%d agent exited, bundle %d", iss.Repo, iss.Issue.Number, len(run))
		r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), who, decisionExitOK, "exit 0")
		r.mu.Lock()
		for _, iss := range run {
			delete(r.failTries, iss.key())
		}
		r.mu.Unlock()
		r.markRunDone(run)
		r.noteNoPR(ctx, run[0])
		return
	}
	if ctx.Err() != nil {
		r.logf("queue: %s#%d stopped with the queue", iss.Repo, iss.Issue.Number)
		return
	}
	// An ExitError means the process ran and failed. That is a failed try: the
	// issue is started again after wait, and blocked after three. Anything
	// else means the command never started (the binary is missing, or it
	// cannot be executed).
	var exitErr *exec.ExitError
	if agentNotRun(err) {
		r.logf("queue: %s#%d agent not run (exit %d), bundle %d; no try counted, tried again after %s", iss.Repo, iss.Issue.Number, agentNotRunExit, len(run), r.cfg.Wait)
		r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), who, "skip", fmt.Sprintf("agent not run (exit %d)", agentNotRunExit))
		r.deferAll(run, r.deferRetry)
		return
	}
	if errors.As(err, &exitErr) {
		r.recordDecisionAt(startedAt, iss.Repo, strconv.Itoa(iss.Issue.Number), who, "start", cmdSummary)
		r.logf("queue: %s#%d agent exited: %v, bundle %d", iss.Repo, iss.Issue.Number, err, len(run))
		r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), who, decisionExitFail, firstErrorLine(err.Error()))
		r.failRun(ctx, run, "the agent failed: "+firstErrorLine(err.Error()))
		return
	}
	r.setLastError(err.Error())
	r.logf("queue: %s#%d did not start: %v", iss.Repo, iss.Issue.Number, err)
	r.deferAll(run, r.deferRetry)
}

func (r *queueRunner) deferAll(run []queuedIssue, fn func(queuedIssue)) {
	for _, iss := range run {
		fn(iss)
	}
}

// deferGateSkipped handles a gate skip (exit 3). The gate judged run[0], so
// only that issue waits. The others in the bundle are left out of this run,
// not deferred: they form a run again on the next tick without it. Each
// issue gets a skip row in the decision log.
func (r *queueRunner) deferGateSkipped(run []queuedIssue, err error) {
	first := run[0]
	r.deferRetry(first)
	r.recordDecision(first.Repo, strconv.Itoa(first.Issue.Number), r.laneFor(first), "skip", "gate skips it: "+firstErrorLine(err.Error()))
	for _, iss := range run[1:] {
		r.recordDecision(iss.Repo, strconv.Itoa(iss.Issue.Number), r.laneFor(iss), "skip",
			fmt.Sprintf("left out of the run while the gate skips %s#%d", first.Repo, first.Issue.Number))
	}
}

func (r *queueRunner) deferRetry(iss queuedIssue) {
	r.mu.Lock()
	r.retryAt[iss.key()] = r.env.now().Add(r.cfg.Wait)
	r.mu.Unlock()
}

func (r *queueRunner) markRunDone(run []queuedIssue) {
	now := r.env.now()
	r.mu.Lock()
	for _, iss := range run {
		k := iss.key()
		r.done[k] = true
		if r.state != nil {
			if r.state.Done == nil {
				r.state.Done = map[string]time.Time{}
			}
			r.state.Done[k] = now
			delete(r.state.Active, k)
			delete(r.state.ActiveAt, k)
		}
	}
	r.mu.Unlock()
	r.saveState()
}

// activeKeep is how long a recorded agent process group counts as alive. An
// agent runs for hours, not days; past this the ID may have been reused.
const activeKeep = 24 * time.Hour

func (r *queueRunner) pause(ctx context.Context) {
	t := time.NewTimer(r.cfg.Wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-r.wake:
	case <-t.C:
	}
}

func (r *queueRunner) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *queueRunner) logf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stamp := r.env.now().UTC().Format(time.RFC3339)
	_, _ = fmt.Fprintf(r.env.out, "%s "+format+"\n", append([]any{stamp}, args...)...)
}

// prListing is one repository's open pull requests, and when they were
// listed. files caches each pull request's changed-file list for the life
// of the listing.
type prListing struct {
	prs   []ghx.OpenPR
	files map[int][]string
	err   error
	at    time.Time
}

// prListTTL is how long the fix stage reuses a repository's listing. Every
// session on the machine shares one GitHub API limit, so the fix stage does
// not list each repository every tick: a pull request is judged at most
// this late. A listing older than a fix run's settling time is never used
// to judge that run's pull request.
const prListTTL = 5 * time.Minute

// listPRs is repo's open pull requests for new work's open pull request
// check: the round's listing, else a cached one younger than prListTTL,
// else a new one shared with the fix stage. An issue waiting for its pull
// request to land is seen in every round's pick, so a fresh listing each
// round would spend a call per tick on a pull request nothing acts on. An
// issue this process started is not started again whatever the listing
// says, and a restarted process lists afresh.
func (r *queueRunner) listPRs(repo string) ([]ghx.OpenPR, error) {
	got := r.fixListing(repo, time.Time{})
	return got.prs, got.err
}

func (r *queueRunner) roundListing(repo string) prListing {
	r.mu.Lock()
	got, ok := r.round[repo]
	r.mu.Unlock()
	if ok {
		return got
	}
	prs, err := r.env.prs(repo)
	var files map[int][]string
	if err == nil {
		files = map[int][]string{}
	}
	got = prListing{prs: prs, files: files, err: err, at: r.env.now()}
	r.mu.Lock()
	r.round[repo] = got
	if err == nil {
		r.prCache[repo] = got
	}
	r.mu.Unlock()
	if err == nil {
		r.pruneIgnored(repo, prs)
	}
	return got
}

// fixListing is repo's listing for the fix stage: the round's, else a cached
// one younger than prListTTL and taken no earlier than after, else a new one.
func (r *queueRunner) fixListing(repo string, after time.Time) prListing {
	r.mu.Lock()
	got, inRound := r.round[repo]
	cached, ok := r.prCache[repo]
	now := r.env.now()
	r.mu.Unlock()
	if inRound {
		return got
	}
	if ok && now.Sub(cached.at) < prListTTL && !cached.at.Before(after) {
		return cached
	}
	return r.roundListing(repo)
}

// heldListing is a listing already in hand for repo, without a call.
func (r *queueRunner) heldListing(repo string) (prListing, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if got, ok := r.round[repo]; ok && got.err == nil {
		return got, true
	}
	got, ok := r.prCache[repo]
	return got, ok && r.env.now().Sub(got.at) < prListTTL
}

// forgetListing drops repo's cached listing after the queue changed one of
// its pull requests, so the next round sees the change.
func (r *queueRunner) forgetListing(repo string) {
	r.mu.Lock()
	delete(r.prCache, repo)
	r.mu.Unlock()
}

// forgetRunListings drops the cached listing of every repository in run
// when its run ends. The run may have opened a pull request, and a retry
// sooner than prListTTL would not see it in an older listing.
func (r *queueRunner) forgetRunListings(run []queuedIssue) {
	for _, iss := range run {
		r.forgetListing(iss.Repo)
	}
}

// prFiles returns pull request number's changed files, cached with got so
// each pull request is read at most once per listing.
func (r *queueRunner) prFiles(repo string, number int, got prListing) ([]string, error) {
	if got.files != nil {
		r.mu.Lock()
		cached, ok := got.files[number]
		r.mu.Unlock()
		if ok {
			return cached, nil
		}
	}
	files, err := r.env.prFiles(repo, number)
	if err != nil {
		return nil, err
	}
	if got.files != nil {
		r.mu.Lock()
		got.files[number] = files
		r.mu.Unlock()
	}
	return files, nil
}

// watchSessionCap reads the run's transcript every Interval. When the context
// passes Limit it calls stop once and returns the size it saw. It returns 0
// when ctx ends first.
func watchSessionCap(ctx context.Context, c *queueSessionCap, tdir string, since time.Time, stop func()) int {
	t := time.NewTicker(c.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case <-t.C:
			n, err := claudex.ContextOf(tdir, since)
			if err == nil && n >= c.Limit {
				stop()
				return n
			}
		}
	}
}

// gitLines runs git in dir and returns its output lines, at most max.
func gitLines(dir string, limit int, args ...string) []string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	if len(lines) > limit {
		lines = append(lines[:limit], fmt.Sprintf("... and %d more", len(lines)-limit))
	}
	return lines
}

// handoverBody is the issue comment the queue writes for a run it ended: what
// the run left in each clone of the workspace, read from git, and its last
// words from the transcript.
func handoverBody(ws string, tokens, limit int, last string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "The queue ended this agent run: its context reached %d tokens, past the cap of %d. "+
		"The run did not write a handover, so this one comes from the workspace. The next run starts fresh in the same workspace.\n\n", tokens, limit)
	entries, _ := os.ReadDir(ws)
	for _, e := range entries {
		dir := filepath.Join(ws, e.Name())
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		branch := gitLines(dir, 1, "rev-parse", "--abbrev-ref", "HEAD")
		fmt.Fprintf(&b, "**%s**", e.Name())
		if len(branch) > 0 {
			fmt.Fprintf(&b, " on `%s`", branch[0])
		}
		b.WriteString("\n")
		writeList(&b, "Commits not on origin/main", gitLines(dir, 20, "log", "--oneline", "origin/main..HEAD"))
		writeList(&b, "Commits not pushed", gitLines(dir, 20, "log", "--oneline", "@{upstream}..HEAD"))
		writeList(&b, "Uncommitted changes (unfinished)", gitLines(dir, 30, "status", "--short"))
		b.WriteString("\n")
	}
	if last = strings.TrimSpace(last); last != "" {
		if len(last) > 1500 {
			last = last[:1500] + "..."
		}
		fmt.Fprintf(&b, "The run's last message:\n\n> %s\n", strings.ReplaceAll(last, "\n", "\n> "))
	}
	return b.String()
}

func writeList(b *strings.Builder, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n", title)
	for _, l := range lines {
		fmt.Fprintf(b, "- `%s`\n", l)
	}
}

// handOver comments the handover on the run's first issue and tells the
// shadow. A failure of either is logged; the run is over either way.
func (r *queueRunner) handOver(ctx context.Context, iss queuedIssue, ws string, tokens int, tdir string) {
	c := r.cfg.SessionCap
	_, last, _ := claudex.LatestUsage(tdir)
	if r.env.comment != nil {
		if err := r.env.comment(iss.Repo, iss.Issue.Number, handoverBody(ws, tokens, c.Limit, last)); err != nil {
			r.logf("queue: %s#%d: comment the handover: %v", iss.Repo, iss.Issue.Number, err)
		}
	}
	if len(c.Notify) == 0 {
		return
	}
	reason := fmt.Sprintf("run ended at %d tokens (cap %d); handover is on the issue", tokens, c.Limit)
	vars := map[string]string{"repo": iss.Repo, "number": strconv.Itoa(iss.Issue.Number), "context": strconv.Itoa(tokens), "reason": reason}
	if err := r.runCmd(ctx, "", expandArgv(c.Notify, vars), nil); err != nil {
		r.logf("queue: %s#%d: notify the cap: %v", iss.Repo, iss.Issue.Number, err)
	}
}

// runningByAgent counts the runs going per agent name, from the heartbeat
// table. The caller holds r.mu.
func (r *queueRunner) runningByAgent() map[string]int {
	out := map[string]int{}
	for _, run := range r.active {
		out[run.Agent]++
	}
	return out
}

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
