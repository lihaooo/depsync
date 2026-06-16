package config

import (
	"os"
	"path/filepath"
	"testing"

	"depsync/internal/types"
)

// withTempDir points the config package at a fresh temp dir and returns a
// restore function. Each test starts with an empty config cache.
func withTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	SetDir(dir)
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDefaultsWhenNoFile(t *testing.T) {
	withTempDir(t)
	cfg := Load()
	if cfg.Port != 18080 {
		t.Errorf("Port = %d, want 18080", cfg.Port)
	}
	if cfg.LastNpmRegistry != "https://registry.npmjs.org" {
		t.Errorf("LastNpmRegistry = %q", cfg.LastNpmRegistry)
	}
	if cfg.AKURL != "" || cfg.Token != "" {
		t.Errorf("expected empty AKURL/Token, got %+v", cfg)
	}
	if cfg.Repos != nil && len(cfg.Repos) != 0 {
		t.Errorf("Repos = %v", cfg.Repos)
	}
}

func TestLoadReadsFile(t *testing.T) {
	dir := withTempDir(t)
	writeFile(t, filepath.Join(dir, "depsync.config.json"),
		`{"akUrl":"http://x:30080","token":"abc","repos":["r1","r2"],"port":9999}`)
	cfg := Load()
	if cfg.AKURL != "http://x:30080" {
		t.Errorf("AKURL = %q", cfg.AKURL)
	}
	if cfg.Token != "abc" {
		t.Errorf("Token = %q", cfg.Token)
	}
	if len(cfg.Repos) != 2 || cfg.Repos[0] != "r1" {
		t.Errorf("Repos = %v", cfg.Repos)
	}
	if cfg.Port != 9999 {
		t.Errorf("Port = %d", cfg.Port)
	}
	// Untouched fields keep defaults.
	if cfg.LastNpmRegistry != "https://registry.npmjs.org" {
		t.Errorf("LastNpmRegistry default lost: %q", cfg.LastNpmRegistry)
	}
}

func TestLoadMergesUnknownFieldsGracefully(t *testing.T) {
	dir := withTempDir(t)
	// Garbage JSON → falls back to defaults without panicking.
	writeFile(t, filepath.Join(dir, "depsync.config.json"), `{not valid json`)
	cfg := Load()
	if cfg.Port != 18080 {
		t.Errorf("Port = %d, want default 18080", cfg.Port)
	}
}

func TestLoadIsMemoized(t *testing.T) {
	dir := withTempDir(t)
	first := Load()
	// Mutate the on-disk file; second Load returns the cached value.
	writeFile(t, filepath.Join(dir, "depsync.config.json"), `{"port":1}`)
	second := Load()
	if first.Port != second.Port {
		t.Errorf("cache not honored: %d vs %d", first.Port, second.Port)
	}
}

func TestSavePersistsAndReturnsMerged(t *testing.T) {
	dir := withTempDir(t)
	// Seed the file, then Load() so the cache picks it up.
	writeFile(t, filepath.Join(dir, "depsync.config.json"),
		`{"akUrl":"http://keep","lastNpmOutDir":"/old","port":18080}`)
	Load()

	// Save a patch: a new field and an override.
	merged := Save(types.DepSyncConfig{LastNpmOutDir: "/new", Token: "tok"})
	if merged.LastNpmOutDir != "/new" {
		t.Errorf("LastNpmOutDir = %q", merged.LastNpmOutDir)
	}
	if merged.Token != "tok" {
		t.Errorf("Token = %q", merged.Token)
	}
	// Untouched fields preserved from disk.
	if merged.AKURL != "http://keep" {
		t.Errorf("AKURL = %q (should persist)", merged.AKURL)
	}
	if merged.Port != 18080 {
		t.Errorf("Port = %d", merged.Port)
	}

	// A fresh Load (new cache) reads the persisted file.
	SetDir(dir)
	reloaded := Load()
	if reloaded.AKURL != "http://keep" || reloaded.LastNpmOutDir != "/new" || reloaded.Token != "tok" {
		t.Errorf("reload mismatch: %+v", reloaded)
	}
}

func TestSaveOverwritesReposAndStringsWithPatch(t *testing.T) {
	dir := withTempDir(t)
	Save(types.DepSyncConfig{AKURL: "u1", Repos: []string{"a"}})
	Save(types.DepSyncConfig{Repos: []string{"b", "c"}})
	SetDir(dir)
	cfg := Load()
	if cfg.AKURL != "u1" {
		t.Errorf("AKURL not preserved: %q", cfg.AKURL)
	}
	if len(cfg.Repos) != 2 || cfg.Repos[0] != "b" || cfg.Repos[1] != "c" {
		t.Errorf("Repos not overwritten: %v", cfg.Repos)
	}
}

func TestSaveEmptyPatchKeepsExisting(t *testing.T) {
	dir := withTempDir(t)
	writeFile(t, filepath.Join(dir, "depsync.config.json"),
		`{"akUrl":"keep-me","port":1234}`)
	Load() // populate cache from disk
	merged := Save(types.DepSyncConfig{})
	if merged.AKURL != "keep-me" {
		t.Errorf("AKURL = %q", merged.AKURL)
	}
	if merged.Port != 1234 {
		t.Errorf("Port = %d", merged.Port)
	}
}

func TestPathUsesDir(t *testing.T) {
	dir := withTempDir(t)
	if p := Path(); p != filepath.Join(dir, "depsync.config.json") {
		t.Errorf("Path = %q", p)
	}
}

func TestSetDirResetsCache(t *testing.T) {
	d1 := withTempDir(t)
	writeFile(t, filepath.Join(d1, "depsync.config.json"), `{"port":1111}`)
	if cfg := Load(); cfg.Port != 1111 {
		t.Fatalf("first load Port = %d", cfg.Port)
	}
	// Switch dir → cache cleared, new file loaded.
	d2 := t.TempDir()
	SetDir(d2)
	writeFile(t, filepath.Join(d2, "depsync.config.json"), `{"port":2222}`)
	if cfg := Load(); cfg.Port != 2222 {
		t.Errorf("after SetDir Port = %d, want 2222", cfg.Port)
	}
}
