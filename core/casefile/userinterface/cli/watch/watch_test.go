package watch_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/analyzetarget"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/watch"
)

func TestNewCommandMetadata(t *testing.T) {
	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{}

	cmd := watch.NewCommand(depsOf(handler, resolver))

	assert.Equal(t, "watch", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
	assert.NotNil(t, cmd.Flags().Lookup("debounce"))
	assert.NotNil(t, cmd.Flags().Lookup("languages"))
	assert.NotNil(t, cmd.Flags().Lookup("workspace"))
}

func TestRunEmitsStartedAndStopped(t *testing.T) {
	dir := t.TempDir()

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{}
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, depsOf(handler, resolver)) }()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, <-errCh)

	output := buf.String()
	assert.Contains(t, output, `"event":"started"`)
	assert.Contains(t, output, `"event":"stopped"`)
	assert.Contains(t, output, dir)
}

func TestRunOnChangeAnalyzesTargets(t *testing.T) {
	dir := t.TempDir()

	analyzer := &fakeTargetAnalyzer{
		findings: []analyzetarget.Finding{
			{Tool: "lint", RuleID: "R1", Severity: "warning", FilePath: "a.go", Line: 1, Message: "msg", Fingerprint: "fp"},
		},
	}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{targets: []string{"//pkg:lib"}}

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, depsOf(handler, resolver)) }()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))

	require.Eventually(t, func() bool { return analyzer.called.Load() }, 5*time.Second, 10*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	cancel()
	<-errCh

	output := buf.String()
	assert.Contains(t, output, `"event":"changed"`)
	assert.Contains(t, output, `"event":"affected"`)
	assert.Contains(t, output, `"event":"analysis_started"`)
	assert.Contains(t, output, `"event":"finding"`)
	assert.Contains(t, output, `"event":"analysis_done"`)
}

func TestRunOnChangeHandlesResolverError(t *testing.T) {
	dir := t.TempDir()

	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{err: assert.AnError}

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, depsOf(handler, resolver)) }()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"changed"`)
	}, 5*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-errCh

	output := buf.String()
	assert.Contains(t, output, `"event":"changed"`)
	assert.NotContains(t, output, `"event":"affected"`)
}

func TestRunContextCancelledDuringAnalysis(t *testing.T) {
	dir := t.TempDir()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	analyzer := &fakeTargetAnalyzer{
		onAnalyze: func(_ context.Context) {
			cancel()
		},
	}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{targets: []string{"//a:lib", "//b:lib", "//c:lib"}}

	var buf syncBuffer
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, depsOf(handler, resolver)) }()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))

	select {
	case err := <-errCh:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for Run to exit after context cancellation")
	}
}

func TestNewCommandRunEDelegatesToRun(t *testing.T) {
	dir := t.TempDir()

	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{}

	cmd := watch.NewCommand(depsOf(handler, resolver))
	require.NoError(t, cmd.Flags().Set("workspace", dir))
	require.NoError(t, cmd.Flags().Set("debounce", "10ms"))
	cmd.SetOut(&syncBuffer{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cmd.SetContext(ctx)

	err := cmd.RunE(cmd, nil)
	require.NoError(t, err)
}

func TestRunOnChangeHandlesNoTargets(t *testing.T) {
	dir := t.TempDir()

	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetFinder{targets: nil}

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, depsOf(handler, resolver)) }()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"changed"`)
	}, 5*time.Second, 10*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-errCh

	assert.False(t, analyzer.called.Load())
}

func startRun(t *testing.T, workspace string, analyzer *fakeTargetAnalyzer, resolver *fakeTargetFinder) (*syncBuffer, context.CancelFunc, <-chan error) {
	t.Helper()
	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	opts := watch.Options{Workspace: workspace, Debounce: 10 * time.Millisecond}
	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, depsOf(analyzetarget.NewHandler(analyzer), resolver)) }()
	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)
	return &buf, cancel, errCh
}

func TestRunSaysWhichToolFailedBeforeSayingTheAnalysisIsDone(t *testing.T) {
	dir := t.TempDir()
	analyzer := &fakeTargetAnalyzer{failures: []analyzetarget.ToolFailure{{Tool: "golangci-lint", Reason: "56 compile errors prevented analysis"}}}
	buf, cancel, errCh := startRun(t, dir, analyzer, &fakeTargetFinder{targets: []string{"//pkg:lib"}})
	defer cancel()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"analysis_done"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-errCh

	output := buf.String()
	failed := strings.Index(output, `"event":"tool_failed"`)
	require.GreaterOrEqual(t, failed, 0, output)
	assert.Less(t, failed, strings.Index(output, `"event":"analysis_done"`))
	assert.Contains(t, output, `"tool":"golangci-lint"`)
	assert.Contains(t, output, "56 compile errors prevented analysis")
	assert.Contains(t, output, `"target":"//pkg:lib"`)
}

