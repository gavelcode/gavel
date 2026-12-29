package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func mustScope(t *testing.T, pattern string, excludes ...string) valueobjects.Scope {
	t.Helper()
	parsed := make([]valueobjects.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsed = append(parsed, mustPattern(t, exclude))
	}
	scope, err := valueobjects.NewScope(mustPattern(t, pattern), parsed)
	require.NoError(t, err)
	return scope
}

func TestNewScopeAcceptsOnlyExcludesInsideThePattern(t *testing.T) {
	tests := []struct {
		pattern string
		exclude string
		valid   bool
	}{
		{"//app/...", "//app/gen/...", true},
		{"//app/...", "//app:legacy", true},
		{"//app/...", "//app/gen:all", true},
		{"//app/...", "//app/gen", true},
		{"//app/...", "//app/...", true},
		{"//app/...", "//app-other/...", false},
		{"//app/...", "//other/...", false},
		{"//app/...", "//...", false},
		{"//...", "//app/...", true},
		{"//...", "//:root", true},
		{"//app", "//app-other/...", false},
		{"//app", "//app:app", true},
		{"//app", "//app:other", false},
		{"//app", "//app/...", false},
		{"//app:lib", "//app:library", false},
		{"//app:lib", "//app:lib", true},
		{"//app:all", "//app:lib", true},
		{"//app:all", "//app/sub:lib", false},
		{"//:all", "//:x", true},
		{"//:all", "//app:x", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.pattern+" minus "+tcase.exclude, func(t *testing.T) {
			_, err := valueobjects.NewScope(mustPattern(t, tcase.pattern), []valueobjects.TargetPattern{mustPattern(t, tcase.exclude)})

			if tcase.valid {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
			assert.Contains(t, err.Error(), tcase.exclude)
		})
	}
}

func TestNewScopeRefusesZeroPatternAndZeroExclude(t *testing.T) {
	_, err := valueobjects.NewScope(valueobjects.TargetPattern{}, nil)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)

	_, err = valueobjects.NewScope(mustPattern(t, "//app/..."), []valueobjects.TargetPattern{{}})
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestScopeCopiesItsExcludes(t *testing.T) {
	excludes := []valueobjects.TargetPattern{mustPattern(t, "//app/gen/...")}
	scope, err := valueobjects.NewScope(mustPattern(t, "//app/..."), excludes)
	require.NoError(t, err)

	excludes[0] = mustPattern(t, "//app/other/...")
	scope.Excludes()[0] = mustPattern(t, "//app/other/...")

	assert.Equal(t, "//app/...", scope.Pattern().String())
	require.Len(t, scope.Excludes(), 1)
	assert.Equal(t, "//app/gen/...", scope.Excludes()[0].String())
}

func TestScopeHasTarget(t *testing.T) {
	tests := []struct {
		name   string
		scope  valueobjects.Scope
		target string
		want   bool
	}{
		{"inside", mustScope(t, "//app/..."), "//app/x:y", true},
		{"outside", mustScope(t, "//app/..."), "//other:y", false},
		{"excluded subtree", mustScope(t, "//app/...", "//app/gen/..."), "//app/gen/sub:y", false},
		{"next to the excluded subtree", mustScope(t, "//app/...", "//app/gen/..."), "//app/genx:y", true},
		{"excluded package", mustScope(t, "//app/...", "//app/gen:all"), "//app/gen:y", false},
		{"excluded package leaves the subpackages", mustScope(t, "//app/...", "//app/gen:all"), "//app/gen/sub:y", true},
		{"excluded one target", mustScope(t, "//app/...", "//app/gen:x"), "//app/gen:x", false},
		{"excluded one target leaves its siblings", mustScope(t, "//app/...", "//app/gen:x"), "//app/gen:y", true},
		{"shorthand exclude is the target of the same name", mustScope(t, "//app/...", "//app/gen"), "//app/gen:gen", false},
		{"shorthand exclude leaves the other targets", mustScope(t, "//app/...", "//app/gen"), "//app/gen:other", true},
		{"shorthand label", mustScope(t, "//app/...", "//app/gen"), "//app/gen", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.scope.HasTarget(tcase.target))
		})
	}
}

