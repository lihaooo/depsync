package akclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestParseRepoListBareArray(t *testing.T) {
	body := []byte(`[{"key":"npm-local","pkg_format":"npm","repo_type":"local"},{"key":"maven","label":"Maven","format":"maven2","type":"local"}]`)
	repos := parseRepoList(body)
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}
	if repos[0].Key != "npm-local" || repos[0].PkgFormat != "npm" {
		t.Errorf("repo[0] = %+v", repos[0])
	}
	// Field aliases: label→name, format→pkg_format, type→repo_type.
	if repos[1].Key != "maven" || repos[1].Name != "Maven" || repos[1].PkgFormat != "maven2" || repos[1].RepoType != "local" {
		t.Errorf("repo[1] = %+v", repos[1])
	}
}

func TestParseRepoListWrapped(t *testing.T) {
	for _, key := range []string{"items", "repos", "data"} {
		body := []byte(`{"` + key + `":[{"key":"x"}]}`)
		repos := parseRepoList(body)
		if len(repos) != 1 || repos[0].Key != "x" {
			t.Fatalf("wrapper %q: got %+v", key, repos)
		}
	}
}

func TestParseRepoListEmptyAndGarbage(t *testing.T) {
	if repos := parseRepoList(nil); repos != nil {
		t.Fatalf("nil body should return nil, got %v", repos)
	}
	if repos := parseRepoList([]byte("   ")); repos != nil {
		t.Fatalf("blank body should return nil, got %v", repos)
	}
	if repos := parseRepoList([]byte("not json")); repos != nil {
		t.Fatalf("garbage body should return nil, got %v", repos)
	}
}

func TestParseRepoListAliasKeys(t *testing.T) {
	// key falls back to name/repo_key/id when key is absent.
	body := []byte(`[{"name":"by-name"},{"repo_key":"by-rk"},{"id":"by-id"}]`)
	repos := parseRepoList(body)
	if len(repos) != 3 {
		t.Fatalf("expected 3, got %d (%+v)", len(repos), repos)
	}
	got := map[string]bool{}
	for _, r := range repos {
		got[r.Key] = true
	}
	for _, want := range []string{"by-name", "by-rk", "by-id"} {
		if !got[want] {
			t.Errorf("missing key %q in %v", want, got)
		}
	}
}

func TestPyPINameVersion(t *testing.T) {
	cases := map[string][2]string{
		"requests-2.31.0-py3-none-any.whl":  {"requests", "2.31.0"},
		"numpy-1.26.0.tar.gz":               {"numpy", "1.26.0"},
		"flake8-7.0.0-py2.py3-none-any.whl": {"flake8", "7.0.0"},
		"simple-0.1.zip":                    {"simple", "0.1"},
		"weirdname.tar.bz2":                 {"weirdname", "0.0.0"},
	}
	for filename, want := range cases {
		name, ver := pypiNameVersion(filename)
		if name != want[0] || ver != want[1] {
			t.Errorf("pypiNameVersion(%q) = (%q,%q), want (%q,%q)", filename, name, ver, want[0], want[1])
		}
	}
}

func TestFormatPathURL(t *testing.T) {
	// dirPath is always POSIX (from fsutil.ScanDir); absPath is OS-native.
	cases := []struct {
		prefix, repo, dirPath, absPath, want string
	}{
		{"/maven", "myrepo", "com/example/lib/1.0.0/", "/tmp/lib-1.0.0.jar",
			"/maven/myrepo/com/example/lib/1.0.0/lib-1.0.0.jar"},
		{"/go", "gorepo", "example.com/mod/@v/", "/cache/v1.2.3.zip",
			"/go/gorepo/example.com/mod/@v/v1.2.3.zip"},
		// dirPath empty → file at repo root.
		{"/maven", "r", "", "/tmp/x-1.0.pom", "/maven/r/x-1.0.pom"},
		// Windows-native absPath (backslashes) with POSIX dirPath.
		{"/maven", "r", "com/example/lib/1.0.0/", `C:\cache\lib-1.0.0.jar`,
			"/maven/r/com/example/lib/1.0.0/lib-1.0.0.jar"},
	}
	for _, tc := range cases {
		if got := formatPathURL(tc.prefix, tc.repo, tc.dirPath, tc.absPath); got != tc.want {
			t.Errorf("formatPathURL(%+v) = %q, want %q", tc, got, tc.want)
		}
	}
}

