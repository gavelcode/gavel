package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
)

func saveJudged(t *testing.T, repo *memory.CaseFileRepository, run casefileagg.CaseFile) casefileagg.CaseFile {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.Save(ctx, run))
	judgment, err := verdict.Compose([]verdict.Ruling{verdict.NewRuling(evidence.SubtypeCodeQuality, true, "ok")}, time.Now().UTC())
	require.NoError(t, err)
	judged, err := casefileagg.ReconstituteCaseFile(run.ID(), testTenantID, run.ProjectID(), run.CommitSHA(), run.Branch(),
		run.StartedAt(), run.CommitSeenAt(), run.Evidences(), &judgment, nil, false, 1)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, judged))
	return judged
}

func TestTheRunThatStartedLastStaysWhenSixRunsOfOneCommitStartInTheSameSecond(t *testing.T) {
	for range 8 {
		repo := memory.NewCaseFileRepository()
		project := mustGenerateProjectID(t)
		second := time.Date(2026, 3, 1, 10, 0, 7, 0, time.UTC)
		var newest casefileagg.CaseFile
		runs := make([]casefileagg.CaseFile, 0, 6)
		for _, offset := range []int{3, 0, 5, 1, 4, 2} {
			judged := saveJudged(t, repo, newCaseFileWithProject(t, project, "same-second", "main", second.Add(time.Duration(offset)*100*time.Millisecond)))
			runs = append(runs, judged)
			if offset == 5 {
				newest = judged
			}
		}

		require.NoError(t, repo.ReplaceEarlierRuns(context.Background(), runs[0]))

		for _, run := range runs {
			_, err := repo.FindByID(context.Background(), testTenantID, run.ID())
			if run.ID().Equal(newest.ID()) {
				require.NoError(t, err)
				continue
			}
			assert.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
		}
	}
}

func TestTheRunOpenedLastStaysWhenSixRunsStartAtTheSameMoment(t *testing.T) {
	for range 8 {
		repo := memory.NewCaseFileRepository()
		project := mustGenerateProjectID(t)
		moment := time.Date(2026, 3, 1, 10, 0, 7, 0, time.UTC)
		var last casefileagg.CaseFile
		runs := make([]casefileagg.CaseFile, 0, 6)
		for range 6 {
			last = saveJudged(t, repo, newCaseFileWithProject(t, project, "same-moment", "main", moment))
			runs = append(runs, last)
		}

		require.NoError(t, repo.ReplaceEarlierRuns(context.Background(), runs[0]))

		for _, run := range runs {
			_, err := repo.FindByID(context.Background(), testTenantID, run.ID())
			if run.ID().Equal(last.ID()) {
				require.NoError(t, err)
				continue
			}
			assert.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
		}
	}
}
