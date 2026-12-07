// Package pathglob matches repository-relative file paths against the globs
// a configuration file names them with.
package pathglob

import (
	"fmt"
	"path"
	"strings"
)

// Validate checks that pattern can match a repository-relative
// file path and that every non-doublestar segment is valid syntax for
// path.Match.
func Validate(pattern string) error {
	if strings.HasSuffix(pattern, "/") {
		return fmt.Errorf("trailing slash never matches a file path (use %s** to match files under a directory)", pattern)
	}
	segs := split(pattern)
	if len(segs) == 0 {
		return fmt.Errorf("empty pattern")
	}
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("segment %q never matches a file path", seg)
		}
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return err
		}
	}
	return nil
}

func split(p string) []string {
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// Match reports whether filePath matches pattern. A pattern without /
// matches at any depth, as gitignore does; a pattern with / is anchored to
// the repository root. A ** segment matches zero or more path segments;
// every other segment uses path.Match.
func Match(pattern, filePath string) bool {
	pat := split(pattern)
	segs := split(filePath)
	if len(pat) == 0 || len(segs) == 0 {
		return false
	}
	if !strings.Contains(pattern, "/") && pat[0] != "**" {
		pat = append([]string{"**"}, pat...)
	}
	dp := make([]bool, len(segs)+1)
	dp[0] = true
	for _, p := range pat {
		next := make([]bool, len(segs)+1)
		if p == "**" {
			matched := false
			for j := 0; j <= len(segs); j++ {
				if dp[j] {
					matched = true
				}
				next[j] = matched
			}
		} else {
			for j := 0; j < len(segs); j++ {
				if dp[j] {
					ok, _ := path.Match(p, segs[j])
					if ok {
						next[j+1] = true
					}
				}
			}
		}
		dp = next
	}
	return dp[len(segs)]
}
