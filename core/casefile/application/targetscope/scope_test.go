package targetscope_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/targetscope"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func patterns(tb testing.TB, values ...string) []projectvo.TargetPattern {
	tb.Helper()
	parsed := make([]projectvo.TargetPattern, 0, len(values))
	for _, value := range values {
		pattern, err := projectvo.NewTargetPattern(value)
		require.NoError(tb, err)
		parsed = append(parsed, pattern)
	}
	return parsed
}

func scopeOf(tb testing.TB, pattern string, excludes []string, opts ...targetscope.Option) targetscope.Scope {
	tb.Helper()
	return targetscope.New(patterns(tb, pattern)[0], patterns(tb, excludes...), opts...)
}

func TestNarrowKeepsTheTargetsOfThePattern(t *testing.T) {
	affected := []string{"//core/domain:model", "//apps/server:server", "//core/application:app"}

	scoped := scopeOf(t, "//core/...", nil).Narrow(affected)

	assert.Equal(t, []string{"//core/domain:model", "//core/application:app"}, scoped)
}

func TestNarrowWithNoMatches(t *testing.T) {
	scoped := scopeOf(t, "//core/...", nil).Narrow([]string{"//apps/server:server", "//apps/cli:cli"})

	assert.Empty(t, scoped)
}

func TestNarrowWithAnExactTarget(t *testing.T) {
	affected := []string{"//core/domain:model", "//core/domain:model_test"}

	scoped := scopeOf(t, "//core/domain:model", nil).Narrow(affected)

	assert.Equal(t, []string{"//core/domain:model"}, scoped)
}

func TestNarrowDropsTheExcluded(t *testing.T) {
	affected := []string{"//core/domain:model", "//core/gen:api", "//core/gen/sub:x"}

	scoped := scopeOf(t, "//core/...", []string{"//core/gen/..."}).Narrow(affected)

	assert.Equal(t, []string{"//core/domain:model"}, scoped)
}

func TestNarrowDoesNotConfuseASiblingPackageWithTheBase(t *testing.T) {
	affected := []string{"//apps/web:web", "//apps/web/src:lib", "//apps/webx:other"}

	scoped := scopeOf(t, "//apps/web/...", nil).Narrow(affected)

	assert.Equal(t, []string{"//apps/web:web", "//apps/web/src:lib"}, scoped)
}

func TestNarrowWithTheWholeWorkspace(t *testing.T) {
	affected := []string{"//:root", "//core:lib"}

	assert.Equal(t, affected, scopeOf(t, "//...", nil).Narrow(affected))
}

func TestContainsTargetIgnoresTheExclusions(t *testing.T) {
	scope := scopeOf(t, "//core/...", []string{"//core/gen/..."})

	assert.True(t, scope.ContainsTarget("//core/gen:api"))
	assert.False(t, scope.ContainsTarget("//apps/cli:cli"))
}

func TestHasFile(t *testing.T) {
	tests := []struct {
		name     string
		scope    targetscope.Scope
		file     string
		expected bool
	}{
		{"file under the pattern", scopeOf(t, "//core/...", nil), "core/domain/model.go", true},
		{"file of another project", scopeOf(t, "//core/...", nil), "apps/cli/main.go", false},
		{"file of a sibling directory with the same prefix", scopeOf(t, "//apps/web/...", nil), "apps/webx/a.ts", false},
		{"file excluded by a subtree", scopeOf(t, "//core/...", []string{"//core/gen/..."}), "core/gen/sub/a.go", false},
		{"file next to the excluded subtree", scopeOf(t, "//core/...", []string{"//core/gen/..."}), "core/domain/a.go", true},
		{"whole workspace reaches the root", scopeOf(t, "//...", nil), "main.go", true},
		{"file of the package of an exact target", scopeOf(t, "//core/domain:model", nil), "core/domain/model.go", true},
		{"file below the package of an exact target", scopeOf(t, "//core/domain:model", nil), "core/domain/sub/model.go", false},
		{"exact target exclusion does not hide the package", scopeOf(t, "//core/...", []string{"//core/gen:api"}), "core/gen/a.go", true},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, tcase.scope.HasFile(tcase.file, nil))
		})
	}
}

