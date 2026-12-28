package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	gspostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func requireInternal(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func TestStoredGavelspacesThatCannotBeReadAreAFaultOfTheServer(t *testing.T) {
	findByName := func(t *testing.T, testDB *database.DB, stored gavelspaceagg.Gavelspace) {
		t.Helper()
		_, err := gspostgres.NewRepository(testDB).FindByName(context.Background(), testTenantID, stored.ID())
		requireInternal(t, err)
	}
	getByName := func(t *testing.T, testDB *database.DB, stored gavelspaceagg.Gavelspace) {
		t.Helper()
		_, err := gspostgres.NewGavelspaceFinder(testDB).GetByName(context.Background(), testTenantID, stored.ID().String())
		requireInternal(t, err)
	}
	list := func(t *testing.T, testDB *database.DB, _ gavelspaceagg.Gavelspace) {
		t.Helper()
		_, _, err := gspostgres.NewGavelspaceFinder(testDB).List(context.Background(), testTenantID, 10, 0)
		requireInternal(t, err)
	}
	cases := []struct {
		breakage  string
		statement string
		read      func(*testing.T, *database.DB, gavelspaceagg.Gavelspace)
	}{
		{"a version of zero through find by name", `UPDATE gavelspaces SET version = 0`, findByName},
		{"a creation date that is not one through get by name", `UPDATE gavelspaces SET created_at = 'not-a-date'`, getByName},
		{"a creation date that is not one through list", `UPDATE gavelspaces SET created_at = 'not-a-date'`, list},
	}
	for _, scenario := range cases {
		t.Run(scenario.breakage, func(t *testing.T) {
			testDB := setupDB(t)
			stored, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"), time.Now().UTC())
			require.NoError(t, err)
			require.NoError(t, gspostgres.NewRepository(testDB).Save(context.Background(), stored))
			_, err = testDB.ExecContext(context.Background(), scenario.statement)
			require.NoError(t, err)

			scenario.read(t, testDB, stored)
		})
	}
}
