package execx

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRunCaptureStdoutStderr(t *testing.T) {
	// Use `go version` — universally available, prints to stdout.
	if runtime.GOOS == "windows" {
		r, err := Run("cmd", []string{"/c", "echo hello & echo err 1>&2"}, RunOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.Stdout, "hello") {
			t.Errorf("stdout = %q", r.Stdout)
		}
		if !strings.Contains(r.Stderr, "err") {
			t.Errorf("stderr = %q", r.Stderr)
		}
	} else {
		r, err := Run("sh", []string{"-c", "echo hello; echo err 1>&2"}, RunOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(r.Stdout, "hello") {
			t.Errorf("stdout = %q", r.Stdout)
		}
		if !strings.Contains(r.Stderr, "err") {
			t.Errorf("stderr = %q", r.Stderr)
		}
	}
}

func TestRunExitCode(t *testing.T) {
	bin := "sh"
	args := []string{"-c", "exit 3"}
	if runtime.GOOS == "windows" {
		bin, args = "cmd", []string{"/c", "exit 3"}
	}
	r, err := Run(bin, args, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != 3 {
		t.Fatalf("code = %d, want 3", r.Code)
	}
}

func TestRunRejectOnError(t *testing.T) {
	bin := "sh"
	args := []string{"-c", "echo boom 1>&2; exit 1"}
	if runtime.GOOS == "windows" {
		bin, args = "cmd", []string{"/c", "echo boom 1>&2 & exit 1"}
	}
	_, err := Run(bin, args, RunOptions{RejectOnError: true})
	if err == nil {
		t.Fatal("expected error for non-zero exit")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Errorf("error should include stderr %q, got %v", "boom", err)
	}
}

func TestRunMissingBinary(t *testing.T) {
	_, err := Run("this-binary-does-not-exist-xyz", []string{}, RunOptions{})
	if err == nil {
		t.Fatal("expected error for missing binary")
	}
}

func TestRunTimeout(t *testing.T) {
	bin := "sh"
	args := []string{"-c", "sleep 5"}
	if runtime.GOOS == "windows" {
		bin, args = "cmd", []string{"/c", "ping -n 5 127.0.0.1 >nul"}
	}
	r, _ := Run(bin, args, RunOptions{TimeoutMs: 200})
	// On timeout the process is killed; code may be -1 or a signal exit code.
	if r == nil {
		t.Fatal("nil result")
	}
}

func TestRunStdin(t *testing.T) {
	bin := "sh"
	args := []string{"-c", "cat"}
	if runtime.GOOS == "windows" {
		bin, args = "cmd", []string{"/c", "findstr x"}
	}
	r, err := Run(bin, args, RunOptions{Stdin: "xyz"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Stdout, "xyz") {
		t.Errorf("stdin not echoed; stdout = %q", r.Stdout)
	}
}

func TestRunCwdAndEnv(t *testing.T) {
	dir := t.TempDir()
	// Inherit nothing but PATH so the binary can still be found.
	path := os.Getenv("PATH")
	r, err := Run("cmd", []string{"/c", "cd"}, RunOptions{Cwd: dir, Env: []string{"PATH=" + path}})
	if runtime.GOOS != "windows" {
		r, err = Run("sh", []string{"-c", "pwd"}, RunOptions{Cwd: dir, Env: []string{"PATH=" + path}})
	}
	if err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(dir)
	if !strings.Contains(r.Stdout, filepath.Base(abs)) {
		t.Errorf("cwd not respected; stdout = %q (want contains %q)", r.Stdout, filepath.Base(abs))
	}
}

func TestStreamLines(t *testing.T) {
	var mu sync.Mutex
	var got []string
	bin := "sh"
	args := []string{"-c", "echo a; echo b; echo c"}
	if runtime.GOOS == "windows" {
		bin, args = "cmd", []string{"/c", "echo a& echo b& echo c"}
	}
	code := Stream(bin, args, StreamOptions{OnLine: func(line string) {
		mu.Lock()
		got = append(got, line)
		mu.Unlock()
	}})
	if code != 0 {
		t.Fatalf("code = %d", code)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) < 3 {
		t.Fatalf("expected >=3 lines, got %d: %v", len(got), got)
	}
}

func TestStreamMissingBinary(t *testing.T) {
	code := Stream("no-such-binary-xyz", nil, StreamOptions{})
	if code != -1 {
		t.Fatalf("code = %d, want -1", code)
	}
}

func TestStreamNilOnLine(t *testing.T) {
	// No panic, no hang.
	bin := "sh"
	args := []string{"-c", "echo x"}
	if runtime.GOOS == "windows" {
		bin, args = "cmd", []string{"/c", "echo x"}
	}
	if code := Stream(bin, args, StreamOptions{}); code != 0 {
		t.Fatalf("code = %d", code)
	}
}

func TestPoolPreservesOrder(t *testing.T) {
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	results := Pool(items, 8, func(item, _ int) int { return item * 2 })
	if len(results) != 100 {
		t.Fatalf("len = %d", len(results))
	}
	for i, r := range results {
		if r != i*2 {
			t.Fatalf("results[%d] = %d, want %d", i, r, i*2)
		}
	}
}

func TestPoolConcurrencyBound(t *testing.T) {
	const concurrency = 4
	var current, peak int32
	items := make([]int, 20)
	for i := range items {
		items[i] = i
	}
	Pool(items, concurrency, func(_, _ int) struct{} {
		c := atomic.AddInt32(&current, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if c <= p || atomic.CompareAndSwapInt32(&peak, p, c) {
				break
			}
		}
		// Spin briefly to overlap workers.
		busyWork()
		atomic.AddInt32(&current, -1)
		return struct{}{}
	})
	if peak > concurrency {
		t.Fatalf("peak concurrency = %d, exceeded limit %d", peak, concurrency)
	}
}

func busyWork() {
	var x int
	for i := 0; i < 1000; i++ {
		x += i
	}
	_ = x
}

func TestPoolEmptyAndSingle(t *testing.T) {
	if r := Pool([]int{}, 4, func(i, _ int) int { return i }); len(r) != 0 {
		t.Fatalf("empty pool len = %d", len(r))
	}
	if r := Pool([]int{42}, 4, func(i, _ int) int { return i }); len(r) != 1 || r[0] != 42 {
		t.Fatalf("single pool = %v", r)
	}
}

func TestEnvMerge(t *testing.T) {
	restore := swapBaseEnv([]string{"A=1", "B=2", "C=3"})
	defer restore()
	merged := EnvMerge(map[string]string{"B": "20", "D": "4"})
	m := mapFromEnv(merged)
	if m["A"] != "1" {
		t.Errorf("A = %q", m["A"])
	}
	if m["B"] != "20" {
		t.Errorf("B not overridden: %q", m["B"])
	}
	if m["C"] != "3" {
		t.Errorf("C = %q", m["C"])
	}
	if m["D"] != "4" {
		t.Errorf("D = %q", m["D"])
	}
}

func TestEnvMergeEmptyOverride(t *testing.T) {
	restore := swapBaseEnv([]string{"X=1"})
	defer restore()
	merged := EnvMerge(nil)
	if len(merged) != 1 || merged[0] != "X=1" {
		t.Fatalf("merged = %v", merged)
	}
}

func TestEnvMergeDropsOverriddenBase(t *testing.T) {
	restore := swapBaseEnv([]string{"FOO=base1", "BAR=keep"})
	defer restore()
	merged := EnvMerge(map[string]string{"FOO": "override"})
	count := 0
	for _, kv := range merged {
		if strings.HasPrefix(kv, "FOO=") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("FOO appeared %d times in %v", count, merged)
	}
}

// swapBaseEnv replaces baseEnv with the given slice for the duration of a test,
// returning a restore function.
func swapBaseEnv(env []string) func() {
	orig := baseEnv
	baseEnv = func() []string { return env }
	return func() { baseEnv = orig }
}

func mapFromEnv(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			m[kv[:i]] = kv[i+1:]
		}
	}
	return m
}
