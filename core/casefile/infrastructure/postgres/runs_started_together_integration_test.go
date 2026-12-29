package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
)

func TestTheRunThatStartedLastStaysWhenSixRunsOfOneCommitStartInTheSameSecond(t *testing.T) {
	for trial := range 8 {
		t.Run(fmt.Sprintf("trial %d", trial), func(t *testing.T) {
			testDB := setupDB(t)
			project := insertProjectNamed(t, testDB, testTenantID, "alpha")
			ctx := context.Background()
			second := time.Date(2026, 3, 1, 10, 0, 7, 0, time.UTC)
			var newest casefileagg.CaseFile
			for _, offset := range []int{3, 0, 5, 1, 4, 2} {
				run := newCaseFileAt(t, project.ID(), "same-second", "main", second.Add(time.Duration(offset)*100*time.Millisecond))
				judged := saveJudgedRun(t, testDB, run)
				if offset == 5 {
					newest = judged
				}
			}

			listed, _, err := casefilepostgres.NewCaseFileFinder(testDB).List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
			require.NoError(t, err)
			require.Len(t, listed, 6)
			assert.Equal(t, newest.ID().String(), listed[0].ID, "the run that started last is the first")

			require.NoError(t, casefilepostgres.NewRepository(testDB).ReplaceEarlierRuns(ctx, newest))
			left, total, err := casefilepostgres.NewCaseFileFinder(testDB).List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
			require.NoError(t, err)
			require.Equal(t, 1, total)
			assert.Equal(t, newest.ID().String(), left[0].ID)
		})
	}
}

func TestTheRunOpenedLastStaysWhenSixRunsStartAtTheSameMoment(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	ctx := context.Background()
	moment := time.Date(2026, 3, 1, 10, 0, 7, 0, time.UTC)
	var last casefileagg.CaseFile
	for range 6 {
		last = saveJudgedRun(t, testDB, newCaseFileAt(t, project.ID(), "same-moment", "main", moment))
	}

	require.NoError(t, casefilepostgres.NewRepository(testDB).ReplaceEarlierRuns(ctx, last))
	left, total, err := casefilepostgres.NewCaseFileFinder(testDB).List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)

	require.NoError(t, err)
	require.Equal(t, 1, total)
	assert.Equal(t, last.ID().String(), left[0].ID)
}

func TestTheMomentsOfARunAreStoredWithTheSameWidthAndKeepTheirMicroseconds(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	started := time.Date(2026, 3, 1, 10, 0, 7, 123456789, time.UTC)
	run := saveJudgedRun(t, testDB, newCaseFileAt(t, project.ID(), "width", "main", started))

	var startedAt, seenAt, createdAt string
	require.NoError(t, testDB.QueryRowContext(context.Background(),
		`SELECT started_at, commit_seen_at, created_at FROM casefiles WHERE id = ?`, run.ID().String()).Scan(&startedAt, &seenAt, &createdAt))

	assert.Equal(t, "2026-03-01T10:00:07.123456Z", startedAt)
	assert.Equal(t, "2026-03-01T10:00:07.123456Z", seenAt)
	assert.Regexp(t, `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{6}Z$`, createdAt)
}
