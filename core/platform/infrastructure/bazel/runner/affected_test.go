package runner

import (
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

func TestExtractPackagePath_WithTargetName(t *testing.T) {
	assert.Equal(t, "internal/domain/order", extractPackagePath("//internal/domain/order:all"))
}

func TestExtractPackagePath_WildcardPattern(t *testing.T) {
	assert.Equal(t, "core", extractPackagePath("//core/..."))
}

func TestExtractPackagePath_BareLabel(t *testing.T) {
	assert.Equal(t, "pkg/data", extractPackagePath("//pkg/data:go_default_library"))
}

func TestExtractPackagePath_RootTarget(t *testing.T) {
	assert.Equal(t, "", extractPackagePath("//:main"))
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

func TestFindOwnerTarget_EmptyPackage(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("\n")},
	}}
	resolver := NewBazelTargetResolver(fake)

	_, err := resolver.FindOwnerTarget(t.Context(), "/ws", "orphan.go")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no package found")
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
