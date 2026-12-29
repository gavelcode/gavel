package runner_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func ownerTargetOf(t *testing.T, stdout string) string {
	t.Helper()
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte(stdout)}}}
	got, err := runner.NewBazel(fake).FindOwnerTarget(t.Context(), "/ws", "x/file.go")
	require.NoError(t, err)
	return got
}

func TestBuildOwnerTarget(t *testing.T) {
	got := ownerTargetOf(t, "pkg/data/bi-storage-uploader/internal/metrics\n")

	assert.Equal(t, "//pkg/data/bi-storage-uploader/internal/metrics:all", got)
}

func TestBuildOwnerTarget_RootPackage(t *testing.T) {
	got := ownerTargetOf(t, "\n")

	assert.Equal(t, "//:all", got)
}

func TestFindOwnerTarget_Success(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("pkg/data/service\n")},
	}}
	resolver := runner.NewBazel(fake)

	target, err := resolver.FindOwnerTarget(t.Context(), "/ws", "pkg/data/service/main.go")

	require.NoError(t, err)
	assert.Equal(t, "//pkg/data/service:all", target)
}

func TestFindOwnerTarget_QuotesFileInQuery(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("web/(group)\n")},
	}}
	resolver := runner.NewBazel(fake)

	target, err := resolver.FindOwnerTarget(t.Context(), "/ws", "web/(group)/page.go")

	require.NoError(t, err)
	assert.Equal(t, "//web/(group):all", target)
	require.Len(t, fake.calls, 1)
	assert.Equal(t, `"web/(group)/page.go"`, fake.calls[0].Args[1])
}

func TestFindOwnerTarget_InexpressibleNameSkipsBazel(t *testing.T) {
	fake := &fakeRunner{}
	resolver := runner.NewBazel(fake)

	_, err := resolver.FindOwnerTarget(t.Context(), "/ws", `a'b"c.go`)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel query owner:")
	assert.Contains(t, err.Error(), `a'b"c.go`)
	assert.Empty(t, fake.calls)
}

func TestFindOwnerTarget_AFileOfTheRootPackageHasTheRootTarget(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("\n")},
	}}
	resolver := runner.NewBazel(fake)

	target, err := resolver.FindOwnerTarget(t.Context(), "/ws", "main.go")

	require.NoError(t, err)
	assert.Equal(t, "//:all", target)
}

func TestFindOwnerTarget_RunnerError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("not found"), Err: fmt.Errorf("query failed")},
	}}
	resolver := runner.NewBazel(fake)

	_, err := resolver.FindOwnerTarget(t.Context(), "/ws", "missing.go")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel query owner")
}

func TestFindOwnerTarget_AFileNoTargetBuildsIsToldApartFromAnyOtherFailure(t *testing.T) {
	tests := map[string]struct {
		stderr    string
		wantNoOne bool
	}{
		"in a package that does not declare it": {
			stderr:    "ERROR: no such target '//:README.md': target 'README.md' not declared in package '' defined by /w/BUILD.bazel; however, a source file of this name exists.  (Perhaps add 'exports_files([\"README.md\"])' to BUILD.bazel?)",
			wantNoOne: true,
		},
		"in no package at all": {
			stderr:    "ERROR: couldn't determine target from filename 'a.go'",
			wantNoOne: true,
		},
		"in a package that does not exist": {
			stderr:    "ERROR: no such package 'docs': BUILD file not found in any of the following directories. Add a BUILD file to a directory to mark it as a package.",
			wantNoOne: true,
		},
		"in a BUILD file with a syntax error, which Bazel also reports as not declaring the file": {
			stderr:    "ERROR: /w/bad/BUILD.bazel:2:1: syntax error at 'newline': expected expression\nERROR: no such target '//bad:b.go': target 'b.go' not declared in package 'bad' defined by /w/bad/BUILD.bazel; however, a source file of this name exists.",
			wantNoOne: false,
		},
		"in a BUILD file that does not load": {
			stderr:    "ERROR: /w/pkg/BUILD.bazel:3:1: syntax error at 'x': expected expression\nERROR: error loading package 'pkg': Package 'pkg' contains errors",
			wantNoOne: false,
		},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			fake := &fakeRunner{results: []fakeResult{{Stderr: []byte(testCase.stderr), Err: errors.New("exit status 7")}}}

			_, err := runner.NewBazel(fake).FindOwnerTarget(t.Context(), "/ws", "x/file.go")

			require.Error(t, err)
			var noOne interface{ BuildsNothing() bool }
			assert.Equal(t, testCase.wantNoOne, errors.As(err, &noOne))
			assert.Contains(t, err.Error(), "bazel query owner")
		})
	}
}

var goTools = map[string][]string{"go": {"golangci-lint"}}

func TestReadsFile_AskBazelForTheSrcsOfThePackageThatHoldTheFile(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//pkg/data:dir/main.go\n")}}}

	read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//pkg/data:all", "pkg/data/dir/main.go", goTools, false)

	require.NoError(t, err)
	assert.True(t, read)
	require.Len(t, fake.calls, 1)
	assert.Equal(t, []string{"query", `labels(srcs, "//pkg/data:all") intersect "//pkg/data:dir/main.go"`, "--output=label", "--color=no", "--noshow_timestamps"}, fake.calls[0].Args)
}

func TestReadsFile_AFileThatNoTargetTakesInSrcsIsNotRead(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("\n")}}}

	read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//pkg:all", "pkg/vitest.config.ts", map[string][]string{"typescript": {"eslint"}}, false)

	require.NoError(t, err)
	assert.False(t, read)
}

