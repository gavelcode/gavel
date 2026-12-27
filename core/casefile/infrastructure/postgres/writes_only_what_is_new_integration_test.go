package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func evidenceOfOneFinding(t *testing.T, source string, fingerprint string) casefileagg.Evidence {
	t.Helper()
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	found, err := finding.NewFinding(source, "rule", finding.SeverityError, fingerprint+".go", 1, "message", id)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{found})
	require.NoError(t, err)
	held, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, source), content, time.Now().UTC())
	require.NoError(t, err)
	return held
}

func findingRowIDs(t *testing.T, db *dbpkg.DB) []int64 {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), `SELECT id FROM findings ORDER BY id`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var ids []int64
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	return ids
}

func TestSavingACaseFileAgainDoesNotWriteTheEvidencesItAlreadyStored(t *testing.T) {
	testDB := setupDB(t)
	project := insertTestProject(t, testDB)
	repo := casefilepostgres.NewRepository(testDB)
	ctx := context.Background()
	opened := newTestCaseFile(t, project.ID(), "once", "main")
	require.NoError(t, opened.AddEvidence(evidenceOfOneFinding(t, "revive", "a"), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, opened))
	firstRows := findingRowIDs(t, testDB)

	stored, err := repo.FindByID(ctx, testTenantID, opened.ID())
	require.NoError(t, err)
	require.NoError(t, stored.AddEvidence(evidenceOfOneFinding(t, "golangci-lint", "b"), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, stored))

	rows := findingRowIDs(t, testDB)
	require.Len(t, rows, 2)
	assert.Equal(t, firstRows[0], rows[0], "the finding that was stored is the same row, not a copy")
	assert.Equal(t, rows[0]+1, rows[1], "nothing was written twice in between")
}

func TestJudgingSetsTheStatusOfEveryFindingInOneStatement(t *testing.T) {
	counted, statements := countedDatabase(t)
	setupDB(t)
	project := insertTestProject(t, counted)
	repo := casefilepostgres.NewRepository(counted)
	ctx := context.Background()
	opened := newTestCaseFile(t, project.ID(), "status", "main")
	for index := range 12 {
		require.NoError(t, opened.AddEvidence(evidenceOfOneFinding(t, "revive", fmt.Sprintf("f%d", index)), time.Now().UTC()))
	}
	require.NoError(t, repo.Save(ctx, opened))
	stored, err := repo.FindByID(ctx, testTenantID, opened.ID())
	require.NoError(t, err)
	gate, err := qualitygate.NewGate(nil)
	require.NoError(t, err)
	_, _, err = stored.Judge(gate, circumstances.New(), time.Now().UTC())
	require.NoError(t, err)

	before := statements.Load()
	require.NoError(t, repo.Save(ctx, stored))
	spent := statements.Load() - before

	assert.LessOrEqual(t, spent, int64(8), "statements to save a judged case file of 12 evidences")
	var notCompared int
	require.NoError(t, counted.QueryRowContext(ctx, `SELECT count(*) FROM findings WHERE status = 'not_compared'`).Scan(&notCompared))
	assert.Equal(t, 12, notCompared)
}

func TestLoadingACaseFileCostsTheSameNumberOfStatementsWhateverItsEvidences(t *testing.T) {
	counted, statements := countedDatabase(t)
	setupDB(t)
	project := insertTestProject(t, counted)
	repo := casefilepostgres.NewRepository(counted)
	ctx := context.Background()
	load := func(evidences int) int64 {
		opened := newTestCaseFile(t, project.ID(), fmt.Sprintf("load%d", evidences), "main")
		for index := range evidences {
			require.NoError(t, opened.AddEvidence(evidenceOfOneFinding(t, "revive", fmt.Sprintf("l%d-%d", evidences, index)), time.Now().UTC()))
		}
		require.NoError(t, repo.Save(ctx, opened))
		before := statements.Load()
		_, err := repo.FindByID(ctx, testTenantID, opened.ID())
		require.NoError(t, err)
		return statements.Load() - before
	}

	few := load(2)
	many := load(40)

	assert.Equal(t, few, many)
}
