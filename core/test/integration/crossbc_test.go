package appintegration_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	gscreate "github.com/usegavel/gavel/core/gavelspace/application/create"
	gsregister "github.com/usegavel/gavel/core/gavelspace/application/registerproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	memgavelspace "github.com/usegavel/gavel/core/gavelspace/infrastructure/memory"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type crossBCFixture struct {
	projectRepo    *memproject.ProjectRepository
	caseFileRepo   *fakeCaseFileRepo
	gavelspaceRepo *memgavelspace.GavelspaceRepository

	createProject   *projectcreate.Handler
	updateGate      *updatequalitygate.Handler
	submitCaseFile  *submit.Handler
	createGS        *gscreate.Handler
	registerProject *gsregister.Handler
}

func newCrossBCFixture(t *testing.T) crossBCFixture {
	t.Helper()

	projectRepo := memproject.NewProjectRepository()
	caseFileRepo := newFakeCaseFileRepo()
	gavelspaceRepo := memgavelspace.NewGavelspaceRepository()

	createProject := projectcreate.NewHandler(projectRepo)
	updateGate := updatequalitygate.NewHandler(projectRepo)

	baselines := casefiletest.NewBaselines()
	classifyH := classify.NewHandler(baselines)
	judgeH := judge.NewHandler(caseFileRepo, judgingPolicies(projectRepo))
	finalizeH := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, classifyH, judgeH, nil)
	createCF := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo))
	ingestEv := ingestevidence.NewHandler(caseFileRepo)
	submitH := submit.NewHandler(createCF, ingestEv, finalizeH)

	createGS := gscreate.NewHandler(gavelspaceRepo)
	registerH := gsregister.NewHandler(gavelspaceRepo)

	return crossBCFixture{
		projectRepo:    projectRepo,
		caseFileRepo:   caseFileRepo,
		gavelspaceRepo: gavelspaceRepo,

		createProject:   createProject,
		updateGate:      updateGate,
		submitCaseFile:  submitH,
		createGS:        createGS,
		registerProject: registerH,
	}
}

func TestCrossBC_ProjectGateControlsVerdict(t *testing.T) {
	ctx := context.Background()
	crossFixture := newCrossBCFixture(t)

	createCmd, err := projectcreate.NewCommand(testTenant, "gate-test", "Gate Test", "//gate/...")
	require.NoError(t, err)
	createRes, err := crossFixture.createProject.Execute(ctx, createCmd)
	require.NoError(t, err)
	projectID := createRes.ProjectID

	gateInput := updatequalitygate.Input{
		Rules: []updatequalitygate.RuleInput{
			{
				Subtype: "code_quality",
				Strategy: updatequalitygate.StrategyInput{
					Type: updatequalitygate.StrategyTypeZeroTolerance,
				},
			},
		},
	}
	gateCmd, err := updatequalitygate.NewCommand(testTenant, projectID, gateInput)
	require.NoError(t, err)
	gateRes, err := crossFixture.updateGate.Execute(ctx, gateCmd)
	require.NoError(t, err)
	assert.True(t, gateRes.Changed)

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-gate-1"),
	}
	submitCmd, err := submit.NewCommand(
		testTenant, projectID, "abc123", "main",
		evidences, []string{"fp-gate-1"}, nil,
		evidencedto.ViolationsDelta{}, nil, false, false,
		time.Now().UTC(),
	)
	require.NoError(t, err)

	result, err := crossFixture.submitCaseFile.Execute(ctx, submitCmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	require.NotEmpty(t, result.Verdict.Rulings)
	assert.False(t, result.Verdict.Rulings[0].Passed)
	assert.Contains(t, result.Verdict.Rulings[0].Detail, "1")

	emptyEvidences := []evidencedto.Evidence{
		{
			Subtype:     "code_quality",
			Source:      "test",
			CollectedAt: time.Now().UTC(),
			Findings:    nil,
		},
	}
	passCmd, err := submit.NewCommand(
		testTenant, projectID, "def456", "main",
		emptyEvidences, nil, nil,
		evidencedto.ViolationsDelta{}, nil, false, false,
		time.Now().UTC(),
	)
	require.NoError(t, err)

	passResult, err := crossFixture.submitCaseFile.Execute(ctx, passCmd)
	require.NoError(t, err)

	assert.Equal(t, "pass", passResult.Verdict.Outcome)
}

func TestCrossBC_GavelspaceProjectRegistration(t *testing.T) {
	ctx := context.Background()
	fixture := newCrossBCFixture(t)

	createCmd, err := projectcreate.NewCommand(testTenant, "gs-proj", "GS Project", "//gs/...")
	require.NoError(t, err)
	createRes, err := fixture.createProject.Execute(ctx, createCmd)
	require.NoError(t, err)
	projectID := createRes.ProjectID

	gsCmd, err := gscreate.NewCommand(testTenant, "test-monorepo")
	require.NoError(t, err)
	gsRes, err := fixture.createGS.Execute(ctx, gsCmd)
	require.NoError(t, err)
	assert.Equal(t, "test-monorepo", gsRes.Name)

	regCmd, err := gsregister.NewCommand(testTenant, "test-monorepo", projectID, "//gs/...")
	require.NoError(t, err)
	_, err = fixture.registerProject.Execute(ctx, regCmd)
	require.NoError(t, err)

	gsID, err := valueobjects.NewGavelspaceID("test-monorepo")
	require.NoError(t, err)
	gs, err := fixture.gavelspaceRepo.FindByName(ctx, testTenantID, gsID)
	require.NoError(t, err)

	projects := gs.Projects()
	require.Len(t, projects, 1)
	assert.Equal(t, projectID, projects[0].ID().String())
	assert.Equal(t, "//gs/...", projects[0].TargetPattern())

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-gs-1"),
		buildCoverageEvidence(200, 180),
	}
	submitCmd, err := submit.NewCommand(
		testTenant, projectID, "aaa111", "main",
		evidences, []string{"fp-gs-1"}, nil,
		evidencedto.ViolationsDelta{}, nil, false, false,
		time.Now().UTC(),
	)
	require.NoError(t, err)

	result, err := fixture.submitCaseFile.Execute(ctx, submitCmd)
	require.NoError(t, err)
	assert.NotEmpty(t, result.CaseFileID)
	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, 1, result.Counters.FindingsCount)
	assert.InDelta(t, 90.0, result.Counters.CoveragePercent, 0.001)
}

const testTenant = "22222222-2222-2222-2222-222222222222"

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))