func TestScopeHasPackage(t *testing.T) {
	tests := []struct {
		name  string
		scope valueobjects.Scope
		pkg   string
		want  bool
	}{
		{"inside", mustScope(t, "//app/..."), "app/sub", true},
		{"outside", mustScope(t, "//app/..."), "app-other", false},
		{"whole repository reaches the root", mustScope(t, "//..."), "", true},
		{"excluded subtree", mustScope(t, "//app/...", "//app/gen/..."), "app/gen/sub", false},
		{"root of the excluded subtree", mustScope(t, "//app/...", "//app/gen/..."), "app/gen", false},
		{"excluded package", mustScope(t, "//app/...", "//app/gen:all"), "app/gen", false},
		{"below the excluded package", mustScope(t, "//app/...", "//app/gen:all"), "app/gen/sub", true},
		{"excluded one target keeps the package", mustScope(t, "//app/...", "//app/gen:x"), "app/gen", true},
		{"excluded shorthand keeps the package", mustScope(t, "//app/...", "//app/gen"), "app/gen", true},
		{"a package of one target", mustScope(t, "//app:lib"), "app", true},
		{"below the package of one target", mustScope(t, "//app:lib"), "app/sub", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.scope.HasPackage(tcase.pkg))
		})
	}
}

func TestScopeHasFile(t *testing.T) {
	tests := []struct {
		name  string
		scope valueobjects.Scope
		file  string
		want  bool
	}{
		{"under the pattern", mustScope(t, "//core/..."), "core/domain/model.go", true},
		{"another project", mustScope(t, "//core/..."), "apps/cli/main.go", false},
		{"sibling directory with the same prefix", mustScope(t, "//apps/web/..."), "apps/webx/a.ts", false},
		{"whole repository reaches the root", mustScope(t, "//..."), "main.go", true},
		{"root package pattern", mustScope(t, "//:all"), "main.go", true},
		{"file of the package of one target", mustScope(t, "//core/domain:model"), "core/domain/model.go", true},
		{"file below the package of one target belongs to a package that may own it", mustScope(t, "//core/domain:model"), "core/domain/sub/model.go", true},
		{"file beside the package of one target", mustScope(t, "//core/domain:model"), "core/other/model.go", false},
		{"excluded subtree", mustScope(t, "//core/...", "//core/gen/..."), "core/gen/sub/a.go", false},
		{"directly in the root of the excluded subtree", mustScope(t, "//core/...", "//core/gen/..."), "core/gen/a.go", false},
		{"next to the excluded subtree", mustScope(t, "//core/...", "//core/gen/..."), "core/domain/a.go", true},
		{"sibling with the prefix of the excluded subtree", mustScope(t, "//core/...", "//core/gen/..."), "core/genx/a.go", true},
		{"excluded package takes its own directory", mustScope(t, "//core/...", "//core/gen:all"), "core/gen/a.go", false},
		{"excluded package leaves the subdirectory", mustScope(t, "//core/...", "//core/gen:all"), "core/gen/sub/a.go", true},
		{"excluded one target takes no file", mustScope(t, "//core/...", "//core/gen:api"), "core/gen/a.go", true},
		{"excluded shorthand takes no file", mustScope(t, "//core/...", "//core/gen"), "core/gen/a.go", true},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.want, tcase.scope.HasFile(tcase.file))
		})
	}
}

func TestAScopeIsTheSameAsAnotherWhenPatternAndExcludesAreTheSameInAnyOrder(t *testing.T) {
	scopeOf := func(pattern string, excludes ...string) valueobjects.Scope {
		parsed, err := valueobjects.NewTargetPattern(pattern)
		require.NoError(t, err)
		excluded := make([]valueobjects.TargetPattern, 0, len(excludes))
		for _, each := range excludes {
			exclude, err := valueobjects.NewTargetPattern(each)
			require.NoError(t, err)
			excluded = append(excluded, exclude)
		}
		scope, err := valueobjects.NewScope(parsed, excluded)
		require.NoError(t, err)
		return scope
	}

	assert.True(t, scopeOf("//app/...", "//app/a/...", "//app/b/...").Equal(scopeOf("//app/...", "//app/b/...", "//app/a/...")))
	assert.False(t, scopeOf("//app/...").Equal(scopeOf("//app/a/...")))
	assert.False(t, scopeOf("//app/...").Equal(scopeOf("//app/...", "//app/a/...")))
	assert.False(t, scopeOf("//app/...", "//app/a/...").Equal(scopeOf("//app/...", "//app/b/...")))
}

func TestParseScopeReadsThePatternAndItsExcludes(t *testing.T) {
	scope, err := valueobjects.ParseScope("//core/...", []string{"//core/gen/..."})

	require.NoError(t, err)
	assert.Equal(t, "//core/...", scope.Pattern().String())
	require.Len(t, scope.Excludes(), 1)
}

func TestParseScopeRefusesWhatIsNotAPatternOrAnExcludeOutsideIt(t *testing.T) {
	_, err := valueobjects.ParseScope("", nil)
	require.Error(t, err)
	_, err = valueobjects.ParseScope("//core/...", []string{"//apps/..."})
	require.Error(t, err)
}
