package gavelspace_test

import (
	"testing"
	"time"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

var (
	testTime   = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	later      = testTime.Add(time.Hour)
	testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func newProjectID() projectvo.ProjectID { return projectvo.NewProjectID(uuid.New()) }

func newGavelspace(t *testing.T) gavelspaceagg.Gavelspace {
	t.Helper()
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, projecttest.GavelspaceID(t, "workspace"), testTime)
	require.NoError(t, err)
	gspace.ClearEvents()
	return gspace
}

func TestNewGavelspace(t *testing.T) {
	gspace, err := gavelspaceagg.NewGavelspace(testTenant, projecttest.GavelspaceID(t, "my-workspace"), testTime)

	require.NoError(t, err)
	assert.Equal(t, "my-workspace", gspace.ID().String())
	assert.True(t, testTenant.Equal(gspace.TenantID()))
	assert.Empty(t, gspace.Projects())
	assert.Equal(t, 0, gspace.Version())
	events := gspace.Events()
	require.Len(t, events, 1)
	created, ok := events[0].(gavelspaceagg.Created)
	require.True(t, ok)
	assert.Equal(t, "my-workspace", created.GavelspaceID().String())
	assert.Equal(t, gavelspaceagg.EventNameCreated, created.EventName())
	assert.Equal(t, testTime, created.OccurredAt())
}

func TestNewGavelspaceRejectsWhatHasNoIdentity(t *testing.T) {
	_, err := gavelspaceagg.NewGavelspace(testTenant, gavelspacevo.GavelspaceID{}, testTime)
	require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)

	_, err = gavelspaceagg.NewGavelspace(tenant.TenantID{}, projecttest.GavelspaceID(t, "workspace"), testTime)
	require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
}

func TestRegisterAddsAProjectOnceAndSaysSo(t *testing.T) {
	gspace := newGavelspace(t)
	project := newProjectID()

	require.NoError(t, gspace.Register(project, testTime))

	require.Len(t, gspace.Projects(), 1)
	assert.True(t, project.Equal(gspace.Projects()[0]))
	events := gspace.Events()
	require.Len(t, events, 1)
	added, ok := events[0].(gavelspaceagg.ProjectAdded)
	require.True(t, ok)
	assert.Equal(t, "workspace", added.GavelspaceID().String())
	assert.True(t, project.Equal(added.ProjectID()))
	assert.Equal(t, testTime, added.OccurredAt())

	err := gspace.Register(project, later)
	require.ErrorIs(t, err, gavelspaceagg.ErrProjectAlreadyRegistered)
	assert.Len(t, gspace.Projects(), 1)
	assert.Len(t, gspace.Events(), 1)
}

func TestRegisterRefusesAZeroProject(t *testing.T) {
	gspace := newGavelspace(t)

	err := gspace.Register(projectvo.ProjectID{}, testTime)

	require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
	assert.Empty(t, gspace.Projects())
}

func TestAdoptAddsOnlyTheMissingOnesAndSaysWhich(t *testing.T) {
	gspace := newGavelspace(t)
	kept, fresh, another := newProjectID(), newProjectID(), newProjectID()
	require.NoError(t, gspace.Register(kept, testTime))
	gspace.ClearEvents()

	added, err := gspace.Adopt([]projectvo.ProjectID{kept, fresh, another, fresh}, later)

	require.NoError(t, err)
	require.Len(t, added, 2)
	assert.True(t, fresh.Equal(added[0]))
	assert.True(t, another.Equal(added[1]))
	assert.Len(t, gspace.Projects(), 3)
	events := gspace.Events()
	require.Len(t, events, 2)
	for _, raised := range events {
		assert.IsType(t, gavelspaceagg.ProjectAdded{}, raised)
		assert.Equal(t, later, raised.OccurredAt())
	}
}

func TestAdoptNeverRemovesAndAddingNothingIsNotAnError(t *testing.T) {
	gspace := newGavelspace(t)
	kept := newProjectID()
	require.NoError(t, gspace.Register(kept, testTime))
	gspace.ClearEvents()

	added, err := gspace.Adopt(nil, later)

	require.NoError(t, err)
	assert.Empty(t, added)
	assert.Len(t, gspace.Projects(), 1)
	assert.Empty(t, gspace.Events())
}

func TestAdoptRefusesAZeroProjectAndChangesNothing(t *testing.T) {
	gspace := newGavelspace(t)

	_, err := gspace.Adopt([]projectvo.ProjectID{newProjectID(), {}}, later)

	require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
	assert.Empty(t, gspace.Projects())
	assert.Empty(t, gspace.Events())
}

