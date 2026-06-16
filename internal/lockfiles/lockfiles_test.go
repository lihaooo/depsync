package lockfiles

import (
	"sort"
	"strings"
	"testing"

	"depsync/internal/types"
)

// lines joins arguments with newlines, so the linter cannot collapse the
// content into a raw string literal (which would turn \n into two characters).
func lines(parts ...string) string {
	return strings.Join(parts, "\n")
}

func names(pkgs []types.PackageInfo) []string {
	out := make([]string, len(pkgs))
	for i, p := range pkgs {
		out[i] = p.Name + "@" + p.Version
	}
	sort.Strings(out)
	return out
}

func assertEqual(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// TestPnpmV9UnderscoreNames reproduces the reported bug: '@types/babel__core'
// was truncated at the first '_' to '@types/babel' (a non-existent package),
// so its tarball never downloaded. Names with double underscores are pnpm's
// encoding of scoped dependencies (e.g. @babel/core → @types/babel__core) and
// must be preserved verbatim.
func TestPnpmV9UnderscoreNames(t *testing.T) {
	c := lines(
		"lockfileVersion: '9.0'",
		"",
		"packages:",
		"",
		"  '@types/babel__core@7.20.5':",
		"    resolution: {integrity: sha512-aaa}",
		"",
		"  '@types/babel__generator@7.27.0':",
		"    resolution: {integrity: sha512-bbb}",
		"",
		"  '@types/babel__template@7.4.4':",
		"    resolution: {integrity: sha512-ccc}",
		"",
		"  '@types/node@20.11.0':",
		"    resolution: {integrity: sha512-ddd}",
		"",
	)
	got := names(ParsePnpmLock(c))
	want := []string{
		"@types/babel__core@7.20.5",
		"@types/babel__generator@7.27.0",
		"@types/babel__template@7.4.4",
		"@types/node@20.11.0",
	}
	assertEqual(t, got, want)
}

// TestPnpmV5SlashStylePeerSuffix confirms the fix did NOT regress the v5/v6
// slash-style peer-suffix stripping: '/foo/1.0.0_bar@2.0' must resolve to
// foo@1.0.0, keeping the underscore suffix handling for that key style.
func TestPnpmV5SlashStylePeerSuffix(t *testing.T) {
	c := lines(
		"lockfileVersion: 5.4",
		"",
		"packages:",
		"",
		"  /lodash/4.17.21:",
		"    dev: false",
		"",
		"  /@babel/core/7.22.0_@babel+runtime@7.22.0:",
		"    dev: false",
		"",
		"  /react/18.2.0_react-dom@18.2.0:",
		"    dev: false",
		"",
	)
	got := names(ParsePnpmLock(c))
	want := []string{
		"@babel/core@7.22.0",
		"lodash@4.17.21",
		"react@18.2.0",
	}
	assertEqual(t, got, want)
}

func TestNpmV3(t *testing.T) {
	c := `{"name":"t","lockfileVersion":3,"packages":{"node_modules/lodash":{"version":"4.17.21"},"node_modules/@babel/core":{"version":"7.22.0"}}}`
	pkgs, err := ParseNpmLockfile(c)
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, names(pkgs), []string{"@babel/core@7.22.0", "lodash@4.17.21"})
}

func TestNpmSkipsRootNestedLinks(t *testing.T) {
	c := `{"lockfileVersion":3,"packages":{"":{"name":"root"},"node_modules/a/node_modules/b":{"version":"1.0.0"},"node_modules/c":{"version":"2.0.0","link":true},"node_modules/d":{"version":"3.0.0"}}}`
	pkgs, _ := ParseNpmLockfile(c)
	assertEqual(t, names(pkgs), []string{"d@3.0.0"})
}

func TestNpmV1Recursive(t *testing.T) {
	c := `{"lockfileVersion":1,"dependencies":{"lodash":{"version":"4.17.21","dependencies":{"deep-equal":{"version":"2.2.3"}}}}}`
	pkgs, _ := ParseNpmLockfile(c)
	assertEqual(t, names(pkgs), []string{"deep-equal@2.2.3", "lodash@4.17.21"})
}