func TestRunSaysNothingAboutToolsWhenNoneFailed(t *testing.T) {
	dir := t.TempDir()
	buf, cancel, errCh := startRun(t, dir, &fakeTargetAnalyzer{}, &fakeTargetFinder{targets: []string{"//pkg:lib"}})
	defer cancel()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"analysis_done"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-errCh

	assert.NotContains(t, buf.String(), "tool_failed")
}

func TestRunSaysWhichAnalysisFailed(t *testing.T) {
	dir := t.TempDir()
	analyzer := &fakeTargetAnalyzer{err: assert.AnError}
	buf, cancel, errCh := startRun(t, dir, analyzer, &fakeTargetFinder{targets: []string{"//pkg:lib"}})
	defer cancel()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"analysis_failed"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-errCh

	assert.Contains(t, buf.String(), `"event":"analysis_started"`)
	assert.Contains(t, buf.String(), "analysis failed")
}

func TestRunFailsWhenTheOutputCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	cause := errors.New("broken pipe")

	err := watch.Run(context.Background(), failingWriter{err: cause}, watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}, depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{}))

	require.ErrorIs(t, err, cause)
	require.ErrorContains(t, err, "started event")
}

func TestRunStopsWhenAChangeCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	cause := errors.New("broken pipe")
	out := &failAfterStarted{err: cause}
	errCh := make(chan error, 1)
	go func() {
		errCh <- watch.Run(context.Background(), out, watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}, depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{}))
	}()
	require.Eventually(t, out.started.Load, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))

	select {
	case err := <-errCh:
		require.ErrorIs(t, err, cause)
		require.ErrorContains(t, err, "changed event")
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after the output failed")
	}
}

func eventsOf(t *testing.T, output string) []watch.Event {
	t.Helper()
	var events []watch.Event
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		var event watch.Event
		require.NoError(t, json.Unmarshal([]byte(line), &event), line)
		events = append(events, event)
	}
	return events
}

func firstEvent(events []watch.Event, kind string) *watch.Event {
	for i := range events {
		if events[i].Event == kind {
			return &events[i]
		}
	}
	return nil
}

func touch(t *testing.T, dir string) string {
	t.Helper()
	file := filepath.Join(dir, "trigger.go")
	require.NoError(t, os.WriteFile(file, []byte("package x"), 0o644))
	return file
}

func TestRunSaysWhyTheAffectedTargetsAreUnknown(t *testing.T) {
	cases := map[string]struct {
		finder *fakeTargetFinder
		reason string
	}{
		"no target owns the file": {finder: &fakeTargetFinder{}, reason: "no Bazel target"},
		"bazel could not load":    {finder: &fakeTargetFinder{err: errors.New("bazel query: exit status 7")}, reason: "exit status 7"},
		"bazel said why":          {finder: &fakeTargetFinder{incomplete: "syntax error in pkg/BUILD", err: errors.New("bazel query: exit status 3\nLoading: 0 packages loaded")}, reason: "syntax error in pkg/BUILD"},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			buf, cancel, errCh := startRun(t, dir, &fakeTargetAnalyzer{}, scenario.finder)
			file := touch(t, dir)
			require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"incomplete"`) }, 5*time.Second, 10*time.Millisecond, buf.String())
			cancel()
			<-errCh

			events := eventsOf(t, buf.String())
			incomplete := firstEvent(events, "incomplete")
			require.NotNil(t, incomplete)
			assert.Contains(t, incomplete.Files, filepath.Join(mustResolve(t, dir), filepath.Base(file)))
			assert.Contains(t, incomplete.Reason, scenario.reason)
			assert.NotContains(t, incomplete.Reason, "Loading")
			assert.Nil(t, firstEvent(events, "affected"))
		})
	}
}

func TestRunSaysWhyAPartialAnswerIsPartialAndStillAnalyzesWhatItKnows(t *testing.T) {
	dir := t.TempDir()
	analyzer := &fakeTargetAnalyzer{}
	finder := &fakeTargetFinder{targets: []string{"//pkg:lib"}, incomplete: "no such package 'broken'"}
	buf, cancel, errCh := startRun(t, dir, analyzer, finder)
	touch(t, dir)
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"analysis_done"`) }, 5*time.Second, 10*time.Millisecond, buf.String())
	cancel()
	<-errCh

	events := eventsOf(t, buf.String())
	incomplete := firstEvent(events, "incomplete")
	require.NotNil(t, incomplete)
	assert.Equal(t, "no such package 'broken'", incomplete.Reason)
	require.NotNil(t, firstEvent(events, "affected"))
	assert.True(t, analyzer.called.Load())
}

func TestRunSaysNothingIsIncompleteWhenEverythingWasFound(t *testing.T) {
	dir := t.TempDir()
	buf, cancel, errCh := startRun(t, dir, &fakeTargetAnalyzer{}, &fakeTargetFinder{targets: []string{"//pkg:lib"}})
	touch(t, dir)
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"analysis_done"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-errCh

	assert.NotContains(t, buf.String(), "incomplete")
}

func mustResolve(t *testing.T, dir string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return resolved
}

