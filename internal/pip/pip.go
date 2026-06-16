// Package pip implements the PyPI upload engine: walks a directory for wheels
// and pushes each to the AK pypi repo via the REST API. (Download lives in the
// python package.)
package pip

import (
	"depsync/internal/akclient"
	"depsync/internal/execx"
	"depsync/internal/fsutil"
	"depsync/internal/types"
)

// DefaultExtensions are the wheel/sdist file types.
var DefaultExtensions = []string{".whl", ".tar.gz", ".zip", ".egg", ".tar.bz2"}

// UploadOptions drives Upload.
type UploadOptions struct {
	Dir         string
	AKURL       string
	Repo        string
	Token       string
	Concurrency int
	OnProgress  func(r types.UploadResult)
}

// Upload walks dir and pushes each package to AK.
func Upload(opts UploadOptions) {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	files := fsutil.ScanDir(opts.Dir, DefaultExtensions)
	if len(files) == 0 {
		return
	}
	client := akclient.New(opts.AKURL, opts.Token)
	execx.Pool(files, opts.Concurrency, func(f types.ScanFile, _ int) types.UploadResult {
		r := client.PushPyPI(opts.Repo, f.AbsPath)
		result := types.UploadResult{File: f.RelPath, Size: f.Size, Success: r.Success, Skipped: r.Skipped, Error: r.Error}
		if opts.OnProgress != nil {
			opts.OnProgress(result)
		}
		return result
	})
}
