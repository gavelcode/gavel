package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
)

func TestACaseFileReplacedWhileItIsReadIsReadWholeOrNotAtAll(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	const rounds, readers, evidences = 8, 8, 12

	for range rounds {
		startedAt := time.Now().UTC().Add(-time.Hour)
		earlier := newCaseFileAt(t, project.ID(), "replaced", "main", startedAt)
		for range evidences {
			require.NoError(t, earlier.AddEvidence(severityEvidence(t, finding.SeverityError), startedAt))
		}
		earlier, err := judgedCaseFile(t, repo, earlier, newTestVerdict(t))
		require.NoError(t, err)
		require.NoError(t, repo.Save(ctx, earlier))
		later, err := judgedCaseFile(t, repo, newCaseFileAt(t, project.ID(), "replaced", "main", startedAt.Add(time.Minute)), newTestVerdict(t))
		require.NoError(t, err)
		require.NoError(t, repo.Save(ctx, later))

		var running sync.WaitGroup
		failures := make([]error, readers)
		for reader := range readers {
			running.Go(func() { failures[reader] = readUntilItIsGone(ctx, repo, earlier.ID(), evidences) })
		}
		running.Go(func() { assert.NoError(t, repo.ReplaceEarlierRuns(ctx, later)) })
		running.Wait()

		for _, failure := range failures {
			require.NoError(t, failure)
		}
	}
}

func readUntilItIsGone(ctx context.Context, repo *casefilepostgres.Repository, id casefilevo.CaseFileID, evidences int) error {
	for {
		read, err := repo.FindByID(ctx, testTenantID, id)
		if errors.Is(err, casefileagg.ErrCaseFileNotFound) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read a case file that is being replaced: %w", err)
		}
		if len(read.Evidences()) != evidences {
			return fmt.Errorf("a judged case file came back with %d of its %d evidences", len(read.Evidences()), evidences)
		}
	}
}