// TestNpmAliasUsesRealName reproduces the @openai/codex download failure:
// platform-specific packages are installed under an alias name (e.g.
// "@openai/codex-linux-x64") but the REAL package is "@openai/codex" at a
// platform-tagged version (e.g. "0.140.0-linux-x64"). The lockfile stores the
// real name in the `name` field. Without using it, `npm pack` 404s because no
// package named "@openai/codex-linux-x64" exists on the registry.
func TestNpmAliasUsesRealName(t *testing.T) {
	c := `{
		"lockfileVersion": 3,
		"packages": {
			"node_modules/@openai/codex-linux-x64": {
				"name": "@openai/codex",
				"version": "0.140.0-linux-x64",
				"os": ["linux"],
				"cpu": ["x64"],
				"optional": true
			},
			"node_modules/@openai/codex-darwin-arm64": {
				"name": "@openai/codex",
				"version": "0.140.0-darwin-arm64",
				"optional": true
			},
			"node_modules/lodash": {
				"version": "4.17.21"
			}
		}
	}`
	pkgs, err := ParseNpmLockfile(c)
	if err != nil {
		t.Fatal(err)
	}
	got := names(pkgs)
	// Both platform variants resolve to the REAL name "@openai/codex" but at
	// different platform-tagged versions, so they stay as separate entries.
	assertEqual(t, got, []string{
		"@openai/codex@0.140.0-darwin-arm64",
		"@openai/codex@0.140.0-linux-x64",
		"lodash@4.17.21",
	})
}

// TestNpmAliasWithoutNameField confirms a normal package (no `name` field)
// still uses the path-derived name — the alias fix must not break the common
// case where the key path IS the real name.
func TestNpmAliasWithoutNameField(t *testing.T) {
	c := `{
		"lockfileVersion": 3,
		"packages": {
			"node_modules/@babel/core": {"version": "7.22.0"},
			"node_modules/react": {"version": "18.2.0"}
		}
	}`
	pkgs, _ := ParseNpmLockfile(c)
	assertEqual(t, names(pkgs), []string{"@babel/core@7.22.0", "react@18.2.0"})
}

func TestPnpmSlashStylePeerSuffix(t *testing.T) {
	c := lines(
		"lockfileVersion: 6.0",
		"",
		"packages:",
		"",
		"  /lodash/4.17.21:",
		`    resolution: {integrity: x}`,
		"",
		"  /@babel/core/7.22.0:",
		`    resolution: {integrity: x}`,
		"",
		"  /react/18.2.0/react-dom@18.2.0:",
		`    resolution: {integrity: x}`,
		"",
	)
	pkgs := ParsePnpmLock(c)
	assertEqual(t, names(pkgs), []string{"@babel/core@7.22.0", "lodash@4.17.21", "react@18.2.0"})
}

func TestPnpmV9AtStyleScoped(t *testing.T) {
	c := lines(
		"lockfileVersion: '9.0'",
		"",
		"packages:",
		"",
		"  '@babel/code-frame@7.22.13':",
		`    engines: {node: '>=6.9.0'}`,
		"",
		"  lodash@4.17.21: {}",
		"",
		"  '@scope/pkg@1.2.3[react-dom@18.2.0]':",
		"    deprecated: x",
		"",
	)
	pkgs := ParsePnpmLock(c)
	assertEqual(t, names(pkgs), []string{"@babel/code-frame@7.22.13", "@scope/pkg@1.2.3", "lodash@4.17.21"})
}

func TestYarnV1MultiSpec(t *testing.T) {
	c := lines(
		"# AUTO",
		"lodash@^4.17.21:",
		`  version "4.17.21"`,
		`  resolved "x"`,
		"",
		`"@babel/code-frame@^7.22.0", "@babel/code-frame@^7.0.0":`,
		`  version "7.22.13"`,
		`  resolved "y"`,
		"",
	)
	pkgs := ParseYarnLock(c)
	assertEqual(t, names(pkgs), []string{"@babel/code-frame@7.22.13", "lodash@4.17.21"})
}