func TestHasFileWithAnInstrumentationFilter(t *testing.T) {
	tests := []struct {
		name     string
		filter   string
		file     string
		expected bool
	}{
		{"inclusion matches the package", "^//core/", "core/domain/model.go", true},
		{"inclusion leaves the package out", "^//core/domain", "core/application/app.go", false},
		{"inclusion names the target after the directory", "^//core/domain:domain$", "core/domain/model.go", true},
		{"several inclusions separated by commas", "^//apps/,^//core/domain", "core/domain/model.go", true},
		{"several inclusions and none matches", "^//apps/,^//tools/", "core/domain/model.go", false},
		{"an exclusion takes the package out", "^//core/,-/domain", "core/domain/model.go", false},
		{"an exclusion that does not match leaves it in", "^//core/,-/infra", "core/domain/model.go", true},
		{"only exclusions include everything else", "-/infra", "core/domain/model.go", true},
		{"only exclusions still exclude", "-/domain", "core/domain/model.go", false},
		{"an escaped comma does not separate", `^//core/do\,main`, "core/domain/model.go", false},
		{"an escaped comma stays inside the expression", `^//core/(domain|x)\,?`, "core/domain/model.go", true},
		{"a filter that cannot be interpreted counts the file", "(", "core/domain/model.go", true},
		{"an exclusion that cannot be interpreted counts the file", "^//core/,-(", "core/domain/model.go", true},
		{"an exclusion only of the target label does not take the package out", "^//core/,-:domain$", "core/domain/model.go", true},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			scope := scopeOf(t, "//core/...", nil, targetscope.WithInstrumentationFilter(tcase.filter))

			assert.Equal(t, tcase.expected, scope.HasFile(tcase.file, nil))
		})
	}
}

func TestHasFileOfAnExactTargetUsesThePackageThatOwnsTheFile(t *testing.T) {
	scope := scopeOf(t, "//core/domain:model", nil)
	owners := map[string]string{"core/domain/sub/x.go": "core/domain", "core/domain/y.go": "core/domain", "core/domain/z/w.go": "core/domain/z"}
	owner := func(file string) (string, bool) {
		dir, known := owners[file]
		return dir, known
	}

	assert.True(t, scope.HasFile("core/domain/sub/x.go", owner))
	assert.True(t, scope.HasFile("core/domain/y.go", owner))
	assert.False(t, scope.HasFile("core/domain/z/w.go", owner))
}

func TestHasFileOfAnExactTargetCountsWhenTheOwnerIsUnknown(t *testing.T) {
	scope := scopeOf(t, "//core/domain:model", nil)
	unknown := func(string) (string, bool) { return "", false }

	assert.True(t, scope.HasFile("core/domain/sub/x.go", unknown))
}

func TestHasFileOfAnyOfTheScopedTargets(t *testing.T) {
	scope := targetscope.Of(patterns(t, "//core/domain:model", "//core/app:app"), nil)

	assert.True(t, scope.HasFile("core/domain/model.go", nil))
	assert.True(t, scope.HasFile("core/app/app.go", nil))
	assert.False(t, scope.HasFile("core/other/other.go", nil))
}

