// Package execx wraps os/exec with two modes: capture (runBin) and line-streamed
// (streamCommand), plus a bounded concurrency pool.
package execx

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RunResult is the captured output of runBin.
type RunResult struct {
	Code   int
	Stdout string
	Stderr string
}

// RunOptions controls runBin behavior.
type RunOptions struct {
	Cwd           string
	Env           []string // full env; nil inherits parent
	TimeoutMs     int      // 0 = no timeout
	RejectOnError bool     // return error on non-zero exit
	Stdin         string   // optional stdin content
}

// Run spawns a binary, captures stdout/stderr, and returns once it exits.
func Run(bin string, args []string, opts RunOptions) (*RunResult, error) {
	ctx := context.Background()
	var cancel context.CancelFunc
	if opts.TimeoutMs > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(opts.TimeoutMs)*time.Millisecond)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if opts.Cwd != "" {
		cmd.Dir = opts.Cwd
	}
	if opts.Env != nil {
		cmd.Env = opts.Env
	}
	if opts.Stdin != "" {
		cmd.Stdin = strings.NewReader(opts.Stdin)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code = exitErr.ExitCode()
		} else {
			// Startup failure or timeout — surface as a generic error.
			return &RunResult{Code: -1, Stdout: stdout.String(), Stderr: stderr.String()}, err
		}
	}
	result := &RunResult{Code: code, Stdout: stdout.String(), Stderr: stderr.String()}
	if opts.RejectOnError && code != 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = bin + " exited with code " + strconv.Itoa(code)
		}
		return result, errors.New(msg)
	}
	return result, nil
}

// StreamOptions controls streamCommand behavior.
type StreamOptions struct {
	Cwd       string
	Env       []string
	TimeoutMs int
	OnLine    func(line string) // receives each non-empty stdout/stderr line
}

// Stream spawns a binary and pipes stdout+stderr line-by-line to OnLine.
// Returns the exit code (or -1 if the process couldn't start/ was killed).
func Stream(bin string, args []string, opts StreamOptions) int {
	ctx := context.Background()
	var cancel context.CancelFunc
	if opts.TimeoutMs > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(opts.TimeoutMs)*time.Millisecond)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if opts.Cwd != "" {
		cmd.Dir = opts.Cwd
	}
	if opts.Env != nil {
		cmd.Env = opts.Env
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return -1
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return -1
	}
	if err := cmd.Start(); err != nil {
		return -1
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); readLines(stdoutPipe, opts.OnLine) }()
	go func() { defer wg.Done(); readLines(stderrPipe, opts.OnLine) }()
	wg.Wait()

	err = cmd.Wait()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		return -1
	}
	return 0
}

func readLines(r io.Reader, onLine func(string)) {
	if onLine == nil {
		_, _ = io.Copy(io.Discard, r)
		return
	}
	scanner := bufio.NewScanner(r)
	// Raise the per-line limit so large outputs (e.g. mvn verbose logs) don't abort.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.TrimSpace(line) != "" {
			onLine(line)
		}
	}
}

// Pool runs worker over items with at most concurrency parallel goroutines,
// preserving input order in the returned slice.
func Pool[T any, R any](items []T, concurrency int, worker func(item T, index int) R) []R {
	if concurrency < 1 {
		concurrency = 1
	}
	results := make([]R, len(items))
	if len(items) == 0 {
		return results
	}
	if concurrency > len(items) {
		concurrency = len(items)
	}
	// atomic counter for the next item index — lock-free compared to a mutex,
	// which matters under high concurrency (hundreds of uploads/downloads).
	var idx atomic.Int64
	total := int64(len(items))
	var wg sync.WaitGroup
	wg.Add(concurrency)
	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			for {
				cur := idx.Add(1) - 1
				if cur >= total {
					return
				}
				results[cur] = worker(items[cur], int(cur))
			}
		}()
	}
	wg.Wait()
	return results
}

// baseEnv is the base environment source for EnvMerge. Tests override it to
// avoid depending on the real os.Environ(). It defaults to os.Environ.
var baseEnv = os.Environ

// EnvMerge merges the host environment with overrides (last wins).
func EnvMerge(overrides map[string]string) []string {
	base := baseEnv()
	if len(overrides) == 0 {
		return base
	}
	seen := make(map[string]bool, len(overrides))
	out := make([]string, 0, len(base)+len(overrides))
	// Keep base entries whose key is not overridden.
	for _, kv := range base {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if overrides[key] != "" || seen[key] {
			continue
		}
		out = append(out, kv)
	}
	// Append overrides.
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
