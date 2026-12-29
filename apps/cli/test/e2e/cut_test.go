//go:build e2e

package e2e_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	cutTimeout          = 8 * time.Second
	graceAfterTheCut    = 12 * time.Second
	untilBazelIsWorking = 90 * time.Second
	sampleEvery         = 200 * time.Millisecond
)

type processTable map[int]struct {
	parent  int
	command string
}

func currentProcesses() (processTable, error) {
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,command=").Output()
	if err != nil {
		return nil, err
	}
	table := processTable{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if pidErr != nil || parentErr != nil {
			continue
		}
		table[pid] = struct {
			parent  int
			command string
		}{parent: parent, command: strings.Join(fields[2:], " ")}
	}
	return table, nil
}

func (table processTable) descendantsOf(root int) map[int]string {
	found := map[int]string{}
	for changed := true; changed; {
		changed = false
		for pid, process := range table {
			if _, known := found[pid]; known {
				continue
			}
			if process.parent == root {
				found[pid] = process.command
				changed = true
				continue
			}
			if _, parentKnown := found[process.parent]; parentKnown {
				found[pid] = process.command
				changed = true
			}
		}
	}
	return found
}

type gavelInFlight struct {
	cmd     *exec.Cmd
	stdout  bytes.Buffer
	stderr  bytes.Buffer
	started time.Time
	done    chan error

	mutex  sync.Mutex
	seen   map[int]string
	stopAt chan struct{}
}

func startGavel(t *testing.T, workspace string, args ...string) *gavelInFlight {
	t.Helper()
	run := &gavelInFlight{
		cmd:    exec.Command(gavelBinary(t), args...),
		done:   make(chan error, 1),
		seen:   map[int]string{},
		stopAt: make(chan struct{}),
	}
	run.cmd.Dir = workspace
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "BUILD_WORKSPACE_DIRECTORY=") {
			env = append(env, entry)
		}
	}
	run.cmd.Env = append(env, "GAVEL_LOG_LEVEL=error")
	run.cmd.Stdout = &run.stdout
	run.cmd.Stderr = &run.stderr
	require.NoError(t, run.cmd.Start())
	run.started = time.Now()
	t.Cleanup(func() {
		if run.cmd.ProcessState == nil {
			_ = run.cmd.Process.Kill()
		}
	})
	go func() { run.done <- run.cmd.Wait() }()
	go func() {
		ticker := time.NewTicker(sampleEvery)
		defer ticker.Stop()
		for {
			select {
			case <-run.stopAt:
				return
			case <-ticker.C:
				table, err := currentProcesses()
				if err != nil {
					continue
				}
				found := table.descendantsOf(run.cmd.Process.Pid)
				run.mutex.Lock()
				for pid, command := range found {
					run.seen[pid] = command
				}
				run.mutex.Unlock()
			}
		}
	}()
	return run
}

func (run *gavelInFlight) processesSeen() map[int]string {
	run.mutex.Lock()
	defer run.mutex.Unlock()
	copied := make(map[int]string, len(run.seen))
	for pid, command := range run.seen {
		copied[pid] = command
	}
	return copied
}

func (run *gavelInFlight) waitFor(t *testing.T, within time.Duration) (exitCode int, elapsed time.Duration) {
	t.Helper()
	select {
	case err := <-run.done:
		close(run.stopAt)
		elapsed = time.Since(run.started)
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), elapsed
		}
		require.NoError(t, err)
		return 0, elapsed
	case <-time.After(within):
		_ = run.cmd.Process.Kill()
		close(run.stopAt)
		t.Fatalf("gavel was still running %s after it was asked to stop\nstdout: %s\nstderr: %s", within, run.stdout.String(), run.stderr.String())
		return -1, within
	}
}

func (run *gavelInFlight) untilItHasChildren(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(untilBazelIsWorking)
	for len(run.processesSeen()) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("gavel started no process within %s\nstdout: %s\nstderr: %s", untilBazelIsWorking, run.stdout.String(), run.stderr.String())
		}
		select {
		case err := <-run.done:
			t.Fatalf("gavel ended before it started any process: %v\nstdout: %s\nstderr: %s", err, run.stdout.String(), run.stderr.String())
		case <-time.After(sampleEvery):
		}
	}
	time.Sleep(3 * time.Second)
}

func stillAlive(t *testing.T, seen map[int]string) []string {
	t.Helper()
	now, err := currentProcesses()
	require.NoError(t, err)
	var alive []string
	for pid, command := range seen {
		if current, running := now[pid]; running && current.command == command {
			alive = append(alive, strconv.Itoa(pid)+" "+command)
		}
	}
	return alive
}

func cutWorkspace(t *testing.T) (workspace, config string) {
	t.Helper()
	workspace = usableWorkspace(t)
	config = declared(t, "cut-by-a-slow-test", declaration(
		projectGate("slow", "//slow:slow_test", "go: [golangci-lint, archtest]"),
	))
	output, exit := runBazel(t, workspace, "build", "//slow:slow_test", "//clean:clean")
	require.Zero(t, exit, output)
	return workspace, config
}

func assertACutRunLeftNothing(t *testing.T, workspace string, run *gavelInFlight) {
	t.Helper()
	seen := run.processesSeen()
	require.NotEmpty(t, seen, "the run started processes that could be watched")
	assert.Empty(t, stillAlive(t, seen), "no process that the run started is alive after it ended")
	_, baselineErr := os.Stat(filepath.Join(workspace, ".gavel", "baseline", "slow"))
	assert.ErrorIs(t, baselineErr, os.ErrNotExist, "a cut run writes no baseline")
	_, verdictErr := os.Stat(filepath.Join(workspace, ".gavel", "results", "slow", "verdict.json"))
	assert.ErrorIs(t, verdictErr, os.ErrNotExist, "a cut run writes no verdict")
	output, exit := runBazel(t, workspace, "build", "//clean:clean")
	assert.Zero(t, exit, "the next bazel build works: %s", output)
}

func TestJudge_ARunCutByItsTimeoutEndsInSecondsAndLeavesNothingBehind(t *testing.T) {
	workspace, config := cutWorkspace(t)

	run := startGavel(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main", "--timeout="+cutTimeout.String())
	exitCode, elapsed := run.waitFor(t, cutTimeout+graceAfterTheCut)

	assert.Equal(t, 1, exitCode, "stdout: %s\nstderr: %s", run.stdout.String(), run.stderr.String())
	assert.Less(t, elapsed, cutTimeout+graceAfterTheCut)
	assert.Contains(t, run.stderr.String(), "the time allowed for the run (--timeout) ran out")
	assertACutRunLeftNothing(t, workspace, run)
}

func TestJudge_ARunCutByAnInterruptEndsInSecondsAndLeavesNothingBehind(t *testing.T) {
	workspace, config := cutWorkspace(t)

	run := startGavel(t, workspace, "judge", "--config="+config, "--commit=c1", "--branch=main")
	run.untilItHasChildren(t)
	require.NoError(t, run.cmd.Process.Signal(os.Interrupt))
	exitCode, elapsed := run.waitFor(t, graceAfterTheCut)

	assert.NotEqual(t, 0, exitCode, "stdout: %s\nstderr: %s", run.stdout.String(), run.stderr.String())
	assert.Less(t, elapsed, untilBazelIsWorking)
	assertACutRunLeftNothing(t, workspace, run)
}