func TestInstrumentationFilterIsMadeFromWhatTheScopeAnalyses(t *testing.T) {
	cases := []struct {
		name     string
		patterns []string
		excludes []string
		want     string
	}{
		{"a tree", []string{"//apps/server/..."}, nil, `^//apps/server[/:]`},
		{"the whole workspace", []string{"//..."}, nil, `^//`},
		{"a package", []string{"//apps/cli/cmd/gavel"}, nil, `^//apps/cli/cmd/gavel:`},
		{"a target", []string{"//apps/cli/cmd/gavel:gavel"}, nil, `^//apps/cli/cmd/gavel:`},
		{"all the targets of a package", []string{"//apps/cli:all"}, nil, `^//apps/cli:`},
		{"a tree with an excluded tree", []string{"//core/..."}, []string{"//core/platform/gen/..."}, `^//core[/:],-^//core/platform/gen[/:]`},
		{"an excluded target", []string{"//core/..."}, []string{"//core/x:y"}, `^//core[/:],-^//core/x:y$`},
		{"several targets of a scoped run", []string{"//a/b:c", "//d/..."}, nil, `^//a/b:,^//d[/:]`},
		{"dots and dashes in names", []string{"//a.b/c-d/..."}, nil, `^//a\.b/c-d[/:]`},
		{"the root package", []string{"//:all"}, nil, `^//:`},
		{"an excluded package", []string{"//core/..."}, []string{"//core/gen:all"}, `^//core[/:],-^//core/gen:`},
		{"an excluded package named as a target", []string{"//core/..."}, []string{"//core/gen"}, `^//core[/:],-^//core/gen:gen$`},
		{"an excluded shorthand of a nested package", []string{"//core/..."}, []string{"//core/a/b"}, `^//core[/:],-^//core/a/b:b$`},
		{"an excluded all-targets package", []string{"//core/..."}, []string{"//core/gen:all-targets"}, `^//core[/:],-^//core/gen:`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, targetscope.Of(patterns(t, tc.patterns...), patterns(t, tc.excludes...)).InstrumentationFilter())
		})
	}
}

func TestInstrumentationFilterOfTheConfigurationBeatsTheDerivedOne(t *testing.T) {
	scope := scopeOf(t, "//core/...", nil, targetscope.WithInstrumentationFilter(`^//core/casefile[/:]`))

	assert.Equal(t, `^//core/casefile[/:]`, scope.InstrumentationFilter())
}

func TestDerivedInstrumentationFilterKeepsWhatHasFileKeeps(t *testing.T) {
	scope := scopeOf(t, "//core/...", []string{"//core/gen/..."})
	derived := scopeOf(t, "//core/...", []string{"//core/gen/..."}, targetscope.WithInstrumentationFilter(scope.InstrumentationFilter()))

	assert.True(t, derived.HasFile("core/casefile/a.go", nil))
	assert.False(t, derived.HasFile("core/gen/a.go", nil))
	assert.False(t, derived.HasFile("apps/cli/a.go", nil))
}

func TestExcludedPackageTakesItsFilesOutOfTheCoverageAndOutOfTheFilter(t *testing.T) {
	scope := scopeOf(t, "//core/...", []string{"//core/gen:all"})

	assert.False(t, scope.HasFile("core/gen/a.go", nil))
	assert.True(t, scope.HasFile("core/gen/sub/a.go", nil))
	assert.True(t, scope.HasFile("core/domain/a.go", nil))
	assert.Equal(t, `^//core[/:],-^//core/gen:`, scope.InstrumentationFilter())
}

func TestExcludedTargetNamedAsAPackageLeavesTheRestOfThePackage(t *testing.T) {
	scope := scopeOf(t, "//core/...", []string{"//core/gen"})

	assert.True(t, scope.HasFile("core/gen/a.go", nil))
	assert.Equal(t, []string{"//core/gen:other"}, scope.Narrow([]string{"//core/gen:gen", "//core/gen:other"}))
	assert.Equal(t, `^//core[/:],-^//core/gen:gen$`, scope.InstrumentationFilter())
}

func TestHasFileOfTheRootPackage(t *testing.T) {
	scope := scopeOf(t, "//:all", nil)

	assert.True(t, scope.HasFile("main.go", nil))
	assert.False(t, scope.HasFile("core/a.go", nil))
}

