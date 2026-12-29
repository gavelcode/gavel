package appintegration_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatelanguages"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func mustCreateAndFindProject(t *testing.T, repo *memproject.ProjectRepository, key string) projectagg.Project {
	t.Helper()
	ctx := context.Background()

	handler := projectcreate.NewHandler(repo)
	cmd, err := projectcreate.NewCommand(testTenant, key, key+"-name", projectcreate.WithTargetPattern("//"+key+"/..."))
	require.NoError(t, err)

	result, err := handler.Execute(ctx, cmd)
	require.NoError(t, err)
	require.NotEmpty(t, result.ProjectID)

	projectID, err := valueobjects.ParseProjectID(result.ProjectID)
	require.NoError(t, err)

	project, err := repo.FindByID(ctx, testTenantID, projectID)
	require.NoError(t, err)

	return project
}

func TestProjectLifecycle_CreateAndRetrieve(t *testing.T) {
	ctx := context.Background()
	repo := memproject.NewProjectRepository()

	handler := projectcreate.NewHandler(repo)
	cmd, err := projectcreate.NewCommand(testTenant, "mylib", "My Library", projectcreate.WithTargetPattern("//mylib/..."))
	require.NoError(t, err)

	result, err := handler.Execute(ctx, cmd)
	require.NoError(t, err)
	require.NotEmpty(t, result.ProjectID)

	projectID, err := valueobjects.ParseProjectID(result.ProjectID)
	require.NoError(t, err)
	found, err := repo.FindByID(ctx, testTenantID, projectID)
	require.NoError(t, err)

	assert.Equal(t, result.ProjectID, found.ID().String())
	assert.Equal(t, "mylib", found.Key().String())
	assert.Equal(t, "My Library", found.Name().String())
	assert.Equal(t, "//mylib/...", found.Pattern().String())
	assert.Equal(t, "main", found.DefaultBranch().String())
}

func TestProjectLifecycle_UpdateQualityGate(t *testing.T) {
	ctx := context.Background()
	repo := memproject.NewProjectRepository()

	project := mustCreateAndFindProject(t, repo, "gate-proj")

	handler := updatequalitygate.NewHandler(repo)
	input := gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype: "code_quality",
				Strategy: gateinput.StrategyInput{
					Type: gateinput.StrategyTypeZeroTolerance,
				},
			},
		},
	}
	cmd, err := updatequalitygate.NewCommand(testTenant, project.ID().String(), input)
	require.NoError(t, err)

	result, err := handler.Execute(ctx, cmd)
	require.NoError(t, err)
	assert.NotEmpty(t, result.Events)

	updated, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	rules := updated.GatePolicy().Rules()
	require.Len(t, rules, 1)
	assert.Equal(t, "code_quality", rules[0].Subtype())
}

func TestProjectLifecycle_UpdateLanguages(t *testing.T) {
	ctx := context.Background()
	repo := memproject.NewProjectRepository()

	project := mustCreateAndFindProject(t, repo, "lang-proj")

	handler := updatelanguages.NewHandler(repo)
	cmd, err := updatelanguages.NewCommand(testTenant, project.ID().String(), []string{"go", "java"})
	require.NoError(t, err)

	_, err = handler.Execute(ctx, cmd)
	require.NoError(t, err)

	updated, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	languages := updated.Languages()
	require.Len(t, languages, 2)
	assert.Equal(t, "go", languages[0].String())
	assert.Equal(t, "java", languages[1].String())
}

func TestProjectLifecycle_FullConfiguration(t *testing.T) {
	ctx := context.Background()
	repo := memproject.NewProjectRepository()

	project := mustCreateAndFindProject(t, repo, "full-proj")
	projectID := project.ID().String()

	gateHandler := updatequalitygate.NewHandler(repo)
	gateInput := gateinput.Input{
		Rules: []gateinput.RuleInput{
			{
				Subtype: "code_quality",
				Strategy: gateinput.StrategyInput{
					Type:            gateinput.StrategyTypeCountBySeverity,
					CountBySeverity: &gateinput.CountBySeverity{MaxError: projecttest.Count(0), MaxWarning: projecttest.Count(5), MaxNote: projecttest.Count(10)},
				},
			},
			{
				Subtype: "coverage",
				Strategy: gateinput.StrategyInput{
					Type:          gateinput.StrategyTypeMinPercentage,
					MinPercentage: &gateinput.MinPercentage{Min: projecttest.Number(80)},
				},
			},
		},
	}
	gateCmd, err := updatequalitygate.NewCommand(testTenant, projectID, gateInput)
	require.NoError(t, err)
	_, err = gateHandler.Execute(ctx, gateCmd)
	require.NoError(t, err)

	langHandler := updatelanguages.NewHandler(repo)
	langCmd, err := updatelanguages.NewCommand(testTenant, projectID, []string{"go", "typescript"})
	require.NoError(t, err)
	_, err = langHandler.Execute(ctx, langCmd)
	require.NoError(t, err)

	final, err := repo.FindByID(ctx, testTenantID, project.ID())
	require.NoError(t, err)

	assert.Equal(t, "full-proj", final.Key().String())
	assert.Equal(t, "//full-proj/...", final.Pattern().String())

	languages := final.Languages()
	require.Len(t, languages, 2)
	assert.Equal(t, "go", languages[0].String())
	assert.Equal(t, "typescript", languages[1].String())

	rules := final.GatePolicy().Rules()
	require.Len(t, rules, 2)
}
