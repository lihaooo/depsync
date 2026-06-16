// Package fsbrowser implements the server-side directory browser for the UI
// folder picker. On Windows, an empty/root request lists available drives.
package fsbrowser

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"depsync/internal/types"
)

// Browse resolves a path to a directory listing. On Windows an empty/root input
// returns the list of available drives (isDriveRoot=true).
func Browse(input string) (types.BrowseResult, error) {
	dir := strings.TrimSpace(input)

	// Empty request → drives (Windows) or root (Unix).
	if dir == "" || dir == "/" || dir == "\\" {
		if runtime.GOOS == "windows" {
			drives := listWindowsDrives()
			entries := make([]types.FsEntry, 0, len(drives))
			for _, d := range drives {
				entries = append(entries, types.FsEntry{Name: d, Path: d, IsDir: true})
			}
			return types.BrowseResult{Cwd: "", Entries: entries, Parent: nil, IsDriveRoot: true}, nil
		}
		dir = "/"
	}

	if _, err := os.Stat(dir); err != nil {
		// Climb to the deepest existing ancestor so a pre-filled path whose leaf
		// doesn't exist yet (e.g. a default output dir) still resolves.
		cur := dir
		for cur != "" {
			up := parentOf(cur)
			if up == cur || up == "" {
				cur = ""
				break
			}
			if info, err := os.Stat(up); err == nil && info.IsDir() {
				cur = up
				break
			}
			cur = up
		}
		if cur != "" {
			if info, err := os.Stat(cur); err == nil && info.IsDir() {
				dir = cur
			} else {
				return types.BrowseResult{}, errors.New("Path not found: " + dir)
			}
		} else {
			return types.BrowseResult{}, errors.New("Path not found: " + dir)
		}
	}

	cwd := dir
	if info, err := os.Stat(cwd); err == nil && !info.IsDir() {
		cwd = filepath.Dir(cwd)
	}

	entries := readEntries(cwd)
	parent := parentOf(cwd)
	var parentPtr *string
	if parent != "" {
		parentPtr = &parent
	}
	isDriveRoot := runtime.GOOS == "windows" && isWindowsDriveRoot(cwd)
	return types.BrowseResult{Cwd: cwd, Entries: entries, Parent: parentPtr, IsDriveRoot: isDriveRoot}, nil
}

func readEntries(cwd string) []types.FsEntry {
	dirEntries, err := os.ReadDir(cwd)
	if err != nil {
		return nil
	}
	entries := make([]types.FsEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		full := filepath.Join(cwd, de.Name())
		isDir := de.IsDir()
		var size int64
		if !isDir {
			if info, err := de.Info(); err == nil {
				size = info.Size()
			}
		}
		entries = append(entries, types.FsEntry{
			Name: de.Name(), Path: full, IsDir: isDir, Size: size,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries
}

func listWindowsDrives() []string {
	var drives []string
	for code := 'A'; code <= 'Z'; code++ {
		root := string(code) + `:\`
		if _, err := os.Stat(root); err == nil {
			drives = append(drives, root)
		}
	}
	return drives
}

func parentOf(p string) string {
	parent := filepath.Dir(p)
	if parent == p {
		return ""
	}
	return parent
}

func isWindowsDriveRoot(p string) bool {
	if len(p) < 2 {
		return false
	}
	if !strings.HasSuffix(p, `\`) && !strings.HasSuffix(p, `/`) {
		// filepath.Dir may strip the trailing slash; accept "C:" form too.
		if len(p) == 2 && p[1] == ':' {
			return true
		}
		return false
	}
	letter := p[0]
	return (letter >= 'A' && letter <= 'Z') || (letter >= 'a' && letter <= 'z')
}

// Mkdir creates a directory (and any missing parents) at dir. It is a no-op
// (returns success) when the directory already exists, so re-running an upload
// workflow that auto-creates its output dir is idempotent. Used by the folder
// picker's "new folder" action.
func Mkdir(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return errors.New("path is empty")
	}
	// Clean + make absolute so a relative/odd input can't escape the intended
	// location in surprising ways (MkdirAll already forbids traversal past root,
	// this just normalises the stored path).
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	return os.MkdirAll(abs, 0o755)
}
