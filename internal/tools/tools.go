// Package tools detects build/package tools on the host (npm, mvn, pip, java,
// go, ...). PATH is searched first; for tools with *_HOME env hints the
// <HINT>/bin/<name>{.cmd,.exe} candidates are also checked.
package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"depsync/internal/execx"
	"depsync/internal/types"
)

// ToolDef describes one detectable tool.
type ToolDef struct {
	ID          string
	Name        string
	Bins        []string
	Purpose     string
	DownloadURL string
	VersionArgs []string
	ReadVersion func(combined string) string
	EnvHints    []string
}

// TOOLS is the registry of detectable tools. The old "ak" entry is gone: uploads
// now go through the Artifact Keeper REST API (akclient), so no bundled binary
// is required.
var TOOLS = []ToolDef{
	{ID: "node", Name: "Node.js", Bins: []string{"node"}, Purpose: "JavaScript runtime (ships npm)",
		DownloadURL: "https://nodejs.org/en/download", VersionArgs: []string{"--version"}},
	{ID: "npm", Name: "npm", Bins: []string{"npm"}, Purpose: "Download & publish npm packages",
		DownloadURL: "https://nodejs.org/en/download", VersionArgs: []string{"--version"},
		ReadVersion: func(s string) string { return firstLineWhere(s, digitDot) }},
	{ID: "java", Name: "Java (JDK/JRE)", Bins: []string{"java"}, Purpose: "Required to run Maven",
		DownloadURL: "https://adoptium.net/", VersionArgs: []string{"-version"},
		EnvHints:    []string{"JAVA_HOME", "JDK_HOME"},
		ReadVersion: func(s string) string { return extractQuoted(s, `version "`) }},
	{ID: "mvn", Name: "Maven", Bins: []string{"mvn"}, Purpose: "Download Maven dependencies (pom.xml)",
		DownloadURL: "https://maven.apache.org/download.cgi", VersionArgs: []string{"--version"},
		EnvHints:    []string{"MAVEN_HOME", "M2_HOME", "M3_HOME"},
		ReadVersion: func(s string) string { return firstLineMatching(s, "Apache Maven") }},
	{ID: "python", Name: "Python", Bins: []string{"python", "python3"}, Purpose: "Python runtime",
		DownloadURL: "https://www.python.org/downloads/", VersionArgs: []string{"--version"},
		ReadVersion: func(s string) string { return firstLineMatching(s, "Python") }},
	{ID: "pip", Name: "pip", Bins: []string{"pip", "pip3"}, Purpose: "Download Python packages (requirements.txt)",
		DownloadURL: "https://pip.pypa.io/en/stable/installation/", VersionArgs: []string{"--version"},
		ReadVersion: func(s string) string { return firstNonEmptyLine(s) }},
	{ID: "uv", Name: "uv", Bins: []string{"uv"}, Purpose: "Astral uv 包管理器（Python，推荐）—— 支持 uv.lock / pyproject.toml",
		DownloadURL: "https://docs.astral.sh/uv/getting-started/installation/", VersionArgs: []string{"--version"},
		ReadVersion: func(s string) string { return firstNonEmptyLine(s) }},
	{ID: "go", Name: "Go", Bins: []string{"go"}, Purpose: "下载 Go 模块（go mod download）",
		DownloadURL: "https://go.dev/dl/", VersionArgs: []string{"version"},
		EnvHints:    []string{"GOROOT", "GO_ROOT"},
		ReadVersion: readGoVersion},
	{ID: "gradle", Name: "Gradle", Bins: []string{"gradle"}, Purpose: "Gradle builds (optional)",
		DownloadURL: "https://gradle.org/install/", VersionArgs: []string{"--version"},
		ReadVersion: extractGradleVersion},
}

func winExtensions() []string {
	if runtime.GOOS == "windows" {
		return []string{"", ".cmd", ".exe", ".bat"}
	}
	return []string{""}
}

// FindBin resolves a tool: PATH first (via exec.LookPath), then each
// <ENV_HINT>/bin/<name>{.cmd,.exe} candidate.
func FindBin(bins, envHints []string) string {
	for _, b := range bins {
		if p, err := exec.LookPath(b); err == nil {
			return p
		}
	}
	for _, envVar := range envHints {
		root := os.Getenv(envVar)
		if root == "" {
			continue
		}
		for _, b := range bins {
			for _, ext := range winExtensions() {
				candidate := filepath.Join(root, "bin", b+ext)
				if fileExists(candidate) {
					return candidate
				}
			}
		}
	}
	return ""
}

// ResolveToolBin resolves a tool by id (PATH + env hints).
func ResolveToolBin(id string) string {
	for _, def := range TOOLS {
		if def.ID == id {
			return FindBin(def.Bins, def.EnvHints)
		}
	}
	return ""
}

// HasTool is a quick single-tool check.
func HasTool(id string) bool {
	return ResolveToolBin(id) != ""
}

// Detect probes every tool and returns its status (best-effort version included).
func Detect() []types.ToolStatus {
	out := make([]types.ToolStatus, 0, len(TOOLS))
	for _, def := range TOOLS {
		p := FindBin(def.Bins, def.EnvHints)
		status := types.ToolStatus{
			ID:          def.ID,
			Name:        def.Name,
			Found:       p != "",
			Path:        p,
			Purpose:     def.Purpose,
			DownloadURL: def.DownloadURL,
		}
		if p != "" && len(def.VersionArgs) > 0 {
			r, err := execx.Run(p, def.VersionArgs, execx.RunOptions{TimeoutMs: 8000})
			if err == nil && def.ReadVersion != nil {
				combined := r.Stdout + "\n" + r.Stderr
				status.Version = def.ReadVersion(combined)
			}
		}
		out = append(out, status)
	}
	return out
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func firstLineMatching(s, needle string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.Contains(line, needle) {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// firstLineWhere returns the first line for which pred returns true.
func firstLineWhere(s string, pred func(string) bool) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if pred(line) {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

// extractQuoted pulls the token after a marker like `version "`.
func extractQuoted(s, marker string) string {
	idx := strings.Index(s, marker)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(marker):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

func extractGradleVersion(s string) string {
	// Matches `Gradle 8.x.y`
	idx := strings.Index(s, "Gradle ")
	if idx < 0 {
		return ""
	}
	rest := s[idx+len("Gradle "):]
	var b strings.Builder
	for _, r := range rest {
		if (r >= '0' && r <= '9') || r == '.' {
			b.WriteRune(r)
		} else {
			break
		}
	}
	return b.String()
}

// readGoVersion extracts the Go version from `go version go1.22.0 ...` output.
func readGoVersion(s string) string {
	line := firstLineMatching(s, "go version")
	return strings.TrimSpace(strings.TrimPrefix(line, "go version "))
}

// digitDot matches strings containing digits and dots (used for npm version lines).
func digitDot(s string) bool {
	hasDigit, hasDot := false, false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
		if r == '.' {
			hasDot = true
		}
	}
	return hasDigit && hasDot
}
