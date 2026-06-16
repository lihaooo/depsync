package lockfiles

import (
	"encoding/json"
	"regexp"
	"strings"

	"depsync/internal/types"
)

// ParseBunLock parses bun.lock (Bun ≥1.2 relaxed JSON). The `packages` object
// maps name -> [ "name@version", tarballUrl, deps, integrity ]; we read name
// and version from the first array element.
func ParseBunLock(content string) []types.PackageInfo {
	j, err := parseJSONTolerant(content)
	if err != nil {
		return nil
	}
	root, ok := j.(map[string]any)
	if !ok {
		return nil
	}
	packages, ok := root["packages"].(map[string]any)
	if !ok {
		return nil
	}
	var pkgs []types.PackageInfo
	for _, value := range packages {
		var spec string
		switch v := value.(type) {
		case []any:
			if len(v) > 0 {
				if s, ok := v[0].(string); ok {
					spec = s
				}
			}
		case string:
			spec = v
		}
		if spec == "" {
			continue
		}
		if parsed := parseSpec(spec); parsed != nil && validVersion(parsed.Version) {
			pkgs = append(pkgs, *parsed)
		}
	}
	return dedupe(pkgs)
}

// parseSpec decodes "name@version" / "@scope/name@version", stripping a source
// prefix like "npm:". For scoped packages the separating '@' is the second one.
func parseSpec(spec string) *types.PackageInfo {
	var at int
	if spec != "" && spec[0] == '@' {
		// Scoped: the '@' separating name from version is the second one.
		if i := strings.IndexByte(spec[1:], '@'); i >= 0 {
			at = 1 + i
		} else {
			return nil
		}
	} else {
		i := strings.IndexByte(spec, '@')
		if i <= 0 {
			return nil
		}
		at = i
	}
	name := spec[:at]
	version := spec[at+1:]
	if m := sourcePrefixRe.FindStringSubmatch(version); m != nil {
		version = m[1]
	}
	return &types.PackageInfo{Name: name, Version: version}
}

var sourcePrefixRe = regexp.MustCompile(`^(?:npm|file|tarball|workspace|git|github|link|patch):(.+)$`)

// parseJSONTolerant parses Bun's relaxed JSON (trailing commas). It never strips
// `//` (which would destroy https:// URLs inside strings).
func parseJSONTolerant(text string) (any, error) {
	cleaned := trailingCommaRe.ReplaceAllString(text, "$1")
	var v any
	if err := json.Unmarshal([]byte(cleaned), &v); err != nil {
		return nil, err
	}
	return v, nil
}

var trailingCommaRe = regexp.MustCompile(`,(\s*[}\]])`)
