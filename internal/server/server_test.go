package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"depsync/internal/jobs"
	"depsync/internal/types"
)

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{-5, "0 B"},
		{512, "512 B"},
		{1023, "1023 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1024 * 1024, "1.0 MB"},
		{1024 * 1024 * 1024, "1.0 GB"},
		{1024 * 1024 * 1024 * 5, "5.0 GB"},
	}
	for _, tc := range cases {
		if got := formatBytes(tc.in); got != tc.want {
			t.Errorf("formatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestMimeFor(t *testing.T) {
	cases := map[string]string{
		"index.html":  "text/html; charset=utf-8",
		"app.js":      "text/javascript; charset=utf-8",
		"app.mjs":     "text/javascript; charset=utf-8",
		"style.css":   "text/css; charset=utf-8",
		"data.json":   "application/json; charset=utf-8",
		"logo.svg":    "image/svg+xml",
		"favicon.ico": "image/x-icon",
		"img.png":     "image/png",
		"font.woff2":  "font/woff2",
	}
	for name, want := range cases {
		if got := mimeFor(name); got != want {
			t.Errorf("mimeFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestMimeForCaseInsensitive(t *testing.T) {
	if got := mimeFor("X.HTML"); !strings.Contains(got, "text/html") {
		t.Errorf("uppercase ext: got %q", got)
	}
}

func TestMimeForUnknownEmpty(t *testing.T) {
	if got := mimeFor("file.unknownext"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
	if got := mimeFor("noext"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestUploadEmitterCounts(t *testing.T) {
	job := jobs.Create("emitter-test")
	em := newUploadEmitter(job, 4)

	// 2 ok, 1 skipped, 1 failed.
	em.onProgress(types.UploadResult{File: "a", Size: 10, Success: true})
	em.onProgress(types.UploadResult{File: "b", Size: 20, Success: true})
	em.onProgress(types.UploadResult{File: "c", Size: 30, Success: true, Skipped: true})
	em.onProgress(types.UploadResult{File: "d", Size: 40, Success: false, Error: "boom"})

	s := em.summary()
	if s.OK != 2 {
		t.Errorf("OK = %d, want 2", s.OK)
	}
	if s.Skipped != 1 {
		t.Errorf("Skipped = %d, want 1", s.Skipped)
	}
	if s.Failed != 1 {
		t.Errorf("Failed = %d, want 1", s.Failed)
	}
	if s.Total != 4 {
		t.Errorf("Total = %d, want 4", s.Total)
	}
}

func TestUploadEmitterFailedOverridesSkipped(t *testing.T) {
	// A result that is !Success should count as failed even if Skipped is set
	// A !Success result counts as failed even if Skipped is also set.
	job := jobs.Create("emitter-test2")
	em := newUploadEmitter(job, 1)
	em.onProgress(types.UploadResult{File: "x", Success: false, Skipped: true, Error: "e"})
	s := em.summary()
	if s.Failed != 1 || s.OK != 0 || s.Skipped != 0 {
		t.Errorf("got %+v, want failed=1", s)
	}
}

func TestRequireBinURLsComplete(t *testing.T) {
	for _, id := range []string{"npm", "mvn", "pip", "java", "go"} {
		if u, ok := requireBinURLs[id]; !ok || u == "" {
			t.Errorf("missing download URL for %q", id)
		}
	}
}

// panickingResponseWriter simulates a dead SSE connection whose internal
// *bufio.Writer was torn down: every Write succeeds but Flush dereferences a
// nil pointer and panics — exactly the production crash inside
// bufio.(*Writer).Flush → net/http.(*chunkWriter).flush.
type panickingResponseWriter struct {
	headerWritten bool
}

func (panickingResponseWriter) Header() http.Header        { return http.Header{} }
func (panickingResponseWriter) Write(b []byte) (int, error) { return len(b), nil }
func (panickingResponseWriter) WriteHeader(int)             {}
func (panickingResponseWriter) Flush()                      { panic("nil pointer (dead connection)") }

// TestSSESubscriberSurvivesDeadConnection reproduces the production panic: an
// upload worker calls the subscriber's Write after the browser closed the SSE
// stream. sseSubscriber.Write must recover from the Flush panic and mark itself
// closed, so subsequent writes become no-ops and the upload goroutine survives.
func TestSSESubscriberSurvivesDeadConnection(t *testing.T) {
	w := &panickingResponseWriter{}
	sub := newSSESubscriber(w, w)

	// This loop must not panic. If the recover regresses, the test process dies.
	for i := 0; i < 10; i++ {
		sub.Write("event: progress\ndata: {\"done\":1}\n\n")
	}
	if !sub.Closed() {
		t.Error("subscriber should be marked closed after a panicking flush")
	}
}

// TestSSESubscriberClosedIsNoOp verifies that once Closed, further Writes are
// safe no-ops (the upload keeps emitting progress for other live subscribers).
func TestSSESubscriberClosedIsNoOp(t *testing.T) {
	w := &panickingResponseWriter{}
	sub := newSSESubscriber(w, w)
	sub.Close()
	// Closed before any write: must not touch the (panic-on-flush) writer.
	sub.Write("event: x\ndata: y\n\n")
	if !sub.Closed() {
		t.Error("Closed() should remain true")
	}
}

// TestUploadEmitterDoesNotPanicWhenJobHasDeadSubscriber wires the real emitter
// + jobs.Emit + a panicking subscriber together: the same stack as the crash
// (onProgress → Emit → subscriber.Write → panic). It must complete without
// panicking and the healthy subscriber must still get every item.
func TestUploadEmitterDoesNotPanicWhenJobHasDeadSubscriber(t *testing.T) {
	job := jobs.Create("upload-with-dead-sse")
	healthy := &recordingSubscriber{}
	jobs.Subscribe(job, healthy)
	jobs.Subscribe(job, &panicOnWriteSubscriber{})

	em := newUploadEmitter(job, 3)
	for i := 0; i < 3; i++ {
		em.onProgress(types.UploadResult{File: "a.jar", Success: true})
	}

	if got := len(healthy.frames); got < 3 {
		t.Errorf("healthy subscriber received %d frames, want >=3 (panic leaked)", got)
	}
}

// recordingSubscriber + panicOnWriteSubscriber are minimal jobs.Subscriber
// implementations for the emitter test.
type recordingSubscriber struct{ frames []string }

func (r *recordingSubscriber) Write(p string) { r.frames = append(r.frames, p) }
func (r *recordingSubscriber) Close()         {}

type panicOnWriteSubscriber struct{}

func (panicOnWriteSubscriber) Write(string) { panic("dead connection") }
func (panicOnWriteSubscriber) Close()       {}

// waitForJobDone polls the job store until the job is marked done (or times
// out). startJob runs work in a goroutine, so tests need to sync on completion.
func waitForJobDone(t *testing.T, jobID string) *jobs.Job {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j := jobs.Get(jobID)
		if j != nil && j.Done() {
			return j
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s never finished", jobID)
	return nil
}

// errorEventOf scans a job's buffered events for the first "error" event and
// returns its data (a map[string]any as emitted by emitJobError). nil if none.
func errorEventOf(job *jobs.Job) map[string]any {
	for _, ev := range job.EventsList() {
		if ev.Type == "error" {
			if m, ok := ev.Data.(map[string]any); ok {
				return m
			}
		}
	}
	return nil
}

// TestStartJobConvertsPanicToStructuredError verifies that a panicking work
// function surfaces as an actionable error event (message + hint +
// retryable=false) instead of crashing the test process. This is the contract
// the frontend's error banner depends on.
func TestStartJobConvertsPanicToStructuredError(t *testing.T) {
	id := startJob("panic-probe", func(c *jobCtx) {
		panic("boom from work goroutine")
	})
	job := waitForJobDone(t, id)

	errEv := errorEventOf(job)
	if errEv == nil {
		t.Fatal("expected an error event after panic, got none")
	}
	if msg, _ := errEv["message"].(string); msg == "" {
		t.Errorf("error event missing message, got %#v", errEv)
	}
	if hint, _ := errEv["hint"].(string); !strings.Contains(hint, "boom from work goroutine") {
		t.Errorf("error hint should include the panic detail for reporting, got %q", hint)
	}
	if retryable, _ := errEv["retryable"].(bool); retryable {
		t.Errorf("panic should be retryable=false (probable bug), got true")
	}
}

// TestStartJobNoErrorOnSuccess verifies a clean run emits no error event.
func TestStartJobNoErrorOnSuccess(t *testing.T) {
	var ran bool
	id := startJob("ok-probe", func(c *jobCtx) {
		c.log("working")
		ran = true
	})
	job := waitForJobDone(t, id)
	if !ran {
		t.Fatal("work function did not run")
	}
	if errEv := errorEventOf(job); errEv != nil {
		t.Errorf("successful job should emit no error event, got %#v", errEv)
	}
}

// TestEmitJobErrorShape confirms the helper emits the exact fields the frontend
// reads (message/hint/retryable) so the banner renders correctly.
func TestEmitJobErrorShape(t *testing.T) {
	id := startJob("shape-probe", func(c *jobCtx) {
		c.emitJobError("上传失败", "请检查网络后重试", true)
	})
	job := waitForJobDone(t, id)
	errEv := errorEventOf(job)
	if errEv == nil {
		t.Fatal("missing error event")
	}
	if errEv["message"] != "上传失败" {
		t.Errorf("message = %#v", errEv["message"])
	}
	if errEv["hint"] != "请检查网络后重试" {
		t.Errorf("hint = %#v", errEv["hint"])
	}
	if errEv["retryable"] != true {
		t.Errorf("retryable = %#v", errEv["retryable"])
	}
}
