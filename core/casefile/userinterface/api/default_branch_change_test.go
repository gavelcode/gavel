package api_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	memcf "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func TestAProjectThatChangesItsDefaultBranchKeepsWhatWasAccepted(t *testing.T) {
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance)))
	cfRepo := memcf.NewCaseFileRepository()
	baselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, baselines, recordbaseline.NewHandler(cfRepo, policies, baselines)),
		GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(baselines), &fakeProjectIDs{id: project.ID().String()}, memcf.LocalRegistry{}),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	projectID := project.ID().String()
	run := func(branch, commit string, fingerprints ...string) gen.FinalizedCaseFile {
		return finalizeOnBranch(t, server, projectID, branch, commit, findingsOn(fingerprints...))
	}
	askedBaseline := func() []string {
		resp, err := server.GetProjectBaseline(authContext(), gen.GetProjectBaselineRequestObject{Key: "core"})
		require.NoError(t, err)
		found, ok := resp.(gen.GetProjectBaseline200JSONResponse)
		require.True(t, ok, "expected 200, got %T", resp)
		return found.Fingerprints
	}
	assertRun := func(finalized gen.FinalizedCaseFile, outcome gen.VerdictOutcome, newCount, existing int) {
		t.Helper()
		assert.Equal(t, outcome, finalized.Verdict.Outcome)
		assert.EqualValues(t, newCount, finalized.Counters.NewCount, "new")
		assert.EqualValues(t, existing, finalized.Counters.ExistingCount, "existing")
	}

	run("main", "m1", "a", "b")
	assertRun(run("main", "m2", "a", "b"), gen.Pass, 0, 2)

	followBranch(t, projects, project, "trunk")
	assert.ElementsMatch(t, []string{"a", "b"}, askedBaseline(), "a local run asks the same reference")
	assertRun(run("trunk", "t1", "a", "b"), gen.Pass, 0, 2)
	assertRun(run("trunk", "t2", "a", "b", "c"), gen.Fail, 1, 2)
	assertRun(run("trunk", "t3", "a", "b", "c"), gen.Fail, 1, 2)

	followBranch(t, projects, project, "dev")
	followBranch(t, projects, project, "release")
	assertRun(run("release", "r1", "a", "b"), gen.Pass, 0, 2)
	assertRun(run("feature", "f1", "a", "b", "d"), gen.Fail, 1, 2)

	followBranch(t, projects, project, "main")
	assertRun(run("main", "m3", "a", "b"), gen.Pass, 0, 2)
}

func TestAFeatureBranchJudgedBeforeTheNewDefaultBranchRanDoesNotStartItWithLess(t *testing.T) {
	projects := memproject.NewProjectRepository()
	project := saveProjectWithGate(t, projects, gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyZeroTolerance)))
	cfRepo := memcf.NewCaseFileRepository()
	baselines := memcf.NewBaselineRepository()
	policies := judgingPolicies(projects)
	server := casefilev1.New(casefilev1.Deps{
		CreateCaseFile:   createcasefile.NewHandler(cfRepo, policies, memcf.LocalRegistry{}),
		IngestEvidence:   ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{}),
		FinalizeCaseFile: finalize.NewHandler(cfRepo, policies, baselines, recordbaseline.NewHandler(cfRepo, policies, baselines)),
		Now:              func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
	})
	projectID := project.ID().String()
	finalizeOnBranch(t, server, projectID, "main", "m1", findingsOn("a", "b"))
	finalizeOnBranch(t, server, projectID, "main", "m2", findingsOn("a", "b"))
	followBranch(t, projects, project, "trunk")

	feature := finalizeOnBranch(t, server, projectID, "feature", "f1", findingsOn("a", "b", "d"))
	first := finalizeOnBranch(t, server, projectID, "trunk", "t1", findingsOn("a", "b"))

	assert.Equal(t, gen.Fail, feature.Verdict.Outcome)
	assert.EqualValues(t, 1, feature.Counters.NewCount)
	assert.EqualValues(t, 2, feature.Counters.ExistingCount)
	assert.Equal(t, gen.Pass, first.Verdict.Outcome)
	assert.EqualValues(t, 0, first.Counters.NewCount)
	assert.EqualValues(t, 2, first.Counters.ExistingCount)
}
