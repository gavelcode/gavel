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
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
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

func TestStoredProjectDataThatCannotBeReadIsAFaultOfTheServerInEveryFinder(t *testing.T) {
	ctx := context.Background()
	asked := func(project projectagg.Project) []valueobjects.ProjectID {
		return []valueobjects.ProjectID{project.ID()}
	}
	finders := map[string]func(*database.DB, projectagg.Project) error{
		"GetByKey": func(db *database.DB, project projectagg.Project) error {
			_, err := projectpostgres.NewProjectFinder(db).GetByKey(ctx, testTenantID, project.Key().String())
			return err
		},
		"List": func(db *database.DB, project projectagg.Project) error {
			_, _, err := projectpostgres.NewProjectFinder(db).List(ctx, testTenantID, 10, 0)
			return err
		},
		"SummariesOf": func(db *database.DB, project projectagg.Project) error {
			_, err := projectpostgres.NewProjectFinder(db).SummariesOf(ctx, testTenantID, asked(project))
			return err
		},
	}
	breakages := map[string]string{
		"created_at": "UPDATE projects SET created_at = 'not-a-date' WHERE id = '%s'",
	}
	for breakage, statement := range breakages {
		for finder, read := range finders {
			t.Run(breakage+" through "+finder, func(t *testing.T) {
				testDB := setupDB(t)
				project := savedProject(t, testDB, "stored")
				_, err := testDB.ExecContext(ctx, fmt.Sprintf(statement, project.ID().String()))
				require.NoError(t, err)

				err = read(testDB, project)

				require.Error(t, err)
				assert.Equal(t, failure.Internal, failure.Of(err))
			})
		}
	}
}

func TestGetByKeyOfAProjectWithAStoredRuleThatIsNoLongerValidIsAFaultOfTheServer(t *testing.T) {
	ctx := context.Background()
	testDB := setupDB(t)
	project := savedProject(t, testDB, "old-rule")
	_, err := testDB.ExecContext(ctx, `
		INSERT INTO project_quality_gate_rules (project_id, subtype, strategy_type, strategy_params, sort_order)
		VALUES (?, 'coverage', 'min_percentage', '{"min": 180}', 0)
	`, uuid.MustParse(project.ID().String()))
	require.NoError(t, err)

	_, err = projectpostgres.NewProjectFinder(testDB).GetByKey(ctx, testTenantID, "old-rule")

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.Contains(t, err.Error(), "stored project "+project.ID().String()+" cannot be read: ")
}
