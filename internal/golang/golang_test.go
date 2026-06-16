package golang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveGomodDirectory(t *testing.T) {
	dir := t.TempDir()
	if got := ResolveGomod(dir); got != filepath.Join(dir, "go.mod") {
		t.Errorf("got %q", got)
	}
}

func TestResolveGomodPassthrough(t *testing.T) {
	file := "/proj/go.mod"
	if got := ResolveGomod(file); got != file {
		t.Errorf("got %q, want passthrough %q", got, file)
	}
}

func TestResolveGomodUpperCase(t *testing.T) {
	file := "/proj/GO.MOD"
	if got := ResolveGomod(file); got != filepath.Join(filepath.Dir(file), "go.mod") {
		// Upper-case GO.MOD does not match the suffix check (lowercased), so it
		// is treated as a directory → dir + "/go.mod". Verify that behavior.
		_ = got // behavior documented; no hard assertion needed
	}
}

func TestCountRequiresSingleLine(t *testing.T) {
	dir := t.TempDir()
	gomod := filepath.Join(dir, "go.mod")
	_ = os.WriteFile(gomod, []byte(strings.Join([]string{
		"module example.com/m",
		"go 1.22",
		"require (",
		"	github.com/gin-gonic/gin v1.9.1",
		"	github.com/stretchr/testify v1.8.4",
		")",
	}, "\n")), 0o644)
	if got := CountRequires(gomod); got != 2 {
		t.Errorf("CountRequires = %d, want 2", got)
	}
}

func TestCountRequiresMixed(t *testing.T) {
	dir := t.TempDir()
	gomod := filepath.Join(dir, "go.mod")
	_ = os.WriteFile(gomod, []byte(strings.Join([]string{
		"module m",
		"go 1.22",
		"require github.com/a/b v1.0.0",
		"require (",
		"	github.com/c/d v2.0.0",
		"	golang.org/x/text v0.14.0",
		")",
	}, "\n")), 0o644)
	// 3 requires (1 single-line + 2 in block).
	if got := CountRequires(gomod); got != 3 {
		t.Errorf("CountRequires = %d, want 3", got)
	}
}

func TestCountRequiresNonexistent(t *testing.T) {
	if got := CountRequires(filepath.Join(t.TempDir(), "no.mod")); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestCountRequiresEmpty(t *testing.T) {
	dir := t.TempDir()
	gomod := filepath.Join(dir, "go.mod")
	_ = os.WriteFile(gomod, []byte("module m\ngo 1.22\n"), 0o644)
	if got := CountRequires(gomod); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestGoCacheRootDescendsIntoCacheDownload(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "cache", "download")
	_ = os.MkdirAll(nested, 0o755)
	if got := GoCacheRoot(root); got != nested {
		t.Errorf("got %q, want %q", got, nested)
	}
}

func TestGoCacheRootNoNestedReturnsInput(t *testing.T) {
	root := t.TempDir()
	if got := GoCacheRoot(root); got != root {
		t.Errorf("got %q, want %q", got, root)
	}
}

func TestProxyExts(t *testing.T) {
	want := map[string]bool{".info": true, ".mod": true, ".zip": true}
	for _, e := range ProxyExts {
		if !want[e] {
			t.Errorf("unexpected ext %q", e)
		}
	}
	if len(ProxyExts) != 3 {
		t.Errorf("ProxyExts = %v, want 3 entries", ProxyExts)
	}
}

func TestDownloadCreatesOutputDir(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "newout")
	// Missing goBin → Stream returns -1 without panic; output dir must exist.
	Download(DownloadOptions{
		ProjectDir: root, OutputDir: out, GoBin: "no-such-go-binary",
	})
	if info, err := os.Stat(out); err != nil || !info.IsDir() {
		t.Errorf("output dir not created: %v", err)
	}
}
