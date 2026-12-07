package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bottega-cereghino/facet/internal/ghx"
)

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
