//go:build e2e

package golang_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"depsync/internal/golang"
	"depsync/internal/types"
)

// TestDownloadThenUploadAgainstMockAK exercises the full DepSync Go pipeline
// WITHOUT a live Artifact Keeper: it downloads a real module
// (golang.org/x/mod) via the host's own `go`, then pushes the proxy files to
// a MOCK HTTP server that mimics the real AK /go/{repo}/... PUT contract that
// DepSync depends on:
//
//   - PUT of .zip and .mod → 201 Created
//   - PUT of .info         → 405 (AK never stores .info; it is synthesized
//                                  on GET from the .zip/.mod rows)
//
// It asserts the DepSync client does the right thing:
//   - .info files are skipped CLIENT-SIDE (the server must never see them)
//   - every .mod and .zip uploads successfully
//   - every PUT path is shaped "<module>/@v/<version>.<ext>" so AK's parser
//     (which keys off "/@v/") can resolve module + version
//
// Needs only `go` on PATH + internet (no AK, no token).
func TestDownloadThenUploadAgainstMockAK(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-download integration test in -short mode")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go not on PATH")
	}

	// One lowercase module path and one with uppercase letters. Uppercase
	// letters are the GOPROXY protocol's trickiest rule: they are
	// case-encoded as "!<lowercase>" in both the on-disk cache path and the
	// URL. DepSync must carry that encoding straight through to AK so that a
	// consumer's `go mod download` (which also case-encodes) resolves.
	cases := []struct {
		name    string
		module  string
		version string
		importPkg string // the import path used in main.go (module + subpath)
	}{
		{"lowercase", "golang.org/x/mod", "v0.17.0", "golang.org/x/mod/modfile"},
		{"uppercase", "github.com/BurntSushi/toml", "v1.4.0", "github.com/BurntSushi/toml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runDownloadUpload(t, tc.module, tc.version, tc.importPkg)
		})
	}
}

func runDownloadUpload(t *testing.T, module, version, importPkg string) {
	t.Helper()
	const repo = "testrepo"

	// --- mock AK: record every PUT, accept only .zip/.mod like real AK ---
	var (
		mu       sync.Mutex
		putPaths []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		putPaths = append(putPaths, r.URL.Path)
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, ".info") {
			// Real AK rejects .info PUT with 405 — DepSync must skip .info
			// client-side rather than rely on uploading it.
			http.Error(w, "PUT is only supported for .zip and .mod files", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	// --- 1. throwaway module requiring one small dependency ---
	work := t.TempDir()
	projDir := filepath.Join(work, "proj")
	writeFile(t, filepath.Join(projDir, "go.mod"), strings.Join([]string{
		"module probe", "", "go 1.22", "", "require " + module + " " + version, "",
	}, "\n"))
	writeFile(t, filepath.Join(projDir, "main.go"), strings.Join([]string{
		"package main", "", `import _ "` + importPkg + `"`, "", "func main() {}", "",
	}, "\n"))

	// --- 2. DOWNLOAD (populate the proxy cache tree) ---
	cacheOut := filepath.Join(work, "gocache")
	dl := golang.Download(golang.DownloadOptions{
		ProjectDir: projDir, OutputDir: cacheOut,
		Goproxy: "https://goproxy.cn,direct", GoBin: "go",
	})
	if dl.Code != 0 {
		t.Fatalf("go mod download failed (code %d): %s", dl.Code, dl.Error)
	}
	if len(dl.Artifacts) == 0 {
		t.Fatal("download produced no proxy artifacts")
	}
	t.Logf("downloaded %d proxy files under %s", len(dl.Artifacts), dl.CacheDir)

	// Sanity: the cache tree must contain the three proxy file types. The
	// on-disk module path is GOPROXY case-encoded (! = next letter uppercase),
	// so build the expected relative path from the encoded module name.
	enc := encodeModulePath(module)
	for _, ext := range golang.ProxyExts {
		rel := enc + "/@v/" + version + ext
		if _, err := os.Stat(filepath.Join(dl.CacheDir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("expected proxy file %s in cache: %v", rel, err)
		}
	}

	// --- 3. UPLOAD against the mock AK ---
	// Pass the DOWNLOAD output dir (not the nested cache/download): this also
	// exercises GoCacheRoot's descent into cache/download.
	var (
		ok, skipped, failed int
	)
	golang.Upload(golang.UploadOptions{
		Dir: cacheOut, AKURL: srv.URL, Repo: repo, Token: "tok",
		OnProgress: func(r types.UploadResult) {
			switch {
			case !r.Success:
				failed++
			case r.Skipped:
				skipped++
			default:
				ok++
			}
			if !r.Success {
				t.Errorf("upload %s failed: %s", r.File, r.Error)
			}
		},
	})

	// --- assertions ---
	mu.Lock()
	paths := append([]string{}, putPaths...)
	mu.Unlock()

	t.Logf("upload: ok=%d skipped=%d failed=%d ; server saw %d PUTs", ok, skipped, failed, len(paths))

	if failed != 0 {
		t.Fatalf("%d uploads failed", failed)
	}
	// The .info file MUST be skipped client-side and never reach the server.
	if ok == 0 {
		t.Fatal("nothing was uploaded — .mod/.zip should have been pushed")
	}
	for _, p := range paths {
		if !strings.Contains(p, "/@v/") {
			t.Errorf("PUT path missing /@v/ segment (AK would reject it): %s", p)
		}
		if strings.HasSuffix(p, ".info") {
			t.Errorf(".info file reached the server (should be skipped client-side): %s", p)
		}
		// must be scoped under /go/{repo}/
		if !strings.HasPrefix(p, "/go/"+repo+"/") {
			t.Errorf("PUT path not scoped under /go/%s/: %s", repo, p)
		}
		// The encoded module segment in the PUT path, when case-decoded, MUST
		// round-trip to the original module path — otherwise a consumer's
		// `go mod download` (which also case-encodes) would not resolve.
		encMod := p[len("/go/"+repo+"/"):strings.Index(p, "/@v/")]
		if dec := decodeModulePath(encMod); dec != module {
			t.Errorf("PUT path module round-trip mismatch: path has %q (decodes to %q), want %q", encMod, dec, module)
		}
	}
	// No .info PUT was ever recorded.
	if hasInfoPut(paths) {
		t.Errorf(".info PUT leaked to server: %v", paths)
	}
}

func hasInfoPut(paths []string) bool {
	for _, p := range paths {
		if strings.HasSuffix(p, ".info") {
			return true
		}
	}
	return false
}

// encodeModulePath case-encodes a module path the GOPROXY way: each uppercase
// letter becomes "!"+lowercase (e.g. BurntSushi → !burnt!sushi). This mirrors
// what the Go toolchain writes on disk under cache/download and what AK's
// goproxy handler decodes on the wire.
func encodeModulePath(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte('!')
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// decodeModulePath is the inverse of encodeModulePath.
func decodeModulePath(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] == '!' && i+1 < len(p) {
			c := p[i+1]
			if c >= 'a' && c <= 'z' {
				b.WriteByte(c - ('a' - 'A'))
			} else {
				b.WriteByte(c)
			}
			i++
			continue
		}
		b.WriteByte(p[i])
	}
	return b.String()
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
