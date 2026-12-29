package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

func saveJudgedWith(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha string, startedAt time.Time, rulings ...verdict.Ruling) string {
	t.Helper()
	repo := casefilepostgres.NewRepository(testDB)
	caseFile := newCaseFileAt(t, project.ID(), sha, "main", startedAt)
	judgment, err := verdict.Compose(rulings, startedAt)
	require.NoError(t, err)
	judged, err := judgedCaseFile(t, repo, caseFile, judgment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	return judged.ID().String()
}

func alwaysThereOnly() []verdict.Ruling {
	return []verdict.Ruling{
		verdict.NewRuling(evidence.SubtypeToolExecution, true, ""),
		verdict.NewRuling(evidence.SubtypeTests, true, ""),
	}
}

func TestTheRunsOfAListSayWhetherAGateJudgedThem(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "ungated")
	ungated := saveJudgedWith(t, testDB, project, "sha-1", analysisEpoch, alwaysThereOnly()...)
	gated := saveJudgedWith(t, testDB, project, "sha-2", analysisEpoch.Add(time.Hour),
		append(alwaysThereOnly(), verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""))...)

	items, _, err := casefilepostgres.NewCaseFileFinder(testDB).List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)

	require.NoError(t, err)
	judged := map[string]bool{}
	for _, item := range items {
		judged[item.ID] = item.JudgedByGate
	}
	assert.Equal(t, map[string]bool{ungated: false, gated: true}, judged)
}

func TestTheDetailOfARunSaysWhetherAGateJudgedIt(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "ungated")
	ungated := saveJudgedWith(t, testDB, project, "sha-1", analysisEpoch, alwaysThereOnly()...)
	gated := saveJudgedWith(t, testDB, project, "sha-2", analysisEpoch.Add(time.Hour), verdict.NewRuling(evidence.SubtypeCoverage, true, ""))
	finder := casefilepostgres.NewCaseFileFinder(testDB)

	detail, err := finder.GetByID(context.Background(), testTenantID, mustID(t, ungated))
	require.NoError(t, err)
	assert.False(t, detail.JudgedByGate)

	detail, err = finder.GetByID(context.Background(), testTenantID, mustID(t, gated))
	require.NoError(t, err)
	assert.True(t, detail.JudgedByGate)
}

func TestTheLatestVerdictOfACommitSaysWhetherAGateJudgedIt(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "ungated")
	saveJudgedWith(t, testDB, project, "sha-1", analysisEpoch, alwaysThereOnly()...)
	saveJudgedWith(t, testDB, project, "sha-2", analysisEpoch, verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""))
	commits := []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1"), commitOf(t, project, "sha-2")}

	for _, withRulings := range []bool{false, true} {
		verdicts, err := casefilepostgres.NewLatestVerdictFinder(testDB).LatestVerdicts(context.Background(), testTenantID, commits, withRulings)

		require.NoError(t, err)
		assert.False(t, verdicts[commits[0]].JudgedByGate, "with rulings: %v", withRulings)
		assert.True(t, verdicts[commits[1]].JudgedByGate, "with rulings: %v", withRulings)
	}
}

func TestTheLatestAnalysisOfAProjectSaysWhetherAGateJudgedIt(t *testing.T) {
	testDB := setupDB(t)
	ungated := insertProjectNamed(t, testDB, testTenantID, "ungated")
	gated := insertProjectNamed(t, testDB, testTenantID, "gated")
	saveJudgedWith(t, testDB, ungated, "sha-1", analysisEpoch, alwaysThereOnly()...)
	saveJudgedWith(t, testDB, gated, "sha-1", analysisEpoch, verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""))

	analyses, err := casefilepostgres.NewLatestAnalysisFinder(testDB).LatestAnalyses(context.Background(), testTenantID, following(t, "main", ungated.ID(), gated.ID()))

	require.NoError(t, err)
	assert.False(t, analyses[ungated.ID().String()].JudgedByGate)
	assert.True(t, analyses[gated.ID().String()].JudgedByGate)
}
