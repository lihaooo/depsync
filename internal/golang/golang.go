// Package golang implements the Go module engine: download via the machine's own
// `go mod download` (populating the proxy-protocol tree), then upload each
// .info/.mod/.zip to AK preserving the <module>/@v/<version> layout.
package golang

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"depsync/internal/akclient"
	"depsync/internal/execx"
	"depsync/internal/fsutil"
	"depsync/internal/types"
)

// ProxyExts are the canonical module-proxy files.
var ProxyExts = []string{".info", ".mod", ".zip"}

// DownloadResult is the outcome of a Go download.
type DownloadResult struct {
	Code      int
	CacheDir  string
	Artifacts []types.ScanFile
	Error     string
}

// DownloadOptions drives Download.
type DownloadOptions struct {
	ProjectDir string
	OutputDir  string
	Goproxy    string
	GoBin      string
	All        bool
	OnLog      func(line string)
}

// Download runs `go mod download` with the module cache pointed at outputDir.
func Download(opts DownloadOptions) DownloadResult {
	_ = os.MkdirAll(opts.OutputDir, 0o755)

	goproxy := opts.Goproxy
	if goproxy == "" {
		goproxy = os.Getenv("GOPROXY")
	}
	if goproxy == "" {
		goproxy = "https://proxy.golang.org,direct"
	}
	env := execx.EnvMerge(map[string]string{
		"GOMODCACHE":  opts.OutputDir,
		"GOPROXY":     goproxy,
		"GO111MODULE": "on",
	})

	args := []string{"mod", "download"}
	if opts.All {
		args = append(args, "all")
	}

	code := execx.Stream(opts.GoBin, args, execx.StreamOptions{
		Cwd:       opts.ProjectDir,
		Env:       env,
		OnLine:    opts.OnLog,
		TimeoutMs: 30 * 60 * 1000,
	})

	cacheDir := filepath.Join(opts.OutputDir, "cache", "download")
	var artifacts []types.ScanFile
	if info, err := os.Stat(cacheDir); err == nil && info.IsDir() {
		artifacts = fsutil.ScanDir(cacheDir, ProxyExts)
	}
	result := DownloadResult{Code: code, CacheDir: cacheDir, Artifacts: artifacts}
	if code != 0 {
		result.Error = fmt.Sprintf("go mod download exited with code %d", code)
	}
	return result
}

// ResolveGomod turns a dir or go.mod path into a go.mod path.
func ResolveGomod(input string) string {
	if strings.HasSuffix(strings.ToLower(input), "go.mod") {
		return input
	}
	return filepath.Join(input, "go.mod")
}

var goRequireRe = regexp.MustCompile(`[\w.-]+(?:/[\w.-]+)+\s+v\d+\.\d+\.\d+`)

// CountRequires roughly counts direct `require` entries in a go.mod.
func CountRequires(gomodPath string) int {
	data, err := os.ReadFile(gomodPath)
	if err != nil {
		return 0
	}
	return len(goRequireRe.FindAllString(string(data), -1))
}

// GoCacheRoot descends into cache/download if present.
func GoCacheRoot(dir string) string {
	nested := filepath.Join(dir, "cache", "download")
	if info, err := os.Stat(nested); err == nil && info.IsDir() {
		return nested
	}
	return dir
}

// UploadOptions drives Upload.
type UploadOptions struct {
	Dir         string
	AKURL       string
	Repo        string
	Token       string
	Concurrency int
	OnProgress  func(r types.UploadResult)
}

// Upload pushes each Go proxy file to AK preserving the module layout.
func Upload(opts UploadOptions) {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	root := GoCacheRoot(opts.Dir)
	files := fsutil.ScanDir(root, ProxyExts)
	if len(files) == 0 {
		return
	}
	client := akclient.New(opts.AKURL, opts.Token)
	execx.Pool(files, opts.Concurrency, func(f types.ScanFile, _ int) types.UploadResult {
		r := client.PushGo(opts.Repo, f.AbsPath, f.DirPath)
		result := types.UploadResult{File: f.RelPath, Size: f.Size, Success: r.Success, Skipped: r.Skipped, Error: r.Error}
		if opts.OnProgress != nil {
			opts.OnProgress(result)
		}
		return result
	})
}
