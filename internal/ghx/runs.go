package ghx

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// BranchRunLimit is how many recent workflow runs BranchRuns reads.
const BranchRunLimit = 50

// BranchRun is one workflow run on a branch.
type BranchRun struct {
	ID           int    `json:"databaseId"`
	WorkflowName string `json:"workflowName"`
	// Status is queued, in_progress or completed.
	Status string `json:"status"`
	// Conclusion is empty until the run completes.
	Conclusion string `json:"conclusion"`
	CreatedAt  string `json:"createdAt"`
	URL        string `json:"url"`
}

// BranchRuns lists the most recent workflow runs on branch, newest first.
func (CLI) BranchRuns(repo, branch string) ([]BranchRun, error) {
	if _, _, err := splitRepo("BranchRuns", repo); err != nil {
		return nil, err
	}
	if strings.TrimSpace(branch) == "" {
		return nil, fmt.Errorf("runs of %s: the branch is required", repo)
	}
	out, err := run("run", "list", "--repo", repo, "--branch", branch,
		"--limit", strconv.Itoa(BranchRunLimit),
		"--json", "databaseId,workflowName,status,conclusion,createdAt,url")
	if err != nil {
		return nil, err
	}
	var runs []BranchRun
	if err := json.Unmarshal(out, &runs); err != nil {
		return nil, fmt.Errorf("parse runs of %s: %w", repo, err)
	}
	return runs, nil
}
