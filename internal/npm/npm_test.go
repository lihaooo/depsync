package npm

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"depsync/internal/types"
)

func TestTgzFilename(t *testing.T) {
	cases := []struct {
		name, version, want string
	}{
		{"lodash", "4.17.21", "lodash-4.17.21.tgz"},
		{"@babel/core", "7.22.0", "babel-core-7.22.0.tgz"},
		{"@scope/pkg-name", "1.2.3", "scope-pkg-name-1.2.3.tgz"},
		{"plain", "0.0.1", "plain-0.0.1.tgz"},
	}
	for _, tc := range cases {
		if got := TgzFilename(tc.name, tc.version); got != tc.want {
			t.Errorf("TgzFilename(%q,%q) = %q, want %q", tc.name, tc.version, got, tc.want)
		}
	}
}

func TestParsePackOutputBareFilename(t *testing.T) {
	stdout := "npm notice\nlodash-4.17.21.tgz\n"
	if got := parsePackOutput(stdout, "lodash-4.17.21.tgz"); got != "lodash-4.17.21.tgz" {
		t.Errorf("got %q", got)
	}
}

func TestParsePackOutputAbsolutePath(t *testing.T) {
	stdout := "/tmp/out/lodash-4.17.21.tgz"
	if got := parsePackOutput(stdout, "lodash-4.17.21.tgz"); got != "lodash-4.17.21.tgz" {
		t.Errorf("got %q", got)
	}
}

func TestParsePackOutputWindowsPath(t *testing.T) {
	stdout := `C:\Users\me\out\lodash-4.17.21.tgz`
	if got := parsePackOutput(stdout, "lodash-4.17.21.tgz"); got != "lodash-4.17.21.tgz" {
		t.Errorf("got %q", got)
	}
}

func TestParsePackOutputTakesLastTgzLine(t *testing.T) {
	// When multiple lines mention .tgz, the LAST one wins (npm prints the
	// produced tarball last).
	stdout := "first.tgz\nignored line\nsecond.tgz"
	if got := parsePackOutput(stdout, "expected.tgz"); got != "second.tgz" {
		t.Errorf("got %q, want second.tgz", got)
	}
}

func TestParsePackOutputNoTgzReturnsEmpty(t *testing.T) {
	if got := parsePackOutput("just some noise\nno tarball here", "x.tgz"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestParsePackOutputEmpty(t *testing.T) {
	if got := parsePackOutput("", "x.tgz"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestBuildNpmrc(t *testing.T) {
	got := buildNpmrc("https://ak.local/npm/repo1/", "mytoken")
	if !strings.Contains(got, "registry=https://ak.local/npm/repo1/") {
		t.Errorf("missing registry line: %q", got)
	}
	if !strings.Contains(got, "//ak.local/npm/repo1/:_authToken=mytoken") {
		t.Errorf("missing auth line: %q", got)
	}
}

func TestBuildNpmrcStripsTrailingSlash(t *testing.T) {
	got := buildNpmrc("http://host:8080/npm/r/", "tok")
	// The host in the auth line must not have a trailing slash.
	if !strings.Contains(got, "//host:8080/npm/r/:_authToken=tok") {
		t.Errorf("auth line malformed: %q", got)
	}
}

func TestBuildNpmrcStripsScheme(t *testing.T) {
	got := buildNpmrc("http://example.com/r/", "t")
	if !strings.HasPrefix(got, "registry=") {
		t.Errorf("missing registry: %q", got)
	}
	// host portion should have no scheme prefix.
	if !strings.Contains(got, "//example.com/r/:_authToken=t") {
		t.Errorf("scheme not stripped: %q", got)
	}
}

func TestScanTgzDirRecurses(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.tgz"))
	writeFile(t, filepath.Join(root, "sub", "b.tgz"))
	writeFile(t, filepath.Join(root, "c.txt"))

	files := ScanTgzDir(root)
	if len(files) != 2 {
		t.Fatalf("got %d files, want 2: %+v", len(files), files)
	}
}

func TestTgzPackageName(t *testing.T) {
	cases := map[string]string{
		// Plain package.
		"lodash-4.17.21.tgz": "lodash",
		// Scoped package: '@' is dropped and '/'→'-' by npm pack, so both
		// versions share the same safe-name group key.
		"my-scope-widgets-1.2.0.tgz": "my-scope-widgets",
		"my-scope-widgets-1.3.0.tgz": "my-scope-widgets",
		// Scoped multi-segment.
		"scope-sub-pkg-1.2.3.tgz": "scope-sub-pkg",
		// Names containing hyphens: only the LAST "-<version>" is stripped.
		"multi-part-name-2.0.0.tgz": "multi-part-name",
	}
	for filename, want := range cases {
		if got := tgzPackageName(filename); got != want {
			t.Errorf("tgzPackageName(%q) = %q, want %q", filename, got, want)
		}
	}
}

// TestGroupByPackageCoLocatesSamePackageVersions reproduces the sample-data
// scenario: @my-scope/widgets 1.2.0 + 1.3.0 must land in ONE group so they are
// published SERIALLY (npm registry packument is one document per package; a
// concurrent publish of a second version races and gets misreported as
// "already exists"). lodash must be its own group.
func TestGroupByPackageCoLocatesSamePackageVersions(t *testing.T) {
	files := []types.ScanFile{
		{FileName: "lodash-4.17.21.tgz"},
		{FileName: "my-scope-widgets-1.2.0.tgz"},
		{FileName: "my-scope-widgets-1.3.0.tgz"},
	}
	groups := groupByPackage(files)

	// 2 groups: lodash, my-scope-widgets.
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2: %+v", len(groups), groups)
	}
	// Find the widgets group and assert it holds both versions.
	for _, g := range groups {
		names := []string{}
		for _, f := range g {
			names = append(names, f.FileName)
		}
		if len(g) == 2 {
			sort.Strings(names)
			want := []string{"my-scope-widgets-1.2.0.tgz", "my-scope-widgets-1.3.0.tgz"}
			for i := range want {
				if names[i] != want[i] {
					t.Errorf("widgets group = %v, want %v", names, want)
				}
			}
		}
	}
}

func TestTgzDirSize(t *testing.T) {
	root := t.TempDir()
	writeFileSize(t, filepath.Join(root, "a.tgz"), 100)
	writeFileSize(t, filepath.Join(root, "sub", "b.tgz"), 250)
	writeFileSize(t, filepath.Join(root, "c.txt"), 999) // ignored
	if got := TgzDirSize(root); got != 350 {
		t.Errorf("TgzDirSize = %d, want 350", got)
	}
}

func TestTgzDirSizeNonexistent(t *testing.T) {
	if got := TgzDirSize(filepath.Join(t.TempDir(), "nope")); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestUploadEmptyDirNoCalls(t *testing.T) {
	root := t.TempDir()
	called := false
	Upload(UploadOptions{
		InputDir: root, AKURL: "http://x", Repo: "r", Token: "t", Method: "push",
		OnProgress: func(r types.UploadResult) { called = true },
	})
	// No files → Upload returns immediately without invoking akclient.
	if called {
		t.Error("OnProgress should not be called for empty dir")
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeFileSize(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, size)
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}
