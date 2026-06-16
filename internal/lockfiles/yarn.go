package lockfiles

import (
	"regexp"
	"strings"

	"depsync/internal/types"
)

// ParseYarnLock parses yarn.lock v1 + Berry. Headers at column 0 list one or
// more specs (`"spec1", "spec2":`); the body holds `version "X"` (v1) or
// `version: X` (Berry). The package name is taken from the first spec.
func ParseYarnLock(content string) []types.PackageInfo {
	lines := strings.Split(content, "\n")
	var pkgs []types.PackageInfo
	var names []string
	headerRe := regexp.MustCompile(`^[^\s]`)
	blankOrCommentRe := regexp.MustCompile(`^\s*$|^\s*#`)
	versionRe := regexp.MustCompile(`^[ \t]+version[ \t]*[:=]?[ \t]*"?([^"\s]+)"?`)
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if blankOrCommentRe.MatchString(line) {
			continue
		}
		if headerRe.MatchString(line) {
			header := strings.TrimSuffix(strings.TrimSpace(line), ":")
			if header == "" {
				names = nil
				continue
			}
			names = nil
			for _, spec := range strings.Split(header, ",") {
				if name := specToName(stripQuotes(strings.TrimSpace(spec))); name != "" {
					names = append(names, name)
				}
			}
			continue
		}
		if vm := versionRe.FindStringSubmatch(line); vm != nil && len(names) > 0 {
			if validVersion(vm[1]) {
				for _, name := range names {
					pkgs = append(pkgs, types.PackageInfo{Name: name, Version: vm[1]})
				}
			}
			names = nil
		}
	}
	return dedupe(pkgs)
}

// specToName extracts the package name from a yarn spec (e.g.
// "@babel/core@^7.0.0" → "@babel/core", "lodash@4.17.21" → "lodash").
func specToName(spec string) string {
	if spec == "" {
		return ""
	}
	if spec[0] == '@' {
		// Scoped: find the second '@' (the one separating name from version).
		if i := strings.IndexByte(spec[1:], '@'); i >= 0 {
			return spec[:1+i] // exclude the '@'
		}
		return spec
	}
	if i := strings.IndexByte(spec, '@'); i > 0 {
		return spec[:i]
	}
	return spec
}
