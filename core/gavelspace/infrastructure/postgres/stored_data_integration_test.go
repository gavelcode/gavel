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

func TestStoredGavelspacesThatCannotBeReadAreAFaultOfTheServer(t *testing.T) {
	ctx := context.Background()
	reads := map[string]func(*database.DB, gavelspaceagg.Gavelspace) error{
		"find by name": func(db *database.DB, stored gavelspaceagg.Gavelspace) error {
			_, err := gspostgres.NewRepository(db).FindByName(ctx, testTenantID, stored.ID())
			return err
		},
		"get by name": func(db *database.DB, stored gavelspaceagg.Gavelspace) error {
			_, err := gspostgres.NewGavelspaceFinder(db).GetByName(ctx, testTenantID, stored.ID().String())
			return err
		},
		"list": func(db *database.DB, _ gavelspaceagg.Gavelspace) error {
			_, _, err := gspostgres.NewGavelspaceFinder(db).List(ctx, testTenantID, 10, 0)
			return err
		},
	}
	cases := []struct {
		breakage  string
		statement string
		reads     []string
	}{
		{"a version of zero", `UPDATE gavelspaces SET version = 0`, []string{"find by name"}},
		{"a creation date that is not one", `UPDATE gavelspaces SET created_at = 'not-a-date'`, []string{"get by name", "list"}},
	}
	for _, scenario := range cases {
		for _, name := range scenario.reads {
			t.Run(scenario.breakage+" through "+name, func(t *testing.T) {
				db := setupDB(t)
				now := time.Now().UTC()
				stored, err := gavelspaceagg.NewGavelspace(testTenantID, gavelspacetest.ID(t, "my-monorepo"), now)
				require.NoError(t, err)
				require.NoError(t, gspostgres.NewRepository(db).Save(ctx, stored))
				_, err = db.ExecContext(ctx, scenario.statement)
				require.NoError(t, err)

				err = reads[name](db, stored)

				require.Error(t, err)
				assert.Equal(t, failure.Internal, failure.Of(err))
			})
		}
	}
}
