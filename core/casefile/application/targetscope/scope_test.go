package targetscope_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/targetscope"
)

func TestNarrowKeepsTheTargetsOfThePattern(t *testing.T) {
	affected := []string{"//core/domain:model", "//apps/server:server", "//core/application:app"}

	scoped := targetscope.New("//core/...", nil).Narrow(affected)

	assert.Equal(t, []string{"//core/domain:model", "//core/application:app"}, scoped)
}

func TestNarrowWithNoMatches(t *testing.T) {
	scoped := targetscope.New("//core/...", nil).Narrow([]string{"//apps/server:server", "//apps/cli:cli"})

	assert.Empty(t, scoped)
}

func TestNarrowWithAnExactTarget(t *testing.T) {
	affected := []string{"//core/domain:model", "//core/domain:model_test"}

	scoped := targetscope.New("//core/domain:model", nil).Narrow(affected)

	assert.Equal(t, []string{"//core/domain:model"}, scoped)
}

func TestNarrowDropsTheExcluded(t *testing.T) {
	affected := []string{"//core/domain:model", "//core/gen:api", "//core/gen/sub:x"}

	scoped := targetscope.New("//core/...", []string{"//core/gen/..."}).Narrow(affected)

	assert.Equal(t, []string{"//core/domain:model"}, scoped)
}

func TestNarrowDoesNotConfuseASiblingPackageWithTheBase(t *testing.T) {
	affected := []string{"//apps/web:web", "//apps/web/src:lib", "//apps/webx:other"}

	scoped := targetscope.New("//apps/web/...", nil).Narrow(affected)

	assert.Equal(t, []string{"//apps/web:web", "//apps/web/src:lib"}, scoped)
}

func TestNarrowWithTheWholeWorkspace(t *testing.T) {
	affected := []string{"//:root", "//core:lib"}

	assert.Equal(t, affected, targetscope.New("//...", nil).Narrow(affected))
}

func TestContainsTargetIgnoresTheExclusions(t *testing.T) {
	scope := targetscope.New("//core/...", []string{"//core/gen/..."})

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
		{"file under the pattern", targetscope.New("//core/...", nil), "core/domain/model.go", true},
		{"file of another project", targetscope.New("//core/...", nil), "apps/cli/main.go", false},
		{"file of a sibling directory with the same prefix", targetscope.New("//apps/web/...", nil), "apps/webx/a.ts", false},
		{"file excluded by a subtree", targetscope.New("//core/...", []string{"//core/gen/..."}), "core/gen/sub/a.go", false},
		{"file next to the excluded subtree", targetscope.New("//core/...", []string{"//core/gen/..."}), "core/domain/a.go", true},
		{"whole workspace reaches the root", targetscope.New("//...", nil), "main.go", true},
		{"file of the package of an exact target", targetscope.New("//core/domain:model", nil), "core/domain/model.go", true},
		{"file below the package of an exact target", targetscope.New("//core/domain:model", nil), "core/domain/sub/model.go", false},
		{"exact target exclusion does not hide the package", targetscope.New("//core/...", []string{"//core/gen:api"}), "core/gen/a.go", true},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			assert.Equal(t, tcase.expected, tcase.scope.HasFile(tcase.file))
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
		{"filter matches the package", "^//core/", "core/domain/model.go", true},
		{"filter leaves the package out", "^//core/domain", "core/application/app.go", false},
		{"filter names the target after the directory", "^//core/domain:domain$", "core/domain/model.go", true},
		{"an invalid filter cannot be applied faithfully so the file does not count", "(", "core/domain/model.go", false},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			scope := targetscope.New("//core/...", nil, targetscope.WithInstrumentationFilter(tcase.filter))

			assert.Equal(t, tcase.expected, scope.HasFile(tcase.file))
		})
	}
}

func TestHasFileOfAnyOfTheScopedTargets(t *testing.T) {
	scope := targetscope.Of([]string{"//core/domain:model", "//core/app:app"}, nil)

	assert.True(t, scope.HasFile("core/domain/model.go"))
	assert.True(t, scope.HasFile("core/app/app.go"))
	assert.False(t, scope.HasFile("core/other/other.go"))
}
