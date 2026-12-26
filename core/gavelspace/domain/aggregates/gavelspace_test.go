package aggregates_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var (
	testTime   = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func TestNewGavelspace(t *testing.T) {
	tests := []struct {
		name      string
		input     gavelspacevo.GavelspaceID
		wantName  string
		wantError bool
	}{
		{name: "valid name", input: mustGavelspaceID(t, "my-workspace"), wantName: "my-workspace"},
		{name: "zero name rejected", input: gavelspacevo.GavelspaceID{}, wantError: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			gspace, err := gavelspaceagg.NewGavelspace(testTenant, tcase.input)

			if tcase.wantError {
				require.Error(t, err)
				assert.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tcase.wantName, gspace.ID().String())
			assert.True(t, testTenant.Equal(gspace.TenantID()))
			assert.Empty(t, gspace.Projects())
			assert.Empty(t, gspace.Events())
		})
	}
}

func TestGavelspaceAddProject(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	projID := projectvo.NewProjectID(uuid.New())
	ref, err := gavelspacevo.NewProjectRef(projID, projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)

	err = gspace.AddProject(ref, testTime)
	require.NoError(t, err)

	projects := gspace.Projects()
	require.Len(t, projects, 1)
	assert.True(t, projID.Equal(projects[0].ID()))
	assert.Equal(t, "//src/...", projects[0].TargetPattern())

	events := gspace.Events()
	require.Len(t, events, 1)
	added, ok := events[0].(gavelspaceagg.ProjectAdded)
	require.True(t, ok)
	assert.Equal(t, "workspace", added.GavelspaceID().String())
	assert.True(t, projID.Equal(added.ProjectID()))
	assert.Equal(t, "//src/...", added.TargetPattern())
}

func TestGavelspaceAddProjectDuplicateTargetPattern(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	ref1, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)
	ref2, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)

	require.NoError(t, gspace.AddProject(ref1, testTime))

	err = gspace.AddProject(ref2, testTime)
	require.Error(t, err)
	assert.ErrorIs(t, err, gavelspacevo.ErrDuplicateTargetPattern)
}

func TestGavelspaceAddProjectDifferentPatterns(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	ref1, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)
	ref2, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//lib/..."))
	require.NoError(t, err)

	require.NoError(t, gspace.AddProject(ref1, testTime))
	require.NoError(t, gspace.AddProject(ref2, testTime))

	projects := gspace.Projects()
	require.Len(t, projects, 2)
}

func TestGavelspaceRemoveProject(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	projID := projectvo.NewProjectID(uuid.New())
	ref, err := gavelspacevo.NewProjectRef(projID, projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)
	require.NoError(t, gspace.AddProject(ref, testTime))
	gspace.ClearEvents()

	err = gspace.RemoveProject(projID, testTime)
	require.NoError(t, err)

	assert.Empty(t, gspace.Projects())

	events := gspace.Events()
	require.Len(t, events, 1)
	removed, ok := events[0].(gavelspaceagg.ProjectRemoved)
	require.True(t, ok)
	assert.Equal(t, "workspace", removed.GavelspaceID().String())
	assert.True(t, projID.Equal(removed.ProjectID()))
}

func TestGavelspaceRemoveProjectNotFound(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	err = gspace.RemoveProject(projectvo.NewProjectID(uuid.New()), testTime)
	require.Error(t, err)
	assert.ErrorIs(t, err, gavelspaceagg.ErrProjectNotFound)
}

func TestGavelspaceProjectsDefensiveCopy(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	projID := projectvo.NewProjectID(uuid.New())
	ref, err := gavelspacevo.NewProjectRef(projID, projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)
	require.NoError(t, gspace.AddProject(ref, testTime))

	projects := gspace.Projects()
	projects[0] = gavelspacevo.ProjectRef{}

	assert.True(t, projID.Equal(gspace.Projects()[0].ID()), "mutating returned slice must not affect aggregate")
}

func TestReconstituteGavelspace(t *testing.T) {
	name, err := gavelspacevo.NewGavelspaceID("workspace")
	require.NoError(t, err)

	t.Run("valid with pre-existing projects", func(t *testing.T) {
		ref1, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
		require.NoError(t, err)
		ref2, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//lib/..."))
		require.NoError(t, err)

		gspace, err := gavelspaceagg.ReconstituteGavelspace(name, testTenant, []gavelspacevo.ProjectRef{ref1, ref2})
		require.NoError(t, err)

		assert.Equal(t, "workspace", gspace.ID().String())
		projects := gspace.Projects()
		require.Len(t, projects, 2)
		assert.Empty(t, gspace.Events())
	})

	t.Run("defensive copy of projects", func(t *testing.T) {
		projID := projectvo.NewProjectID(uuid.New())
		ref, err := gavelspacevo.NewProjectRef(projID, projecttest.TargetPattern(t, "//src/..."))
		require.NoError(t, err)

		input := []gavelspacevo.ProjectRef{ref}
		gspace, err := gavelspaceagg.ReconstituteGavelspace(name, testTenant, input)
		require.NoError(t, err)

		input[0] = gavelspacevo.ProjectRef{}

		assert.True(t, projID.Equal(gspace.Projects()[0].ID()))
	})

	t.Run("zero id rejected", func(t *testing.T) {
		_, err := gavelspaceagg.ReconstituteGavelspace(gavelspacevo.GavelspaceID{}, testTenant, nil)
		require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
	})

	t.Run("zero tenant rejected", func(t *testing.T) {
		_, err := gavelspaceagg.ReconstituteGavelspace(name, tenant.TenantID{}, nil)
		require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
	})

	t.Run("duplicate target pattern rejected", func(t *testing.T) {
		ref1, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
		require.NoError(t, err)
		ref2, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
		require.NoError(t, err)

		_, err = gavelspaceagg.ReconstituteGavelspace(name, testTenant, []gavelspacevo.ProjectRef{ref1, ref2})
		require.Error(t, err)
		assert.ErrorIs(t, err, gavelspacevo.ErrDuplicateTargetPattern)
	})
}

func TestGavelspaceClearEvents(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacetest.ID(t, "workspace"))
	require.NoError(t, err)

	ref, err := gavelspacevo.NewProjectRef(projectvo.NewProjectID(uuid.New()), projecttest.TargetPattern(t, "//src/..."))
	require.NoError(t, err)
	require.NoError(t, gspace.AddProject(ref, testTime))
	require.NotEmpty(t, gspace.Events())

	gspace.ClearEvents()

	assert.Empty(t, gspace.Events())
}

func TestNewGavelspaceRejectsZeroTenant(t *testing.T) {
	_, err := gavelspaceagg.NewGavelspace(tenant.TenantID{}, gavelspacetest.ID(t, "workspace"))
	require.Error(t, err)
	assert.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
}

func mustGavelspaceID(t *testing.T, value string) gavelspacevo.GavelspaceID {
	t.Helper()
	id, err := gavelspacevo.NewGavelspaceID(value)
	require.NoError(t, err)
	return id
}
