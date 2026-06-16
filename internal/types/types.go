// Package types defines the shared data shapes exchanged with the frontend.
// These mirror the TypeScript types in src/types.ts and frontend/src/types.ts
package types

// PackageInfo is a single {name, version} coordinate resolved from a lockfile.
type PackageInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ScanFile is a file discovered by scanDir, with both an absolute path and a
// root-relative POSIX path (used as the AK repo path).
type ScanFile struct {
	AbsPath  string `json:"-"`
	RelPath  string `json:"-"`
	DirPath  string `json:"-"` // POSIX, with trailing slash (for ak --path)
	FileName string `json:"-"`
	Size     int64  `json:"-"`
}

// UploadResult is the per-file outcome of an upload worker.
type UploadResult struct {
	File    string `json:"file"`
	Size    int64  `json:"size"`
	Success bool   `json:"success"`
	Skipped bool   `json:"skipped"`
	Error   string `json:"error,omitempty"`
}

// JobSummary holds the authoritative final counts for a job.
type JobSummary struct {
	OK      int `json:"ok"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
	Total   int `json:"total"`
}

// ToolStatus is one detected host build tool.
type ToolStatus struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Found       bool   `json:"found"`
	Path        string `json:"path"`
	Purpose     string `json:"purpose"`
	DownloadURL string `json:"downloadUrl"`
	Version     string `json:"version,omitempty"`
}

// RepoInfo is one AK repository (normalized from several JSON aliases).
type RepoInfo struct {
	Key       string `json:"key"`
	Name      string `json:"name,omitempty"`
	PkgFormat string `json:"pkg_format,omitempty"`
	RepoType  string `json:"repo_type,omitempty"`
}

// DepSyncConfig is the persisted configuration (depsync.config.json).
type DepSyncConfig struct {
	AKURL           string   `json:"akUrl"`
	Token           string   `json:"token"`
	Repos           []string `json:"repos"`
	LastNpmRegistry string   `json:"lastNpmRegistry"`
	LastNpmOutDir   string   `json:"lastNpmOutDir"`
	LastMavenPomDir string   `json:"lastMavenPomDir"`
	LastMavenOutDir string   `json:"lastMavenOutDir"`
	LastPipReq      string   `json:"lastPipReq"`
	LastPipOutDir   string   `json:"lastPipOutDir"`
	Port            int      `json:"port"`
}

// FsEntry is one row in the directory browser.
type FsEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
}

// BrowseResult is the response of /api/fs/browse.
type BrowseResult struct {
	Cwd         string    `json:"cwd"`
	Entries     []FsEntry `json:"entries"`
	Parent      *string   `json:"parent"`
	IsDriveRoot bool      `json:"isDriveRoot"`
	Error       string    `json:"error,omitempty"`
}
