package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRdepsQuery_DefaultScope(t *testing.T) {
	got, err := buildRdepsQuery("file1.go file2.go", "")

	require.NoError(t, err)
	assert.Equal(t, `rdeps(//..., set(file1.go file2.go))`, got)
}

func TestBuildRdepsQuery_WithProjectScope(t *testing.T) {
	got, err := buildRdepsQuery("file1.go", "//core/...")

	require.NoError(t, err)
	assert.Equal(t, `rdeps("//core/...", set(file1.go))`, got)
}

func TestBuildRdepsQuery_QuotesAScopeWhoseNamesMeanSomethingInTheQueryLanguage(t *testing.T) {
	for _, scope := range []string{"//libs/(group)/...", "//packages/@acme/ui:all", "//a+b=c/..."} {
		t.Run(scope, func(t *testing.T) {
			got, err := buildRdepsQuery("f.go", scope)

			require.NoError(t, err)
			assert.Equal(t, `rdeps("`+scope+`", set(f.go))`, got)
		})
	}
}

func TestBuildRdepsQuery_ASuppliedScopeThatCannotBeQuotedIsAnError(t *testing.T) {
	_, err := buildRdepsQuery("f.go", `//a"b'c`)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be written in a Bazel query")
}

func TestFindAffectedTargets_AScopeThatCannotBeQuotedRunsNothing(t *testing.T) {
	fake := &fakeRunner{}
	resolver := NewBazelTargetResolver(fake)

	_, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, `//a"b'c`)

	require.Error(t, err)
	assert.Empty(t, fake.calls)
}

func TestBuildAffectedFileSet_StripsWorkspacePrefix(t *testing.T) {
	got := buildAffectedFileSet("/workspace", []string{"/workspace/core/main.go", "/workspace/apps/server.go"})

	assert.Equal(t, `"core/main.go" "apps/server.go"`, got)
}

func TestBuildAffectedFileSet_RelativePaths(t *testing.T) {
	got := buildAffectedFileSet("/workspace", []string{"core/main.go"})

	assert.Equal(t, `"core/main.go"`, got)
}

func TestBuildAffectedFileSet_QuotesUnusualNames(t *testing.T) {
	cases := []struct {
		name   string
		files  []string
		expect string
	}{
		{name: "parentheses", files: []string{"/ws/web/(group)/page.tsx"}, expect: `"web/(group)/page.tsx"`},
		{name: "spaces", files: []string{"/ws/web/my file.go"}, expect: `"web/my file.go"`},
		{name: "double quote", files: []string{`/ws/web/it"s.go`}, expect: `'web/it"s.go'`},
		{name: "both quotes dropped", files: []string{`/ws/a'b"c.go`, "/ws/ok.go"}, expect: `"ok.go"`},
		{name: "only both quotes", files: []string{`/ws/a'b"c.go`}, expect: ""},
		{name: "pattern like", files: []string{"/ws/x//...y.go"}, expect: `"x//...y.go"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expect, buildAffectedFileSet("/ws", tc.files))
		})
	}
}

func TestParseAffectedLabels_FiltersNonLabels(t *testing.T) {
	input := "Loading: 5 packages\n//core:main\nERROR: something\n//apps:server\n\n"

	got := parseAffectedLabels(input)

	assert.Equal(t, []string{"//core:main", "//apps:server"}, got)
}

func TestParseAffectedLabels_EmptyOutput(t *testing.T) {
	got := parseAffectedLabels("")

	assert.Empty(t, got)
}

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

func TestFindAffectedTargets_Success(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("//core:main\n//apps:server\n")},
	}}
	resolver := NewBazelTargetResolver(fake)

	targets, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/core/main.go"}, "")

	require.NoError(t, err)
	assert.Equal(t, []string{"//core:main", "//apps:server"}, targets)
	require.Len(t, fake.calls, 1)
	assert.Equal(t, "bazel", fake.calls[0].Name)
	assert.Equal(t, "/ws", fake.calls[0].Dir)
}

func queryFileFromArgs(t *testing.T, args []string) string {
	t.Helper()
	for _, arg := range args {
		if path, ok := strings.CutPrefix(arg, "--query_file="); ok {
			return path
		}
	}
	t.Fatalf("no --query_file argument in %v", args)
	return ""
}

func TestFindAffectedTargets_QuotesFilesInQueryFile(t *testing.T) {
	var path, query string
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//web:app\n")}}}
	fake.runHook = func(_ string, args []string) {
		path = queryFileFromArgs(t, args)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		query = string(data)
	}
	resolver := NewBazelTargetResolver(fake)

	_, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/web/(group)/page.tsx", "/ws/core/main.go"}, "")

	require.NoError(t, err)
	assert.Equal(t, `rdeps(//..., set("web/(group)/page.tsx" "core/main.go"))`, query)
	require.Len(t, fake.calls, 1)
	assert.Equal(t, []string{"query", "--query_file=" + path, "--output=label", "--keep_going"}, fake.calls[0].Args)
}

func TestFindAffectedTargets_RemovesQueryFile(t *testing.T) {
	cases := []struct {
		name    string
		result  fakeResult
		wantErr bool
	}{
		{name: "success", result: fakeResult{Stdout: []byte("//a:b\n")}},
		{name: "runner error", result: fakeResult{Stderr: []byte("boom"), Err: fmt.Errorf("query failed")}, wantErr: true},
	}
	for _, scenario := range cases {
		t.Run(scenario.name, func(t *testing.T) {
			var path string
			fake := &fakeRunner{results: []fakeResult{scenario.result}}
			fake.runHook = func(_ string, args []string) { path = queryFileFromArgs(t, args) }
			resolver := NewBazelTargetResolver(fake)

			_, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "")

			assert.Equal(t, scenario.wantErr, err != nil)
			require.NotEmpty(t, path)
			_, err = os.Stat(filepath.Dir(path))
			assert.True(t, os.IsNotExist(err))
		})
	}
}

func TestFindAffectedTargets_LargeBatchStaysOutOfArguments(t *testing.T) {
	files := make([]string, 5000)
	for i := range files {
		files[i] = fmt.Sprintf("/ws/%sfile%d.go", strings.Repeat("deep/", 10), i)
	}
	var content string
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//a:b\n")}}}
	fake.runHook = func(_ string, args []string) {
		for _, arg := range args {
			assert.Less(t, len(arg), 128<<10)
		}
		data, err := os.ReadFile(queryFileFromArgs(t, args))
		require.NoError(t, err)
		content = string(data)
	}
	resolver := NewBazelTargetResolver(fake)

	_, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", files, "")

	require.NoError(t, err)
	assert.Greater(t, len(content), 128<<10)
	assert.Contains(t, content, "file4999.go")
}

func TestFindAffectedTargets_QueryFileCreationFails(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	fake := &fakeRunner{}
	resolver := NewBazelTargetResolver(fake)

	_, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "")

	require.Error(t, err)
	assert.Empty(t, fake.calls)
}

func TestFindAffectedTargets_InexpressibleNamesSkipBazel(t *testing.T) {
	fake := &fakeRunner{}
	resolver := NewBazelTargetResolver(fake)

	targets, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{`/ws/a'b"c.go`}, "")

	require.NoError(t, err)
	assert.Nil(t, targets)
	assert.Empty(t, fake.calls)
}

