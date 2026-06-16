package jobs

import (
	"strings"
	"testing"

	"depsync/internal/types"
)

// captureSubscriber is a test jobs.Subscriber that records every frame written.
type captureSubscriber struct {
	frames []string
}

func (c *captureSubscriber) Write(payload string) { c.frames = append(c.frames, payload) }
func (c *captureSubscriber) Close()               {}

func TestEmitAndSubscribeReplay(t *testing.T) {
	job := Create("test")
	Emit(job, "phase", map[string]string{"name": "working"})
	Emit(job, "total", map[string]int{"total": 3})

	cap := &captureSubscriber{}
	unsub := Subscribe(job, cap)
	defer unsub()

	if len(cap.frames) != 2 {
		t.Fatalf("expected 2 replayed frames, got %d: %v", len(cap.frames), cap.frames)
	}
	if !strings.HasPrefix(cap.frames[0], "event: phase") {
		t.Errorf("first frame = %q", cap.frames[0])
	}
	if !strings.HasPrefix(cap.frames[1], "event: total") {
		t.Errorf("second frame = %q", cap.frames[1])
	}
}

func TestLiveFanOut(t *testing.T) {
	job := Create("fanout")
	cap := &captureSubscriber{}
	unsub := Subscribe(job, cap)
	defer unsub()

	Emit(job, "log", map[string]string{"message": "hello"})

	last := cap.frames[len(cap.frames)-1]
	if !strings.Contains(last, "hello") || !strings.HasPrefix(last, "event: log") {
		t.Errorf("live frame = %q", last)
	}
}

func TestDoneFrameCarriesSummary(t *testing.T) {
	job := Create("summary-test")
	Emit(job, "summary", types.JobSummary{OK: 5, Skipped: 2, Failed: 1, Total: 8})

	cap := &captureSubscriber{}
	unsub := Subscribe(job, cap)
	defer unsub()

	Finish(job)

	var done string
	for _, f := range cap.frames {
		if strings.HasPrefix(f, "event: done") {
			done = f
		}
	}
	if done == "" {
		t.Fatal("no done frame")
	}
	for _, want := range []string{`"ok":5`, `"skipped":2`, `"failed":1`, `"total":8`} {
		if !strings.Contains(done, want) {
			t.Errorf("done frame %q missing %q", done, want)
		}
	}
}

func TestLateSubscriberReplaysAndCloses(t *testing.T) {
	job := Create("late-test")
	Emit(job, "phase", map[string]string{"name": "done phase"})
	Emit(job, "summary", types.JobSummary{OK: 1, Total: 1})
	Finish(job)

	cap := &captureSubscriber{}
	Subscribe(job, cap)

	hasPhase, hasDone := false, false
	for _, f := range cap.frames {
		if strings.HasPrefix(f, "event: phase") {
			hasPhase = true
		}
		if strings.HasPrefix(f, "event: done") {
			hasDone = true
		}
	}
	if !hasPhase {
		t.Error("late subscriber missing replayed phase")
	}
	if !hasDone {
		t.Error("late subscriber missing done frame")
	}
}

func TestToJobSummaryShapes(t *testing.T) {
	wantStruct := types.JobSummary{OK: 1, Skipped: 2, Failed: 3, Total: 6}
	ptr := wantStruct
	cases := []struct {
		name string
		in   any
		want *types.JobSummary
	}{
		{"struct", wantStruct, &wantStruct},
		{"ptr", &ptr, &wantStruct},
		{"nil", (*types.JobSummary)(nil), nil},
		{"badType", "nope", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := toJobSummary(tc.in)
			if tc.want == nil {
				if got != nil {
					t.Fatalf("expected nil, got %+v", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("expected %+v, got nil", tc.want)
			}
			if *got != *tc.want {
				t.Fatalf("got %+v, want %+v", *got, *tc.want)
			}
		})
	}
}

// panicSubscriber simulates an SSE subscriber whose underlying connection was
// torn down (the exact condition that produced the production panic: the
// http.Response's internal *bufio.Writer is nil, so Flush panics). It panics
// on every Write.
type panicSubscriber struct{}

func (panicSubscriber) Write(string) { panic("nil pointer dereference (dead connection)") }
func (panicSubscriber) Close()       {}

// TestEmitSurvivesPanickingSubscriber reproduces the production crash: an
// upload worker calls Emit while one of the job's subscribers is a dead SSE
// connection that panics on Write. Emit MUST isolate the panic so the upload
// goroutine keeps running instead of taking down the process.
func TestEmitSurvivesPanickingSubscriber(t *testing.T) {
	job := Create("panic-sub")
	// Mix a healthy subscriber with a panicking one to prove fan-out continues.
	healthy := &captureSubscriber{}
	bad := panicSubscriber{}
	Subscribe(job, healthy)
	Subscribe(job, bad)

	// This must not panic. If safeWrite regresses, the test process crashes.
	for i := 0; i < 50; i++ {
		Emit(job, "item", map[string]any{"i": i})
	}

	// The healthy subscriber must still have received all 50 frames.
	if len(healthy.frames) != 50 {
		t.Errorf("healthy subscriber got %d frames, want 50 (panic leaked)", len(healthy.frames))
	}
}

// TestEmitSurvivesManyPanickingSubscribers stress-tests fan-out with several
// dead subscribers concurrently, mirroring multiple browser tabs disconnected
// mid-upload.
func TestEmitSurvivesManyPanickingSubscribers(t *testing.T) {
	job := Create("many-panic")
	healthy := &captureSubscriber{}
	Subscribe(job, healthy)
	for i := 0; i < 5; i++ {
		Subscribe(job, panicSubscriber{})
	}

	for i := 0; i < 100; i++ {
		Emit(job, "progress", map[string]int{"done": i, "total": 100})
	}
	if len(healthy.frames) != 100 {
		t.Errorf("healthy subscriber got %d frames, want 100", len(healthy.frames))
	}
}
