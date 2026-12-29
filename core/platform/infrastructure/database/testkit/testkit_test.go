package testkit_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func TestTestDBGivesAMigratedDatabaseWithNothingInAnyTable(t *testing.T) {
	pool := testkit.TestDB(t)

	rows, err := pool.QueryContext(context.Background(), `
		SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relname <> 'goose_db_version'`)
	require.NoError(t, err)
	var tables []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.NotEmpty(t, tables, "the database is migrated")

	for _, name := range tables {
		var count int
		require.NoError(t, pool.QueryRowContext(context.Background(), "SELECT count(*) FROM "+name).Scan(&count))
		assert.Zero(t, count, name)
	}
}

func TestStartPostgresContainerReturnsErrorOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := testkit.StartPostgresContainer(ctx)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "container runtime unavailable")
}
