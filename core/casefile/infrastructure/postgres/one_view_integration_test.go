package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func lockingTable(t *testing.T, testDB *dbpkg.DB, table string) *dbpkg.Tx {
	t.Helper()
	writer, err := testDB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		err := writer.Rollback()
		assert.True(t, err == nil || errors.Is(err, sql.ErrTxDone))
	})
	_, err = writer.ExecContext(context.Background(), "LOCK TABLE "+table+" IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	return writer
}

func readerWaitsOn(ctx context.Context, testDB *dbpkg.DB, queryFragment string) bool {
	var waiting int
	err := testDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database()
		  AND wait_event_type = 'Lock'
		  AND query LIKE ?
		  AND query NOT LIKE '%pg_stat_activity%'
	`, "%"+queryFragment+"%").Scan(&waiting)
	return err == nil && waiting > 0
}

func awaitRead[T any](t *testing.T, done <-chan T) T {
	t.Helper()
	select {
	case read := <-done:
		return read
	case <-time.After(10 * time.Second):
		t.Fatal("the read did not finish")
		var none T
		return none
	}
}

func TestACaseFileIsReadAsItWasAtOneMomentWhileAnotherWriteCommits(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	finder := casefilepostgres.NewCaseFileFinder(testDB)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	judged, err := judgedCaseFile(t, repo, caseFile, newTestVerdict(t))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, judged))

	writer := lockingTable(t, testDB, "rulings")
	type outcome struct {
		verdict string
		rulings int
		err     error
	}
	done := make(chan outcome, 1)
	go func() {
		detail, err := finder.GetByID(ctx, testTenantID, judged.ID())
		if err != nil {
			done <- outcome{err: err}
			return
		}
		done <- outcome{verdict: detail.VerdictOutcome, rulings: len(detail.Rulings)}
	}()
	require.Eventually(t, func() bool { return readerWaitsOn(ctx, testDB, "FROM rulings") }, 5*time.Second, 10*time.Millisecond)

	_, err = writer.ExecContext(ctx, "UPDATE casefiles SET verdict_outcome = 'pass' WHERE id = ?", judged.ID().UUID())
	require.NoError(t, err)
	_, err = writer.ExecContext(ctx, "DELETE FROM rulings WHERE casefile_id = ?", judged.ID().UUID())
	require.NoError(t, err)
	require.NoError(t, writer.Commit())

	read := awaitRead(t, done)
	require.NoError(t, read.err)
	assert.Contains(t, []outcome{{verdict: "fail", rulings: 2}, {verdict: "pass", rulings: 0}}, read, "the read must be all before or all after the write")
}

func TestTheListOfCaseFilesCountsWhatItPages(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	finder := casefilepostgres.NewCaseFileFinder(testDB)
	ctx := context.Background()
	first := newTestCaseFile(t, project.ID(), "first", "main")
	require.NoError(t, repo.Save(ctx, first))
	require.NoError(t, repo.Save(ctx, newTestCaseFile(t, project.ID(), "second", "main")))

	writer := lockingTable(t, testDB, "casefiles")
	type outcome struct {
		total int
		items int
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		items, total, err := finder.List(ctx, testTenantID, casefilelist.Filters{}, 100, 0)
		done <- outcome{total: total, items: len(items), err: err}
	}()
	require.Eventually(t, func() bool { return readerWaitsOn(ctx, testDB, "FROM casefiles c") }, 5*time.Second, 10*time.Millisecond)

	_, err := writer.ExecContext(ctx, "DELETE FROM casefiles WHERE id = ?", first.ID().UUID())
	require.NoError(t, err)
	require.NoError(t, writer.Commit())

	read := awaitRead(t, done)
	require.NoError(t, read.err)
	assert.Equal(t, read.total, read.items, "the total counts what the page shows")
	assert.Contains(t, []int{1, 2}, read.items)
}

func TestTheListOfFindingsCountsWhatItPages(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	finder := casefilepostgres.NewFindingFinder(testDB)
	ctx := context.Background()
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	writer := lockingTable(t, testDB, "evidences")
	type outcome struct {
		total int
		items int
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		items, total, err := finder.List(ctx, testTenantID, findinglist.Filters{CaseFileID: caseFile.ID()}, 100, 0)
		done <- outcome{total: total, items: len(items), err: err}
	}()
	require.Eventually(t, func() bool { return readerWaitsOn(ctx, testDB, "JOIN evidences") }, 5*time.Second, 10*time.Millisecond)

	_, err := writer.ExecContext(ctx, "DELETE FROM findings WHERE casefile_id = ? AND fingerprint = 'fp-bbb'", caseFile.ID().UUID())
	require.NoError(t, err)
	require.NoError(t, writer.Commit())

	read := awaitRead(t, done)
	require.NoError(t, read.err)
	assert.Equal(t, read.total, read.items, "the total counts what the page shows")
	assert.Contains(t, []int{1, 2}, read.items)
}

func TestAReadCancelledWhileItWaitsAnswersTheCancellationAloneNotTheEndOfTheTransaction(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	finder := casefilepostgres.NewCaseFileFinder(testDB)
	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
	judged, err := judgedCaseFile(t, repo, caseFile, newTestVerdict(t))
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	lockingTable(t, testDB, "rulings")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := finder.GetByID(ctx, testTenantID, judged.ID())
		done <- err
	}()
	require.Eventually(t, func() bool { return readerWaitsOn(context.Background(), testDB, "FROM rulings") }, 5*time.Second, 10*time.Millisecond)

	cancel()

	err = awaitRead(t, done)
	require.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), "transaction has already been")
}
