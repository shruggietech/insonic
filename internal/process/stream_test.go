// SPDX-License-Identifier: Apache-2.0
package process

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

func TestStreamHelper(t *testing.T) {
	if os.Getenv("INSONIC_STREAM_HELPER") != "1" {
		return
	}
	io.Copy(os.Stdout, os.Stdin)
	os.Stderr.WriteString("stream diagnostic")
	if marker := os.Getenv("INSONIC_STREAM_EXIT_MARKER"); marker != "" {
		if os.WriteFile(marker, []byte(strconv.Itoa(os.Getpid())), 0600) != nil {
			os.Exit(3)
		}
	}
	os.Exit(0)
}

func TestStreamWritesBeyondCaptureLimitWithoutBuffering(t *testing.T) {
	exe, _ := os.Executable()
	input := strings.Repeat("abcd", 1<<18)
	var output bytes.Buffer
	result, err := Stream(processTestContext(t), Spec{Executable: exe, Args: []string{"-test.run=^TestStreamHelper$"}, Env: []string{"INSONIC_STREAM_HELPER=1"}, Input: strings.NewReader(input), MaxOutput: 1024}, &output)
	if err != nil || output.String() != input || len(result.Stdout) != 0 || string(result.Stderr) != "stream diagnostic" {
		t.Fatalf("stream result %+v: %v (%d bytes)", result, err, output.Len())
	}
}

type pausedStreamWriter struct {
	ctx     context.Context
	entered chan struct{}
	release chan struct{}
	output  bytes.Buffer
}

func (w *pausedStreamWriter) Write(p []byte) (int, error) {
	select {
	case <-w.entered:
	default:
		close(w.entered)
	}
	select {
	case <-w.release:
		return w.output.Write(p)
	case <-w.ctx.Done():
		return 0, w.ctx.Err()
	}
}

func TestStreamDrainsChildTailAcrossBackpressureAfterExit(t *testing.T) {
	ctx := processTestContext(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "exiting.pid")
	input := "complete owned decoder tail"
	writer := &pausedStreamWriter{ctx: ctx, entered: make(chan struct{}), release: make(chan struct{})}
	type outcome struct {
		result CaptureResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := Stream(ctx, Spec{Executable: exe, Args: []string{"-test.run=^TestStreamHelper$"},
			Env:   []string{"INSONIC_STREAM_HELPER=1", "INSONIC_STREAM_EXIT_MARKER=" + marker},
			Input: strings.NewReader(input), MaxOutput: 1024}, writer)
		done <- outcome{result, err}
	}()
	select {
	case <-writer.entered:
	case <-ctx.Done():
		t.Fatal("the stream did not reach the paused consumer")
	}
	pid := requireProcessFixture(t, ctx, marker)
	if runtime.GOOS == "windows" {
		// A Windows process handle signals exit before Cmd.Wait. On Linux an
		// exited child remains a zombie until the stream drains and Wait reaps it.
		requireFixtureProcessStopped(t, ctx, pid)
	}
	// Keep the real consumer pause longer than the inherited one-second
	// os/exec copier wait. The child has written its tail and reached its exit path.
	select {
	case <-time.After(1500 * time.Millisecond):
	case <-ctx.Done():
		t.Fatal("test expired before the consumer could resume")
	}
	close(writer.release)
	select {
	case got := <-done:
		if got.err != nil || got.result.ExitCode != 0 || writer.output.String() != input || string(got.result.Stderr) != "stream diagnostic" {
			t.Fatalf("drained stdout = %q, result = %+v, error = %v", writer.output.String(), got.result, got.err)
		}
	case <-ctx.Done():
		t.Fatal("stream did not complete after the consumer resumed")
	}
}

type failedStreamWriter struct{}

func (failedStreamWriter) Write([]byte) (int, error) { return 0, errors.New("injected writer failure") }

func TestStreamRejectsOutputFailureAndCancellation(t *testing.T) {
	exe, _ := os.Executable()
	spec := Spec{Executable: exe, Args: []string{"-test.run=^TestStreamHelper$"}, Env: []string{"INSONIC_STREAM_HELPER=1"}, Input: strings.NewReader("data"), MaxOutput: 1024}
	if _, err := Stream(processTestContext(t), spec, failedStreamWriter{}); err == nil {
		t.Fatal("writer failure accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, err := Stream(ctx, spec, io.Discard)
	if err == nil || result.Started {
		t.Fatal("cancelled stream launched")
	}
	spec.MaxOutput = 1
	result, err = Stream(processTestContext(t), spec, io.Discard)
	if err == nil || contracts.SafeError(err).Code != "output_limit" || !result.Truncated || len(result.Stderr) != 1 {
		t.Fatalf("stderr overflow was not bounded: %+v: %v", result, err)
	}
}

func TestStreamCancelsDescendantHoldingStdout(t *testing.T) {
	ctx, cancel := context.WithCancel(processTestContext(t))
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "heartbeat")
	done := make(chan error, 1)
	go func() {
		_, err := Stream(ctx, Spec{Executable: exe, Args: []string{"-test.run=^TestTreeHelper$", "--", "--wait", file},
			Env: []string{"INSONIC_TREE_HELPER=1"}, MaxOutput: 1024}, io.Discard)
		done <- err
	}()
	pid := requireProcessFixture(t, ctx, file+".pid")
	requireProcessFixture(t, ctx, file)
	cancel()
	observation := processTestContext(t)
	select {
	case err := <-done:
		if err == nil || contracts.SafeError(err).Code != "cancelled" {
			t.Fatal("stream did not classify cancellation", err)
		}
	case <-observation.Done():
		t.Fatal("stdout drain remained open after cancellation")
	}
	requireFixtureProcessStopped(t, observation, pid)
}
