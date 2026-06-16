// Package npm implements the npm engine: download via the machine's own
// `npm pack`, and upload either via `npm publish` (default, registers the
// packument) or via the AK REST API (raw file push).
package npm

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"depsync/internal/akclient"
	"depsync/internal/execx"
	"depsync/internal/fsutil"
	"depsync/internal/lockfiles"
	"depsync/internal/types"
)

// ParseLockfile parses package-lock.json v1/v2/v3 into a deduped list.
func ParseLockfile(content string) ([]types.PackageInfo, error) {
	return lockfiles.ParseNpmLockfile(content)
}

// TgzFilename builds the local tarball name: lodash@4.17.21 → lodash-4.17.21.tgz,
// @babel/core@7.22.0 → babel-core-7.22.0.tgz.
func TgzFilename(name, version string) string {
	safe := strings.ReplaceAll(name, "@", "")
	safe = strings.ReplaceAll(safe, "/", "-")
	return safe + "-" + version + ".tgz"
}

// DownloadResult is the outcome of a single package download.
type DownloadResult struct {
	Name    string
	Version string
	Success bool
	Skipped bool
	File    string
	Error   string
}

// DownloadSummary aggregates a batch.
type DownloadSummary struct {
	OK      int
	Skipped int
	Failed  int
}

// DownloadOptions drives Download.
type DownloadOptions struct {
	Packages    []types.PackageInfo
	OutputDir   string
	Registry    string
	NpmBin      string
	Concurrency int
	OnLog       func(line string)
	OnProgress  func(pkg types.PackageInfo, result DownloadResult)
}

// Download fetches every package via the machine's npm.
func Download(opts DownloadOptions) DownloadSummary {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 6
	}
	_ = os.MkdirAll(opts.OutputDir, 0o755)

	results := execx.Pool(opts.Packages, opts.Concurrency, func(pkg types.PackageInfo, _ int) DownloadResult {
		expected := TgzFilename(pkg.Name, pkg.Version)
		expectedPath := filepath.Join(opts.OutputDir, expected)
		if info, err := os.Stat(expectedPath); err == nil && info.Size() > 0 {
			r := DownloadResult{Name: pkg.Name, Version: pkg.Version, Success: true, Skipped: true, File: expected}
			if opts.OnProgress != nil {
				opts.OnProgress(pkg, r)
			}
			return r
		}

		spec := pkg.Name + "@" + pkg.Version
		args := []string{"pack", spec, "--pack-destination", opts.OutputDir}
		if opts.Registry != "" {
			args = append(args, "--registry", opts.Registry)
		}

		r, err := execx.Run(opts.NpmBin, args, execx.RunOptions{TimeoutMs: 5 * 60 * 1000})
		if err != nil {
			res := DownloadResult{Name: pkg.Name, Version: pkg.Version, Error: err.Error()}
			if opts.OnProgress != nil {
				opts.OnProgress(pkg, res)
			}
			return res
		}
		produced := parsePackOutput(r.Stdout, expected)
		if r.Code != 0 && produced == "" {
			errMsg := strings.TrimSpace(r.Stderr + "\n" + r.Stdout)
			if errMsg == "" {
				errMsg = "npm pack failed"
			}
			res := DownloadResult{Name: pkg.Name, Version: pkg.Version, Error: errMsg}
			if opts.OnProgress != nil {
				opts.OnProgress(pkg, res)
			}
			return res
		}
		file := expected
		if produced != "" {
			file = produced
		}
		if _, err := os.Stat(filepath.Join(opts.OutputDir, file)); err != nil {
			res := DownloadResult{Name: pkg.Name, Version: pkg.Version, Error: "tarball not found after pack"}
			if opts.OnProgress != nil {
				opts.OnProgress(pkg, res)
			}
			return res
		}
		res := DownloadResult{Name: pkg.Name, Version: pkg.Version, Success: true, File: file}
		if opts.OnProgress != nil {
			opts.OnProgress(pkg, res)
		}
		return res
	})

	var summary DownloadSummary
	for _, r := range results {
		if !r.Success {
			summary.Failed++
		} else if r.Skipped {
			summary.Skipped++
		} else {
			summary.OK++
		}
	}
	return summary
}

