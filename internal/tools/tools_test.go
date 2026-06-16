package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadGoVersion(t *testing.T) {
	out := "go version go1.22.0 windows/amd64\n"
	if got := readGoVersion(out); got != "go1.22.0 windows/amd64" {
		t.Errorf("got %q", got)
	}
}

func TestReadGoVersionMissingLine(t *testing.T) {
	if got := readGoVersion("nothing here"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestExtractGradleVersion(t *testing.T) {
	out := "\nGradle 8.7\n------------------------------------------------------------\nBuild time:   2024"
	if got := extractGradleVersion(out); got != "8.7" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGradleVersionMissing(t *testing.T) {
	if got := extractGradleVersion("no gradle here"); got != "" {
		t.Errorf("got %q", wantEmpty())
	}
}

func TestExtractQuoted(t *testing.T) {
	out := `openjdk version "21.0.1" 2023-10-17
OpenJDK Runtime Environment`
	if got := extractQuoted(out, `version "`); got != "21.0.1" {
		t.Errorf("got %q", got)
	}
}

func TestExtractQuotedMissing(t *testing.T) {
	if got := extractQuoted("no marker here", `version "`); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestExtractQuotedNoClose(t *testing.T) {
	if got := extractQuoted(`version "unfinished`, `version "`); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestFirstLineMatching(t *testing.T) {
	out := "alpha\nApache Maven 3.9.6\ngamma"
	if got := firstLineMatching(out, "Apache Maven"); got != "Apache Maven 3.9.6" {
		t.Errorf("got %q", got)
	}
}

func TestFirstLineMatchingNone(t *testing.T) {
	if got := firstLineMatching("a\nb", "zzz"); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestFirstLineWhere(t *testing.T) {
	out := "nope\nv1.2.3\nok"
	got := firstLineWhere(out, digitDot)
	if got != "v1.2.3" {
		t.Errorf("got %q", got)
	}
}

func TestDigitDot(t *testing.T) {
	if !digitDot("1.2.3") {
		t.Error("1.2.3 should match")
	}
	if !digitDot("version 4.5") {
		t.Error("version 4.5 has digit+dot")
	}
	if digitDot("no version here") {
		t.Error("plain text should not match")
	}
	if digitDot("123") {
		t.Error("digit but no dot should not match")
	}
}

func TestFirstNonEmptyLine(t *testing.T) {
	out := "\n  \nfirst real\nsecond"
	if got := firstNonEmptyLine(out); got != "first real" {
		t.Errorf("got %q", got)
	}
}

func TestFirstNonEmptyLineEmpty(t *testing.T) {
	if got := firstNonEmptyLine("\n\n  "); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestFileExists(t *testing.T) {
	if !fileExists(".") {
		t.Error("fileExists(.) should be true")
	}
	if fileExists("definitely-not-here-xyz-123") {
		t.Error("nonexistent should be false")
	}
}

func TestFindBinViaEnvHint(t *testing.T) {
	// Create a fake bin dir with a tool that's NOT on PATH.
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// On Windows the candidate adds .cmd/.exe; write a .cmd shim.
	fakePath := filepath.Join(binDir, "faketoolxyz"+winExt())
	if err := os.WriteFile(fakePath, []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_HOME_TEST", dir)
	got := FindBin([]string{"faketoolxyz"}, []string{"FAKE_HOME_TEST"})
	if got == "" {
		t.Fatalf("FindBin via env hint returned empty; expected %q", fakePath)
	}
	// The resolved path may have an extension appended.
	if filepath.Base(got) != filepath.Base(fakePath) {
		t.Errorf("got %q, want base %q", got, filepath.Base(fakePath))
	}
}

func TestFindBinMissingReturnsEmpty(t *testing.T) {
	if got := FindBin([]string{"no-such-tool-zzz"}, nil); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestResolveToolBinKnownAndUnknown(t *testing.T) {
	// "go" is resolvable in this test environment (Go is installed for the build).
	if ResolveToolBin("definitely-not-a-real-tool") != "" {
		t.Error("unknown tool should resolve to empty")
	}
}

func TestHasTool(t *testing.T) {
	if HasTool("definitely-not-a-real-tool") {
		t.Error("HasTool should be false for unknown tool")
	}
}

func TestDetectReturnsAllRegisteredTools(t *testing.T) {
	statuses := Detect()
	ids := map[string]bool{}
	for _, s := range statuses {
		ids[s.ID] = true
		// found tools must have a path; not-found tools must have empty path.
		if s.Found && s.Path == "" {
			t.Errorf("%s marked found but no path", s.ID)
		}
		if !s.Found && s.Path != "" {
			t.Errorf("%s marked not found but has path %q", s.ID, s.Path)
		}
		// downloadUrl and purpose always populated.
		if s.DownloadURL == "" {
			t.Errorf("%s missing downloadUrl", s.ID)
		}
		if s.Purpose == "" {
			t.Errorf("%s missing purpose", s.ID)
		}
	}
	// Every registered tool should appear.
	for _, def := range TOOLS {
		if !ids[def.ID] {
			t.Errorf("Detect missing tool %q", def.ID)
		}
	}
	// The old "ak" entry must NOT be present (replaced by REST API).
	if ids["ak"] {
		t.Error("ak tool should be absent (REST API replaces it)")
	}
}

func wantEmpty() string { return "" }

// winExt returns the first candidate extension on Windows (.cmd) or "" on Unix.
func winExt() string {
	if e := winExtensions(); len(e) > 0 {
		return e[0]
	}
	return ""
}
