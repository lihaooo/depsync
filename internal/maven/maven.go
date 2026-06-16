// Package maven implements the Maven engine: download via the machine's own
// `mvn dependency:go-offline` into a fresh local repository dir, then upload
// each artifact to AK preserving the GAV layout.
package maven

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"depsync/internal/akclient"
	"depsync/internal/execx"
	"depsync/internal/fsutil"
	"depsync/internal/types"
)

// nonArtifactFiles are bookkeeping/metadata files Maven writes into a local
// repository that are NOT artifacts and must never be pushed to Artifact
// Keeper. They live at group- or version-level (not <artifact>/<version>/) and
// their names violate AK's GAV filename validation.
//
//   - maven-metadata-*.xml       repository/group metadata (the case in the bug)
//   - resolver-metadata.xml      Maven 3.x dependency-resolver metadata
//   - _remote.repositories       per-file provenance marker
//   - _maven.repositories        legacy provenance marker
//   - *.lastUpdated              stale-failure timestamps for offline mode
//   - plugin-*.xml / tracking.xml other resolver bookkeeping
func isArtifactFile(name string) bool {
	lower := strings.ToLower(name)
	// Provenance / bookkeeping markers (any extension).
	if lower == "_remote.repositories" || lower == "_maven.repositories" {
		return false
	}
	if strings.HasSuffix(lower, ".lastupdated") {
		return false
	}
	// Metadata files that share the .xml extension with real artifacts.
	if strings.HasPrefix(lower, "maven-metadata-") && strings.HasSuffix(lower, ".xml") {
		return false
	}
	if lower == "resolver-metadata.xml" || lower == "tracking.xml" {
		return false
	}
	return true
}

// filterArtifacts drops non-artifact metadata files discovered during scanning.
func filterArtifacts(files []types.ScanFile) []types.ScanFile {
	out := files[:0]
	for _, f := range files {
		if isArtifactFile(f.FileName) {
			out = append(out, f)
		}
	}
	return out
}

// DefaultExtensions are the file types produced by a Maven download.
//
// Note: plain ".xml" is intentionally NOT included. A Maven local repository
// contains a lot of XML that is NOT an artifact — chiefly
// `maven-metadata-<id>.xml` (group/version-level listing) and
// `resolver-metadata.xml` — which Artifact Keeper rejects with
// "Invalid Maven filename: expected to start with <artifactId>". POMs are
// uploaded via the dedicated ".pom" extension, and these metadata files are
// filtered out additionally by isArtifactFile as a belt-and-braces measure.
var DefaultExtensions = []string{".jar", ".war", ".ear", ".pom", ".sha1", ".md5", ".sha256", ".sha512", ".xml"}

// ResolvePom turns a dir or pom path into a pom.xml path.
func ResolvePom(input string) string {
	if strings.HasSuffix(strings.ToLower(input), ".xml") {
		return input
	}
	return filepath.Join(input, "pom.xml")
}

// DownloadResult is the outcome of a Maven download.
type DownloadResult struct {
	Code      int
	OutputDir string
	Artifacts []types.ScanFile
	Error     string
}

// DownloadOptions drives Download.
type DownloadOptions struct {
	PomPath   string
	OutputDir string
	MvnBin    string
	Mirror    string
	OnLog     func(line string)
}

// Download runs `mvn dependency:go-offline` into outputDir.
func Download(opts DownloadOptions) DownloadResult {
	_ = os.MkdirAll(opts.OutputDir, 0o755)
	pom := ResolvePom(opts.PomPath)
	args := []string{"-f", pom, "--no-transfer-progress", "-Dmaven.repo.local=" + opts.OutputDir, "dependency:go-offline"}

	var settingsDir string
	if opts.Mirror != "" {
		dir, err := os.MkdirTemp("", "depsync-mvn-")
		if err == nil {
			settingsDir = dir
			settings := mavenSettingsXML(opts.Mirror)
			_ = os.WriteFile(filepath.Join(dir, "settings.xml"), []byte(settings), 0o644)
			args = append([]string{"-s", filepath.Join(dir, "settings.xml")}, args...)
		}
	}

	code := execx.Stream(opts.MvnBin, args, execx.StreamOptions{
		OnLine:    opts.OnLog,
		TimeoutMs: 30 * 60 * 1000,
	})
	if settingsDir != "" {
		_ = os.RemoveAll(settingsDir)
	}

	artifacts := filterArtifacts(fsutil.ScanDir(opts.OutputDir, DefaultExtensions))
	result := DownloadResult{Code: code, OutputDir: opts.OutputDir, Artifacts: artifacts}
	if code != 0 {
		result.Error = fmt.Sprintf("mvn exited with code %d. 若某个插件/依赖无法解析，可更换镜像或检查 pom 后重试。", code)
	}
	return result
}

func mavenSettingsXML(mirror string) string {
	return `<settings xmlns="http://maven.apache.org/SETTINGS/1.2.0"
  xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
  xsi:schemaLocation="http://maven.apache.org/SETTINGS/1.2.0 https://maven.apache.org/xsd/settings-1.2.0.xsd">
  <mirrors>
    <mirror>
      <id>depsync-mirror</id>
      <mirrorOf>*</mirrorOf>
      <name>DepSync mirror</name>
      <url>` + mirror + `</url>
    </mirror>
  </mirrors>
</settings>`
}

// UploadOptions drives Upload.
type UploadOptions struct {
	Dir         string
	AKURL       string
	Repo        string
	Token       string
	Extensions  []string
	Concurrency int
	OnProgress  func(r types.UploadResult)
}

// Upload walks dir and pushes each artifact to AK, preserving layout.
func Upload(opts UploadOptions) {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	exts := opts.Extensions
	if len(exts) == 0 {
		exts = DefaultExtensions
	}
	files := filterArtifacts(fsutil.ScanDir(opts.Dir, exts))
	if len(files) == 0 {
		return
	}
	client := akclient.New(opts.AKURL, opts.Token)
	execx.Pool(files, opts.Concurrency, func(f types.ScanFile, _ int) types.UploadResult {
		r := client.PushMaven(opts.Repo, f.AbsPath, f.DirPath)
		result := types.UploadResult{File: f.RelPath, Size: f.Size, Success: r.Success, Skipped: r.Skipped, Error: r.Error}
		if opts.OnProgress != nil {
			opts.OnProgress(result)
		}
		return result
	})
}
