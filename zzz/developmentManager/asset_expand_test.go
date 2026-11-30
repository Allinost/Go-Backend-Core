package developmentmanager

import "testing"

func TestWithinDir(t *testing.T) {
	cases := []struct {
		base   string
		target string
		want   bool
	}{
		// Windows 风格：在 Linux CI 与 Windows 本地都应通过
		{`C:\repo`, `C:\repo`, true},
		{`C:\repo`, `C:\repo\docs`, true},
		{`C:\repo`, `C:\repo\docs\a.md`, true},
		{`C:\repo`, `C:\repository`, false},
		{`C:\repo`, `C:\repo\..\other`, false},
		{`C:\repo`, `D:\repo\docs`, false},

		// POSIX 风格：Linux/macOS 本地与 CI
		{"/repo", "/repo", true},
		{"/repo", "/repo/docs", true},
		{"/repo", "/repo/docs/a.md", true},
		{"/repo", "/repository", false},
		{"/repo", "/repo/../other", false},
	}
	for _, tc := range cases {
		if got := withinDir(tc.base, tc.target); got != tc.want {
			t.Errorf("withinDir(%q, %q)=%v，期望 %v", tc.base, tc.target, got, tc.want)
		}
	}
}

func TestResolveAssetDirRejectsUnsafe(t *testing.T) {
	p := &Project{RepoPath: "."}
	for _, uri := range []string{"", "../etc", "docs/../../etc", "/abs/path"} {
		if _, err := resolveAssetDir(p, uri); err == nil {
			t.Errorf("URI %q 应被拒绝", uri)
		}
	}
}
