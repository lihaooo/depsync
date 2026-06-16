// Package python implements the Python dependency engine (pip + uv). Accepts
// requirements.txt, uv.lock (JSON), or pyproject.toml (compiled with uv), then
// runs `pip download` to fetch wheels/sdists.
package python

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"depsync/internal/execx"
	"depsync/internal/types"
)

// Format identifies a Python manifest format.
type Format string

const (
	FormatUvLock       Format = "uv-lock"
	FormatRequirements Format = "requirements"
	FormatPyproject    Format = "pyproject"
	FormatUnknown      Format = "unknown"
)

// DownloaderKind identifies which downloader is available.
type DownloaderKind int

const (
	DownloaderPip    DownloaderKind = iota // direct pip
	DownloaderPython                       // python -m pip
	DownloaderUV                           // uv (seeded venv)
)

// Downloader is the resolved wheel downloader.
type Downloader struct {
	Kind  DownloaderKind
	Bin   string // pip / python bin
	UVBin string // for uv
	Label string
}

// PyPackage is a {name, version} parsed from uv.lock.
type PyPackage = types.PackageInfo

var (
	sectionRe  = regexp.MustCompile(`(?m)^\s*\[(project|tool\.[\w.-]+|build-system)\]`)
	uvLockHint = regexp.MustCompile(`^\{`)
)

// ResolveDownloader picks the best wheel downloader: pip → python -m pip → uv.
func ResolveDownloader() (*Downloader, error) {
	for _, name := range []string{"pip", "pip3"} {
		if p, err := exec.LookPath(name); err == nil {
			return &Downloader{Kind: DownloaderPip, Bin: p, Label: "pip"}, nil
		}
	}
	for _, name := range []string{"python", "python3"} {
		if p, err := exec.LookPath(name); err == nil {
			return &Downloader{Kind: DownloaderPython, Bin: p, Label: "pip (python -m)"}, nil
		}
	}
	if p, err := exec.LookPath("uv"); err == nil {
		return &Downloader{Kind: DownloaderUV, UVBin: p, Label: "uv (seeded venv)"}, nil
	}
	return nil, errors.New("uv / pip / python 均未找到，请安装其一（推荐 uv：https://docs.astral.sh/uv/getting-started/installation/）")
}

// DetectFormat identifies the manifest format from filename + content.
func DetectFormat(filename, content string) Format {
	name := strings.ToLower(filename)
	text := strings.TrimSpace(content)
	if strings.HasSuffix(name, ".lock") || strings.Contains(name, "uv.lock") {
		if looksLikeUvLock(text) {
			return FormatUvLock
		}
	}
	if strings.HasSuffix(name, ".toml") || strings.Contains(name, "pyproject") {
		return FormatPyproject
	}
	if strings.HasSuffix(name, ".txt") || strings.Contains(name, "requirements") {
		return FormatRequirements
	}
	if looksLikeUvLock(text) {
		return FormatUvLock
	}
	if sectionRe.MatchString(content) {
		return FormatPyproject
	}
	return FormatRequirements
}

func looksLikeUvLock(text string) bool {
	if !uvLockHint.MatchString(text) {
		return false
	}
	var j map[string]any
	if json.Unmarshal([]byte(text), &j) != nil {
		return false
	}
	_, ok := j["packages"].([]any)
	return ok
}

// ParseUvLock parses uv.lock into {name, version}, skipping local/workspace pkgs.
func ParseUvLock(content string) []PyPackage {
	var j struct {
		Packages []struct {
			Name    string         `json:"name"`
			Version string         `json:"version"`
			Source  map[string]any `json:"source"`
		} `json:"packages"`
	}
	if json.Unmarshal([]byte(content), &j) != nil {
		return nil
	}
	var out []PyPackage
	for _, p := range j.Packages {
		if p.Name == "" || p.Version == "" {
			continue
		}
		// Skip local/workspace sources.
		for _, key := range []string{"virtual", "editable", "directory", "git", "path"} {
			if _, ok := p.Source[key]; ok {
				goto skip
			}
		}
		out = append(out, PyPackage{Name: p.Name, Version: p.Version})
	skip:
	}
	return out
}

var reqLineRe = regexp.MustCompile(`\r?\n`)

// CountRequirements counts non-comment requirement lines.
func CountRequirements(content string) int {
	count := 0
	for _, line := range reqLineRe.Split(content, -1) {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "-") {
			continue
		}
		count++
	}
	return count
}

// DownloadResult is the outcome of a Python download.
type DownloadResult struct {
	Code         int
	Format       Format
	PackageCount int
	Error        string
}

