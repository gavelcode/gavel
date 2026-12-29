package postgres_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func savedProject(t *testing.T, testDB *database.DB, key string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, "Stored"), projecttest.TargetPattern(t, "//..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(testDB).Save(context.Background(), project))
	return project
}

func requireInternal(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func TestStoredProjectDataThatCannotBeReadIsAFaultOfTheServerInEveryFinder(t *testing.T) {
	finders := map[string]func(*testing.T, *database.DB, projectagg.Project){
		"GetByKey": func(t *testing.T, testDB *database.DB, project projectagg.Project) {
			t.Helper()
			_, err := projectpostgres.NewProjectFinder(testDB).GetByKey(context.Background(), testTenantID, project.Key().String())
			requireInternal(t, err)
		},
		"List": func(t *testing.T, testDB *database.DB, _ projectagg.Project) {
			t.Helper()
			_, _, err := projectpostgres.NewProjectFinder(testDB).List(context.Background(), testTenantID, 10, 0)
			requireInternal(t, err)
		},
		"SummariesOrderedByName": func(t *testing.T, testDB *database.DB, project projectagg.Project) {
			t.Helper()
			_, err := projectpostgres.NewProjectFinder(testDB).SummariesOrderedByName(context.Background(), testTenantID, []valueobjects.ProjectID{project.ID()})
			requireInternal(t, err)
		},
	}
	for finder, read := range finders {
		t.Run("created_at through "+finder, func(t *testing.T) {
			testDB := setupDB(t)
			project := savedProject(t, testDB, "stored")
			_, err := testDB.ExecContext(context.Background(), fmt.Sprintf("UPDATE projects SET created_at = 'not-a-date' WHERE id = '%s'", project.ID().String()))
			require.NoError(t, err)

			read(t, testDB, project)
		})
	}
}

func TestGetByKeyOfAProjectWithAStoredRuleThatIsNoLongerValidIsAFaultOfTheServer(t *testing.T) {
	testDB := setupDB(t)
	project := savedProject(t, testDB, "old-rule")
	_, err := testDB.ExecContext(context.Background(), `
		INSERT INTO project_quality_gate_rules (project_id, subtype, strategy_type, strategy_params, sort_order)
		VALUES (?, 'coverage', 'min_percentage', '{"min": 180}', 0)
	`, uuid.MustParse(project.ID().String()))
	require.NoError(t, err)

	_, err = projectpostgres.NewProjectFinder(testDB).GetByKey(context.Background(), testTenantID, "old-rule")

	requireInternal(t, err)
	assert.Contains(t, err.Error(), "stored project "+project.ID().String()+" cannot be read: ")
}
