package lockfiles

import (
	"regexp"
	"strings"

	"depsync/internal/types"
)

// Format identifies which lockfile format produced a package list.
type Format string

const (
	FormatNpm     Format = "npm"
	FormatPnpm    Format = "pnpm"
	FormatYarn    Format = "yarn"
	FormatBun     Format = "bun"
	FormatUnknown Format = "unknown"
)

// Result is the output of DetectAndParse.
type Result struct {
	Packages []types.PackageInfo
	Format   Format
}

var (
	digitRe      = regexp.MustCompile(`\d`)
	whitespaceRe = regexp.MustCompile(`\s`)
	// indentedVerRe detects a yarn-like `  version "X"` / `  version: X` line
	// anywhere in the content (multiline, hence the (?m) flag). Used as a content
	// sniff when no filename hint is available.
	indentedVerRe = regexp.MustCompile(`(?m)^[ \t]+version\b`)
	quoteRe       = regexp.MustCompile(`^['"]|['"]$`)
)

// stripQuotes removes a single layer of surrounding quotes.
func stripQuotes(s string) string {
	return quoteRe.ReplaceAllString(s, "")
}

// validVersion: contains a digit, no whitespace, < 200 chars.
func validVersion(v string) bool {
	if v == "" || len(v) >= 200 {
		return false
	}
	if !digitRe.MatchString(v) {
		return false
	}
	return !whitespaceRe.MatchString(v)
}

// dedupe keeps the first occurrence of each name@version, dropping empty names.
func dedupe(pkgs []types.PackageInfo) []types.PackageInfo {
	seen := make(map[string]bool, len(pkgs))
	out := make([]types.PackageInfo, 0, len(pkgs))
	for _, p := range pkgs {
		if p.Name == "" {
			continue
		}
		key := p.Name + "@" + p.Version
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, p)
	}
	return out
}

// DetectAndParse picks the right parser by filename hint, then by content sniff.
// — filename hints win over the `{`
// content sniff because bun.lock is also JSON-like.
func DetectAndParse(filename, content string) Result {
	name := strings.ToLower(filename)
	text := strings.TrimSpace(content)
	format := FormatUnknown
	var packages []types.PackageInfo
	var err error

	defer func() {
		// recover guards against panics in any parser .
		if r := recover(); r != nil {
			packages = nil
			format = FormatUnknown
		}
	}()

	switch {
	case strings.Contains(name, "pnpm-lock") || strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml"):
		format = FormatPnpm
		packages = ParsePnpmLock(content)
	case strings.Contains(name, "bun.lock"):
		format = FormatBun
		packages = ParseBunLock(content)
	case strings.Contains(name, "yarn.lock"):
		format = FormatYarn
		packages = ParseYarnLock(content)
	case strings.HasSuffix(name, ".json") || strings.Contains(name, "package-lock") || strings.HasPrefix(text, "{"):
		format = FormatNpm
		packages, err = ParseNpmLockfile(content)
		if err != nil {
			packages = nil
			format = FormatUnknown
		}
	case indentedVerRe.MatchString(content):
		format = FormatYarn
		packages = ParseYarnLock(content)
	default:
		format = FormatPnpm
		packages = ParsePnpmLock(content)
	}

	return Result{Packages: dedupe(packages), Format: format}
}
