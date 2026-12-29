package database_test

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const runTotalsMigrationDatabase = "test_run_totals_migration"

type seededRun struct {
	id     uuid.UUID
	commit string
}

func seedRun(t *testing.T, db *sql.DB, tenantID, projectID uuid.UUID, commit string) seededRun {
	t.Helper()
	run := seededRun{id: uuid.New(), commit: commit}
	_, err := db.ExecContext(t.Context(),
		`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at)
		 VALUES ($1, $2, $3, $4, 'main', '2026-03-01T10:00:00Z', '2026-03-01T10:00:00Z')`,
		run.id, projectID, tenantID, commit)
	require.NoError(t, err)
	return run
}

func seedEvidence(t *testing.T, db *sql.DB, run seededRun, subtype string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.ExecContext(t.Context(),
		`INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES ($1, $2, $3, 'tool', '2026-03-01T10:00:00Z')`,
		id, run.id, subtype)
	require.NoError(t, err)
	return id
}

func seedCoverage(t *testing.T, db *sql.DB, run seededRun, covered, total int) {
	t.Helper()
	evidenceID := seedEvidence(t, db, run, "coverage")
	_, err := db.ExecContext(t.Context(),
		`INSERT INTO coverage_data (evidence_id, covered_lines, total_lines) VALUES ($1, $2, $3)`, evidenceID, covered, total)
	require.NoError(t, err)
}

func seedFinding(t *testing.T, db *sql.DB, run seededRun, projectID uuid.UUID, evidenceID uuid.UUID, fingerprint, severity, file string, line int) {
	t.Helper()
	_, err := db.ExecContext(t.Context(),
		`INSERT INTO findings (evidence_id, casefile_id, project_id, tool, rule_id, severity, file_path, line, message, fingerprint)
		 VALUES ($1, $2, $3, 'revive', 'r', $4, $5, $6, 'm', $7)`,
		evidenceID, run.id, projectID, severity, file, line, fingerprint)
	require.NoError(t, err)
}

func TestRunsFromBeforeKeepTheCoverageThatTheirEvidenceSumsTo(t *testing.T) {
	ctx := t.Context()
	migrated, provider := migratingDatabase(t, runTotalsMigrationDatabase)
	_, err := provider.UpTo(ctx, 35)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000031")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000d1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "rt")
	measured := seedRun(t, migrated.DB, tenantID, projectID, "measured")
	seedCoverage(t, migrated.DB, measured, 8, 10)
	seedCoverage(t, migrated.DB, measured, 1, 5)
	nothing := seedRun(t, migrated.DB, tenantID, projectID, "nothing-to-count")
	seedCoverage(t, migrated.DB, nothing, 0, 0)
	without := seedRun(t, migrated.DB, tenantID, projectID, "without-coverage")
	seedEvidence(t, migrated.DB, without, "findings")
	moreThanTotal := seedRun(t, migrated.DB, tenantID, projectID, "more-covered-than-total")
	seedCoverage(t, migrated.DB, moreThanTotal, 12, 10)
	negative := seedRun(t, migrated.DB, tenantID, projectID, "negative-lines")
	seedCoverage(t, migrated.DB, negative, -3, 10)

	_, err = provider.UpTo(ctx, 36)
	require.NoError(t, err)

	covered := func(run seededRun) (sql.NullInt64, sql.NullInt64) {
		var coveredLines, totalLines sql.NullInt64
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`SELECT covered_lines, total_lines FROM casefiles WHERE id = $1`, run.id).Scan(&coveredLines, &totalLines))
		return coveredLines, totalLines
	}
	coveredLines, totalLines := covered(measured)
	assert.Equal(t, sql.NullInt64{Int64: 9, Valid: true}, coveredLines)
	assert.Equal(t, sql.NullInt64{Int64: 15, Valid: true}, totalLines)
	for _, run := range []seededRun{nothing, without, moreThanTotal, negative} {
		coveredLines, totalLines = covered(run)
		assert.False(t, coveredLines.Valid, run.commit)
		assert.False(t, totalLines.Valid, run.commit)
	}
}

func TestFindingsFromBeforeKeepTheReportThatTheOrderOfTodayChose(t *testing.T) {
	ctx := t.Context()
	migrated, provider := migratingDatabase(t, runTotalsMigrationDatabase+"_findings")
	_, err := provider.UpTo(ctx, 35)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000032")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000d2")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "rf")
	run := seedRun(t, migrated.DB, tenantID, projectID, "repeated")
	other := seedRun(t, migrated.DB, tenantID, projectID, "other-run")
	first, second := seedEvidence(t, migrated.DB, run, "findings"), seedEvidence(t, migrated.DB, run, "findings")
	elsewhere := seedEvidence(t, migrated.DB, other, "findings")
	seedFinding(t, migrated.DB, run, projectID, first, "fp-1", "warning", "a.go", 1)
	seedFinding(t, migrated.DB, run, projectID, first, "fp-1", "error", "z.go", 9)
	seedFinding(t, migrated.DB, run, projectID, second, "fp-1", "error", "b.go", 2)
	seedFinding(t, migrated.DB, run, projectID, second, "fp-1", "error", "b.go", 2)
	seedFinding(t, migrated.DB, run, projectID, second, "fp-2", "note", "c.go", 3)
	seedFinding(t, migrated.DB, other, projectID, elsewhere, "fp-1", "note", "n.go", 7)

	_, err = provider.UpTo(ctx, 36)
	require.NoError(t, err)

	rows, err := migrated.DB.QueryContext(ctx,
		`SELECT f.casefile_id, f.fingerprint, f.severity, f.file_path, f.line FROM findings f WHERE f.stands ORDER BY f.casefile_id, f.fingerprint`)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	type standing struct {
		run                   uuid.UUID
		fingerprint, severity string
		file                  string
		line                  int
	}
	var got []standing
	for rows.Next() {
		var each standing
		require.NoError(t, rows.Scan(&each.run, &each.fingerprint, &each.severity, &each.file, &each.line))
		got = append(got, each)
	}
	require.NoError(t, rows.Err())
	assert.ElementsMatch(t, []standing{
		{run.id, "fp-1", "error", "b.go", 2},
		{run.id, "fp-2", "note", "c.go", 3},
		{other.id, "fp-1", "note", "n.go", 7},
	}, got)
	var standingTwins int
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM findings WHERE stands AND casefile_id = $1 AND fingerprint = 'fp-1'`, run.id).Scan(&standingTwins))
	assert.Equal(t, 1, standingTwins, "two equal reports of one fingerprint leave one that stands")
}
