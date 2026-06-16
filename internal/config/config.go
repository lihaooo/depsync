// Package config persists DepSync configuration (AK connection + remembered
// directories) to depsync.config.json next to the executable.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"depsync/internal/types"
)

var (
	DefaultConfig = types.DepSyncConfig{
		LastNpmRegistry: "https://registry.npmjs.org",
		Port:            18080,
	}

	mu        sync.Mutex
	cache     *types.DepSyncConfig
	configDir string
)

// SetDir overrides the directory holding depsync.config.json (used in tests).
func SetDir(dir string) {
	mu.Lock()
	defer mu.Unlock()
	configDir = dir
	cache = nil
}

// Dir returns the directory used to store depsync.config.json: the directory of
// the running executable, falling back to the working directory. This does not
// take mu (configDir is only mutated by SetDir, which tests call before any
// Load/Save), so it is safe to call from inside Load/Save which already hold mu.
func Dir() string {
	if configDir != "" {
		return configDir
	}
	exe, err := os.Executable()
	if err == nil && exe != "" {
		return filepath.Dir(exe)
	}
	wd, err := os.Getwd()
	if err == nil {
		return wd
	}
	return "."
}

// Path returns the full path to depsync.config.json.
func Path() string {
	return filepath.Join(Dir(), "depsync.config.json")
}

// Load reads (and memoizes) the merged configuration.
func Load() types.DepSyncConfig {
	mu.Lock()
	defer mu.Unlock()
	if cache != nil {
		return *cache
	}
	cfg := DefaultConfig
	data, err := os.ReadFile(Path())
	if err == nil {
		// Merge onto defaults so newly-added fields keep their default values.
		merged := DefaultConfig
		if json.Unmarshal(data, &merged) == nil {
			cfg = merged
		}
	}
	cache = &cfg
	return cfg
}

// Save merges a patch onto the on-disk config, persists it, and returns the
// merged result. Best-effort: write errors are ignored
func Save(patch types.DepSyncConfig) types.DepSyncConfig {
	mu.Lock()
	defer mu.Unlock()
	current := DefaultConfig
	if cache != nil {
		current = *cache
	}
	merged := merge(current, patch)
	data, err := json.MarshalIndent(merged, "", "  ")
	if err == nil {
		_ = os.MkdirAll(Dir(), 0o755)
		_ = os.WriteFile(Path(), data, 0o644)
	}
	cache = &merged
	return merged
}

// merge applies non-zero / non-empty fields of patch onto base. Slice and string
// fields are overwritten when the patch value is present; ints when non-zero.
func merge(base, patch types.DepSyncConfig) types.DepSyncConfig {
	out := base
	if patch.AKURL != "" {
		out.AKURL = patch.AKURL
	}
	if patch.Token != "" {
		out.Token = patch.Token
	}
	if patch.Repos != nil {
		out.Repos = patch.Repos
	}
	if patch.LastNpmRegistry != "" {
		out.LastNpmRegistry = patch.LastNpmRegistry
	}
	if patch.LastNpmOutDir != "" {
		out.LastNpmOutDir = patch.LastNpmOutDir
	}
	if patch.LastMavenPomDir != "" {
		out.LastMavenPomDir = patch.LastMavenPomDir
	}
	if patch.LastMavenOutDir != "" {
		out.LastMavenOutDir = patch.LastMavenOutDir
	}
	if patch.LastPipReq != "" {
		out.LastPipReq = patch.LastPipReq
	}
	if patch.LastPipOutDir != "" {
		out.LastPipOutDir = patch.LastPipOutDir
	}
	if patch.Port != 0 {
		out.Port = patch.Port
	}
	return out
}