func TestReadsFile_TheRootPackageHoldsItsFilesByTheirName(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//:main.go\n")}}}

	_, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//:all", "main.go", goTools, false)

	require.NoError(t, err)
	assert.Equal(t, `labels(srcs, "//:all") intersect "//:main.go"`, fake.calls[0].Args[1])
}

func TestReadsFile_BazelFailingIsAnErrorThatSaysWhatWasAsked(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("boom"), Err: errors.New("exit status 7")}}}

	_, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//pkg:all", "pkg/a.go", goTools, false)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pkg/a.go")
	assert.Contains(t, err.Error(), "boom")
}

func TestReadsFile_NoEnabledToolReadsTheExtensionSoBazelIsNotAsked(t *testing.T) {
	cases := map[string]struct {
		selection map[string][]string
		file      string
	}{
		"a js file with typescript":   {map[string][]string{"typescript": {"eslint"}}, "frontend/eslint.config.js"},
		"an mts file with typescript": {map[string][]string{"typescript": {"eslint"}}, "web/a.mts"},
		"a kotlin file with java":     {map[string][]string{"java": {"pmd"}}, "app/A.kt"},
		"a go file with rust":         {map[string][]string{"rust": {"clippy"}}, "core/a.go"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeRunner{}

			read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//pkg:all", each.file, each.selection, false)

			require.NoError(t, err)
			assert.False(t, read)
			assert.Empty(t, fake.calls)
		})
	}
}

func TestReadsFile_EachExtensionIsReadByItsToolFromSrcs(t *testing.T) {
	cases := map[string]struct {
		selection map[string][]string
		file      string
	}{
		"go":         {map[string][]string{"go": {"golangci-lint"}}, "a.go"},
		"python":     {map[string][]string{"python": {"ruff"}}, "a.py"},
		"java":       {map[string][]string{"java": {"pmd"}}, "A.java"},
		"rust":       {map[string][]string{"rust": {"clippy"}}, "a.rs"},
		"typescript": {map[string][]string{"typescript": {"eslint"}}, "a.ts"},
		"tsx":        {map[string][]string{"typescript": {"eslint"}}, "a.tsx"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//:" + each.file + "\n")}}}

			read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//:all", each.file, each.selection, false)

			require.NoError(t, err)
			assert.True(t, read)
			assert.Equal(t, `labels(srcs, "//:all") intersect "//:`+each.file+`"`, fake.calls[0].Args[1])
		})
	}
}

func TestReadsFile_AFileInDataIsReadByACommonTool(t *testing.T) {
	common := map[string][]string{"common": {"nocomments"}}
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//web:vitest.config.ts\n")}}}

	read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//web:all", "web/vitest.config.ts", common, false)

	require.NoError(t, err)
	assert.True(t, read)
	assert.Equal(t, `(labels(srcs, "//web:all") union labels(data, "//web:all") union labels(compile_data, "//web:all")) intersect "//web:vitest.config.ts"`, fake.calls[0].Args[1])
}

func TestReadsFile_AFileInDataIsNotReadWithoutACommonTool(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("\n")}}}

	read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//web:all", "web/vitest.config.ts", map[string][]string{"typescript": {"eslint"}}, false)

	require.NoError(t, err)
	assert.False(t, read)
	assert.Equal(t, `labels(srcs, "//web:all") intersect "//web:vitest.config.ts"`, fake.calls[0].Args[1])
}

func TestReadsFile_ABridgeMayReadAnyFileSoTheRunGoesOnWithoutAsking(t *testing.T) {
	fake := &fakeRunner{}

	read, err := runner.NewBazel(fake).ReadsFile(t.Context(), "/ws", "//scripts:all", "scripts/run.sh", goTools, true)

	require.NoError(t, err)
	assert.True(t, read)
	assert.Empty(t, fake.calls)
}

type deadlineRecorder struct {
	hadDeadline bool
	err         error
}

func (r *deadlineRecorder) Run(ctx context.Context, _, _ string, _ ...string) ([]byte, []byte, error) {
	_, r.hadDeadline = ctx.Deadline()
	return []byte("pkg/data\n"), nil, r.err
}

func TestTheQueriesAreLimitedOnlyByTheTimeOfTheRun(t *testing.T) {
	recorder := &deadlineRecorder{}
	resolver := runner.NewBazel(recorder)

	_, err := resolver.FindOwnerTarget(t.Context(), "/ws", "pkg/data/a.go")

	require.NoError(t, err)
	assert.False(t, recorder.hadDeadline, "no limit of its own: the run says how long it may take")
}

func TestAQueryCutByTheTimeOfTheRunSaysSoAndNotSignalKilled(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	resolver := runner.NewBazel(&deadlineRecorder{err: errors.New("signal: killed")})

	_, err := resolver.FindOwnerTarget(ctx, "/ws", "pkg/data/a.go")

	var failed runner.RunFailedError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, "the time allowed for the run (--timeout) ran out while bazel was working", failed.Reason)
	assert.True(t, failed.OfTheWorkspace())
	assert.NotContains(t, err.Error(), "signal: killed")
}

func TestAReadsFileQueryCutByTheInterruptionOfTheRunSaysSo(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	resolver := runner.NewBazel(&deadlineRecorder{err: errors.New("signal: killed")})

	_, err := resolver.ReadsFile(ctx, "/ws", "//pkg/data:all", "pkg/data/a.go", map[string][]string{"go": {"golangci-lint"}}, false)

	var failed runner.RunFailedError
	require.ErrorAs(t, err, &failed)
	assert.Equal(t, "the run was interrupted while bazel was working", failed.Reason)
}
