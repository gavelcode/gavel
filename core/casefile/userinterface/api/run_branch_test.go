package api_test

import (
	"context"
	"path"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/measurenewcode"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type changedOnlyOnTheBranch struct {
	branch string
	lines  map[string][]int
	asked  []string
}

func (source *changedOnlyOnTheBranch) ChangedLines(_ context.Context, _, baseRef string) (map[string][]int, error) {
	source.asked = append(source.asked, baseRef)
	if baseRef != source.branch {
		return map[string][]int{}, nil
	}
	return source.lines, nil
}

type goSources struct{}

func (goSources) HoldsFile(string, string) bool { return false }

func (goSources) DeclaresItselfGenerated(string, string) (bool, error) { return false, nil }
func (goSources) ExecutableLinesOf(string, string) ([]int, error)      { return nil, nil }
func (goSources) TestLinesOf(string, string) ([]int, error)            { return nil, nil }
func (goSources) PackageOf(_, file string) (string, bool)              { return path.Dir(file), true }
func (goSources) ExecutableLines(_, _ string, lines []int) ([]int, error) {
	return lines, nil
}

type measuredCoverage struct{ data []byte }

func (measured measuredCoverage) CollectCoverage(context.Context, string, []string, []string, collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	return collectevidence.CoverageResult{Data: measured.data, Tests: collectevidence.TestsPassed}, nil
}

func TestNewCodeWithoutTestsFailsWhenTheServerFollowsAnotherBranchThanGavelYaml(t *testing.T) {
	gate := gateOf(t, ruleOf(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80)))
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gate)
	cfRepo := memcf.NewCaseFileRepository()
	serverBaselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, serverBaselines, recordbaseline.NewHandler(cfRepo, policies, serverBaselines)),
		GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(serverBaselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	prepare, err := preparebaseline.NewCommand(testTenant, []preparebaseline.ProjectInput{{ID: project.ID().String(), Key: "core", Name: "core", DefaultBranch: "develop"}})
	require.NoError(t, err)
	prepared, err := preparebaseline.NewHandler(casefiletest.NewBaselines(), preparebaseline.WithFetcher(baselineOfTheHandler{handler: server, projects: projects, project: project}), preparebaseline.WithOnlyTheServerBaseline()).Execute(context.Background(), prepare)
	require.NoError(t, err)

	changed := &changedOnlyOnTheBranch{branch: "main", lines: map[string][]int{"core/refund/refund.go": {1, 2, 3, 4, 5, 6, 7, 8}}}
	parser := lcov.NewParser()
	collector := collectevidence.NewHandler(
		emptyFindings{}, measuredCoverage{data: []byte("SF:core/known/known.go\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nend_of_record\n")}, nil,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": parser}, goSources{}),
		measurenewcode.NewHandler(goSources{}),
		collectevidence.WithChangedLinesSource(changed),
	)
	collect, err := collectevidence.NewCommand("/ws", "//core/...", "core", prepared.Baselines[0].Branch, []string{"go"}, false)
	require.NoError(t, err)
	collected, err := collector.Execute(context.Background(), collect)
	require.NoError(t, err)

	onTheServer := runOnTheServer(t, server, project.ID().String(), "c1", collected.Evidences, gen.Passed)

	assert.Equal(t, []string{"main"}, changed.asked)
	assert.Equal(t, "fail", onTheServer.Outcome)
	assert.Contains(t, onTheServer.Rulings["new_code_coverage"].Detail, "core/refund/refund.go")
}

func TestAnAbsoluteRunAlsoComparesNewCodeWithTheBranchTheServerFollows(t *testing.T) {
	gate := gateOf(t, ruleOf(t, "new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage, gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 80)))
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gate)
	cfRepo := memcf.NewCaseFileRepository()
	serverBaselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, serverBaselines, recordbaseline.NewHandler(cfRepo, policies, serverBaselines)),
		GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(serverBaselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	prepare, err := preparebaseline.NewCommand(testTenant, []preparebaseline.ProjectInput{{ID: project.ID().String(), Key: "core", Name: "core", DefaultBranch: "develop"}})
	require.NoError(t, err)
	prepared, err := preparebaseline.NewHandler(casefiletest.NewBaselines(), preparebaseline.WithFetcher(baselineOfTheHandler{handler: server, projects: projects, project: project}), preparebaseline.WithOnlyTheServerBaseline(), preparebaseline.WithOnlyTheComparedBranch()).Execute(context.Background(), prepare)
	require.NoError(t, err)

	changed := &changedOnlyOnTheBranch{branch: "main", lines: map[string][]int{"core/refund/refund.go": {1, 2, 3, 4, 5, 6, 7, 8}}}
	parser := lcov.NewParser()
	collector := collectevidence.NewHandler(
		emptyFindings{}, measuredCoverage{data: []byte("SF:core/known/known.go\nDA:1,1\nDA:2,1\nLF:2\nLH:2\nend_of_record\n")}, nil,
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}),
		parsecov.NewHandler(map[string]parsecov.Parser{"lcov": parser}, goSources{}),
		measurenewcode.NewHandler(goSources{}),
		collectevidence.WithChangedLinesSource(changed),
	)
	collect, err := collectevidence.NewCommand("/ws", "//core/...", "core", prepared.Baselines[0].Branch, []string{"go"}, false)
	require.NoError(t, err)
	collected, err := collector.Execute(context.Background(), collect)
	require.NoError(t, err)

	onTheServer := runOnTheServer(t, server, project.ID().String(), "c1", collected.Evidences, gen.Passed)

	assert.Equal(t, []string{"main"}, changed.asked)
	assert.Equal(t, "fail", onTheServer.Outcome)
	assert.Contains(t, onTheServer.Rulings["new_code_coverage"].Detail, "core/refund/refund.go")
}

type emptyFindings struct{}

func (emptyFindings) CollectFindings(context.Context, string, []string, map[string][]string, []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{}, nil
}