var tgzRe = regexp.MustCompile(`\.tgz$`)

// parsePackOutput extracts the produced .tgz name from `npm pack` stdout.
func parsePackOutput(stdout, expected string) string {
	lines := strings.Split(stdout, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		base := line
		if strings.ContainsAny(line, "/\\") {
			base = filepath.Base(line)
		}
		if tgzRe.MatchString(strings.ToLower(base)) {
			return base
		}
	}
	return ""
}

// ScanTgzDir collects all .tgz files under inputDir.
func ScanTgzDir(inputDir string) []types.ScanFile {
	return fsutil.ScanDir(inputDir, []string{".tgz"})
}

// UploadOptions drives Upload.
type UploadOptions struct {
	InputDir    string
	AKURL       string
	Repo        string
	Token       string
	Method      string // "publish" (default) or "push"
	NpmBin      string
	Concurrency int
	OnProgress  func(r types.UploadResult)
}

// Upload uploads tarballs. publish → npm publish (registers packument);
// push → raw file push via the AK REST API.
func Upload(opts UploadOptions) {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	files := ScanTgzDir(opts.InputDir)
	if len(files) == 0 {
		return
	}
	if opts.Method == "push" {
		uploadViaPush(files, opts)
		return
	}
	uploadViaPublish(files, opts) // default
}

func uploadViaPush(files []types.ScanFile, opts UploadOptions) {
	client := akclient.New(opts.AKURL, opts.Token)
	execx.Pool(files, opts.Concurrency, func(f types.ScanFile, _ int) types.UploadResult {
		r := client.PushGeneric(opts.Repo, f.AbsPath, f.DirPath)
		result := types.UploadResult{File: f.RelPath, Size: f.Size, Success: r.Success, Skipped: r.Skipped, Error: r.Error}
		if opts.OnProgress != nil {
			opts.OnProgress(result)
		}
		return result
	})
}

// publishSkipRe matches the npm output for a duplicate publish. npm returns a
// non-zero exit with one of these messages when the version already exists on
// the registry. We treat that as success-but-skipped so re-uploading an
// identical folder shows "skipped" instead of a scary error.
//
// Covers: EPUBLISHCONFLICT (npm's own code), E409 / "409 conflict" (HTTP-level
// conflict surfaced by AK's npm endpoint), "cannot publish over", "already
// exists", "previously published".
//
// NOTE: a bare "403" is intentionally NOT matched here. A 403 on publish is
// usually an authz problem (no publish rights), not a duplicate — reporting it
// as a skip would hide a real config error. The HTTP-409 path is handled by
// akclient.doPush instead.
var publishSkipRe = regexp.MustCompile(`(?i)EPUBLISHCONFLICT|E409|\b409\b|cannot publish over|already exists|previously published|conflict`)

