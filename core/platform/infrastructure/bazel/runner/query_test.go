package runner_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/runner"
)

func TestQueryTargetsOfKind_LabelsEmptyOutput(t *testing.T) {
	assert.Empty(t, labelsOf(t, ""))
	assert.Empty(t, labelsOf(t, "\n\n"))
}

func TestQueryTargetsOfKind_LabelsSingleLine(t *testing.T) {
	got := labelsOf(t, "//backend:server\n")
	assert.Equal(t, []string{"//backend:server"}, got)
}

func TestQueryTargetsOfKind_LabelsMultipleLines(t *testing.T) {
	out := []byte("//backend:server\n//backend:server_test\n//backend/api:lib\n")
	got := labelsOf(t, string(out))
	assert.Equal(t, []string{"//backend:server", "//backend:server_test", "//backend/api:lib"}, got)
}

func TestQueryTargetsOfKind_LabelsTrimsAndSkipsBlanks(t *testing.T) {
	out := []byte("  //a:b  \n\n  //c:d\n  \n")
	got := labelsOf(t, string(out))
	assert.Equal(t, []string{"//a:b", "//c:d"}, got)
}

func TestQueryTargetsOfKind_Success(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("//backend:server\n//backend:lib\n")},
	}}

	targets, err := runner.NewBazel(fake).QueryTargetsOfKind(t.Context(), "/ws", "//backend/...", []string{"go_library", "go_binary"})

	require.NoError(t, err)
	assert.Equal(t, []string{"//backend:server", "//backend:lib"}, targets)
	require.Len(t, fake.calls, 1)
	assert.Contains(t, fake.calls[0].Args[1], "kind")
}

func TestQueryTargetsOfKind_EmptyKinds(t *testing.T) {
	fake := &fakeRunner{}

	targets, err := runner.NewBazel(fake).QueryTargetsOfKind(t.Context(), "/ws", "//...", nil)

	require.NoError(t, err)
	assert.Nil(t, targets)
	assert.Empty(t, fake.calls)
}

func TestQueryTargetsOfKind_EmptyPattern(t *testing.T) {
	fake := &fakeRunner{}

	targets, err := runner.NewBazel(fake).QueryTargetsOfKind(t.Context(), "/ws", "  ", []string{"go_library"})

	require.NoError(t, err)
	assert.Nil(t, targets)
	assert.Empty(t, fake.calls)
}

func TestQueryTargetsOfKind_Error(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("query error"), Err: fmt.Errorf("bazel failed")},
	}}

	_, err := runner.NewBazel(fake).QueryTargetsOfKind(t.Context(), "/ws", "//...", []string{"go_library"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel query")
}

func labelsOf(t *testing.T, stdout string) []string {
	t.Helper()
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte(stdout)}}}
	got, err := runner.NewBazel(fake).QueryTargetsOfKind(t.Context(), "/ws", "//...", []string{"go_library"})
	require.NoError(t, err)
	return got
}