func TestTheFilterThatTheScopeDerivesKeepsTheSameFilesAsTheScope(t *testing.T) {
	pattern := "//core/..."
	excludes := []string{
		"//core/gen/...",
		"//core/gen:all",
		"//core/gen:all-targets",
		"//core/gen",
		"//core/gen:api",
		"//core/a/b",
		"//core/a/b:other",
		"//core:all",
		"//core:lib",
		"//core",
	}
	files := []string{
		"core/gen/a.go", "core/gen/sub/a.go", "core/genx/a.go", "core/a/b/c.go",
		"core/a/b/c/d.go", "core/a/x.go", "core/lib.go", "core/domain/a.go",
	}
	for _, exclude := range excludes {
		t.Run(exclude, func(t *testing.T) {
			scope := scopeOf(t, pattern, []string{exclude})
			derived := scopeOf(t, pattern, nil, targetscope.WithInstrumentationFilter(scope.InstrumentationFilter()))

			for _, file := range files {
				assert.Equal(t, scope.HasFile(file, nil), derived.HasFile(file, nil), file)
			}
		})
	}
}

func TestNarrowAndTheOwnerOfAFileAgreeOnTheExcludedPackage(t *testing.T) {
	scope := scopeOf(t, "//core/...", []string{"//core/gen:all"})
	owner := func(string) (string, bool) { return "core/gen", true }

	assert.Empty(t, scope.Narrow([]string{"//core/gen:api"}))
	assert.False(t, scope.HasFile("core/gen/sub/x.go", owner))
}

func TestParsePatternsTurnsTheTextOfTheEdgeIntoPatterns(t *testing.T) {
	parsed, err := targetscope.ParsePatterns([]string{"//core/...", "//core/gen:all"})

	require.NoError(t, err)
	require.Len(t, parsed, 2)
	assert.Equal(t, "//core/gen:all", parsed[1].String())
}

func TestParsePatternsSaysWhichOneIsNotAPattern(t *testing.T) {
	_, err := targetscope.ParsePatterns([]string{"//core/...", "nope"})

	require.ErrorIs(t, err, projectvo.ErrInvalidProject)
	assert.Contains(t, err.Error(), `"nope"`)
}

func TestPackagesNamedLikeNpmScopesRoutesAndGroupsKeepTheirFilesInTheFilterToo(t *testing.T) {
	for _, directory := range []string{"packages/@acme/ui", "app/[id]", "libs/(group)", "tools/a+b=c", ".github/tools"} {
		t.Run(directory, func(t *testing.T) {
			scope := scopeOf(t, "//"+directory+"/...", []string{"//" + directory + "/gen:all"})
			derived := scopeOf(t, "//"+directory+"/...", []string{"//" + directory + "/gen:all"},
				targetscope.WithInstrumentationFilter(scope.InstrumentationFilter()))

			for _, file := range []string{directory + "/a.ts", directory + "/gen/a.ts", directory + "/sub/a.ts", directory + "x/a.ts"} {
				assert.Equal(t, scope.HasFile(file, nil), derived.HasFile(file, nil), file)
			}
			assert.True(t, scope.HasFile(directory+"/a.ts", nil))
			assert.False(t, scope.HasFile(directory+"/gen/a.ts", nil))
			assert.False(t, derived.HasFile(directory+"x/a.ts", nil))
		})
	}
}

func TestOfTargetsReadsTheExcludesMarkedWithAMinus(t *testing.T) {
	scope, err := targetscope.OfTargets([]string{"//payments/...", "-//payments/gen/..."})

	require.NoError(t, err)
	assert.True(t, scope.HasFile("payments/app/a.go", nil))
	assert.False(t, scope.HasFile("payments/gen/g.go", nil))
}

func TestOfTargetsRefusesATargetThatIsNotALabel(t *testing.T) {
	_, err := targetscope.OfTargets([]string{"payments"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "payments")
}

func TestOfTargetsWithoutAnyTargetHasNothing(t *testing.T) {
	scope, err := targetscope.OfTargets(nil)

	require.NoError(t, err)
	assert.False(t, scope.HasFile("a.go", nil))
}
