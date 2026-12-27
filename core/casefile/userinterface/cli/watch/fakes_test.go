package watch_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/usegavel/gavel/core/casefile/application/affectedtargets"
	"github.com/usegavel/gavel/core/casefile/application/analyzetarget"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/watch"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n, err := b.buf.Write(data)
	if err != nil {
		return n, fmt.Errorf("write to buffer: %w", err)
	}
	return n, nil
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fakeTargetAnalyzer struct {
	findings  []analyzetarget.Finding
	failures  []analyzetarget.ToolFailure
	err       error
	called    atomic.Bool
	onAnalyze func(ctx context.Context)
}

func (f *fakeTargetAnalyzer) Analyze(ctx context.Context, _, _ string, _ []string) (analyzetarget.Analysis, error) {
	f.called.Store(true)
	if f.onAnalyze != nil {
		f.onAnalyze(ctx)
	}
	return analyzetarget.Analysis{Findings: f.findings, ToolFailures: f.failures}, f.err
}

type fakeTargetFinder struct {
	mu         sync.Mutex
	targets    []string
	incomplete string
	err        error
	workspaces []string
	files      [][]string
}

func (f *fakeTargetFinder) FindAffectedTargets(_ context.Context, workspace string, files []string, _ string) ([]string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.workspaces = append(f.workspaces, workspace)
	f.files = append(f.files, files)
	return f.targets, f.incomplete, f.err
}

func (f *fakeTargetFinder) askedWorkspaces() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.workspaces...)
}

func depsOf(analyze *analyzetarget.Handler, finder *fakeTargetFinder) watch.Dependencies {
	return watch.Dependencies{
		Analyze:      analyze,
		Affected:     affectedtargets.NewHandler(finder),
		Workspace:    func() (string, error) { return "", errors.New("no workspace was expected to be resolved") },
		BazelVersion: func(context.Context, string) string { return "7.0.0" },
	}
}

type failAfterStarted struct {
	err     error
	started atomic.Bool
}

func (w *failAfterStarted) Write(data []byte) (int, error) {
	if w.started.Load() {
		return 0, w.err
	}
	if strings.Contains(string(data), `"event":"started"`) {
		w.started.Store(true)
	}
	return len(data), nil
}
