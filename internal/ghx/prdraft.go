package ghx

import "strconv"

// MarkPRDraft turns the pull request into a draft. A draft that is one
// already is left a draft.
func (CLI) MarkPRDraft(repo string, number int) error {
	if _, _, err := splitRepo("MarkPRDraft", repo); err != nil {
		return err
	}
	_, err := run("pr", "ready", strconv.Itoa(number), "--repo", repo, "--undo")
	return err
}
