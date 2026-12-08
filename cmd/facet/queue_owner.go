package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bottega-cereghino/facet/internal/ghx"
	"github.com/bottega-cereghino/facet/internal/mergehold"
	"github.com/bottega-cereghino/facet/internal/render"
)

// queueRunTrailer is the key of the line the queue's agent is told to end
// its pull request's description with. The value is a token made for that
// start and kept in the state file. A pull request on the issue's branch
// that does not carry it was not opened by that run: a person's own pull
// request has the same branch shape, and the queue must never fix, update
// or merge it.
const queueRunTrailer = "Facet-Queue-Run"

// markerInstruction is added to a prompt that does not place {marker}
// itself, so the agent always learns the line.
const markerInstruction = " End the pull request's description with this line, exactly as written: {marker}"

// newRunMarker is a token for one start. It only has to tell one run's pull
// request from another's and from a person's, so 64 random bits are plenty.
func newRunMarker() string {
	b := make([]byte, 8)
	// crypto/rand.Read does not fail: since Go 1.24 it crashes the program
	// rather than return an error.
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// markerLine is the trailer line for token.
func markerLine(token string) string {
	return queueRunTrailer + ": " + token
}

// hasMarker reports whether body has the trailer line for token on a line
// of its own. An empty token, from a start recorded before markers, is
// never found.
func hasMarker(body, token string) bool {
	if token == "" {
		return false
	}
	want := markerLine(token)
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

// promptWithMarker is the prompt template for a start that has a marker:
// the configured prompt, with the instruction added when it does not place
// {marker} itself.
func promptWithMarker(prompt, marker string) string {
	if marker == "" || strings.Contains(prompt, "{marker}") {
		return prompt
	}
	return prompt + markerInstruction
}

// ownsPR reports whether pr is the one the start s opened: from this
// repository, not a fork; carrying s's trailer line; and opened by the
// account the queue runs as or by an App named in fix.apps. The trailer
// alone is never enough. An error means the account cannot be read, and
// the caller must not treat that as "not the queue's" and forget the start.
func (r *queueRunner) ownsPR(s startedIssue, pr ghx.OpenPR) (bool, error) {
	if !hasMarker(pr.Body, s.Marker) {
		return false, nil
	}
	why, err := r.ownershipFailure(pr)
	return why == "" && err == nil, err
}

// ownershipFailure is which condition of ownsPR, other than the trailer
// line, pr fails: "" when it passes. An error means the account cannot be
// read.
func (r *queueRunner) ownershipFailure(pr ghx.OpenPR) (string, error) {
	if pr.IsCrossRepository {
		return ignoredFork, nil
	}
	if r.cfg.Fix != nil && authorIsApp(pr.Author.Login, r.cfg.Fix.Apps) {
		return "", nil
	}
	login, err := r.viewerLogin()
	if err != nil {
		return "", err
	}
	if strings.EqualFold(pr.Author.Login, login) {
		return "", nil
	}
	return ignoredAuthor, nil
}

// authorIsApp reports whether login is one of apps, given by slug. gh's
// --json author prints an App as app/<slug>, and the REST API as
// <slug>[bot]. Only those two forms match: a person's login holds neither a
// slash nor brackets, so no account can pass as the App, while the bare
// slug is a login anyone may register.
func authorIsApp(login string, apps []string) bool {
	login = strings.ToLower(login)
	slug, ok := strings.CutPrefix(login, "app/")
	if !ok {
		slug, ok = strings.CutSuffix(login, "[bot]")
	}
	if !ok || slug == "" {
		return false
	}
	for _, app := range apps {
		if slug == app {
			return true
		}
	}
	return false
}

// viewerLogin is the account the queue runs as, read once per process.
func (r *queueRunner) viewerLogin() (string, error) {
	r.mu.Lock()
	login := r.viewer
	r.mu.Unlock()
	if login != "" {
		return login, nil
	}
	if r.env.viewer == nil {
		return "", fmt.Errorf("cannot tell which account the queue runs as: no viewer seam")
	}
	login, err := r.env.viewer()
	if err != nil {
		return "", fmt.Errorf("read the account the queue runs as: %w\nfix: run gh auth status; the queue takes as its own only a pull request that account opened", err)
	}
	r.mu.Lock()
	r.viewer = login
	r.mu.Unlock()
	return login, nil
}

// touchStop is why the queue must leave iss's pull request alone now, or
// "" when it may fix or start work on it. The issue is read again, once per
// round, right before such an act: one closed, without the queue label, or
// carrying the block label is a person's call now. An issue that cannot be
// read is not touched either.
func (r *queueRunner) touchStop(iss queuedIssue) string {
	return r.noteTouch(iss, r.roundStop(iss))
}

// landStop is touchStop for a landing: a missing queue label does not stop
// it, because removing the label pauses new and fix runs and must not
// orphan a green pull request. A closed or blocked issue, or one that
// cannot be read, still does.
func (r *queueRunner) landStop(iss queuedIssue) string {
	why := r.roundStop(iss)
	if why == r.noLabelWhy() {
		why = ""
	}
	return r.noteTouch(iss, why)
}

func (r *queueRunner) noLabelWhy() string {
	return "the issue no longer carries the " + r.cfg.Label + " label"
}

// roundStop is the reading of the issue for this round, kept per issue.
func (r *queueRunner) roundStop(iss queuedIssue) string {
	k := iss.key()
	r.mu.Lock()
	why, ok := r.issueRound[k]
	r.mu.Unlock()
	if ok {
		return why
	}
	why = r.readTouchStop(iss)
	r.mu.Lock()
	r.issueRound[k] = why
	r.mu.Unlock()
	return why
}

func (r *queueRunner) noteTouch(iss queuedIssue, why string) string {
	k := iss.key()
	if why != "" {
		r.noteOnce(k+" touch", why, func() {
			r.logf("queue: %s: %s; leaving its pull request alone", k, why)
		})
	} else {
		r.mu.Lock()
		delete(r.noted, k+" touch")
		r.mu.Unlock()
	}
	return why
}

func (r *queueRunner) readTouchStop(iss queuedIssue) string {
	if r.env.issue == nil {
		return "the issue cannot be read: no issue seam"
	}
	got, err := r.env.issue(iss.Repo, iss.Issue.Number)
	if err != nil {
		return "the issue cannot be read: " + firstErrorLine(err.Error())
	}
	if got == nil {
		return "the issue cannot be read"
	}
	if !got.IsOpen() {
		return "the issue is closed"
	}
	labels := got.LabelNames()
	if !hasLabelFold(labels, r.cfg.Label) {
		return r.noLabelWhy()
	}
	if r.cfg.Fix != nil && hasLabelFold(labels, r.cfg.Fix.BlockLabel) {
		return "the issue is labelled " + r.cfg.Fix.BlockLabel
	}
	return ""
}

func hasLabelFold(labels []string, want string) bool {
	for _, l := range labels {
		if strings.EqualFold(l, want) {
			return true
		}
	}
	return false
}

// The conditions of the ownership check that an ignored pull request fails.
const (
	ignoredFork   = "from a fork"
	ignoredAuthor = "author is neither the queue's account nor an App in fix.apps"
)

// ignoredPR is an open pull request that carries a started issue's marker
// line and fails the ownership check. The queue neither lands nor fixes it;
// the heartbeat and `facet queue status` say so.
type ignoredPR struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	Author string `json:"author"`
	// Reason is the condition that failed.
	Reason string `json:"reason"`
	// Issue is the started issue's key; the entry is kept under it.
	Issue string `json:"issue"`
}

// warning is the line `facet queue status` prints for p, with the fix.
func (p ignoredPR) warning() string {
	fix := "the queue takes as its own only a pull request its account or an App in fix.apps opened"
	switch {
	case p.Reason == ignoredFork:
		fix = "a pull request from a fork is never the queue's"
	case strings.HasPrefix(strings.ToLower(p.Author), "app/") || strings.HasSuffix(strings.ToLower(p.Author), "[bot]"):
		slug := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(p.Author), "app/"), "[bot]")
		fix = fmt.Sprintf("name the App in fix.apps: add %q", slug)
	}
	return fmt.Sprintf("warning: %s#%d is ignored by the queue (author %s: %s); fix: %s", p.Repo, p.Number, p.Author, p.Reason, fix)
}