// DownloadOptions drives Download.
type DownloadOptions struct {
	Content    string
	Filename   string
	OutputDir  string
	Downloader *Downloader
	IndexURL   string
	OnLog      func(line string)
}

// Download resolves the manifest to requirements text then runs pip download.
func Download(opts DownloadOptions) (*DownloadResult, error) {
	_ = os.MkdirAll(opts.OutputDir, 0o755)
	format := DetectFormat(opts.Filename, opts.Content)
	text, count, err := resolveRequirements(format, opts.Content, opts.IndexURL, opts.OnLog)
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "depsync-pip-")
	if err != nil {
		return nil, err
	}
	reqFile := filepath.Join(tmpDir, "requirements.txt")
	_ = os.WriteFile(reqFile, []byte(text), 0o644)
	var venvDir string
	defer func() {
		_ = os.RemoveAll(tmpDir)
		if venvDir != "" {
			_ = os.RemoveAll(venvDir)
		}
	}()

	var bin string
	var args []string
	if opts.Downloader.Kind == DownloaderUV {
		venvDir = filepath.Join(os.TempDir(), fmt.Sprintf("depsync-uvvenv-%d-%d", time.Now().UnixNano(), time.Now().Nanosecond()))
		if opts.OnLog != nil {
			opts.OnLog("Provisioning pip via: uv venv --seed")
		}
		v := execx.Stream(opts.Downloader.UVBin, []string{"venv", "--seed", venvDir}, execx.StreamOptions{
			OnLine: opts.OnLog, TimeoutMs: 120000,
		})
		if v != 0 {
			return nil, fmt.Errorf("uv venv --seed 失败 (code %d)", v)
		}
		if runtime.GOOS == "windows" {
			bin = filepath.Join(venvDir, "Scripts", "python.exe")
		} else {
			bin = filepath.Join(venvDir, "bin", "python")
		}
		args = []string{"-m", "pip", "download", "-r", reqFile, "-d", opts.OutputDir}
	} else if opts.Downloader.Kind == DownloaderPython {
		bin = opts.Downloader.Bin
		args = []string{"-m", "pip", "download", "-r", reqFile, "-d", opts.OutputDir}
	} else {
		bin = opts.Downloader.Bin
		args = []string{"download", "-r", reqFile, "-d", opts.OutputDir}
	}
	if opts.IndexURL != "" {
		args = append(args, "--index-url", opts.IndexURL)
	}

	if opts.OnLog != nil {
		preview := strings.Join(args[:min(4, len(args))], " ")
		opts.OnLog(fmt.Sprintf("$ %s %s … → %s", bin, preview, opts.OutputDir))
	}
	code := execx.Stream(bin, args, execx.StreamOptions{
		OnLine: opts.OnLog, TimeoutMs: 30 * 60 * 1000,
	})
	result := &DownloadResult{Code: code, Format: format, PackageCount: count}
	if code != 0 {
		result.Error = fmt.Sprintf("pip download exited with code %d", code)
	}
	return result, nil
}

func resolveRequirements(format Format, content, indexURL string, onLog func(string)) (string, int, error) {
	switch format {
	case FormatRequirements:
		return content, CountRequirements(content), nil
	case FormatUvLock:
		pkgs := ParseUvLock(content)
		var b strings.Builder
		for _, p := range pkgs {
			b.WriteString(p.Name + "==" + p.Version + "\n")
		}
		return b.String(), len(pkgs), nil
	}
	// pyproject.toml — compile with uv.
	uv, err := exec.LookPath("uv")
	if err != nil {
		return "", 0, errors.New("解析 pyproject.toml 需要 uv（运行 `uv pip compile`）。请安装 uv 后重试。")
	}
	dir, err := os.MkdirTemp("", "depsync-pyproject-")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(dir)
	_ = os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte(content), 0o644)
	args := []string{"pip", "compile", filepath.Join(dir, "pyproject.toml"), "--no-header"}
	if indexURL != "" {
		args = append(args, "--index-url", indexURL)
	}
	r, runErr := execx.Run(uv, args, execx.RunOptions{Cwd: dir, TimeoutMs: 5 * 60 * 1000})
	if runErr != nil {
		return "", 0, fmt.Errorf("uv pip compile 失败：%v", runErr)
	}
	if r.Code != 0 {
		msg := strings.TrimSpace(r.Stderr + "\n" + r.Stdout)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return "", 0, errors.New("uv pip compile 失败：" + msg)
	}
	return r.Stdout, CountRequirements(r.Stdout), nil
}
