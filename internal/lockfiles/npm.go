// Package lockfiles parses package-lock.json / pnpm-lock.yaml / yarn.lock /
// bun.lock into a deduped list of {name, version}. and
// the npm parser in src/npm.ts.
package lockfiles

import (
	"encoding/json"
	"regexp"
	"strings"

	"depsync/internal/types"
)

// ParseNpmLockfile parses package-lock.json v1/v2/v3 into a deduped list of
// {name, version}.
func ParseNpmLockfile(content string) ([]types.PackageInfo, error) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var pkgs []types.PackageInfo

	// v2/v3: top-level `packages` map keyed by node_modules path.
	if packages, ok := raw["packages"].(map[string]any); ok {
		for pkgPath, infoAny := range packages {
			info, ok := infoAny.(map[string]any)
			if !ok || pkgPath == "" {
				continue
			}
			if link, _ := info["link"].(bool); link {
				continue // symlinked workspace
			}
			name := strings.TrimPrefix(pkgPath, "node_modules/")
			if strings.Contains(name, "/node_modules/") {
				continue // nested under another package
			}
			version, _ := info["version"].(string)
			if version == "" {
				continue
			}
			// npm alias: a dependency may be installed under one name but
			// actually resolve to a different package (e.g. platform-specific
			// distributions like "@openai/codex-linux-x64" → real package
			// "@openai/codex" version "0.140.0-linux-x64"). The lockfile records
			// the REAL package name in the `name` field; the key path is only
			// the install alias. We must pack the REAL name, otherwise npm pack
			// 404s on a package that doesn't exist under the alias name.
			if realName, _ := info["name"].(string); realName != "" && realName != name {
				name = realName
			}
			clean := stripVersionPrefix(version)
			key := name + "@" + clean
			if !seen[key] {
				seen[key] = true
				pkgs = append(pkgs, types.PackageInfo{Name: name, Version: clean})
			}
		}
	}

	// v1 fallback: nested `dependencies` tree.
	if len(pkgs) == 0 {
		if deps, ok := raw["dependencies"].(map[string]any); ok {
			walkDepsV1(deps, seen, &pkgs)
		}
	}

	return pkgs, nil
}

func walkDepsV1(deps map[string]any, seen map[string]bool, pkgs *[]types.PackageInfo) {
	for name, infoAny := range deps {
		info, ok := infoAny.(map[string]any)
		if !ok {
			continue
		}
		version, _ := info["version"].(string)
		if version == "" {
			continue
		}
		key := name + "@" + version
		if !seen[key] {
			seen[key] = true
			*pkgs = append(*pkgs, types.PackageInfo{Name: name, Version: version})
		}
		if nested, ok := info["dependencies"].(map[string]any); ok {
			walkDepsV1(nested, seen, pkgs)
		}
	}
}

var npmVersionPrefix = regexp.MustCompile(`^(npm|file|link|git|github|workspace):`)

// stripVersionPrefix removes an optional registry alias prefix like "npm:...".
func stripVersionPrefix(v string) string {
	return npmVersionPrefix.ReplaceAllString(v, "")
}