func ignoredKey(repo string, number int) string {
	return fmt.Sprintf("%s#%d", repo, number)
}

// noteIgnoredPRs replaces the entries of iss with those of prs, a listing of
// its repository: an open pull request on the issue's branch that carries
// the start's marker line and fails the ownership check. A pull request that
// is closed, or passes the check, is no longer in the list. It changes
// nothing the queue does.
func (r *queueRunner) noteIgnoredPRs(iss queuedIssue, prs []ghx.OpenPR) {
	k := iss.key()
	r.mu.Lock()
	s, ok := r.state.Started[k]
	r.mu.Unlock()
	if !ok {
		return
	}
	prefix := issueBranchName(iss.Issue.Number, "")
	found := map[string]ignoredPR{}
	for _, pr := range prs {
		if !strings.HasPrefix(pr.HeadRefName, prefix) || !hasMarker(pr.Body, s.Marker) {
			continue
		}
		why, err := r.ownershipFailure(pr)
		if err != nil {
			// The account cannot be read: keep what is known.
			return
		}
		if why != "" {
			found[ignoredKey(iss.Repo, pr.Number)] = ignoredPR{Repo: iss.Repo, Number: pr.Number, Author: pr.Author.Login, Reason: why, Issue: k}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dropIgnoredLocked(k)
	for key, e := range found {
		r.ignored[key] = e
	}
}

// relistIgnored lists each repository that has an entry, through the cached
// listing, so a pull request that was closed leaves the heartbeat even when
// the queue forgot its start and has no other reason to list there. The
// listing is shared with the fix stage: at most one call per prListTTL.
func (r *queueRunner) relistIgnored() {
	r.mu.Lock()
	repos := map[string]bool{}
	for _, e := range r.ignored {
		repos[e.Repo] = true
	}
	r.mu.Unlock()
	for repo := range repos {
		r.fixListing(repo, time.Time{})
	}
}

// pruneIgnored drops the entries of repo whose pull request is not in prs,
// a listing of its open pull requests: a closed one. The entry of a start
// the queue forgot stays until then, because the queue never looks at that
// pull request again and nothing else would clear it.
func (r *queueRunner) pruneIgnored(repo string, prs []ghx.OpenPR) {
	open := map[int]bool{}
	for _, pr := range prs {
		open[pr.Number] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, e := range r.ignored {
		if e.Repo == repo && !open[e.Number] {
			delete(r.ignored, key)
		}
	}
}

// dropIgnoredLocked removes the entries of issue key k. The caller holds r.mu.
func (r *queueRunner) dropIgnoredLocked(k string) {
	for key, e := range r.ignored {
		if e.Issue == k {
			delete(r.ignored, key)
		}
	}
}

// ignoredListLocked is the entries, in a stable order. The caller holds r.mu.
func (r *queueRunner) ignoredListLocked() []ignoredPR {
	out := make([]ignoredPR, 0, len(r.ignored))
	for _, e := range r.ignored {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Repo != out[j].Repo {
			return out[i].Repo < out[j].Repo
		}
		return out[i].Number < out[j].Number
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

// draftUnqueued turns a queue pull request into a draft, with one comment,
// when its issue lost the queue label and the pull request is open and not
// green. A missing label stops new and fix runs; a draft says so on the pull
// request itself, where the person who removed the label will look. A green
// one is left to land (landStop). It reports whether it acted.
func (r *queueRunner) draftUnqueued(iss queuedIssue, pr ghx.OpenPR, verdict prVerdict) bool {
	if pr.IsDraft || verdict == prGreen || r.roundStop(iss) != r.noLabelWhy() {
		return false
	}
	k := iss.key()
	if r.dry {
		r.logf("dry-run: would turn %s PR #%d into a draft: the issue lost the %s label", k, pr.Number, r.cfg.Label)
		return false
	}
	if r.env.draft == nil {
		return false
	}
	// The listing may be older than the draft just made: once per head.
	acted := false
	r.noteOnce(k+" draft", "head "+pr.HeadRefOid, func() { acted = r.makeDraft(iss, pr) })
	return acted
}

func (r *queueRunner) makeDraft(iss queuedIssue, pr ghx.OpenPR) bool {
	k := iss.key()
	if err := r.env.draft(iss.Repo, pr.Number); err != nil {
		r.mu.Lock()
		delete(r.noted, k+" draft")
		r.mu.Unlock()
		r.logf("queue: %s PR #%d: turn it into a draft: %v; trying again next round", k, pr.Number, err)
		return false
	}
	r.logf("queue: %s PR #%d: the issue lost the %s label and the pull request is not green; turned it into a draft", k, pr.Number, r.cfg.Label)
	if r.env.comment == nil {
		return true
	}
	body := fmt.Sprintf("The queue turned this pull request into a draft: issue #%d no longer carries the `%s` label and the checks are not green. "+
		"A missing `%s` label stops new and fix runs, not a green landing. "+
		"Put the label back and mark the pull request ready for review to have the queue pick it up again.",
		iss.Issue.Number, r.cfg.Label, r.cfg.Label)
	if err := r.env.comment(iss.Repo, pr.Number, body); err != nil {
		r.logf("queue: %s PR #%d: comment the draft: %v", k, pr.Number, err)
	}
	return true
}

// canonicalKey rewrites a "owner/name#number" key so its repository is the
// canonical name. A key with no # is returned as it is.
func canonicalKey(key string, canon func(string) (string, error)) (string, error) {
	i := strings.LastIndex(key, "#")
	if i < 0 {
		return key, nil
	}
	repo, err := canon(key[:i])
	if err != nil {
		return "", err
	}
	return repo + key[i:], nil
}

// rekey moves every entry of m to its canonical key. Two entries that land
// on one key are a conflict, listed in clash, and the map is left unchanged
// for them.
func rekey[V any](name string, m map[string]V, canon func(string) (string, error), clash *[]string) (map[string]V, int, error) {
	out := make(map[string]V, len(m))
	moved := 0
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		nk, err := canonicalKey(k, canon)
		if err != nil {
			return nil, 0, fmt.Errorf("%s %q: %w", name, k, err)
		}
		if _, dup := out[nk]; dup {
			*clash = append(*clash, name+" "+nk)
			continue
		}
		if nk != k {
			moved++
		}
		out[nk] = m[k]
	}
	return out, moved, nil
}

// canonicalizeQueueState re-keys st by the canonical repository names canon
// gives, and rewrites each recorded issue's Repo to match. It returns how
// many keys moved. Nothing is changed when canon fails or two records
// collide on one canonical key: the caller then has the state as it was.
func canonicalizeQueueState(st *queueState, canon func(string) (string, error)) (int, error) {
	// Resolve each repository once.
	seen := map[string]string{}
	cached := func(repo string) (string, error) {
		if c, ok := seen[repo]; ok {
			return c, nil
		}
		c, err := canon(repo)
		if err != nil {
			return "", fmt.Errorf("canonical name of %s: %w", repo, err)
		}
		seen[repo] = c
		return c, nil
	}
	var clash []string
	total := 0
	next := *st
	var fail error
	// move runs one re-key step. After a failure it does nothing.
	move := func(step func() (int, error)) {
		if fail != nil {
			return
		}
		n, err := step()
		total += n
		fail = err
	}
	move(func() (n int, err error) { next.Started, n, err = rekey("started", st.Started, cached, &clash); return })
	move(func() (n int, err error) { next.Fixes, n, err = rekey("fixes", st.Fixes, cached, &clash); return })
	move(func() (n int, err error) { next.Merges, n, err = rekey("merges", st.Merges, cached, &clash); return })
	move(func() (n int, err error) { next.Manual, n, err = rekey("manual", st.Manual, cached, &clash); return })
	move(func() (n int, err error) { next.Done, n, err = rekey("done", st.Done, cached, &clash); return })
	move(func() (n int, err error) { next.Active, n, err = rekey("active", st.Active, cached, &clash); return })
	move(func() (n int, err error) {
		next.ActiveAt, n, err = rekey("active_at", st.ActiveAt, cached, &clash)
		return
	})
	move(func() (n int, err error) { next.NoPR, n, err = rekey("no_pr", st.NoPR, cached, &clash); return })
	move(func() (n int, err error) { next.Failed, n, err = rekey("failed", st.Failed, cached, &clash); return })
	if fail != nil {
		return 0, fail
	}
	if len(clash) > 0 {
		return 0, fmt.Errorf("two records map to one canonical key: %s\nfix: resolve them by hand in the state file, then run again", strings.Join(clash, ", "))
	}
	// Repo fields: Started values and Starts entries.
	for k, s := range next.Started {
		c, err := cached(s.Repo)
		if err != nil {
			return 0, err
		}
		s.Repo = c
		next.Started[k] = s
	}
	next.Starts = make([]startedIssue, len(st.Starts))
	for i, s := range st.Starts {
		c, err := cached(s.Repo)
		if err != nil {
			return 0, err
		}
		s.Repo = c
		next.Starts[i] = s
	}
	if len(st.Starts) == 0 {
		next.Starts = st.Starts
	}
	*st = next
	return total, nil
}

// migrateQueueStateFile moves the state file's keys to canonical repository
// names. It takes the state lock, so a running queue makes it refuse, writes
// a backup beside the file first, and rewrites the file only when a key
// moved. It returns the backup's path ("" when nothing moved) and how many
// keys moved.
func migrateQueueStateFile(path string, canon func(string) (string, error), now time.Time) (string, int, error) {
	release, err := lockQueueState(path)
	if err != nil {
		return "", 0, err
	}
	defer release()
	return migrateQueueStateLocked(path, canon, now)
}

// migrateQueueStateLocked is migrateQueueStateFile for a caller that already
// holds the state lock.
func migrateQueueStateLocked(path string, canon func(string) (string, error), now time.Time) (string, int, error) {
	st, err := loadQueueState(path)
	if err != nil {
		return "", 0, err
	}
	moved, err := canonicalizeQueueState(st, canon)
	if err != nil || moved == 0 {
		return "", 0, err
	}
	orig, err := os.ReadFile(path)
	if err != nil {
		return "", 0, fmt.Errorf("read queue state %s: %w", path, err)
	}
	backup := path + ".bak-" + now.UTC().Format("20060102T150405Z")
	if err := os.WriteFile(backup, orig, 0o600); err != nil {
		return "", 0, fmt.Errorf("write backup %s: %w\nfix: the state file was not changed", backup, err)
	}
	if err := st.save(path); err != nil {
		return backup, 0, err
	}
	return backup, moved, nil
}

func newQueueMigrateStateCmd() *cobra.Command {
	var configPath string
	cmd := &cobra.Command{
		Use:   "migrate-state",
		Short: "Re-key the queue state file by the repositories' canonical names",
		Long: "Asks GitHub for each repository's current owner/name and moves every state\n" +
			"key that still uses an old one (after an organisation move or a rename).\n" +
			"It refuses while a queue holds the state lock, so stop the queue first.\n" +
			"A backup, state file + .bak-<time>, is written before the file changes.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := queueConfigPath(configPath)
			if err != nil {
				return err
			}
			cfg, err := loadQueueConfig(path)
			if err != nil {
				return err
			}
			backup, moved, err := migrateQueueStateFile(cfg.State, ghx.CLI{}.CanonicalRepo, time.Now())
			if err != nil {
				return err
			}
			if moved == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "queue state: every key is already canonical")
				return nil
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "queue state: moved %d keys; backup %s\n", moved, backup)
			return nil
		},
	}
	cmd.Flags().StringVar(&configPath, "config", "", "queue config JSON file (default: FACET_QUEUE)")
	return cmd
}

// censusAuthorNotAllowed is the census reason, and the decision-log reason, of
// an issue whose author the authors block does not allow.
const censusAuthorNotAllowed = "author_not_allowed"

// defaultAuthorAssociations are the author associations whose issues may
// start when the config has no authors block.
var defaultAuthorAssociations = []string{"OWNER", "MEMBER", "COLLABORATOR"}

// knownAuthorAssociations are the values GitHub's author_association takes.
var knownAuthorAssociations = map[string]bool{
	"OWNER": true, "MEMBER": true, "COLLABORATOR": true, "CONTRIBUTOR": true,
	"FIRST_TIMER": true, "FIRST_TIME_CONTRIBUTOR": true, "MANNEQUIN": true, "NONE": true,
}

// queueAuthorsFile is the authors block as written.
type queueAuthorsFile struct {
	Associations []string `json:"associations"`
	Logins       []string `json:"logins"`
	Any          bool     `json:"any"`
}

// queueAuthors says whose issues the queue may start.
type queueAuthors struct {
	Any          bool
	Associations map[string]bool
	Logins       map[string]bool
}

// normalizeAuthors validates the block. A nil block means the default
// associations. An omitted associations list means the defaults; an empty one means none.
func normalizeAuthors(f *queueAuthorsFile) (*queueAuthors, error) {
	a := &queueAuthors{Associations: map[string]bool{}, Logins: map[string]bool{}}
	if f == nil {
		for _, s := range defaultAuthorAssociations {
			a.Associations[s] = true
		}
		return a, nil
	}
	if f.Any {
		if len(f.Associations) > 0 || len(f.Logins) > 0 {
			return nil, fmt.Errorf("queue config: authors.any is true and so are associations or logins\nfix: use any alone, or remove it and list associations and logins")
		}
		a.Any = true
		return a, nil
	}
	for _, s := range f.Associations {
		up := strings.ToUpper(strings.TrimSpace(s))
		if !knownAuthorAssociations[up] {
			return nil, fmt.Errorf("queue config: authors.associations has %q, which GitHub does not use\nfix: use OWNER, MEMBER, COLLABORATOR, CONTRIBUTOR, FIRST_TIMER, FIRST_TIME_CONTRIBUTOR, MANNEQUIN or NONE", s)
		}
		a.Associations[up] = true
	}
	for _, l := range f.Logins {
		l = strings.TrimSpace(l)
		if l == "" {
			return nil, fmt.Errorf("queue config: authors.logins has an empty login\nfix: name an account or app login such as helper[bot], or remove the entry")
		}
		a.Logins[strings.ToLower(l)] = true
	}
	if f.Associations == nil {
		for _, s := range defaultAuthorAssociations {
			a.Associations[s] = true
		}
	}
	return a, nil
}

// allows reports whether an issue by login with the association may start. A
// nil receiver allows everyone: only a config built without normalize has one.
// Missing author information is not allowed.
func (a *queueAuthors) allows(login, association string) bool {
	if a == nil || a.Any {
		return true
	}
	if login != "" && a.Logins[strings.ToLower(login)] {
		return true
	}
	return a.Associations[strings.ToUpper(association)]
}

// authorWhy is the reason iss may not start, or "" when its author is allowed.
func (r *queueRunner) authorWhy(iss queuedIssue) string {
	if r.cfg.Authors.allows(iss.Issue.Author.Login, iss.Issue.AuthorAssociation) {
		return ""
	}
	who := render.InlineText(iss.Issue.Author.Login)
	if who == "" {
		who = "unknown author"
	}
	return fmt.Sprintf("author %s (%s) is not allowed by the authors config", who, render.InlineText(iss.Issue.AuthorAssociation))
}

// recordAuthorSkips logs once per reason and writes a skip row for each
// ranked issue whose author is not allowed.
func (r *queueRunner) recordAuthorSkips(ranked []queuedIssue) {
	for _, iss := range ranked {
		why := r.authorWhy(iss)
		if why == "" {
			continue
		}
		r.noteOnce(iss.key()+" author", why, func() {
			r.logf("queue: %s#%d is not started: %s\nfix: add the author's association or login to authors in the queue config, or set authors.any", iss.Repo, iss.Issue.Number, why)
		})
		if !r.dry && r.cfg.Decisions != "" {
			r.recordDecision(iss.Repo, fmt.Sprint(iss.Issue.Number), r.laneFor(iss), "skip", why)
		}
	}
}

// canonicalizeQueueStart runs once when the queue starts, with the state lock
// held. It replaces each configured repository, and each manualMerge entry,
// by the canonical owner/name GitHub gives, and re-keys the state file the
// same way (backup first), so an old owner or a rename cannot orphan the
// records. When GitHub cannot be asked, the names stay as configured and the
// state is not touched: the notes say so. Two records on one canonical key
// stop the start, as migrate-state does.
func canonicalizeQueueStart(cfg queueConfig, env queueEnv) (queueConfig, []string, error) {
	if env.canonical == nil {
		return cfg, nil, nil
	}
	var notes []string
	repos := make([]string, 0, len(cfg.Repos))
	have := map[string]bool{}
	renamed := map[string]string{}
	for _, repo := range cfg.Repos {
		c, err := env.canonical(repo)
		if err != nil {
			return cfg, []string{fmt.Sprintf("queue: canonical name of %s: %v\nfix: the configured names and the state keys stay as they are until the queue restarts with GitHub reachable", repo, err)}, nil
		}
		if c != repo {
			notes = append(notes, fmt.Sprintf("queue: repository %s is now %s", repo, c))
		}
		renamed[strings.ToLower(repo)] = c
		if have[strings.ToLower(c)] {
			continue
		}
		have[strings.ToLower(c)] = true
		repos = append(repos, c)
	}
	if cfg.State != "" {
		backup, moved, err := migrateQueueStateLocked(cfg.State, env.canonical, env.now())
		if err != nil {
			return cfg, nil, err
		}
		if moved > 0 {
			notes = append(notes, fmt.Sprintf("queue: moved %d state keys to canonical repository names; backup %s", moved, backup))
		}
	}
	cfg.Repos = repos
	if cfg.Manual != nil {
		m := *cfg.Manual
		m.Repos = make(map[string]mergehold.Rule, len(cfg.Manual.Repos))
		for k, rule := range cfg.Manual.Repos {
			if c, ok := renamed[k]; ok {
				k = strings.ToLower(c)
			}
			m.Repos[k] = rule
		}
		cfg.Manual = &m
	}
	return cfg, notes, nil
}
