package ghx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// ErrFilesIncomplete is PRChangedFiles' answer for a comparison that
// reaches CompareFileLimit, where GitHub stops listing without saying so.
var ErrFilesIncomplete = errors.New("GitHub does not list all the changed files")

// PRChangedFiles is every path pull request number changes, a renamed
// file's previous name included, for a caller that must not miss one. The
// list is the comparison of base with the commit head, so it is of that
// commit whatever the branch is pushed to meanwhile. After it, the pull
// request is read, and the answer is refused when its head or base is no
// longer the one asked about. A comparison that reaches CompareFileLimit is
// ErrFilesIncomplete, returned with the paths that were listed.
func (CLI) PRChangedFiles(repo string, number int, base, head string) ([]string, error) {
	if _, _, err := splitRepo("PRChangedFiles", repo); err != nil {
		return nil, err
	}
	if head == "" || base == "" {
		return nil, fmt.Errorf("list files of %s#%d: base and head are required", repo, number)
	}
	// The files are all on the first page; per_page counts commits.
	out, err := run("api",
		fmt.Sprintf("repos/%s/compare/%s...%s?per_page=1", repo, url.PathEscape(base), url.PathEscape(head)))
	if err != nil {
		return nil, err
	}
	paths, count, err := parseChangedFiles(out)
	if err != nil {
		return nil, fmt.Errorf("parse files of %s#%d: %w", repo, number, err)
	}
	out, err = run("api", "repos/"+repo+"/pulls/"+strconv.Itoa(number))
	if err != nil {
		return nil, err
	}
	var pr struct {
		Head struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := json.Unmarshal(out, &pr); err != nil {
		return nil, fmt.Errorf("parse %s#%d: %w", repo, number, err)
	}
	if pr.Head.SHA != head || pr.Base.Ref != base {
		return nil, fmt.Errorf("list files of %s#%d: its head or base changed since it was listed", repo, number)
	}
	if count >= CompareFileLimit {
		return paths, fmt.Errorf("%w: %s#%d reaches the %d-file compare limit", ErrFilesIncomplete, repo, number, CompareFileLimit)
	}
	return paths, nil
}

// parseChangedFiles reads the files of one comparison. count is the number
// of files listed; paths adds each rename's previous name.
func parseChangedFiles(out []byte) (paths []string, count int, err error) {
	var cmp struct {
		Files *[]struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
			Status           string `json:"status"`
		} `json:"files"`
	}
	if err := json.Unmarshal(out, &cmp); err != nil {
		return nil, 0, err
	}
	if cmp.Files == nil {
		return nil, 0, errors.New("the comparison has no file list")
	}
	for _, f := range *cmp.Files {
		if f.Filename == "" {
			return nil, 0, errors.New("a changed file has no name")
		}
		if f.Status == "renamed" && f.PreviousFilename == "" {
			return nil, 0, fmt.Errorf("renamed file %q has no previous name", f.Filename)
		}
		paths = append(paths, f.Filename)
		if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
			paths = append(paths, f.PreviousFilename)
		}
	}
	return paths, len(*cmp.Files), nil
}

// DisableAutoMerge turns auto-merge off on the pull request.
func (CLI) DisableAutoMerge(repo string, number int) error {
	if _, _, err := splitRepo("DisableAutoMerge", repo); err != nil {
		return err
	}
	_, err := run("pr", "merge", strconv.Itoa(number), "--repo", repo, "--disable-auto")
	return err
}
