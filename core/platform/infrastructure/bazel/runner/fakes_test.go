package runner_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

const (
	bazelExitBuildFailed  = 1
	bazelExitTestsFailed  = 3
	bazelExitNoTestsFound = 4

	printedReportPrefix = "INFO: LCOV coverage report is located at "
)

var printedEmptyReports = sync.OnceValue(func() string {
	dir, err := os.MkdirTemp("", "gavel-printed-report")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_baseline_report.dat"), nil, 0o600); err != nil {
		panic(err)
	}
	return dir
})

type fakeCall struct {
	Dir  string
	Name string
	Args []string
}

type fakeResult struct {
	Stdout []byte
	Stderr []byte
	Err    error
}

type fakeRunner struct {
	calls   []fakeCall
	results []fakeResult
	idx     int
	runHook func(dir string, args []string)

	printsNoReport bool
}

func (f *fakeRunner) Run(_ context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, fakeCall{Dir: dir, Name: name, Args: args})
	if f.runHook != nil {
		f.runHook(dir, args)
	}
	if f.idx >= len(f.results) {
		return nil, nil, fmt.Errorf("fakeRunner: unexpected call #%d to %s %v", f.idx+1, name, args)
	}
	outcome := f.results[f.idx]
	f.idx++
	stderr := outcome.Stderr
	if len(args) > 0 && args[0] == "coverage" && !f.printsNoReport && !bytes.Contains(stderr, []byte(printedReportPrefix)) {
		stderr = append(append([]byte(nil), stderr...), []byte(printedReportPrefix+filepath.Join(printedEmptyReports(), "_coverage_report.dat")+"\n")...)
	}
	return outcome.Stdout, stderr, outcome.Err
}

func firstCallArgs(fake *fakeRunner, bepPath string, err error) ([]string, error) {
	if len(fake.calls) == 0 {
		return nil, err
	}
	args := slices.Clone(fake.calls[0].Args)
	for index, arg := range args {
		if strings.HasPrefix(arg, "--build_event_json_file=") {
			args[index] = "--build_event_json_file=" + bepPath
		}
	}
	return args, nil
}

func bazelArgs(config runner.AnalysisConfig, bepPath string) ([]string, error) {
	fake := &fakeRunner{results: []fakeResult{{Err: errors.New("stopped after the first call")}}}
	_, err := bazelOf(fake).RunAnalysis(context.Background(), config)
	return firstCallArgs(fake, bepPath, err)
}

func bridgeArgs(config runner.BridgeConfig, bepPath string) ([]string, error) {
	fake := &fakeRunner{results: []fakeResult{{Err: errors.New("stopped after the first call")}}}
	_, err := bazelOf(fake).RunBridge(context.Background(), config)
	return firstCallArgs(fake, bepPath, err)
}

func bazelOf(commandRunner runner.CommandRunner) *runner.Bazel {
	return runner.NewBazel(commandRunner, slog.New(slog.DiscardHandler))
}
