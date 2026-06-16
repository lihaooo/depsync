// Package akclient talks to the Artifact Keeper REST API directly,
//
// Each ecosystem is served over its OWN registry-compatible URL scheme (NOT a
// single generic path). These were verified empirically against a live AK:
//
//	npm     packument   PUT  /npm/{repo}/{pkg}            (via `npm publish`)
//	maven   raw GAV     PUT  /maven/{repo}/{GAV path}
//	go      proxy tree  PUT  /go/{repo}/{module}/@v/{ver}.{zip|mod}
//	pypi    twine       POST /pypi/{repo}/  (multipart :action=file_upload)
//	pypi dl simple idx  GET  /pypi/{repo}/simple/{pkg}/
//	generic api         PUT  /api/v1/repositories/{repo}/artifacts/{path}
//
// Auth is `Authorization: Bearer <token>`. Already-uploaded artifacts return
// HTTP 409 (or "already exists") and are reported as success-but-skipped.
package akclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"depsync/internal/types"
)

// PushResult is the per-file outcome of any push operation.
type PushResult struct {
	Success bool
	Skipped bool
	Error   string
}

// Client is an HTTP client scoped to one AK instance + token.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
	// pushClient is a dedicated, connection-pool-backed client for artifact
	// uploads (PUT). Reused across all pushRaw calls so TCP/TLS connections are
	// kept alive between uploads instead of being torn down and re-established
	// per file — this is the single biggest upload-throughput lever (a shared
	// Transport is ~2.5x faster than a per-call one, per the benchmarks).
	pushClient *http.Client
}

// New builds a Client with sensible timeouts.
func New(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		// Shared upload transport: large pool, no compression (we push already-
		// compressed archives), generous timeouts for large files.
		pushClient: &http.Client{
			Timeout: 10 * time.Minute,
			Transport: &http.Transport{
				MaxIdleConns:        128,
				MaxIdleConnsPerHost: 64,
				IdleConnTimeout:     90 * time.Second,
				DisableCompression:  true,
			},
		},
	}
}

// ListRepos returns the repositories visible to the token.
func (c *Client) ListRepos() ([]types.RepoInfo, error) {
	url := c.BaseURL + "/api/v1/repositories"
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	c.applyAuth(req)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("artifact keeper returned %d: %s", resp.StatusCode, truncate(string(body), 300))
	}
	return parseRepoList(body), nil
}

// TestConnection verifies URL+token by listing repos. Returns the repo list.
func (c *Client) TestConnection() ([]types.RepoInfo, error) {
	return c.ListRepos()
}

/* ------------------------------- raw pushes ------------------------------- */

// alreadyExistsRe matches the responses AK / npm return for a duplicate
// upload across ecosystems (maven/go/pypi/generic + npm push). Covers:
//   - HTTP 409 Conflict bodies ("conflict", "409", "E409")
//   - npm packument conflict codes ("EPUBLISHCONFLICT")
//   - generic "already exists" / "previously published" messages
// A match means the exact same artifact is already on the server, so the
// upload is reported as success-but-skipped rather than an error — this is the
// desired behaviour when a user re-uploads an identical folder.
var alreadyExistsRe = regexp.MustCompile(`(?i)already exist|EPUBLISHCONFLICT|previously published|E409|\b409\b|conflict`)

// putMaxAttempts is the number of times putRaw retries an upload that failed
// with a TRANSIENT transport error (connection reset, EOF mid-write, etc.).
// Uploads that get a definitive HTTP response (any status, incl. errors) are
// NOT retried — only failures to get a response at all.
const putMaxAttempts = 3

// transientErrRe matches transport errors worth retrying. A connection reset
// mid-write surfaces as one of: "connection reset by peer", "use of closed
// network connection", "EOF", "broken pipe", "forcibly closed", etc. HTTP-level
// errors (e.g. 4xx) are NOT in here because retrying those would be pointless
// and could create duplicate artifacts.
var transientErrRe = regexp.MustCompile(`(?i)connection reset|closed network connection|broken pipe|EOF|forcibly closed|transport connection|no such host|i/o timeout|context deadline|dial tcp|write tcp|readfrom tcp`)