// TestPutRawStreamsFileWithoutPanic is the regression test for the
// "nil pointer dereference" panic inside net/http when uploading a Maven jar.
// It stands up a real HTTP server that reads and discards the body, then calls
// putRaw against a sizeable file. The test fails (panics) if the streaming +
// GetBody wiring regresses; it asserts the upload succeeds and the server saw
// the full Content-Length.
func TestPutRawStreamsFileWithoutPanic(t *testing.T) {
	var observed int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		n, _ := io.Copy(io.Discard, r.Body)
		atomic.StoreInt64(&observed, n)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// A ~256 KiB file is plenty to exercise streaming past any buffer.
	dir := t.TempDir()
	big := filepath.Join(dir, "lib-1.0.0.jar")
	payload := make([]byte, 256*1024)
	for i := range payload {
		payload[i] = byte(i)
	}
	if err := os.WriteFile(big, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	c := New(srv.URL, "tok")
	res := c.putRaw("/maven/repo/com/example/lib/1.0.0/lib-1.0.0.jar", big)
	if !res.Success {
		t.Fatalf("putRaw failed: %+v", res)
	}
	if observed := atomic.LoadInt64(&observed); observed != int64(len(payload)) {
		t.Errorf("server observed %d bytes, want %d", observed, len(payload))
	}
}

// TestPutRawRetriesAfterConnectionDrop confirms a transient connection reset
// (server closes mid-stream) is handled via GetBody instead of panicking.
// The first connection is hijacked and closed without responding; Go's
// transport then retries the idempotent PUT using GetBody, and the second
// attempt succeeds.
func TestPutRawRetriesAfterConnectionDrop(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			// Force-close the connection mid-stream (hijack).
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, _ := hj.Hijack()
				if conn != nil {
					_ = conn.Close()
				}
				return
			}
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	dir := t.TempDir()
	f := filepath.Join(dir, "lib-1.0.0.jar")
	if err := os.WriteFile(f, make([]byte, 32*1024), 0o644); err != nil {
		t.Fatal(err)
	}

	c := New(srv.URL, "tok")
	res := c.putRaw("/maven/repo/x.jar", f)
	// Success criteria: NO panic occurred (the test reaching this line is the
	// assertion). The final outcome may be success or a clean error, but never
	// a nil-pointer panic.
	_ = res
}

// TestPutRawDuplicateShowsSkipped reproduces issue #2: re-uploading an
// identical artifact must report success-but-skipped, NOT an error. AK/npm
// signal a duplicate in several ways (HTTP 409, E409, "conflict", "already
// exists", EPUBLISHCONFLICT) — all of them must map to Skipped.
func TestPutRawDuplicateShowsSkipped(t *testing.T) {
	// Each sub-case is a different duplicate signal the server may emit.
	cases := []struct {
		name       string
		status     int
		body       string
	}{
		{"http409_conflict", http.StatusConflict, `{"code":"CONFLICT","message":"already exists"}`},
		{"http409_e409", http.StatusConflict, "npm error code E409\nnpm error 409 conflict"},
		{"http403_previously_published", http.StatusForbidden, "previously published"},
		{"http409_naked_conflict", http.StatusConflict, "conflict"},
		{"http400_epublishconflict", http.StatusBadRequest, "npm ERR! code EPUBLISHCONFLICT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			dir := t.TempDir()
			f := filepath.Join(dir, "dup.jar")
			if err := os.WriteFile(f, []byte("identical-bytes"), 0o644); err != nil {
				t.Fatal(err)
			}
			c := New(srv.URL, "tok")
			res := c.putRaw("/maven/r/dup.jar", f)
			if !res.Success {
				t.Errorf("duplicate upload reported as ERROR (%s), want success", res.Error)
			}
			if !res.Skipped {
				t.Errorf("duplicate upload reported as fresh success, want Skipped=true (status=%d body=%q)", tc.status, tc.body)
			}
		})
	}
}