func TestRemoveTakesTheProjectOutAndSaysSo(t *testing.T) {
	gspace := newGavelspace(t)
	project, other := newProjectID(), newProjectID()
	require.NoError(t, gspace.Register(project, testTime))
	require.NoError(t, gspace.Register(other, testTime))
	gspace.ClearEvents()

	require.NoError(t, gspace.Remove(project, later))

	require.Len(t, gspace.Projects(), 1)
	assert.True(t, other.Equal(gspace.Projects()[0]))
	events := gspace.Events()
	require.Len(t, events, 1)
	removed, ok := events[0].(gavelspaceagg.ProjectRemoved)
	require.True(t, ok)
	assert.Equal(t, "workspace", removed.GavelspaceID().String())
	assert.True(t, project.Equal(removed.ProjectID()))
}

func TestRemoveOfAProjectThatIsNotThereIsRefused(t *testing.T) {
	gspace := newGavelspace(t)

	err := gspace.Remove(newProjectID(), testTime)

	require.ErrorIs(t, err, gavelspaceagg.ErrProjectNotRegistered)
}

func TestRemoveDoesNotChangeWhatSomebodyElseHolds(t *testing.T) {
	gspace := newGavelspace(t)
	first, second, third := newProjectID(), newProjectID(), newProjectID()
	for _, project := range []projectvo.ProjectID{first, second, third} {
		require.NoError(t, gspace.Register(project, testTime))
	}
	held := gspace.Projects()

	require.NoError(t, gspace.Remove(first, later))

	assert.True(t, first.Equal(held[0]))
	assert.True(t, second.Equal(held[1]))
	assert.True(t, third.Equal(held[2]))
}

func TestProjectsIsACopy(t *testing.T) {
	gspace := newGavelspace(t)
	project := newProjectID()
	require.NoError(t, gspace.Register(project, testTime))

	projects := gspace.Projects()
	projects[0] = projectvo.ProjectID{}

	assert.True(t, project.Equal(gspace.Projects()[0]))
}

func TestReconstituteGavelspace(t *testing.T) {
	name := projecttest.GavelspaceID(t, "workspace")

	t.Run("keeps what was stored without events", func(t *testing.T) {
		first, second := newProjectID(), newProjectID()

		gspace, err := gavelspaceagg.ReconstituteGavelspace(name, testTenant, []projectvo.ProjectID{first, second}, 3)

		require.NoError(t, err)
		assert.Equal(t, "workspace", gspace.ID().String())
		assert.Equal(t, 3, gspace.Version())
		assert.Len(t, gspace.Projects(), 2)
		assert.Empty(t, gspace.Events())
	})

	t.Run("copies the projects it is given", func(t *testing.T) {
		project := newProjectID()
		input := []projectvo.ProjectID{project}

		gspace, err := gavelspaceagg.ReconstituteGavelspace(name, testTenant, input, 1)

		require.NoError(t, err)
		input[0] = projectvo.ProjectID{}
		assert.True(t, project.Equal(gspace.Projects()[0]))
	})

	t.Run("refuses what cannot have been stored", func(t *testing.T) {
		project := newProjectID()
		cases := []struct {
			name     string
			id       gavelspacevo.GavelspaceID
			tenantID tenant.TenantID
			projects []projectvo.ProjectID
			version  int
		}{
			{name: "zero id", id: gavelspacevo.GavelspaceID{}, tenantID: testTenant, version: 1},
			{name: "zero tenant", id: name, tenantID: tenant.TenantID{}, version: 1},
			{name: "version zero", id: name, tenantID: testTenant, version: 0},
			{name: "negative version", id: name, tenantID: testTenant, version: -1},
			{name: "zero project", id: name, tenantID: testTenant, projects: []projectvo.ProjectID{{}}, version: 1},
			{name: "project twice", id: name, tenantID: testTenant, projects: []projectvo.ProjectID{project, project}, version: 1},
		}
		for _, tcase := range cases {
			t.Run(tcase.name, func(t *testing.T) {
				_, err := gavelspaceagg.ReconstituteGavelspace(tcase.id, tcase.tenantID, tcase.projects, tcase.version)

				require.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
			})
		}
	})
}

func TestClearEvents(t *testing.T) {
	gspace := newGavelspace(t)
	require.NoError(t, gspace.Register(newProjectID(), testTime))
	require.NotEmpty(t, gspace.Events())

	gspace.ClearEvents()

	assert.Empty(t, gspace.Events())
}