// putRaw PUTs a file's bytes to urlSuffix (relative to BaseURL).
// 2xx → success; 409 / "already exists" → skipped; otherwise failure.
//
// The file is STREAMED from disk (never fully buffered in memory) and the
// request is retried up to putMaxAttempts times when the transport fails with
// a transient error (connection reset / broken pipe / EOF). Each attempt
// re-opens the file, so the body is always fresh; a GetBody closure is also set
// for net/http's own internal retries. Together these eliminate the original
// "nil pointer dereference" panic that happened when a *bytes.Buffer body was
// consumed on a failed attempt and then re-read on retry.
func (c *Client) putRaw(urlSuffix, absPath string) PushResult {
	info, err := os.Stat(absPath)
	if err != nil {
		return PushResult{Success: false, Error: err.Error()}
	}

	// Use the shared push client (connection pool reused across all uploads).
	// Benchmark shows this is ~2.5x faster than creating a client per call,
	// because TCP/TLS connections are kept alive between uploads.
	httpClient := c.pushClient
	url := c.BaseURL + urlSuffix

	var last PushResult
	for attempt := 1; attempt <= putMaxAttempts; attempt++ {
		// Open a fresh body handle per attempt — a streamed body is consumed on
		// send and cannot be reused.
		f, err := os.Open(absPath)
		if err != nil {
			return PushResult{Success: false, Error: err.Error()}
		}
		req, err := http.NewRequest(http.MethodPut, url, f)
		if err != nil {
			f.Close()
			return PushResult{Success: false, Error: err.Error()}
		}
		req.GetBody = func() (io.ReadCloser, error) { return os.Open(absPath) }
		req.ContentLength = info.Size()
		c.applyAuth(req)
		req.Header.Set("Content-Type", "application/octet-stream")

		res := c.doPush(httpClient, req)
		f.Close()
		last = res

		// Only retry if we got a transport-level error that looks transient AND
		// we never received a definitive HTTP response. A response (even 4xx/5xx)
		// means the server saw the upload — retrying could double-write.
		if res.Success || res.Error == "" || !transientErrRe.MatchString(res.Error) {
			return res
		}
		// Transient: back off briefly and retry with a fresh body.
		time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
	}
	return last
}

// doPush executes a push request and maps the response to a PushResult.
func (c *Client) doPush(httpClient *http.Client, req *http.Request) PushResult {
	resp, err := httpClient.Do(req)
	if err != nil {
		return PushResult{Success: false, Error: strings.TrimSpace(err.Error())}
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	text := strings.TrimSpace(string(respBody))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return PushResult{Success: true}
	}
	if resp.StatusCode == http.StatusConflict || alreadyExistsRe.MatchString(text) {
		return PushResult{Success: true, Skipped: true}
	}
	if text == "" {
		text = fmt.Sprintf("artifact keeper returned %d", resp.StatusCode)
	}
	return PushResult{Success: false, Error: text}
}

// PushMaven uploads one Maven artifact, preserving the GAV layout, served at
// /maven/{repo}/{path}. dirPath is the POSIX repo-relative directory.
func (c *Client) PushMaven(repo, absPath, dirPath string) PushResult {
	return c.putRaw(formatPathURL("/maven", repo, dirPath, absPath), absPath)
}

// PushGo uploads one Go module-proxy file at /go/{repo}/{path}. AK only accepts
// PUT of .zip and .mod; .info is auto-generated, so report it as skipped.
func (c *Client) PushGo(repo, absPath, dirPath string) PushResult {
	if strings.HasSuffix(strings.ToLower(absPath), ".info") {
		return PushResult{Success: true, Skipped: true}
	}
	return c.putRaw(formatPathURL("/go", repo, dirPath, absPath), absPath)
}

// PushGeneric uploads a file to a generic repo via the artifacts API path.
func (c *Client) PushGeneric(repo, absPath, dirPath string) PushResult {
	base := filepath.Base(absPath)
	rel := path.Join(dirPath, base)
	rel = strings.ReplaceAll(rel, "\\", "/")
	return c.putRaw("/api/v1/repositories/"+repo+"/artifacts/"+rel, absPath)
}

