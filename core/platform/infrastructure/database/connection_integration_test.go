package database_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func TestOpenAndMigrateIdempotent(t *testing.T) {
	dsn := testkit.TestDSN(t)

	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	require.NoError(t, database.Migrate(ctx, db, slog.New(slog.DiscardHandler)))
}

func TestMigrateRecordsSchemaVersion(t *testing.T) {
	db := testkit.TestDB(t)

	version, err := goose.GetDBVersion(db.DB)
	require.NoError(t, err, "Migrate must track applied migrations")
	assert.GreaterOrEqual(t, version, int64(1), "the bootstrap migration must be recorded")
}

func TestMigrateScopesJudicialTablesByTenant(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	for _, table := range []string{"gavelspaces", "projects", "casefiles", "pleadings", "project_baselines"} {
		var hasColumn bool
		err := db.QueryRowContext(ctx,
			`SELECT EXISTS (
				SELECT FROM information_schema.columns
				WHERE table_name = $1 AND column_name = 'tenant_id')`, table).Scan(&hasColumn)
		require.NoError(t, err)
		assert.True(t, hasColumn, "%s must be tenant-scoped with a tenant_id column", table)
	}
}

func TestBeginTxAndCommit(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	dbTx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	_, err = dbTx.ExecContext(ctx, "SELECT 1")
	require.NoError(t, err)

	require.NoError(t, dbTx.Commit())
}

func TestBeginTxAndRollback(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)

	require.NoError(t, tx.Rollback())
}

func TestMigrateSkipsAlreadyMigratedDB(t *testing.T) {
	db := testkit.TestDB(t)
	require.NoError(t, database.Migrate(context.Background(), db, slog.New(slog.DiscardHandler)))
}

func TestMigrateAppliesSchemaToFreshDB(t *testing.T) {
	dsn := testkit.TestDSN(t)
	ctx := context.Background()

	mainDB, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, mainDB.Close()) })

	name := testkit.OwnDatabaseName("test_fresh_migrate")
	_, err = mainDB.DB.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := mainDB.DB.ExecContext(context.Background(), "DROP DATABASE "+name)
		require.NoError(t, dropErr)
	})

	freshDSN := strings.Replace(dsn, "/gaveltest?", "/"+name+"?", 1)
	freshDB, err := database.Open(ctx, freshDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, freshDB.Close()) })

	require.NoError(t, database.Migrate(ctx, freshDB, slog.New(slog.DiscardHandler)))

	var exists bool
	err = freshDB.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT FROM information_schema.tables WHERE table_name = 'iam_tenants')").Scan(&exists)
	require.NoError(t, err)
	assert.True(t, exists)
}

func TestDBQueryRowContext(t *testing.T) {
	db := testkit.TestDB(t)
	var result int
	err := db.QueryRowContext(context.Background(), "SELECT 1").Scan(&result)
	require.NoError(t, err)
	assert.Equal(t, 1, result)
}

func TestMigrateReturnsErrorOnClosedDB(t *testing.T) {
	dsn := testkit.TestDSN(t)
	ctx := context.Background()
	db, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	err = database.Migrate(ctx, db, slog.New(slog.DiscardHandler))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "apply migrations")
}

func TestOpenReturnsErrorOnUnreachableHost(t *testing.T) {
	ctx := context.Background()
	_, err := database.Open(ctx, "postgres://localhost:1/nonexistent?sslmode=disable&connect_timeout=1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ping postgres")
}

func TestBeginTxReturnsErrorOnCancelledContext(t *testing.T) {
	db := testkit.TestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := db.BeginTx(ctx, nil)
	assert.Error(t, err)
}

func TestMigrateReturnsErrorOnSchemaConflict(t *testing.T) {
	dsn := testkit.TestDSN(t)
	ctx := context.Background()

	mainDB, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, mainDB.Close()) })

	name := testkit.OwnDatabaseName("test_schema_conflict")
	_, err = mainDB.DB.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := mainDB.DB.ExecContext(context.Background(), "DROP DATABASE "+name)
		require.NoError(t, dropErr)
	})

	freshDSN := strings.Replace(dsn, "/gaveltest?", "/"+name+"?", 1)
	freshDB, err := database.Open(ctx, freshDSN)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, freshDB.Close()) })

	_, err = freshDB.DB.ExecContext(ctx, "CREATE TABLE projects (id int)")
	require.NoError(t, err)

	err = database.Migrate(ctx, freshDB, slog.New(slog.DiscardHandler))
	require.Error(t, err)
}

func TestTxRebindNonPostgres(t *testing.T) {
	pgDB := testkit.TestDB(t)
	nonPgDB := database.NewDB(pgDB.DB, "mysql")
	ctx := context.Background()

	tx, err := nonPgDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tx.Rollback()) })

	var result int
	err = tx.QueryRowContext(ctx, "SELECT 1").Scan(&result)
	require.NoError(t, err)
	assert.Equal(t, 1, result)
}

func TestDBQueryContext(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	rows, err := db.QueryContext(ctx, "SELECT 1")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, rows.Close()) })
	require.True(t, rows.Next())
	require.NoError(t, rows.Err())
}

func TestTxQueryContext(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tx.Rollback()) })

	rows, err := tx.QueryContext(ctx, "SELECT 1")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, rows.Close()) })
	require.True(t, rows.Next())
	require.NoError(t, rows.Err())
}

func TestTxRebindPostgres(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tx.Rollback()) })

	var result int
	err = tx.QueryRowContext(ctx, "SELECT ?::int", 42).Scan(&result)
	require.NoError(t, err)
	require.Equal(t, 42, result)
}
