package ghx

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxListedFiles is the most changed files GitHub's pull request files
// endpoint lists. It stops there without saying so.
const maxListedFiles = 3000

// ErrFilesIncomplete is PRChangedFiles' answer for a pull request that
// changes more files than GitHub lists.
var ErrFilesIncomplete = errors.New("GitHub does not list all the changed files")

// PRChangedFiles is every path pull request number changes, a renamed
// file's previous name included, for a caller that must not miss one. It
// answers only when the list is whole and is the one of head against base:
// after the last page it reads the pull request, and refuses when the head
// or the base is another, or the number of files listed is not the number
// the pull request says it changes. Past maxListedFiles the error is
// ErrFilesIncomplete, returned with the paths that were listed.
func (CLI) PRChangedFiles(repo string, number int, base, head string) ([]string, error) {
	if _, _, err := splitRepo("PRChangedFiles", repo); err != nil {
		return nil, err
	}
	if head == "" || base == "" {
		return nil, fmt.Errorf("list files of %s#%d: base and head are required", repo, number)
	}
	out, err := run("api", "--paginate",
		fmt.Sprintf("repos/%s/pulls/%d/files?per_page=%d", repo, number, restPerPage))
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
		ChangedFiles *int `json:"changed_files"`
		Head         struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := json.Unmarshal(out, &pr); err != nil {
		return nil, fmt.Errorf("parse %s#%d: %w", repo, number, err)
	}
	switch {
	case pr.Head.SHA != head || pr.Base.Ref != base:
		return nil, fmt.Errorf("list files of %s#%d: its head or base changed since it was listed", repo, number)
	case pr.ChangedFiles == nil:
		return nil, fmt.Errorf("list files of %s#%d: the pull request does not say how many files it changes", repo, number)
	case *pr.ChangedFiles > maxListedFiles:
		return paths, fmt.Errorf("%w: %s#%d changes %d", ErrFilesIncomplete, repo, number, *pr.ChangedFiles)
	case *pr.ChangedFiles != count:
		return nil, fmt.Errorf("list files of %s#%d: listed %d of %d changed files", repo, number, count, *pr.ChangedFiles)
	}
	return paths, nil
}

// parseChangedFiles reads the pages of the files endpoint. count is the
// number of different files listed; paths adds each rename's previous name.
func parseChangedFiles(out []byte) (paths []string, count int, err error) {
	dec := json.NewDecoder(strings.NewReader(string(out)))
	seen := map[string]bool{}
	pages := 0
	for dec.More() {
		var page []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
			Status           string `json:"status"`
		}
		if err := dec.Decode(&page); err != nil {
			return nil, 0, err
		}
		pages++
		for _, f := range page {
			if f.Filename == "" {
				return nil, 0, errors.New("a changed file has no name")
			}
			if f.Status == "renamed" && f.PreviousFilename == "" {
				return nil, 0, fmt.Errorf("renamed file %q has no previous name", f.Filename)
			}
			if !seen[f.Filename] {
				seen[f.Filename] = true
				paths = append(paths, f.Filename)
			}
			if f.PreviousFilename != "" && f.PreviousFilename != f.Filename {
				paths = append(paths, f.PreviousFilename)
			}
		}
	}
	if pages == 0 {
		return nil, 0, errors.New("no answer")
	}
	return paths, len(seen), nil
}

// DisableAutoMerge turns auto-merge off on the pull request.
func (CLI) DisableAutoMerge(repo string, number int) error {
	if _, _, err := splitRepo("DisableAutoMerge", repo); err != nil {
		return err
	}
	_, err := run("pr", "merge", strconv.Itoa(number), "--repo", repo, "--disable-auto")
	return err
}