func TestFindAffectedTargets_EmptyChangedFiles(t *testing.T) {
	fake := &fakeRunner{}
	resolver := NewBazelTargetResolver(fake)

	targets, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", nil, "")

	require.NoError(t, err)
	assert.Nil(t, targets)
	assert.Empty(t, fake.calls)
}

func TestFindAffectedTargets_PartialResultsSayWhyTheyArePartial(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{
			Stdout: []byte("//core:main\n"),
			Stderr: []byte("Loading: 3 packages\nERROR: no such package 'broken': BUILD file not found\nERROR: no such target '//:a.txt'\nINFO: done\n"),
			Err:    fmt.Errorf("exit status 3"),
		},
	}}
	resolver := NewBazelTargetResolver(fake)

	targets, incomplete, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "//core/...")

	require.NoError(t, err)
	assert.Equal(t, []string{"//core:main"}, targets)
	assert.Contains(t, incomplete, "no such package 'broken'")
	assert.Contains(t, incomplete, "no such target '//:a.txt'")
	assert.NotContains(t, incomplete, "Loading")
}

func TestFindAffectedTargets_PartialResultsWithoutErrorLinesQuoteTheExit(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stdout: []byte("//core:main\n"), Err: fmt.Errorf("exit status 3")},
	}}
	resolver := NewBazelTargetResolver(fake)

	_, incomplete, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "")

	require.NoError(t, err)
	assert.Contains(t, incomplete, "exit status 3")
}

func TestFindAffectedTargets_CompleteAnswerHasNoReason(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{{Stdout: []byte("//core:main\n")}}}
	resolver := NewBazelTargetResolver(fake)

	_, incomplete, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "")

	require.NoError(t, err)
	assert.Empty(t, incomplete)
}

func TestFindAffectedTargets_ErrorNoResults(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{Stderr: []byte("no targets found"), Err: fmt.Errorf("query failed")},
	}}
	resolver := NewBazelTargetResolver(fake)

	_, _, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel query")
	assert.Contains(t, err.Error(), "no targets found")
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

func TestFindAffectedTargets_ATotalFailureSummarizesWhyAndKeepsTheWholeOutputInTheError(t *testing.T) {
	fake := &fakeRunner{results: []fakeResult{
		{
			Stderr: []byte("Loading: 0 packages loaded\nERROR: /ws/pkg/BUILD:3:1: syntax error\nERROR: no such package 'broken'\nLoading: 0 packages loaded\n"),
			Err:    fmt.Errorf("exit status 3"),
		},
	}}
	resolver := NewBazelTargetResolver(fake)

	targets, incomplete, err := resolver.FindAffectedTargets(t.Context(), "/ws", []string{"/ws/a.go"}, "")

	require.Error(t, err)
	assert.Empty(t, targets)
	assert.Equal(t, "/ws/pkg/BUILD:3:1: syntax error; no such package 'broken'", incomplete)
	assert.Contains(t, err.Error(), "Loading: 0 packages loaded")
}
