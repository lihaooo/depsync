// Package fsutil holds shared filesystem helpers: scanDir (recursive walk that
// produces POSIX-relative paths used as AK repo paths) and project root
// resolution.
package fsutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"depsync/internal/types"
)

// ScanFile is a discovered file with its repo-relative layout.
type ScanFile = types.ScanFile

// ScanDir walks rootDir recursively and returns files whose extension (case-
// insensitive, dot-prefixed) is in extensions. Returns POSIX relative paths and
// a DirPath with a trailing slash (suitable for AK --path). Skips entries whose
// name starts with ".ak-tmp".
func ScanDir(rootDir string, extensions []string) []ScanFile {
	extSet := buildExtSet(extensions)
	var out []ScanFile
	walk(rootDir, rootDir, extSet, &out)
	return out
}

func walk(rootDir, current string, extSet map[string]bool, out *[]ScanFile) {
	entries, err := os.ReadDir(current)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".ak-tmp") {
			continue
		}
		full := filepath.Join(current, name)
		if entry.IsDir() {
			walk(rootDir, full, extSet, out)
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if len(extSet) > 0 {
			ext := extLower(name)
			if !extSet[ext] {
				continue
			}
		}
		rel := relativePosix(rootDir, full)
		idx := strings.LastIndexByte(rel, '/')
		dirPath := ""
		if idx >= 0 {
			dirPath = rel[:idx+1]
		}
		*out = append(*out, ScanFile{
			AbsPath:  full,
			RelPath:  rel,
			DirPath:  dirPath,
			FileName: name,
			Size:     info.Size(),
		})
	}
}

func buildExtSet(extensions []string) map[string]bool {
	set := make(map[string]bool, len(extensions))
	for _, e := range extensions {
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		set[strings.ToLower(e)] = true
	}
	return set
}

func extLower(name string) string {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return ""
	}
	return strings.ToLower(name[dot:])
}

// relativePosix returns a POSIX-style path (forward slashes) of target relative
// to base, normalizing Windows backslashes.
func relativePosix(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		rel = target
	}
	if runtime.GOOS == "windows" {
		rel = filepath.ToSlash(rel)
	}
	return rel
}

// ProjectRoot returns the directory holding the executable (production) or, in
// dev, falls back to the working directory.
func ProjectRoot() string {
	exe, err := os.Executable()
	if err == nil && exe != "" {
		return filepath.Dir(exe)
	}
	wd, err := os.Getwd()
	if err == nil {
		return wd
	}
	return "."
}
