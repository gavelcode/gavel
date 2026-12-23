package gavelconfig_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

func planOf(t *testing.T, config gavelconfig.WorkspaceConfig, project projectagg.Project) analysisplan.Plan {
	t.Helper()
	plan, found := config.Workspace().PlanOf(project.ID())
	require.True(t, found, "the workspace holds a plan for every project it declares")
	return plan
}

func excludesOf(plan analysisplan.Plan) []string {
	scoped := plan.Scope().Excludes()
	excludes := make([]string, 0, len(scoped))
	for _, exclude := range scoped {
		excludes = append(excludes, exclude.String())
	}
	return excludes
}
