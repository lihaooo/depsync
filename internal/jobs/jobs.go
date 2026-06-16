// Package jobs implements the in-memory job store + SSE event fan-out.
//
// Events are buffered per job and replayed to late subscribers, then a terminal
// "done" frame carrying the authoritative summary is emitted. Finished jobs are
// garbage-collected a minute after completion.
package jobs

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"depsync/internal/types"
)

// Subscriber receives SSE frames for a job. Implementations must be safe to
// call concurrently; Write after Close is a no-op.
type Subscriber interface {
	// Write sends one complete SSE frame ("event: ...\ndata: ...\n\n").
	Write(payload string)
	// Close releases the underlying connection. Safe to call multiple times.
	Close()
}

// Event is one buffered job event.
type Event struct {
	Type string
	Data any
}

// Job is one background task.
type Job struct {
	ID        string
	Title     string
	Events    []Event
	Summary   *types.JobSummary
	StartedAt time.Time

	done bool
	subs map[Subscriber]struct{}
	mu   sync.Mutex
}

// encodeFrame builds an SSE frame: `event: <type>\ndata: <json>\n\n`.
func encodeFrame(eventType string, data any) string {
	b, err := json.Marshal(data)
	if err != nil {
		b = []byte("null")
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", eventType, string(b))
}

var (
	store   = make(map[string]*Job)
	counter uint64
	storeMu sync.Mutex
)

// Create makes a new job and returns it.
func Create(title string) *Job {
	storeMu.Lock()
	defer storeMu.Unlock()
	counter++
	id := fmt.Sprintf("job-%d-%s", counter, randomSuffix(6))
	job := &Job{
		ID:        id,
		Title:     title,
		StartedAt: time.Now(),
		subs:      make(map[Subscriber]struct{}),
	}
	store[id] = job
	return job
}

// Get returns the job with the given id (nil if not found).
func Get(id string) *Job {
	storeMu.Lock()
	defer storeMu.Unlock()
	return store[id]
}

// Done reports whether the job has finished (Finish was called). Safe for
// concurrent use; handy for tests that need to wait on completion.
func (j *Job) Done() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.done
}

// EventsList returns a snapshot of the buffered events (for inspection/testing).
func (j *Job) EventsList() []Event {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]Event, len(j.Events))
	copy(out, j.Events)
	return out
}

// Emit buffers an event and fans it out to all live subscribers. The "summary"
// event type is also stored as the job's authoritative summary.
//
// Each subscriber write is isolated: a panic or misbehaving subscriber (e.g. an
// SSE connection whose ResponseWriter was torn down) cannot crash the calling
// goroutine — this is critical because Emit is called from upload workers, and
// a single dead subscriber must not abort a multi-hundred-file upload.
func Emit(job *Job, eventType string, data any) {
	job.mu.Lock()
	job.Events = append(job.Events, Event{Type: eventType, Data: data})
	if eventType == "summary" {
		if s := toJobSummary(data); s != nil {
			job.Summary = s
		}
	}
	subs := make([]Subscriber, 0, len(job.subs))
	for s := range job.subs {
		subs = append(subs, s)
	}
	job.mu.Unlock()

	payload := encodeFrame(eventType, data)
	for _, s := range subs {
		safeWrite(s, payload)
	}
}

// safeWrite delivers a frame to one subscriber, swallowing any panic so a
// single bad subscriber can never propagate a fault to the caller.
func safeWrite(s Subscriber, payload string) {
	defer func() { _ = recover() }()
	s.Write(payload)
}

// toJobSummary coerces a summary event's payload into a *types.JobSummary for
// the authoritative done frame. Handlers emit either a types.JobSummary value
// or a pointer to one.
func toJobSummary(data any) *types.JobSummary {
	switch v := data.(type) {
	case types.JobSummary:
		s := v
		return &s
	case *types.JobSummary:
		if v == nil {
			return nil
		}
		s := *v
		return &s
	}
	return nil
}

// Subscribe attaches a subscriber, replaying buffered events first. If the job
// is already done, the terminal done frame is sent and the subscriber closed.
// Returns a cleanup function that detaches the subscriber.
func Subscribe(job *Job, sub Subscriber) func() {
	job.mu.Lock()
	for _, ev := range job.Events {
		safeWrite(sub, encodeFrame(ev.Type, ev.Data))
	}
	if job.done {
		job.mu.Unlock()
		safeWrite(sub, encodeFrame("done", map[string]any{"summary": cloneSummary(job.Summary)}))
		sub.Close()
		return func() {}
	}
	job.subs[sub] = struct{}{}
	job.mu.Unlock()
	return func() {
		job.mu.Lock()
		delete(job.subs, sub)
		job.mu.Unlock()
	}
}

// Finish marks the job complete and closes all live subscribers with a done frame.
func Finish(job *Job) {
	job.mu.Lock()
	if job.done {
		job.mu.Unlock()
		return
	}
	job.done = true
	subs := make([]Subscriber, 0, len(job.subs))
	for s := range job.subs {
		subs = append(subs, s)
	}
	summary := cloneSummary(job.Summary)
	job.subs = make(map[Subscriber]struct{})
	job.mu.Unlock()

	payload := encodeFrame("done", map[string]any{"summary": summary})
	for _, s := range subs {
		safeWrite(s, payload)
		s.Close()
	}
}

// cloneSummary returns a shallow copy of s, or nil if s is nil.
func cloneSummary(s *types.JobSummary) *types.JobSummary {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

// GC removes finished jobs older than maxAge.
func GC(maxAge time.Duration) {
	storeMu.Lock()
	defer storeMu.Unlock()
	now := time.Now()
	for id, job := range store {
		job.mu.Lock()
		done := job.done
		started := job.StartedAt
		job.mu.Unlock()
		if done && now.Sub(started) > maxAge {
			delete(store, id)
		}
	}
}

// ScheduleGC removes finished jobs older than one minute.
func ScheduleGC() {
	GC(time.Minute)
}

const suffixChars = "abcdefghijklmnopqrstuvwxyz0123456789"

func randomSuffix(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = suffixChars[rand.Intn(len(suffixChars))]
	}
	return string(b)
}
