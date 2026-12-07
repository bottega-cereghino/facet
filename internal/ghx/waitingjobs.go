package ghx

import (
	"encoding/json"
	"fmt"
)

// runsPage is how many workflow runs, and how many jobs of one run,
// WaitingJobs reads in one call. More than that is an error, not a guess.
const runsPage = 100

// WaitingJobs counts the CI jobs of repo that are queued, waiting for a
// runner. A job waits inside a run that is queued or, when its siblings
// already run, in progress, so both kinds of run are read. Any call that
// fails, or any list that is longer than one page, is an error: a count
// that may be short must not read as a small one.
func (CLI) WaitingJobs(repo string) (int, error) {
	n := 0
	for _, status := range []string{"queued", "in_progress"} {
		out, err := run("api", fmt.Sprintf("repos/%s/actions/runs?status=%s&per_page=%d", repo, status, runsPage))
		if err != nil {
			return 0, err
		}
		var runs struct {
			Total int `json:"total_count"`
			Runs  []struct {
				ID int64 `json:"id"`
			} `json:"workflow_runs"`
		}
		if err := json.Unmarshal(out, &runs); err != nil {
			return 0, fmt.Errorf("parse %s runs of %s: %w", status, repo, err)
		}
		if runs.Total > len(runs.Runs) {
			return 0, fmt.Errorf("%s has %d %s runs and only %d were read; the count would be short", repo, runs.Total, status, len(runs.Runs))
		}
		for _, r := range runs.Runs {
			out, err := run("api", fmt.Sprintf("repos/%s/actions/runs/%d/jobs?filter=latest&per_page=%d", repo, r.ID, runsPage))
			if err != nil {
				return 0, err
			}
			var jobs struct {
				Total int `json:"total_count"`
				Jobs  []struct {
					Status string `json:"status"`
				} `json:"jobs"`
			}
			if err := json.Unmarshal(out, &jobs); err != nil {
				return 0, fmt.Errorf("parse jobs of run %d in %s: %w", r.ID, repo, err)
			}
			if jobs.Total > len(jobs.Jobs) {
				return 0, fmt.Errorf("run %d of %s has %d jobs and only %d were read; the count would be short", r.ID, repo, jobs.Total, len(jobs.Jobs))
			}
			for _, j := range jobs.Jobs {
				if j.Status == "queued" {
					n++
				}
			}
		}
	}
	return n, nil
}
