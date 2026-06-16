//go:build e2e

// Package e2e contains end-to-end integration tests that run the real DepSync
// download→upload→install roundtrip against a live Artifact Keeper instance and
// the host's own package managers (npm/mvn/pip/go).
//
// These tests require:
//   - a running AK instance (AK_URL env, default http://localhost:30080)
//   - an admin token (AK_TOKEN env)
//   - the relevant package managers on PATH (npm, mvn, pip/uv, go)
//
// Run with:  go test -tags=e2e ./e2e/ -v
//
// Each test:
//  1. creates a fresh local repo of the right format on AK,
//  2. downloads real dependencies from the public internet (internet machine),
//  3. uploads them to the AK repo (the DepSync push path),
//  4. then installs/pulls those deps pointing the package manager ONLY at AK
//     (simulating the intranet machine) and asserts success.
package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// AK connection (override via env).
var (
	akURL   = envOr("AK_URL", "http://localhost:30080")
	akToken = os.Getenv("AK_TOKEN")
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// requireAK skips the test unless AK_URL is reachable and AK_TOKEN is set.
func requireAK(t *testing.T) {
	t.Helper()
	if akToken == "" {
		t.Skip("AK_TOKEN not set; skipping live AK e2e test")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	req, _ := http.NewRequest("GET", akURL+"/api/v1/repositories", nil)
	req.Header.Set("Authorization", "Bearer "+akToken)
	resp, err := client.Do(req)
	if err != nil {
		t.Skipf("AK instance not reachable at %s: %v", akURL, err)
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		t.Skipf("AK returned %d; is the token valid?", resp.StatusCode)
	}
}

// requireBin skips unless the given executable is on PATH.
func requireBin(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := exec.LookPath(n); err != nil {
			t.Skipf("%s not on PATH; skipping", n)
		}
	}
}

// uniqueRepoKey returns a per-test repo key derived from the test name + a
// short timestamp so concurrent/ repeated runs never collide.
func uniqueRepoKey(t *testing.T, suffix string) string {
	t.Helper()
	name := strings.ToLower(t.Name())
	name = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, name)
	name = strings.Trim(name, "-")
	stamp := fmt.Sprintf("%d", time.Now().UnixNano()%100000)
	return "e2e-" + name + "-" + suffix + "-" + stamp
}

// createRepo creates a local repo of the given format and returns its key.
func createRepo(t *testing.T, format string) string {
	t.Helper()
	key := uniqueRepoKey(t, format)
	body := fmt.Sprintf(
		`{"key":%q,"name":%q,"format":%q,"repo_type":"local","is_public":true,"allow_anonymous_access":true}`,
		key, key, format,
	)
	req, _ := http.NewRequest("POST", akURL+"/api/v1/repositories", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+akToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create repo: %v", err)
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		t.Fatalf("create repo %s failed: %d %s", key, resp.StatusCode, string(rb))
	}
	t.Cleanup(func() { deleteRepo(t, key) })
	t.Logf("created repo %s (format=%s)", key, format)
	return key
}

func deleteRepo(t *testing.T, key string) {
	t.Helper()
	req, _ := http.NewRequest("DELETE", akURL+"/api/v1/repositories/"+key, nil)
	req.Header.Set("Authorization", "Bearer "+akToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Logf("cleanup: delete repo %s: %v", key, err)
		return
	}
	resp.Body.Close()
}

// run executes a command in dir, streaming combined output to the test log.
// Returns an error if the command exits non-zero (caller decides t.Fatal).
func run(t *testing.T, dir, name string, args ...string) error {
	t.Helper()
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	t.Logf("  $ %s %s  (cwd=%s)", name, strings.Join(args, " "), dir)
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if text != "" {
		// Log last ~40 lines to keep output readable.
		lines := strings.Split(text, "\n")
		if len(lines) > 40 {
			lines = append([]string{"... (" + fmt.Sprintf("%d", len(lines)) + " lines, showing last 40)"}, lines[len(lines)-40:]...)
		}
		t.Logf("  output:\n    %s", strings.Join(lines, "\n    "))
	}
	return err
}

// runEnv is run with extra environment variables.
func runEnv(t *testing.T, dir string, env map[string]string, name string, args ...string) error {
	t.Helper()
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = append(os.Environ(), envSlice(env)...)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	t.Logf("  $ %s %s  (cwd=%s)", name, strings.Join(args, " "), dir)
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if text != "" {
		lines := strings.Split(text, "\n")
		if len(lines) > 40 {
			lines = append([]string{"... (" + fmt.Sprintf("%d", len(lines)) + " lines, showing last 40)"}, lines[len(lines)-40:]...)
		}
		t.Logf("  output:\n    %s", strings.Join(lines, "\n    "))
	}
	return err
}

func envSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

// writeFile writes content into path (creating parent dirs).
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// diagGet fetches url with the AK token and logs status + a truncated body.
// For debugging e2e failures where the AK index/artifact state is unclear.
func diagGet(t *testing.T, url, label string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Authorization", "Bearer "+akToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Logf("  [diag] %s -> ERR %v", label, err)
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 800))
	text := strings.TrimSpace(string(body))
	if len(text) > 600 {
		text = text[:600] + "..."
	}
	t.Logf("  [diag] %s -> %d\n    %s", label, resp.StatusCode, text)
}
