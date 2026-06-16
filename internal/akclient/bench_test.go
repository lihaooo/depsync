package akclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// makeFiles creates n small files in a temp dir for upload benchmarking.
func makeFiles(t *testing.T, dir string, n int) []string {
	t.Helper()
	files := make([]string, n)
	for i := 0; i < n; i++ {
		p := filepath.Join(dir, "f"+itoa(i)+".jar")
		os.WriteFile(p, make([]byte, 4096), 0o644)
		files[i] = p
	}
	return files
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// BenchmarkPutRawPerCallTransport measures the CURRENT design: a new
// http.Client + Transport per putRaw call (no connection reuse). This is the
// suspected upload bottleneck.
func BenchmarkPutRawPerCallTransport(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	dir := b.TempDir()
	files := makeFilesB(b, dir, b.N)
	c := New(srv.URL, "tok")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.putRaw("/maven/r/f"+itoa(i)+".jar", files[i])
	}
}

// BenchmarkPutRawSharedClient measures the PROPOSED fix: a single shared
// http.Client whose Transport reuses connections across uploads.
func BenchmarkPutRawSharedClient(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	dir := b.TempDir()
	files := makeFilesB(b, dir, b.N)
	// Shared client — connection pool reused across all calls.
	shared := &http.Client{
		Timeout: 10 * time.Minute,
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 64,
			IdleConnTimeout:     30 * time.Second,
		},
	}
	c := New(srv.URL, "tok")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		putShared(shared, c, "/maven/r/f"+itoa(i)+".jar", files[i])
	}
}

func makeFilesB(b *testing.B, dir string, n int) []string {
	files := make([]string, n)
	for i := 0; i < n; i++ {
		p := filepath.Join(dir, "f"+itoa(i)+".jar")
		os.WriteFile(p, make([]byte, 4096), 0o644)
		files[i] = p
	}
	return files
}

// putShared is a connection-reusing variant of putRaw for benchmark comparison.
func putShared(client *http.Client, c *Client, urlSuffix, absPath string) PushResult {
	f, err := os.Open(absPath)
	if err != nil {
		return PushResult{Success: false, Error: err.Error()}
	}
	defer f.Close()
	req, _ := http.NewRequest(http.MethodPut, c.BaseURL+urlSuffix, f)
	info, _ := os.Stat(absPath)
	req.ContentLength = info.Size()
	req.GetBody = func() (io.ReadCloser, error) { return os.Open(absPath) }
	c.applyAuth(req)
	req.Header.Set("Content-Type", "application/octet-stream")
	return c.doPush(client, req)
}