func TestRunStopsWithAnErrorWhenTheWorkspaceDoesNotExist(t *testing.T) {
	var buf syncBuffer
	missing := filepath.Join(t.TempDir(), "missing")

	err := watch.Run(context.Background(), &buf, watch.Options{Workspace: missing, Debounce: 10 * time.Millisecond}, depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{}))

	require.Error(t, err)
	assert.Contains(t, err.Error(), missing)
	assert.Empty(t, buf.String())
}

func TestRunStopsWithAnErrorWhenTheWorkspaceIsAFile(t *testing.T) {
	var buf syncBuffer
	file := touch(t, t.TempDir())

	err := watch.Run(context.Background(), &buf, watch.Options{Workspace: file, Debounce: 10 * time.Millisecond}, depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{}))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a directory")
}

func TestRunUsesTheWorkspaceOfTheOtherCommandsWhenNoneIsGiven(t *testing.T) {
	dir := t.TempDir()
	deps := depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{})
	deps.Workspace = func() (string, error) { return dir, nil }
	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, watch.Options{Debounce: 10 * time.Millisecond}, deps) }()
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"started"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, <-errCh)

	started := firstEvent(eventsOf(t, buf.String()), "started")
	require.NotNil(t, started)
	assert.Equal(t, mustResolve(t, dir), started.Workspace)
}

func TestRunFailsWhenTheWorkspaceCannotBeResolved(t *testing.T) {
	deps := depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{})
	deps.Workspace = func() (string, error) { return "", assert.AnError }

	err := watch.Run(context.Background(), &syncBuffer{}, watch.Options{Debounce: 10 * time.Millisecond}, deps)

	require.ErrorIs(t, err, assert.AnError)
}

func TestRunReportsTheVersionItWasGiven(t *testing.T) {
	deps := depsOf(analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetFinder{})
	var asked string
	deps.BazelVersion = func(_ context.Context, workspace string) string {
		asked = workspace
		return "9.9.9"
	}
	dir := t.TempDir()
	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- watch.Run(ctx, &buf, watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}, deps)
	}()
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"started"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, <-errCh)

	assert.Contains(t, buf.String(), `"bazel_version":"9.9.9"`)
	assert.Equal(t, mustResolve(t, dir), asked)
}

func TestRunWatchesTheWorkspaceGivenAsADot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	finder := &fakeTargetFinder{targets: []string{"//:all"}}
	buf, cancel, errCh := startRun(t, ".", &fakeTargetAnalyzer{}, finder)
	touch(t, dir)
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"changed"`) }, 5*time.Second, 10*time.Millisecond, "nothing was watched")
	cancel()
	<-errCh

	resolved := mustResolve(t, dir)
	assert.Equal(t, resolved, firstEvent(eventsOf(t, buf.String()), "started").Workspace)
	assert.Equal(t, []string{resolved}, finder.askedWorkspaces()[:1])
	assert.Equal(t, []string{filepath.Join(resolved, "trigger.go")}, firstEvent(eventsOf(t, buf.String()), "changed").Files)
}

func TestRunWatchesTheWorkspaceGivenThroughASymlink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(real, link))
	finder := &fakeTargetFinder{targets: []string{"//:all"}}
	buf, cancel, errCh := startRun(t, link, &fakeTargetAnalyzer{}, finder)
	touch(t, real)
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"changed"`) }, 5*time.Second, 10*time.Millisecond, "nothing was watched")
	cancel()
	<-errCh

	resolved := mustResolve(t, real)
	assert.Equal(t, resolved, firstEvent(eventsOf(t, buf.String()), "started").Workspace)
	assert.Equal(t, resolved, finder.askedWorkspaces()[0])
}

func TestRunAsksForTheFilesOfAWorkspaceGivenWithATrailingSlash(t *testing.T) {
	dir := t.TempDir()
	finder := &fakeTargetFinder{targets: []string{"//:all"}}
	buf, cancel, errCh := startRun(t, dir+"/", &fakeTargetAnalyzer{}, finder)
	touch(t, dir)
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"changed"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-errCh

	resolved := mustResolve(t, dir)
	assert.Equal(t, resolved, finder.askedWorkspaces()[0])
	assert.Equal(t, []string{filepath.Join(resolved, "trigger.go")}, finder.files[0])
}

func TestRunSaysSignalWhenItWasStoppedByOne(t *testing.T) {
	buf, cancel, errCh := startRun(t, t.TempDir(), &fakeTargetAnalyzer{}, &fakeTargetFinder{})
	cancel()
	require.NoError(t, <-errCh)

	stopped := firstEvent(eventsOf(t, buf.String()), "stopped")
	require.NotNil(t, stopped)
	assert.Equal(t, "signal", stopped.Reason)
}

func TestStopReasonIsTheFailureUnlessItWasASignal(t *testing.T) {
	assert.Equal(t, "signal", watch.StopReason(nil))
	assert.Equal(t, "watch the tree: too many open files", watch.StopReason(errors.New("watch the tree: too many open files")))
}
