package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
)

func TestTwoJudgedRunsThatTieAreOrderedByTheGreatestIDEverywhere(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	ctx := context.Background()
	first := newCaseFileAt(t, project.ID(), "tie-sha", "main", analysisEpoch)
	require.NoError(t, first.AddEvidence(severityEvidence(t, finding.SeverityError), time.Now().UTC()))
	second := newCaseFileAt(t, project.ID(), "tie-sha", "main", analysisEpoch)
	require.NoError(t, second.AddEvidence(severityEvidence(t, finding.SeverityNote, finding.SeverityNote), time.Now().UTC()))
	judgedFirst := saveJudgedRun(t, testDB, first)
	judgedSecond := saveJudgedRun(t, testDB, second)
	_, err := testDB.ExecContext(ctx, "UPDATE casefiles SET created_at = ? WHERE project_id = ?", analysisEpoch.Format("2006-01-02T15:04:05Z"), project.ID().UUID())
	require.NoError(t, err)
	winner, loser, winnerFindings := judgedFirst, judgedSecond, 1
	if judgedSecond.ID().String() > judgedFirst.ID().String() {
		winner, loser, winnerFindings = judgedSecond, judgedFirst, 2
	}
	commit := latestverdicts.ProjectCommit{ProjectID: project.ID(), CommitSHA: "tie-sha", Branch: casefiletest.Branch(t, "main")}

	verdicts, err := casefilepostgres.NewLatestVerdictFinder(testDB).LatestVerdicts(ctx, testTenantID, []latestverdicts.ProjectCommit{commit}, false)
	require.NoError(t, err)
	listed, _, err := casefilepostgres.NewCaseFileFinder(testDB).List(ctx, testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)
	found, err := casefilepostgres.NewCaseFileSearchFinder(testDB).Find(ctx, testTenantID, "tie-sha", 10)
	require.NoError(t, err)
	analyses, err := casefilepostgres.NewLatestAnalysisFinder(testDB).LatestAnalyses(ctx, testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)
	repo := casefilepostgres.NewRepository(testDB)
	require.NoError(t, repo.ReplaceEarlierRuns(ctx, winner))
	_, loserErr := repo.FindByID(ctx, testTenantID, loser.ID())

	assert.Equal(t, winner.ID().String(), verdicts[commit].CaseFileID)
	require.Len(t, listed, 2)
	assert.Equal(t, winner.ID().String(), listed[0].ID)
	require.Len(t, found, 2)
	assert.Equal(t, winner.ID().String(), found[0].ID)
	assert.Equal(t, winnerFindings, *analyses[project.ID().String()].TotalFindings)
	assert.ErrorIs(t, loserErr, casefileagg.ErrCaseFileNotFound, "the run the finders show is the run that stays")
}
