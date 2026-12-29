package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	gslist "github.com/usegavel/gavel/core/project/application/gavelspace/list"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	gspostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

func TestTheListOfGavelspacesCountsAndPagesAsItWasAtOneMomentWhileAnotherSaveCommits(t *testing.T) {
	testDB := setupDB(t)
	finder := gspostgres.NewGavelspaceFinder(testDB)
	ctx := context.Background()
	insertGavelspaceWithProjects(t, testDB, "first", []projectagg.Project{insertProject(t, testDB, "alpha", "Alpha")})

	writer, err := testDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		err := writer.Rollback()
		assert.True(t, err == nil || errors.Is(err, sql.ErrTxDone))
	})
	_, err = writer.ExecContext(ctx, "LOCK TABLE gavelspace_projects IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)

	type outcome struct {
		items []gslist.GavelspaceSummary
		total int
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		items, total, err := finder.List(ctx, testTenantID, 10, 0)
		done <- outcome{items: items, total: total, err: err}
	}()

	require.Eventually(t, func() bool { return readerWaitsForLinks(ctx, testDB) }, 5*time.Second, 10*time.Millisecond)

	_, err = writer.ExecContext(ctx, "INSERT INTO gavelspaces (name, tenant_id) VALUES ('second', ?)", testTenantID.UUID())
	require.NoError(t, err)
	require.NoError(t, writer.Commit())

	select {
	case read := <-done:
		require.NoError(t, read.err)
		assert.Len(t, read.items, read.total, "the total and the page must be of the same moment")
	case <-time.After(10 * time.Second):
		t.Fatal("the read did not finish")
	}
}

func readerWaitsForLinks(ctx context.Context, testDB *database.DB) bool {
	var waiting int
	err := testDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database()
		  AND wait_event_type = 'Lock'
		  AND query LIKE '%gavelspace_projects%'
		  AND query NOT LIKE '%pg_stat_activity%'
	`).Scan(&waiting)
	return err == nil && waiting > 0
}
