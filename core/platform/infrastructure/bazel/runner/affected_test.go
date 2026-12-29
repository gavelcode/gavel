package runner

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildOwnerTarget(t *testing.T) {
	got := buildOwnerTarget("pkg/data/bi-storage-uploader/internal/metrics")

	assert.Equal(t, "//pkg/data/bi-storage-uploader/internal/metrics:all", got)
}

func TestBuildOwnerTarget_RootPackage(t *testing.T) {
	got := buildOwnerTarget("")

	assert.Equal(t, "//:all", got)
}

func TestFindOwnerTarget_Success(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("pkg/data/service\n")},
	}}
	resolver := NewBazelTargetResolver(fake)

	target, err := resolver.FindOwnerTarget(t.Context(), "/ws", "pkg/data/service/main.go")

	require.NoError(t, err)
	assert.Equal(t, "//pkg/data/service:all", target)
}

func TestFindOwnerTarget_QuotesFileInQuery(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("web/(group)\n")},
	}}
	resolver := NewBazelTargetResolver(fake)

	target, err := resolver.FindOwnerTarget(t.Context(), "/ws", "web/(group)/page.go")

	require.NoError(t, err)
	assert.Equal(t, "//web/(group):all", target)
	require.Len(t, fake.calls, 1)
	assert.Equal(t, `"web/(group)/page.go"`, fake.calls[0].Args[1])
}

func TestFindOwnerTarget_InexpressibleNameSkipsBazel(t *testing.T) {
	fake := &fakeRunner{}
	resolver := NewBazelTargetResolver(fake)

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
	resolver := NewBazelTargetResolver(fake)

	target, err := resolver.FindOwnerTarget(t.Context(), "/ws", "main.go")

	require.NoError(t, err)
	assert.Equal(t, "//:all", target)
}

func TestFindOwnerTarget_RunnerError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("not found"), Err: fmt.Errorf("query failed")},
	}}
	resolver := NewBazelTargetResolver(fake)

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

			_, err := NewBazelTargetResolver(fake).FindOwnerTarget(t.Context(), "/ws", "x/file.go")

			require.Error(t, err)
			var noOne interface{ BuildsNothing() bool }
			assert.Equal(t, testCase.wantNoOne, errors.As(err, &noOne))
			assert.Contains(t, err.Error(), "bazel query owner")
		})
	}
}

func TestListsAsSource_AskBazelForTheSrcsOfThePackageThatHoldTheFile(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//pkg/data:dir/main.go\n")}}}

	listed, err := NewBazelTargetResolver(fake).ListsAsSource(t.Context(), "/ws", "//pkg/data:all", "pkg/data/dir/main.go")

	require.NoError(t, err)
	assert.True(t, listed)
	require.Len(t, fake.calls, 1)
	assert.Equal(t, []string{"query", `labels(srcs, "//pkg/data:all") intersect "//pkg/data:dir/main.go"`, "--output=label", "--color=no", "--noshow_timestamps"}, fake.calls[0].Args)
}

func TestListsAsSource_AFileThatNoTargetTakesInSrcsIsNotListed(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("\n")}}}

	listed, err := NewBazelTargetResolver(fake).ListsAsSource(t.Context(), "/ws", "//pkg:all", "pkg/vitest.config.ts")

	require.NoError(t, err)
	assert.False(t, listed)
}

func TestListsAsSource_TheRootPackageHoldsItsFilesByTheirName(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//:main.go\n")}}}

	_, err := NewBazelTargetResolver(fake).ListsAsSource(t.Context(), "/ws", "//:all", "main.go")

	require.NoError(t, err)
	assert.Equal(t, `labels(srcs, "//:all") intersect "//:main.go"`, fake.calls[0].Args[1])
}

func TestListsAsSource_BazelFailingIsAnErrorThatSaysWhatWasAsked(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stderr: []byte("boom"), Err: errors.New("exit status 7")}}}

	_, err := NewBazelTargetResolver(fake).ListsAsSource(t.Context(), "/ws", "//pkg:all", "pkg/a.go")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pkg/a.go")
	assert.Contains(t, err.Error(), "boom")
}
