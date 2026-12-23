package pipeline_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	ingestcov "github.com/usegavel/gavel/core/casefile/application/ingestcoverage"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/pipeline"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type serverBaseline struct{}

func (serverBaseline) FetchBaseline(_ context.Context, _, _ string) (*preparebaseline.RemoteBaseline, error) {
	return &preparebaseline.RemoteBaseline{Fingerprints: []string{"fp-server"}, HasPrevious: true}, nil
}

type fileFixture struct {
	deps      pipeline.Deps
	baselines preparebaseline.BaselineRepository
	projRepo  *memproject.ProjectRepository
	dir       string
}

func newFileFixture(t *testing.T) fileFixture {
	t.Helper()
	workspace := t.TempDir()
	cfRepo := memcasefile.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	baselines := baselinefile.NewRepository(workspace, getpolicy.NewHandler(projRepo))

	classifyH := classify.NewHandler(baselines)
	judgeH := judge.NewHandler(cfRepo, judgingPolicies(projRepo))
	createCF := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo))
	ingestEv := ingestevidence.NewHandler(cfRepo)
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, classifyH, judgeH, nil)

	return fileFixture{
		deps: pipeline.Deps{
			Log:      slog.Default(),
			Submit:   submit.NewHandler(createCF, ingestEv, finalizeH),
			Findings: ingestfind.NewHandler(map[string]ingestfind.Parser{"sarif": sarif.NewParser()}),
			Coverage: ingestcov.NewHandler(map[string]ingestcov.Parser{"lcov": lcov.NewParser()}),
		},
		baselines: baselines,
		projRepo:  projRepo,
		dir:       filepath.Join(workspace, ".gavel", "baseline", "Test staged"),
	}
}

func (fix fileFixture) writeOwn(t *testing.T, findings, architecture string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(fix.dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(fix.dir, "findings"), []byte(findings), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(fix.dir, "architecture"), []byte(architecture), 0o644))
}

func (fix fileFixture) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fix.dir, name))
	require.NoError(t, err)
	return string(data)
}

func (fix fileFixture) adoptServerBaseline(t *testing.T, projectID, name string) {
	t.Helper()
	cmd, err := preparebaseline.NewCommand(tenant.LocalTenantID.String(), []preparebaseline.ProjectInput{{ID: projectID, Name: name, DefaultBranch: "main"}})
	require.NoError(t, err)
	result, err := preparebaseline.NewHandler(fix.baselines, preparebaseline.WithFetcher(serverBaseline{})).Execute(context.Background(), cmd)
	require.NoError(t, err)
	require.Equal(t, "server", result.Baselines[0].Source)
}

func (fix fileFixture) run(t *testing.T, projectID, name, branch string, options pipeline.Options) {
	t.Helper()
	_, err := pipeline.RunLocal(
		context.Background(), fix.deps, testWorkspace,
		buildCollectedEvidence(t, []string{"fp-current"}, 85.0),
		tenant.LocalTenantID.String(), projectID, name, testCommitSHA, branch, time.Now().UTC(), options,
	)
	require.NoError(t, err)
}

func TestAdoptingTheServerBaselineDoesNotTouchTheFilesWhenTheBaselineIsNotUpdated(t *testing.T) {
	fix := newFileFixture(t)
	proj := mustSeedProject(t, fix.projRepo, "staged")
	fix.writeOwn(t, "fp-local\n", "arch-local\n")

	fix.adoptServerBaseline(t, proj.ID().String(), proj.Name())
	fix.run(t, proj.ID().String(), proj.Name(), "main", pipeline.Options{NoBaselineUpdate: true})

	assert.Equal(t, "fp-local\n", fix.read(t, "findings"))
	assert.Equal(t, "arch-local\n", fix.read(t, "architecture"))
}

func TestAPassingVerdictOnTheDefaultBranchUpdatesTheFilesAfterAdoptingTheServerBaseline(t *testing.T) {
	fix := newFileFixture(t)
	proj := mustSeedProject(t, fix.projRepo, "staged")
	fix.writeOwn(t, "fp-local\n", "arch-local\n")

	fix.adoptServerBaseline(t, proj.ID().String(), proj.Name())
	fix.run(t, proj.ID().String(), proj.Name(), "main", pipeline.Options{})

	assert.Equal(t, "fp-current\n", fix.read(t, "findings"))
}

func TestAdoptingTheServerBaselineDoesNotTouchTheFilesOnAFeatureBranch(t *testing.T) {
	fix := newFileFixture(t)
	proj := mustSeedProject(t, fix.projRepo, "staged")
	fix.writeOwn(t, "fp-local\n", "arch-local\n")

	fix.adoptServerBaseline(t, proj.ID().String(), proj.Name())
	fix.run(t, proj.ID().String(), proj.Name(), "feature", pipeline.Options{})

	assert.Equal(t, "fp-local\n", fix.read(t, "findings"))
	assert.Equal(t, "arch-local\n", fix.read(t, "architecture"))
}
