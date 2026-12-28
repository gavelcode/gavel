package database_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func TestWithinJoinsTheTransactionOfTheContextAndCommitsOnce(t *testing.T) {
	pool := testkit.TestDB(t)
	ctx := context.Background()

	err := database.Within(ctx, pool, func(outer context.Context, first *database.Tx) error {
		return database.Within(outer, pool, func(_ context.Context, second *database.Tx) error {
			assert.Same(t, first, second)
			return nil
		})
	})

	require.NoError(t, err)
}

func TestWithinRollsBackWhatAJoinedWorkWroteWhenTheOuterWorkFails(t *testing.T) {
	pool := testkit.TestDB(t)
	ctx := context.Background()
	_, err := pool.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS within_probe (id INTEGER)`)
	require.NoError(t, err)
	_, err = pool.ExecContext(ctx, `DELETE FROM within_probe`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := pool.ExecContext(context.Background(), `DROP TABLE IF EXISTS within_probe`)
		require.NoError(t, dropErr)
	})
	refused := errors.New("the outer work failed")

	err = database.Within(ctx, pool, func(outer context.Context, _ *database.Tx) error {
		require.NoError(t, database.Within(outer, pool, func(_ context.Context, inner *database.Tx) error {
			_, writeErr := inner.ExecContext(outer, `INSERT INTO within_probe VALUES (1)`)
			if writeErr != nil {
				return fmt.Errorf("write the probe row: %w", writeErr)
			}
			return nil
		}))
		return refused
	})

	require.ErrorIs(t, err, refused)
	var rows int
	require.NoError(t, pool.QueryRowContext(ctx, `SELECT COUNT(*) FROM within_probe`).Scan(&rows))
	assert.Zero(t, rows)
}
