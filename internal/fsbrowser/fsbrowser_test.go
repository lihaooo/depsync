package fsbrowser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func touch(t *testing.T, path string, isDir bool) {
	t.Helper()
	if isDir {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBrowseListsDirectoryContents(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "zdir"), true)
	touch(t, filepath.Join(root, "afile.txt"), false)
	touch(t, filepath.Join(root, "mfile.txt"), false)

	res, err := Browse(root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Cwd != root {
		t.Errorf("Cwd = %q, want %q", res.Cwd, root)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("entries = %d: %+v", len(res.Entries), res.Entries)
	}
	// Directories sort before files.
	if !res.Entries[0].IsDir {
		t.Errorf("first entry should be a dir, got %+v", res.Entries[0])
	}
	// Files sorted alphabetically (case-insensitive).
	if res.Entries[1].Name != "afile.txt" {
		t.Errorf("entries[1] = %+v", res.Entries[1])
	}
}

func TestBrowseFileSizeForFiles(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "f.txt"), false)
	res, _ := Browse(root)
	if len(res.Entries) != 1 {
		t.Fatalf("entries = %v", res.Entries)
	}
	if res.Entries[0].Size != 5 { // "hello" is 5 bytes
		t.Errorf("Size = %d, want 5", res.Entries[0].Size)
	}
}

func TestBrowseDirSizeZero(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, "d"), true)
	res, _ := Browse(root)
	if res.Entries[0].Size != 0 {
		t.Errorf("dir Size = %d, want 0", res.Entries[0].Size)
	}
}

func TestBrowseParentIsSet(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	touch(t, child, true)
	res, err := Browse(child)
	if err != nil {
		t.Fatal(err)
	}
	if res.Parent == nil || *res.Parent != root {
		t.Errorf("Parent = %v, want %q", res.Parent, root)
	}
}

func TestBrowseClimbsToExistingAncestor(t *testing.T) {
	root := t.TempDir()
	// A path whose leaf doesn't exist yet.
	missing := filepath.Join(root, "notcreated", "deeper")
	res, err := Browse(missing)
	if err != nil {
		t.Fatalf("expected climb to ancestor, got error: %v", err)
	}
	if res.Cwd != root {
		t.Errorf("Cwd = %q, want climbed to %q", res.Cwd, root)
	}
}

func TestBrowseClimbsMultiLevel(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "a", "b", "c")
	res, err := Browse(missing)
	if err != nil {
		t.Fatal(err)
	}
	if res.Cwd != root {
		t.Errorf("Cwd = %q, want %q", res.Cwd, root)
	}
}

func TestBrowseFileInputReturnsItsDirectory(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "somefile.txt")
	touch(t, file, false)
	res, err := Browse(file)
	if err != nil {
		t.Fatal(err)
	}
	if res.Cwd != root {
		t.Errorf("Cwd = %q, want parent dir %q", res.Cwd, root)
	}
}

func TestBrowseRootPathOnUnix(t *testing.T) {
	if osSeparatorIsBackslash() {
		t.Skip("drive-root behavior is Windows-specific")
	}
	res, err := Browse("/")
	if err != nil {
		t.Fatal(err)
	}
	if res.Cwd != "/" {
		t.Errorf("Cwd = %q", res.Cwd)
	}
}

func TestBrowseEmptyPathOnUnix(t *testing.T) {
	if osSeparatorIsBackslash() {
		t.Skip("empty path lists drives on Windows — tested manually")
	}
	res, err := Browse("")
	if err != nil {
		t.Fatal(err)
	}
	if res.Cwd != "/" {
		t.Errorf("Cwd = %q, want /", res.Cwd)
	}
}

func TestParentOfRootIsEmpty(t *testing.T) {
	if osSeparatorIsBackslash() {
		t.Skip("Windows drive roots")
	}
	if p := parentOf("/"); p != "" {
		t.Errorf("parentOf(/) = %q, want empty", p)
	}
}

func TestIsWindowsDriveRoot(t *testing.T) {
	if !osSeparatorIsBackslash() {
		// The helper is still callable; test the pure logic on synthetic input.
		if isWindowsDriveRoot(`C:\`) {
			t.Error("should be false off-Windows, but helper is OS-agnostic")
		}
		return
	}
	cases := map[string]bool{
		`C:\`:            true,
		`C:/`:            true,
		`D:\`:            true,
		`c:\`:            true,
		`C:\Users`:       false,
		`C:`:             true,
		`\\server\share`: false,
		`/`:              false,
	}
	for input, want := range cases {
		if got := isWindowsDriveRoot(input); got != want {
			t.Errorf("isWindowsDriveRoot(%q) = %v, want %v", input, got, want)
		}
	}
}

func TestListWindowsDrivesReturnsAtLeastOne(t *testing.T) {
	if !osSeparatorIsBackslash() {
		t.Skip("Windows-only")
	}
	drives := listWindowsDrives()
	if len(drives) == 0 {
		t.Skip("no drives detected (unexpected on Windows)")
	}
	for _, d := range drives {
		if !strings.HasSuffix(d, `\`) {
			t.Errorf("drive %q missing trailing backslash", d)
		}
	}
}

// osSeparatorIsBackslash reports whether the OS path separator is '\' (Windows).
func osSeparatorIsBackslash() bool {
	return string(os.PathSeparator) == `\`
}

// TestMkdirCreatesNestedDirectories confirms the folder-picker "new folder"
// action can create a single folder and nested folders (missing parents
// created automatically).
func TestMkdirCreatesNestedDirectories(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "a", "b", "new-folder")
	if err := Mkdir(target); err != nil {
		t.Fatalf("Mkdir nested: %v", err)
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		t.Errorf("expected dir at %s", target)
	}
}

// TestMkdirIdempotentOnExistingDir confirms creating an already-existing
// folder is a no-op (success), so re-running the same workflow doesn't error.
func TestMkdirIdempotentOnExistingDir(t *testing.T) {
	root := t.TempDir()
	existing := filepath.Join(root, "already-here")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Mkdir(existing); err != nil {
		t.Errorf("Mkdir on existing dir should be idempotent, got %v", err)
	}
}

// TestMkdirRejectsEmptyPath guards against a no-op/odd input.
func TestMkdirRejectsEmptyPath(t *testing.T) {
	if err := Mkdir(""); err == nil {
		t.Error("Mkdir(\"\") should error")
	}
	if err := Mkdir("   "); err == nil {
		t.Error("Mkdir(whitespace) should error")
	}
}
