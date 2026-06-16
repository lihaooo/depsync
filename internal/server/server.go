// Package server wires the HTTP API: a chi router with 20 JSON endpoints, one
// SSE job stream, static SPA serving (embedded first, then disk), and the job
// helpers (startJob / log / uploadEmitter).
package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"depsync/internal/config"
	"depsync/internal/jobs"
	"depsync/internal/types"
)

// EmbeddedAssets is the SPA's embedded filesystem (set by main). When nil,
// assets are served only from disk.
var EmbeddedAssets fs.FS

// AKPathLabel is shown in /api/health and /api/state (purely informational now
// that uploads go through the REST API rather than a bundled CLI).
const AKPathLabel = "artifact-keeper-api"

var requireBinURLs = map[string]string{
	"npm":  "https://nodejs.org/en/download",
	"mvn":  "https://maven.apache.org/download.cgi",
	"pip":  "https://pip.pypa.io/en/stable/installation/",
	"java": "https://adoptium.net/",
	"go":   "https://go.dev/dl/",
}

// writeJSON writes data as JSON with the given status. Errors are always
// signaled as {"error":"..."} per the frontend contract.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// readBody decodes the JSON request body into out, tolerating empty/invalid
// bodies ().
func readBody(r *http.Request, out any) {
	if r.Body == nil {
		return
	}
	_ = json.NewDecoder(r.Body).Decode(out)
}

/* ------------------------------- job helpers ------------------------------ */

// jobCtx is the per-job context passed to a work function.
type jobCtx struct {
	job *jobs.Job
}

func (c *jobCtx) log(message string, level ...string) {
	lvl := "info"
	if len(level) > 0 {
		lvl = level[0]
	}
	jobs.Emit(c.job, "log", map[string]string{"message": message, "level": lvl})
}

// emitJobError sends a structured, actionable error event that the frontend
// renders as a prominent banner with the message, a troubleshooting hint, and
// a retry affordance. retryable=true means the failure is likely transient
// (network, auth, tool missing) and the user can simply hit Retry; false means
// a probable bug where the user should copy the details and report.
//
// This is the SINGLE funnel for surfacing job failures: every work function
// ends either successfully or by calling emitJobError, so users always get a
// clear verdict instead of a wall of undifferentiated log lines.
func (c *jobCtx) emitJobError(message, hint string, retryable bool) {
	c.log(message, "error")
	jobs.Emit(c.job, "error", map[string]any{
		"message":   message,
		"hint":      hint,
		"retryable": retryable,
	})
}

// startJob creates a job, emits the initial phase, runs work in a goroutine,
// and returns the job id immediately. A panic inside work is converted into a
// friendly, report-this-bug error event (retryable=false) so the process never
// dies silently and the user is told exactly what to do.
func startJob(title string, work func(*jobCtx)) string {
	job := jobs.Create(title)
	jobs.Emit(job, "phase", map[string]string{"name": title})
	ctx := &jobCtx{job: job}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				// A panic is almost always a code defect. Give the user a clear,
				// copy-pasteable summary rather than a raw stack value.
				ctx.emitJobError(
					"程序发生内部错误，任务已中止。",
					"请点击「反馈 Bug」复制错误详情后反馈，并尝试重试。若反复出现请附上错误信息。\n错误详情："+fmt.Sprintf("%v", r),
					false, // probable bug, not a simple retry
				)
			}
			jobs.Finish(job)
			time.AfterFunc(time.Minute, jobs.ScheduleGC)
		}()
		work(ctx)
	}()
	return job.ID
}

// uploadEmitter tracks per-file upload progress and produces the final summary.
type uploadEmitter struct {
	total          int
	mu             sync.Mutex
	done, ok, skip int
	failed         int
	job            *jobs.Job
}

func newUploadEmitter(job *jobs.Job, total int) *uploadEmitter {
	return &uploadEmitter{total: total, job: job}
}

func (e *uploadEmitter) onProgress(r types.UploadResult) {
	e.mu.Lock()
	e.done++
	if !r.Success {
		e.failed++
	} else if r.Skipped {
		e.skip++
	} else {
		e.ok++
	}
	status := "ok"
	if !r.Success {
		status = "fail"
	} else if r.Skipped {
		status = "skipped"
	}
	done := e.done
	e.mu.Unlock()

	jobs.Emit(e.job, "item", map[string]any{
		"name": r.File, "status": status, "detail": r.Error,
	})
	jobs.Emit(e.job, "progress", map[string]int{"done": done, "total": e.total})
}

func (e *uploadEmitter) summary() types.JobSummary {
	e.mu.Lock()
	defer e.mu.Unlock()
	return types.JobSummary{OK: e.ok, Skipped: e.skip, Failed: e.failed, Total: e.total}
}

/* -------------------------------- routing -------------------------------- */

// New builds the configured chi router.
func New(port int) http.Handler {
	r := chi.NewRouter()
	registerAPI(r, port)
	r.NotFound(serveStatic)
	return r
}

// formatBytes formats a byte count with a human-readable unit.
func formatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	switch {
	case b < 1024:
		return fmt.Sprintf("%d B", b)
	case b < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	case b < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(b)/(1024*1024*1024))
	}
}

/* --------------------------- static file serving -------------------------- */

var mimeTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".ico":   "image/x-icon",
	".png":   "image/png",
	".woff2": "font/woff2",
}

func mimeFor(rel string) string {
	dot := strings.LastIndexByte(rel, '.')
	if dot < 0 {
		return ""
	}
	return mimeTypes[strings.ToLower(rel[dot:])]
}

// publicDir returns the on-disk fallback for SPA assets.
func publicDir() string {
	root := config.Dir()
	if info, err := os.Stat(filepath.Join(root, "frontend", "dist")); err == nil && info.IsDir() {
		return filepath.Join(root, "frontend", "dist")
	}
	return filepath.Join(root, "public")
}

// serveStatic serves a SPA asset: embedded first, then disk, with SPA fallback.
func serveStatic(w http.ResponseWriter, r *http.Request) {
	urlPath := r.URL.Path
	rel := strings.TrimPrefix(urlPath, "/")
	if rel == "" {
		rel = "index.html"
	}
	// Block path traversal.
	if strings.Contains(rel, "..") {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	// 1. Embedded assets (baked into the compiled exe).
	if EmbeddedAssets != nil {
		if data, err := fs.ReadFile(EmbeddedAssets, filepath.ToSlash(rel)); err == nil {
			writeStatic(w, rel, data)
			return
		}
	}

	// 2. On-disk assets.
	full := filepath.Join(publicDir(), rel)
	if info, err := os.Stat(full); err == nil && !info.IsDir() {
		data, err := os.ReadFile(full)
		if err == nil {
			writeStatic(w, rel, data)
			return
		}
	}

	// 3. SPA fallback for unknown non-asset routes → index.html.
	if !strings.Contains(urlPath, ".") {
		if EmbeddedAssets != nil {
			if data, err := fs.ReadFile(EmbeddedAssets, "index.html"); err == nil {
				writeStatic(w, "index.html", data)
				return
			}
		}
		index := filepath.Join(publicDir(), "index.html")
		if data, err := os.ReadFile(index); err == nil {
			writeStatic(w, "index.html", data)
			return
		}
	}
	http.Error(w, "Not found", http.StatusNotFound)
}

func writeStatic(w http.ResponseWriter, rel string, data []byte) {
	if ct := mimeFor(rel); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
