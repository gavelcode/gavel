package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func TestWithinJoinsTheTransactionOfTheContextAndCommitsOnce(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()

	err := database.Within(ctx, db, func(outer context.Context, first *database.Tx) error {
		return database.Within(outer, db, func(_ context.Context, second *database.Tx) error {
			assert.Same(t, first, second)
			return nil
		})
	})

	require.NoError(t, err)
}

func TestWithinRollsBackWhatAJoinedWorkWroteWhenTheOuterWorkFails(t *testing.T) {
	db := testkit.TestDB(t)
	ctx := context.Background()
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS within_probe (id INTEGER)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `DELETE FROM within_probe`)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), `DROP TABLE IF EXISTS within_probe`) })
	refused := errors.New("the outer work failed")

	err = database.Within(ctx, db, func(outer context.Context, _ *database.Tx) error {
		require.NoError(t, database.Within(outer, db, func(_ context.Context, inner *database.Tx) error {
			_, writeErr := inner.ExecContext(outer, `INSERT INTO within_probe VALUES (1)`)
			return writeErr
		}))
		return refused
	})

	require.ErrorIs(t, err, refused)
	var rows int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM within_probe`).Scan(&rows))
	assert.Zero(t, rows)
}
