package watch_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/supporting/application/analyzetarget"
	"github.com/usegavel/gavel/core/supporting/userinterface/cli/watch"
)

func TestNewCommandMetadata(t *testing.T) {
	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{}

	cmd := watch.NewCommand(handler, resolver)

	assert.Equal(t, "watch", cmd.Use)
	assert.NotEmpty(t, cmd.Short)
	assert.NotNil(t, cmd.Flags().Lookup("debounce"))
	assert.NotNil(t, cmd.Flags().Lookup("languages"))
	assert.NotNil(t, cmd.Flags().Lookup("workspace"))
}

func TestRunEmitsStartedAndStopped(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{}
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, handler, resolver) }()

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

func TestRunAutoDetectsWorkspace(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `
case "$1" in
  info) echo "`+dir+`" ;;
  version) echo "Build label: 7.0.0" ;;
esac`)

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{}
	opts := watch.Options{Workspace: "", Debounce: 50 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, handler, resolver) }()

	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)
	cancel()
	require.NoError(t, <-errCh)

	output := buf.String()
	assert.Contains(t, output, `"event":"started"`)
	assert.Contains(t, output, dir)
}

func TestRunOnChangeAnalyzesTargets(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)

	analyzer := &fakeTargetAnalyzer{
		findings: []analyzetarget.Finding{
			{Tool: "lint", RuleID: "R1", Severity: "warning", FilePath: "a.go", Line: 1, Message: "msg", Fingerprint: "fp"},
		},
	}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{targets: []string{"//pkg:lib"}}

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, handler, resolver) }()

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
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)

	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{err: assert.AnError}

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, handler, resolver) }()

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

func TestRunAutoDetectWorkspaceErrorReturnsError(t *testing.T) {
	setupFakeBazel(t, "exit 1")

	var buf syncBuffer
	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{}
	opts := watch.Options{Workspace: "", Debounce: 10 * time.Millisecond}

	err := watch.Run(context.Background(), &buf, opts, handler, resolver)
	require.Error(t, err)
}

func TestRunContextCancelledDuringAnalysis(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	analyzer := &fakeTargetAnalyzer{
		onAnalyze: func(_ context.Context) {
			cancel()
		},
	}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{targets: []string{"//a:lib", "//b:lib", "//c:lib"}}

	var buf syncBuffer
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, handler, resolver) }()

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
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)

	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{}

	cmd := watch.NewCommand(handler, resolver)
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
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)

	analyzer := &fakeTargetAnalyzer{}
	handler := analyzetarget.NewHandler(analyzer)
	resolver := &fakeTargetResolver{targets: nil}

	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}

	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, handler, resolver) }()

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

func startRun(t *testing.T, workspace string, analyzer *fakeTargetAnalyzer, resolver *fakeTargetResolver) (*syncBuffer, context.CancelFunc, <-chan error) {
	t.Helper()
	var buf syncBuffer
	ctx, cancel := context.WithCancel(context.Background())
	opts := watch.Options{Workspace: workspace, Debounce: 10 * time.Millisecond}
	errCh := make(chan error, 1)
	go func() { errCh <- watch.Run(ctx, &buf, opts, analyzetarget.NewHandler(analyzer), resolver) }()
	require.Eventually(t, func() bool {
		return strings.Contains(buf.String(), `"event":"started"`)
	}, 5*time.Second, 10*time.Millisecond)
	return &buf, cancel, errCh
}

func TestRunReportsTheBazelVersion(t *testing.T) {
	cases := map[string]struct{ script, want string }{
		"label":         {`echo "Build label: 7.2.0"`, `"bazel_version":"7.2.0"`},
		"failure":       {"exit 1", `"bazel_version":"unknown"`},
		"without label": {`echo "some other output"`, `"bazel_version":"unknown"`},
	}
	for name, tcase := range cases {
		t.Run(name, func(t *testing.T) {
			setupFakeBazel(t, tcase.script)
			buf, cancel, errCh := startRun(t, t.TempDir(), &fakeTargetAnalyzer{}, &fakeTargetResolver{})
			cancel()
			require.NoError(t, <-errCh)
			assert.Contains(t, buf.String(), tcase.want)
		})
	}
}

func TestRunSaysWhichToolFailedBeforeSayingTheAnalysisIsDone(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)
	analyzer := &fakeTargetAnalyzer{failures: []analyzetarget.ToolFailure{{Tool: "golangci-lint", Reason: "56 compile errors prevented analysis"}}}
	buf, cancel, errCh := startRun(t, dir, analyzer, &fakeTargetResolver{targets: []string{"//pkg:lib"}})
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
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)
	buf, cancel, errCh := startRun(t, dir, &fakeTargetAnalyzer{}, &fakeTargetResolver{targets: []string{"//pkg:lib"}})
	defer cancel()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "trigger.go"), []byte("package x"), 0o644))
	require.Eventually(t, func() bool { return strings.Contains(buf.String(), `"event":"analysis_done"`) }, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-errCh

	assert.NotContains(t, buf.String(), "tool_failed")
}

func TestRunSaysWhichAnalysisFailed(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)
	analyzer := &fakeTargetAnalyzer{err: assert.AnError}
	buf, cancel, errCh := startRun(t, dir, analyzer, &fakeTargetResolver{targets: []string{"//pkg:lib"}})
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
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)
	cause := errors.New("broken pipe")

	err := watch.Run(context.Background(), failingWriter{err: cause}, watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}, analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetResolver{})

	require.ErrorIs(t, err, cause)
	require.ErrorContains(t, err, "started event")
}

func TestRunStopsWhenAChangeCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	setupFakeBazel(t, `echo "Build label: 7.0.0"`)
	cause := errors.New("broken pipe")
	out := &failAfterStarted{err: cause}
	errCh := make(chan error, 1)
	go func() {
		errCh <- watch.Run(context.Background(), out, watch.Options{Workspace: dir, Debounce: 10 * time.Millisecond}, analyzetarget.NewHandler(&fakeTargetAnalyzer{}), &fakeTargetResolver{})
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
