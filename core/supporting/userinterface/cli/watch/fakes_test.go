package watch_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/usegavel/gavel/core/supporting/application/analyzetarget"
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

type fakeTargetResolver struct {
	targets []string
	err     error
}

func (f *fakeTargetResolver) FindAffectedTargets(_ context.Context, _ string, _ []string, _ string) ([]string, error) {
	return f.targets, f.err
}

func setupFakeBazel(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	fakePath := filepath.Join(dir, "bazel")
	if err := os.WriteFile(fakePath, fmt.Appendf(nil, "#!/bin/sh\n%s", script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return dir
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