func TestYarnBerryColon(t *testing.T) {
	c := lines(
		`"@babel/code-frame@npm:^7.22.13":`,
		"  version: 7.22.13",
		`  resolution: "@babel/code-frame@npm:7.22.13"`,
		"  languageName: node",
		"  linkType: hard",
		"",
	)
	pkgs := ParseYarnLock(c)
	assertEqual(t, names(pkgs), []string{"@babel/code-frame@7.22.13"})
}

func TestBunRealFormat(t *testing.T) {
	realBun := lines(
		"{",
		`  "lockfileVersion": 1,`,
		`  "workspaces": { "": { "name": "t", "dependencies": { "is-odd": "^3.0.1" } } },`,
		`  "packages": {`,
		`    "is-number": ["is-number@6.0.0", "https://registry.npmmirror.com/is-number/-/is-number-6.0.0.tgz", {}, "sha512-AAA=="],`,
		`    "is-odd": ["is-odd@3.0.1", "https://registry.npmmirror.com/is-odd/-/is-odd-3.0.1.tgz", { "dependencies": { "is-number": "^6.0.0" } }, "sha512-BBB=="],`,
		`    "@scope/x": ["@scope/x@1.0.0", "https://x", {}, "sha512-CCC=="],`,
		`  },`,
		"}",
	)
	pkgs := ParseBunLock(realBun)
	assertEqual(t, names(pkgs), []string{"@scope/x@1.0.0", "is-number@6.0.0", "is-odd@3.0.1"})
}

func TestBunInvalidJSON(t *testing.T) {
	if pkgs := ParseBunLock("not json at all"); len(pkgs) != 0 {
		t.Fatalf("expected empty, got %v", pkgs)
	}
}

func TestDetectAndParseBunNotNpm(t *testing.T) {
	bunContent := lines(
		`{ "lockfileVersion": 1, "packages": { "is-odd": ["is-odd@3.0.1", "https://x", {}, "s"] } }`,
	)
	r := DetectAndParse("bun.lock", bunContent)
	if r.Format != FormatBun {
		t.Fatalf("format = %s, want bun", r.Format)
	}
	if len(r.Packages) != 1 {
		t.Fatalf("packages = %d, want 1", len(r.Packages))
	}
}

func TestDetectAndParseFilenameHints(t *testing.T) {
	if r := DetectAndParse("pnpm-lock.yaml", "lockfileVersion: '9.0'"); r.Format != FormatPnpm {
		t.Fatalf("got %s", r.Format)
	}
	if r := DetectAndParse("yarn.lock", lines("# yarn", `x@1.0.0:`, `  version "1.0.0"`, "")); r.Format != FormatYarn {
		t.Fatalf("got %s", r.Format)
	}
	if r := DetectAndParse("package-lock.json", `{"packages":{}}`); r.Format != FormatNpm {
		t.Fatalf("got %s", r.Format)
	}
}

func TestDetectAndParseContentSniff(t *testing.T) {
	if r := DetectAndParse("", `{"packages":{"node_modules/x":{"version":"1.0.0"}}}`); r.Format != FormatNpm {
		t.Fatalf("got %s", r.Format)
	}
	if r := DetectAndParse("", lines("# yarn", "x@1:", `  version "1.0.0"`, "")); r.Format != FormatYarn {
		t.Fatalf("got %s", r.Format)
	}
}

func TestNpmDedup(t *testing.T) {
	c := `{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"1.0.0"},"node_modules/b/node_modules/a":{"version":"1.0.0"}}}`
	pkgs, _ := ParseNpmLockfile(c)
	if len(pkgs) != 1 {
		t.Fatalf("expected 1, got %d", len(pkgs))
	}
}
