package pathglob

import "testing"

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"**/*baseline*", "baseline.json", true},
		{"**/*baseline*", "docs/lint-baseline.md", true},
		{"**/*baseline*", "a/b/my-baseline-file.txt", true},
		{"**/*baseline*", "a/b/other.txt", false},
		{"**/config.json", "config.json", true},
		{"**/config.json", "a/config.json", true},
		{"**/config.json", "a/b/config.json", true},
		{"**/config.json", "a/myconfig.json", false},
		{"**/*.lock", "uv.lock", true},
		{"**/*.lock", "app/Cargo.lock", true},
		{"**/*.lock", "lock.txt", false},
		{"package-lock.json", "package-lock.json", true},
		{"package-lock.json", "web/package-lock.json", true},
		{"/package-lock.json", "package-lock.json", true},
		{"/package-lock.json", "sub/package-lock.json", false},
		{"*.lock", "uv.lock", true},
		{"*.lock", "web/yarn.lock", true},
		{"go.sum", "go.sum", true},
		{"go.sum", "sub/go.sum", true},
		{"/go.sum", "go.sum", true},
		{"/go.sum", "sub/go.sum", false},
		{"a/**/b", "a/b", true},
		{"a/**/b", "a/x/b", true},
		{"a/**/b", "a/x/y/b", true},
		{"a/**/b", "a/x/c", false},
	}
	for _, tc := range cases {
		if got := Match(tc.pattern, tc.path); got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
		}
	}
}
