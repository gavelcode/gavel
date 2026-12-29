package database_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

func probeTable(t *testing.T, connection *database.DB) {
	t.Helper()
	_, err := connection.ExecContext(context.Background(), "DROP TABLE IF EXISTS one_view_probe; CREATE TABLE one_view_probe (n INTEGER)")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := connection.ExecContext(context.Background(), "DROP TABLE one_view_probe")
		require.NoError(t, dropErr)
	})
}

func probeCount(t *testing.T, transaction *database.Tx) int {
	t.Helper()
	var count int
	require.NoError(t, transaction.QueryRowContext(context.Background(), "SELECT count(*) FROM one_view_probe").Scan(&count))
	return count
}

func TestReadInOneViewSeesTheSameMomentInEveryReadWhileOthersWrite(t *testing.T) {
	pool := testkit.TestDB(t)
	probeTable(t, pool)

	var before, after int
	err := database.ReadInOneView(context.Background(), pool, "the probe", func(transaction *database.Tx) error {
		before = probeCount(t, transaction)
		_, err := pool.ExecContext(context.Background(), "INSERT INTO one_view_probe (n) VALUES (1)")
		require.NoError(t, err)
		after = probeCount(t, transaction)
		return nil
	})

	require.NoError(t, err)
	assert.Equal(t, 0, before)
	assert.Equal(t, 0, after)
}

func TestReadInOneViewDoesNotWrite(t *testing.T) {
	pool := testkit.TestDB(t)
	probeTable(t, pool)

	err := database.ReadInOneView(context.Background(), pool, "the probe", func(transaction *database.Tx) error {
		_, err := transaction.ExecContext(context.Background(), "INSERT INTO one_view_probe (n) VALUES (1)")
		if err != nil {
			return fmt.Errorf("insert into the probe: %w", err)
		}
		return nil
	})

	require.Error(t, err)
}

func TestReadInOneViewReturnsWhatTheReadReturns(t *testing.T) {
	pool := testkit.TestDB(t)

	err := database.ReadInOneView(context.Background(), pool, "the probe", func(*database.Tx) error { return assert.AnError })

	require.ErrorIs(t, err, assert.AnError)
}

func TestReadInOneViewSaysWhatItCouldNotReadWhenItCannotBegin(t *testing.T) {
	pool := testkit.TestDB(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	err := database.ReadInOneView(cancelled, pool, "the probe", func(*database.Tx) error { return nil })

	require.ErrorContains(t, err, "begin read of the probe")
}
