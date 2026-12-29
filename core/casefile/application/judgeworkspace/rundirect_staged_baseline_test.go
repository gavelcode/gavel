package judgeworkspace_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type serverBaseline struct{}

func (serverBaseline) DefaultBranch(context.Context, string) (string, error) {
	return "", preparebaseline.ErrRemoteProjectNotFound
}

func (serverBaseline) FetchBaseline(_ context.Context, _ string) (*preparebaseline.RemoteBaseline, error) {
	return &preparebaseline.RemoteBaseline{Fingerprints: map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp-server"}}, HasPrevious: true}, nil
}

type fileFixture struct {
	deps      judgeworkspace.Deps
	baselines preparebaseline.BaselineRepository
	projRepo  *memproject.ProjectRepository
	dir       string
}

func newFileFixture(t *testing.T) fileFixture {
	t.Helper()
	workspace := t.TempDir()
	cfRepo := memcasefile.NewCaseFileRepository()
	projRepo := memproject.NewProjectRepository()
	baselines := baselinefile.NewRepository(workspace, getpolicy.NewHandler(memproject.NewPolicyFinder(projRepo)))

	createCF := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), memcasefile.LocalRegistry{})
	ingestEv := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines))

	return fileFixture{
		deps: judgeworkspace.Deps{
			Log:    slog.Default(),
			Submit: submit.NewHandler(createCF, ingestEv, finalizeH),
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
	cmd, err := preparebaseline.NewCommand(tenant.LocalTenantID.String(), []preparebaseline.ProjectInput{{ID: projectID, Key: name, Name: name, DefaultBranch: "main"}})
	require.NoError(t, err)
	result, err := preparebaseline.NewHandler(fix.baselines, preparebaseline.WithFetcher(serverBaseline{})).Execute(context.Background(), cmd)
	require.NoError(t, err)
	require.Equal(t, "server", result.Baselines[0].Source)
}

func (fix fileFixture) run(t *testing.T, projectID, name, branch string, options judgeworkspace.Options) {
	t.Helper()
	_, err := judgeworkspace.RunLocal(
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

	fix.adoptServerBaseline(t, proj.ID().String(), proj.Name().String())
	fix.run(t, proj.ID().String(), proj.Name().String(), "main", judgeworkspace.Options{NoBaselineUpdate: true})

	assert.Equal(t, "fp-local\n", fix.read(t, "findings"))
	assert.Equal(t, "arch-local\n", fix.read(t, "architecture"))
}

func TestAPassingVerdictOnTheDefaultBranchLeavesTheFilesAloneAfterAdoptingTheServerBaseline(t *testing.T) {
	for name, options := range map[string]judgeworkspace.Options{"full": {}, "quick": {Quick: true}} {
		t.Run(name, func(t *testing.T) {
			fix := newFileFixture(t)
			proj := mustSeedProject(t, fix.projRepo, "staged")
			fix.writeOwn(t, "fp-local\n", "arch-local\n")
			require.NoError(t, os.WriteFile(filepath.Join(fix.dir, "coverage"), []byte("70.0\n"), 0o644))

			fix.adoptServerBaseline(t, proj.ID().String(), proj.Name().String())
			fix.run(t, proj.ID().String(), proj.Name().String(), "main", options)

			assert.Equal(t, "fp-local\n", fix.read(t, "findings"))
			assert.Equal(t, "arch-local\n", fix.read(t, "architecture"))
			assert.Equal(t, "70.0\n", fix.read(t, "coverage"))
		})
	}
}

func TestAdoptingTheServerBaselineDoesNotTouchTheFilesOnAFeatureBranch(t *testing.T) {
	fix := newFileFixture(t)
	proj := mustSeedProject(t, fix.projRepo, "staged")
	fix.writeOwn(t, "fp-local\n", "arch-local\n")

	fix.adoptServerBaseline(t, proj.ID().String(), proj.Name().String())
	fix.run(t, proj.ID().String(), proj.Name().String(), "feature", judgeworkspace.Options{})

	assert.Equal(t, "fp-local\n", fix.read(t, "findings"))
	assert.Equal(t, "arch-local\n", fix.read(t, "architecture"))
}