func uploadViaPublish(files []types.ScanFile, opts UploadOptions) {
	npmBin := opts.NpmBin
	if npmBin == "" {
		npmBin = "npm"
	}
	registryURL := strings.TrimRight(opts.AKURL, "/") + "/npm/" + opts.Repo + "/"
	npmrc := buildNpmrc(registryURL, opts.Token)
	tmpDir, err := os.MkdirTemp("", "depsync-npm-")
	if err != nil {
		// Without a tmp dir we can't scope the .npmrc; fall back to push.
		uploadViaPush(files, opts)
		return
	}
	defer os.RemoveAll(tmpDir)
	npmrcPath := filepath.Join(tmpDir, ".npmrc")
	_ = os.WriteFile(npmrcPath, []byte(npmrc), 0o600)

	publishOne := func(f types.ScanFile) {
		result := types.UploadResult{File: f.FileName, Size: f.Size}
		r, err := execx.Run(npmBin, []string{"publish", f.AbsPath, "--registry", registryURL, "--provenance=false"},
			execx.RunOptions{
				Cwd:       tmpDir,
				Env:       execx.EnvMerge(map[string]string{"npm_config_userconfig": npmrcPath}),
				TimeoutMs: 120000,
			})
		if err != nil {
			if publishSkipRe.MatchString(err.Error()) {
				result.Success = true
				result.Skipped = true
			} else {
				result.Error = strings.TrimSpace(err.Error())
			}
			if opts.OnProgress != nil {
				opts.OnProgress(result)
			}
			return
		}
		out := r.Stderr + "\n" + r.Stdout
		if r.Code == 0 {
			result.Success = true
		} else if publishSkipRe.MatchString(out) {
			result.Success = true
			result.Skipped = true
		} else {
			text := strings.TrimSpace(out)
			if text == "" {
				text = "npm publish failed"
			}
			result.Error = text
		}
		if opts.OnProgress != nil {
			opts.OnProgress(result)
		}
	}

	// npm publishes by PACKAGE NAME, not by file: every version of a package
	// shares a single packument document on the registry. Publishing two
	// versions of the same package concurrently races on that document (the
	// second publish sees the packument created by the first and reports a
	// "cannot publish over" / 409, which we'd wrongly treat as "already
	// exists" → the new version gets silently skipped). So we group tarballs
	// by package name and run each group SERIALLY, while still publishing
	// DIFFERENT package names in parallel up to opts.Concurrency.
	groups := groupByPackage(files)
	execx.Pool(groups, opts.Concurrency, func(grp []types.ScanFile, _ int) struct{} {
		for _, f := range grp {
			publishOne(f)
		}
		return struct{}{}
	})
}

// tgzPackageName extracts the npm package name from a packed tarball filename
// in the "<safe-name>-<version>.tgz" form produced by `npm pack`, where
// <safe-name> is the package name with '@' removed and '/'→'-'. It returns the
// *safe* name (not the original) — which is exactly the right grouping key,
// because two tarballs belong to the same packument iff their safe names match.
//
//	e.g. "@my-scope/widgets-1.2.0.tgz" → "my-scope-widgets"
//	     "lodash-4.17.21.tgz"           → "lodash"
//
// When the filename can't be split, the whole stem (minus .tgz) is returned so
// the file is still grouped (just alone).
func tgzPackageName(filename string) string {
	stem := strings.TrimSuffix(filename, ".tgz")
	// Strip an optional scoped-package leading "@" (npm pack drops it, but be
	// defensive in case a tarball keeps it).
	stem = strings.TrimPrefix(stem, "@")
	// version is the last "-<version>" segment.
	if i := strings.LastIndexByte(stem, '-'); i > 0 {
		return stem[:i]
	}
	return stem
}

// groupByPackage returns the files partitioned into groups that share a package
// name, each group sorted so versions publish in a stable order (helps when
// retrying a partially-uploaded packument).
func groupByPackage(files []types.ScanFile) [][]types.ScanFile {
	byName := make(map[string][]types.ScanFile, len(files))
	order := make([]string, 0, len(files))
	for _, f := range files {
		name := tgzPackageName(f.FileName)
		if _, ok := byName[name]; !ok {
			order = append(order, name)
		}
		byName[name] = append(byName[name], f)
	}
	groups := make([][]types.ScanFile, 0, len(order))
	for _, name := range order {
		grp := byName[name]
		sort.Slice(grp, func(i, j int) bool { return grp[i].FileName < grp[j].FileName })
		groups = append(groups, grp)
	}
	return groups
}

func buildNpmrc(registryURL, token string) string {
	host := registryURL
	host = strings.TrimPrefix(host, "http://")
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimRight(host, "/")
	return "registry=" + registryURL + "\n//" + host + "/:_authToken=" + token + "\n"
}

// TgzDirSize returns the total size of all .tgz files under dir (best-effort).
func TgzDirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".tgz") {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
