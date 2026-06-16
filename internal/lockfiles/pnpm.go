package lockfiles

import (
	"regexp"
	"strings"

	"depsync/internal/types"
)

// ParsePnpmLock parses pnpm-lock.yaml v5/v6/v9. Only the top-level `packages:`
// map is read; keys are `/name/version` (v5/v6) or `name@version` (v9), with
// peer/patch suffixes stripped.
func ParsePnpmLock(content string) []types.PackageInfo {
	lines := strings.Split(content, "\n")
	var pkgs []types.PackageInfo
	inPackages := false
	pkgKeyRe := regexp.MustCompile(`^  (\S[^:]*):`)
	for _, line := range lines {
		if packagesHeaderRe.MatchString(line) {
			inPackages = true
			continue
		}
		if !inPackages {
			continue
		}
		// A new top-level key (column 0, non-space) ends the packages block.
		if len(line) > 0 && line[0] != ' ' && line[0] != '\t' && line[0] != '\r' {
			inPackages = false
			continue
		}
		m := pkgKeyRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		parsed := parsePnpmKey(stripQuotes(m[1]))
		if parsed != nil && validVersion(parsed.Version) {
			pkgs = append(pkgs, *parsed)
		}
	}
	return dedupe(pkgs)
}

var packagesHeaderRe = regexp.MustCompile(`^packages:\s*$`)

// parsePnpmKey decodes one pnpm package key into {name, version}.
//
// pnpm encodes keys two ways depending on lockfile version:
//
//	v5/v6: /name/version(_peername@peerver)        e.g. /@babel/core/7.20.5
//	v9:    name@version                              e.g. '@types/babel__core@7.20.5'
//
// Peer/patch suffixes `_...` (parenthesised or underscore-joined) only ever
// appear in the v5/v6 SLASH-style form. They MUST NOT be stripped from v9
// @-style keys, because a name like '@types/babel__core' legitimately contains
// double underscores (pnpm's encoding of a scoped dependency whose original
// name had a '/', e.g. @babel/core → @types/babel__core). Stripping at the
// first '_' truncated such names to '@types/babel' and made the download fail.
func parsePnpmKey(rawKey string) *types.PackageInfo {
	k := strings.TrimPrefix(rawKey, "/") // drop leading slash (v5/v6)
	// Strip parenthesised peer/patch suffixes (both styles): '/foo/1.0.0(bar@2.0)'.
	if i := strings.IndexByte(k, '('); i >= 0 {
		k = k[:i]
	}
	if i := strings.IndexByte(k, '['); i >= 0 {
		k = k[:i]
	}

	// v5/v6 slash-style: name/version[_peername@peerver...]. Only here do we
	// strip the underscore-joined peer suffix — and only the SUFFIX, by looking
	// for the version segment (starts with a digit) first.
	if strings.Contains(rawKey, "/") {
		segs := strings.Split(k, "/")
		for i := 1; i < len(segs); i++ {
			seg := segs[i]
			if idx := strings.IndexByte(seg, '_'); idx >= 0 {
				seg = seg[:idx] // drop peer suffix on the version segment
			}
			if len(seg) > 0 && seg[0] >= '0' && seg[0] <= '9' {
				return &types.PackageInfo{Name: strings.Join(segs[:i], "/"), Version: seg}
			}
		}
	}

	// v9 @-style: name@version. Names may contain '@' only at the very start
	// (scope) and the version is after the LAST '@'. Do NOT touch underscores —
	// '@types/babel__core' is a valid, complete name.
	if at := strings.LastIndexByte(k, '@'); at > 0 {
		name := k[:at]
		version := k[at+1:]
		if validVersion(version) && strings.Contains(version, ".") {
			return &types.PackageInfo{Name: name, Version: version}
		}
	}
	return nil
}
