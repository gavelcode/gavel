package judgeworkspace_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
)

func plainWorkspace(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "plain"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "plain", "x.txt"), []byte("x\n"), 0o644))
	return workspace
}

func theProject(name string) declaredworkspace.Project {
	return declaredworkspace.Project{Name: name, Key: name, ID: coreProjectID, TargetPattern: "//...", DefaultBranch: "main"}
}

func (setup *fixture) declare(t *testing.T, projects ...declaredworkspace.Project) {
	t.Helper()
	for index := range projects {
		saved := newTestProject(t, setup.projects)
		projects[index].ID = saved.ID().String()
	}
	setup.registrar.view.Projects = projects
}

func TestExecute_ATargetFileThatNoAnalyzerLooksAtIsNamedNotJudged(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway")}

	_, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.txt"))

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
	assert.Equal(t, "plain/x.txt", nobody.File)
	assert.Equal(t, []string{"api-gateway"}, nobody.Projects)
	assert.Equal(t, "No analyzer of api-gateway looks at plain/x.txt: no finding is not a clean file.", nobody.Error())
	assert.NotContains(t, err.Error(), "at least one evidence")
	assert.Empty(t, setup.verdicts.saved)
}

func TestExecute_AProjectWhereNobodyLooksIsSkippedLikeAnExcludedOne(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway"), theProject("web")}

	_, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.txt"))

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
	assert.Equal(t, []string{"api-gateway", "web"}, nobody.Projects)
	assert.Equal(t, "No analyzer of api-gateway, web looks at plain/x.txt: no finding is not a clean file.", nobody.Error())
}

type looksOnlyWhenToldTools struct{}

func (looksOnlyWhenToldTools) CollectFindings(_ context.Context, _ string, _ []string, selection map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	if len(selection) == 0 {
		return collectevidence.FindingsRun{}, nil
	}
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "sarif", Data: []byte("{}")}}}, nil
}

type noFindings struct{}

func (noFindings) Parse(context.Context, []byte) ([]parsefind.Parsed, error) { return nil, nil }

func TestExecute_TheProjectsWhereAnAnalyzerLooksAreJudgedAndTheOthersAreSkipped(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.deps.Collect = collectevidence.NewHandler(looksOnlyWhenToldTools{}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	looks := theProject("web")
	looks.ToolSelection = map[string][]string{"go": {"golangci-lint"}}
	setup.declare(t, looks)
	setup.registrar.view.Projects = append([]declaredworkspace.Project{theProject("api-gateway")}, setup.registrar.view.Projects...)

	result, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.txt"))

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
	assert.Equal(t, "web", result.Projects[0].Name)
}

func TestExecute_AgainstAServerNothingIsSentWhenNobodyLooks(t *testing.T) {
	setup := newFixture(t)
	setup.deps.TargetResolver = &ownerResolver{owner: "//plain:f"}
	setup.registrar.view.ServerURL = "https://gavel.example.com"
	setup.deps.Connector = func(string, string, string) (judgeworkspace.RemoteServer, error) { return &scriptedServer{}, nil }
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway")}

	_, err := setup.execute(t, plainWorkspace(t), judgeworkspace.WithTargetFile("plain/x.txt"))

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
}

func TestExecute_AWholeProjectWithNothingCollectedSaysToEnableToolsForIt(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.view.Projects = []declaredworkspace.Project{theProject("api-gateway")}

	_, err := setup.execute(t, t.TempDir())

	var nothing judgeworkspace.NothingToJudgeError
	require.ErrorAs(t, err, &nothing)
	assert.Equal(t, "api-gateway", nothing.Project)
	assert.Contains(t, err.Error(), "no analyzer and no test produced anything for project api-gateway, so there is nothing to judge")
	assert.Contains(t, err.Error(), "enable tools for it in gavel.yaml")
	assert.NotContains(t, err.Error(), "at least one evidence")
}

func TestExecute_ToolsThatFailedAreARunWithEvidence(t *testing.T) {
	setup := newFixture(t)
	setup.deps.Collect = collectevidence.NewHandler(unanalyzedTools{}, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
	setup.declare(t, theProject("api-gateway"))

	result, err := setup.execute(t, t.TempDir())

	require.NoError(t, err)
	require.Len(t, result.Projects, 1)
}

type unanalyzedTools struct{}

func (unanalyzedTools) CollectFindings(context.Context, string, []string, map[string][]string, []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Unreported: []string{"golangci-lint"}}, nil
}

func TestExecute_AJudgmentThatStopsLeavesNoEarlierVerdictOfItsProjects(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("api-gateway"))

	_, err := setup.execute(t, plainWorkspace(t))

	var nothing judgeworkspace.NothingToJudgeError
	require.ErrorAs(t, err, &nothing)
	assert.Equal(t, [][]string{{"api-gateway"}}, setup.verdicts.forgotten)
	assert.Empty(t, setup.verdicts.saved)
}

func TestExecute_ARunThatStoresNothingForgetsNothing(t *testing.T) {
	for name, option := range map[string]judgeworkspace.CommandOption{
		"dry run":       judgeworkspace.DryRun(),
		"findings only": judgeworkspace.FindingsOnly(),
	} {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			setup.declare(t, theProject("api-gateway"))

			_, err := setup.execute(t, plainWorkspace(t), option)

			require.Error(t, err)
			assert.Empty(t, setup.verdicts.forgotten)
		})
	}
}
