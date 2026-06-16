package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func relPaths(files []ScanFile) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.RelPath
	}
	sort.Strings(out)
	return out
}

func TestScanDirCollectsByExtension(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.jar"))
	writeFile(t, filepath.Join(root, "a.pom"))
	writeFile(t, filepath.Join(root, "ignore.txt"))
	writeFile(t, filepath.Join(root, "sub", "b.jar"))

	files := ScanDir(root, []string{".jar", ".pom"})
	got := relPaths(files)
	want := []string{"a.jar", "a.pom", "sub/b.jar"}
	if runtime.GOOS == "windows" {
		// ScanDir already returns POSIX paths, so this should match.
	}
	if len(got) != 3 {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestScanDirSkipsAkTmp(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "keep.jar"))
	writeFile(t, filepath.Join(root, ".ak-tmp123", "skip.jar"))
	writeFile(t, filepath.Join(root, ".ak-tmp-xyz.jar"))

	files := ScanDir(root, []string{".jar"})
	got := relPaths(files)
	if len(got) != 1 || got[0] != "keep.jar" {
		t.Fatalf("got %v, want [keep.jar]", got)
	}
}

func TestScanDirExtensionCaseInsensitive(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "upper.JAR"))
	writeFile(t, filepath.Join(root, "mixed.Jar"))
	writeFile(t, filepath.Join(root, "lower.jar"))

	files := ScanDir(root, []string{".jar"})
	if len(files) != 3 {
		t.Fatalf("got %d files, want 3: %v", len(files), relPaths(files))
	}
}

func TestScanDirDirPathHasTrailingSlash(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "sub", "x.jar"))

	files := ScanDir(root, []string{".jar"})
	if len(files) != 1 {
		t.Fatalf("got %v", files)
	}
	if files[0].DirPath != "sub/" {
		t.Errorf("DirPath = %q, want %q", files[0].DirPath, "sub/")
	}
	if files[0].FileName != "x.jar" {
		t.Errorf("FileName = %q", files[0].FileName)
	}
}

func TestScanDirTopLevelFileHasEmptyDirPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "top.jar"))

	files := ScanDir(root, []string{".jar"})
	if len(files) != 1 {
		t.Fatalf("got %v", files)
	}
	if files[0].DirPath != "" {
		t.Errorf("DirPath = %q, want empty", files[0].DirPath)
	}
}

func TestScanDirAbsPathIsAbsolute(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "x.jar"))
	files := ScanDir(root, []string{".jar"})
	if len(files) != 1 {
		t.Fatalf("got %v", files)
	}
	if !filepath.IsAbs(files[0].AbsPath) {
		t.Errorf("AbsPath not absolute: %q", files[0].AbsPath)
	}
}

func TestScanDirEmptyExtensionsReturnsAllFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"))
	writeFile(t, filepath.Join(root, "b.log"))
	writeFile(t, filepath.Join(root, "noext"))

	files := ScanDir(root, nil)
	if len(files) != 3 {
		t.Fatalf("got %d files, want 3: %v", len(files), relPaths(files))
	}
}

func TestScanDirExtensionsWithoutDotPrefix(t *testing.T) {
	// Extensions supplied without a leading dot should still match.
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.jar"))
	writeFile(t, filepath.Join(root, "b.txt"))
	files := ScanDir(root, []string{"jar"})
	if len(files) != 1 || files[0].FileName != "a.jar" {
		t.Fatalf("got %v", files)
	}
}

func TestScanDirNonexistentRootReturnsEmpty(t *testing.T) {
	files := ScanDir(filepath.Join(t.TempDir(), "nope"), []string{".jar"})
	if len(files) != 0 {
		t.Fatalf("expected empty, got %v", files)
	}
}

func TestScanDirPosixSeparators(t *testing.T) {
	// Nested path must use forward slashes regardless of OS.
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "deep", "nest", "x.jar"))
	files := ScanDir(root, []string{".jar"})
	if len(files) != 1 {
		t.Fatalf("got %v", files)
	}
	if strings.Contains(files[0].RelPath, "\\") {
		t.Errorf("RelPath has backslashes: %q", files[0].RelPath)
	}
	if !strings.Contains(files[0].RelPath, "/") {
		t.Errorf("RelPath not POSIX: %q", files[0].RelPath)
	}
}

func TestProjectRootReturnsNonEmpty(t *testing.T) {
	r := ProjectRoot()
	if r == "" {
		t.Fatal("ProjectRoot empty")
	}
}