// PushPyPI uploads a wheel/sdist via the twine-style multipart API at
// POST /pypi/{repo}/.
func (c *Client) PushPyPI(repo, absPath string) PushResult {
	name, version := pypiNameVersion(filepath.Base(absPath))
	data, err := os.ReadFile(absPath)
	if err != nil {
		return PushResult{Success: false, Error: err.Error()}
	}
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	_ = w.WriteField(":action", "file_upload")
	_ = w.WriteField("name", name)
	_ = w.WriteField("version", version)
	if strings.HasSuffix(absPath, ".whl") {
		_ = w.WriteField("filetype", "bdist_wheel")
		_ = w.WriteField("pyversion", "py3")
	} else {
		_ = w.WriteField("filetype", "sdist")
	}
	fw, err := w.CreateFormFile("content", filepath.Base(absPath))
	if err != nil {
		return PushResult{Success: false, Error: err.Error()}
	}
	fw.Write(data)
	w.Close()

	url := c.BaseURL + "/pypi/" + repo + "/"
	httpClient := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequest(http.MethodPost, url, body)
	if err != nil {
		return PushResult{Success: false, Error: err.Error()}
	}
	c.applyAuth(req)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return c.doPush(httpClient, req)
}

// pypiNameVersion parses a wheel/sdist filename into (name, version).
// e.g. "requests-2.31.0-py3-none-any.whl" → ("requests", "2.31.0"),
//
//	"numpy-1.26.0.tar.gz" → ("numpy", "1.26.0").
func pypiNameVersion(filename string) (string, string) {
	stem := filename
	for _, suf := range []string{".whl", ".tar.gz", ".tar.bz2", ".zip", ".egg"} {
		stem = strings.TrimSuffix(stem, suf)
	}
	parts := strings.SplitN(stem, "-", 3)
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	return stem, "0.0.0"
}

// formatPathURL builds /{format}/{repo}/{dirPath}/{basename}. dirPath is a
// POSIX repo-relative directory (with trailing slash, as produced by fsutil);
// absPath is an OS-native absolute path, so filepath.Base is used to extract
// the filename (path.Base would mishandle Windows backslashes).
func formatPathURL(formatPrefix, repo, dirPath, absPath string) string {
	base := filepath.Base(absPath) // OS-aware basename
	rel := path.Join(dirPath, base)
	rel = strings.ReplaceAll(rel, "\\", "/")
	return formatPrefix + "/" + repo + "/" + rel
}

func (c *Client) applyAuth(req *http.Request) {
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

/* ------------------------------ repo parsing ------------------------------ */

// parseRepoList accepts the various shapes the AK API returns: a bare array,
// an object wrapping the array under items/repos/data, or a single repo.
func parseRepoList(data []byte) []types.RepoInfo {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	var arr []json.RawMessage
	if json.Unmarshal(trimmed, &arr) == nil {
		return parseRepoObjects(arr)
	}
	var wrapper map[string]json.RawMessage
	if json.Unmarshal(trimmed, &wrapper) == nil {
		for _, key := range []string{"items", "repos", "data"} {
			if raw, ok := wrapper[key]; ok {
				if json.Unmarshal(raw, &arr) == nil {
					return parseRepoObjects(arr)
				}
			}
		}
		if _, ok := wrapper["key"]; ok {
			return parseRepoObjects([]json.RawMessage{trimmed})
		}
	}
	return nil
}

func parseRepoObjects(arr []json.RawMessage) []types.RepoInfo {
	out := make([]types.RepoInfo, 0, len(arr))
	for _, raw := range arr {
		var m map[string]any
		if json.Unmarshal(raw, &m) != nil {
			continue
		}
		r := normalizeRepo(m)
		if r.Key != "" {
			out = append(out, r)
		}
	}
	return out
}

func normalizeRepo(m map[string]any) types.RepoInfo {
	var r types.RepoInfo
	r.Key = firstStr(m, "key", "name", "repo_key", "id")
	r.Name = firstStr(m, "label", "display_name")
	r.PkgFormat = firstStr(m, "pkg_format", "format")
	r.RepoType = firstStr(m, "repo_type", "type")
	return r
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				s = strings.TrimSpace(s)
				if s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
