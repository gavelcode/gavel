package runner_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func aliveProcess(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

func readPID(t *testing.T, path string) int {
	t.Helper()
	var raw []byte
	require.Eventually(t, func() bool {
		var err error
		raw, err = os.ReadFile(path)
		return err == nil && strings.TrimSpace(string(raw)) != ""
	}, 5*time.Second, 20*time.Millisecond)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	return pid
}

func TestExecRunnerStopsTheWholeTreeWhenTheContextEnds(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, err := runner.NewExecRunner(quiet(), runner.WithGrace(300*time.Millisecond)).Run(ctx, dir, "sh", "-c", "sleep 60 & echo $! > child.pid; wait")
		done <- err
	}()
	child := readPID(t, pidFile)

	cancel()

	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not end after the context ended")
	}
	assert.Eventually(t, func() bool { return !aliveProcess(child) }, 5*time.Second, 20*time.Millisecond, "the child of the command is still running")
}

func TestExecRunnerInterruptsFirstSoThatTheProgramEndsWell(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, err := runner.NewExecRunner(quiet(), runner.WithGrace(20*time.Second)).Run(ctx, dir, "sh", "-c", "trap 'kill $c; echo ended > ended.txt; exit 0' INT; sleep 60 & c=$!; echo ready > ready.txt; wait")
		assert.True(t, err == nil || errors.Is(err, context.Canceled), "the run ended with %v", err)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(dir, "ready.txt")); return err == nil }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(200 * time.Millisecond)

	cancel()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the run waited for the grace although the program ended")
	}
	ended, err := os.ReadFile(filepath.Join(dir, "ended.txt"))
	require.NoError(t, err)
	assert.Equal(t, "ended\n", string(ended))
}

func TestExecRunnerKillsWhatIgnoresTheInterruptBeforeRunReturns(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	started := time.Now()
	go func() {
		_, _, err := runner.NewExecRunner(quiet(), runner.WithGrace(400*time.Millisecond)).Run(ctx, dir, "sh", "-c", "(trap '' INT; sleep 60 >/dev/null 2>&1 & echo $! > child.pid); echo ready > ready.txt; sleep 0.1")
		done <- err
	}()
	child := readPID(t, filepath.Join(dir, "child.pid"))
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(dir, "ready.txt")); return err == nil }, 5*time.Second, 20*time.Millisecond)
	cancel()
	cancelled := time.Now()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not end after the context ended")
	}

	returnedAfter := time.Since(cancelled)
	assert.Eventually(t, func() bool { return !aliveProcess(child) }, 2*time.Second, 20*time.Millisecond, "what ignored the interrupt was still running")
	assert.GreaterOrEqual(t, returnedAfter, 300*time.Millisecond, "the grace was not given")
	assert.Less(t, time.Since(started), 8*time.Second)
}

func TestExecRunnerReturnsAtOnceWhenWhatItRanEndedByItself(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, err := runner.NewExecRunner(quiet(), runner.WithGrace(20*time.Second)).Run(ctx, dir, "sh", "-c", "echo ready > ready.txt; sleep 0.2")
		done <- err
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(dir, "ready.txt")); return err == nil }, 5*time.Second, 20*time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the run waited for the grace although nothing was left")
	}
}
