package database_test

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const (
	baselineMigrationDatabase       = "test_baseline_migration"
	coverageMigrationDatabase       = "test_coverage_migration"
	commitSeenMigrationDatabase     = "test_commit_seen_migration"
	notComparedMigrationDatabase    = "test_not_compared_migration"
	bySubtypeMigrationDatabase      = "test_by_subtype_migration"
	storedNamesMigrationDatabase    = "test_stored_names_migration"
	storedBranchesMigrationDatabase = "test_stored_branches_migration"
	formerBranchesMigrationDatabase = "test_former_branches_migration"
	whatARunLookedAtDatabase        = "test_what_a_run_looked_at_migration"
)

func migratingDatabase(t *testing.T, purpose string) (*database.DB, *goose.Provider) {
	t.Helper()
	ctx := context.Background()
	dsn := testkit.TestDSN(t)

	admin, err := database.Open(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	name := testkit.OwnDatabaseName(purpose)
	_, err = admin.DB.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := admin.DB.ExecContext(context.Background(), "DROP DATABASE "+name)
		require.NoError(t, dropErr)
	})

	migrated, err := database.Open(ctx, strings.Replace(dsn, "/gaveltest?", "/"+name+"?", 1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, migrated.Close()) })

	files, err := fs.Sub(migrationFiles, "migrations")
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectPostgres, migrated.DB, files)
	require.NoError(t, err)
	return migrated, provider
}

func TestCoverageOfBaselinesFromBeforeUntestedFilesCountedIsClearedAndTheRestKept(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, coverageMigrationDatabase)
	_, err := provider.UpTo(ctx, 15)
	require.NoError(t, err)
	tenantID := uuid.MustParse("cccccccc-0000-0000-0000-000000000001")
	projectID := uuid.MustParse("cccccccc-0000-0000-0000-0000000000c1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "c")
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO project_baselines (project_id, branch, tenant_id, fingerprints, arch_ids, coverage_percent, coverage_by_file)
		 VALUES ($1, 'main', $2, '["fp-1"]', '["arch-1"]', 93.1, '[{"file_path":"a.go","covered":[1],"uncovered":[2]}]')`, projectID, tenantID)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 16)
	require.NoError(t, err)

	var fingerprints, archIDs string
	var percent sql.NullFloat64
	var byFile sql.NullString
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT fingerprints::text, arch_ids::text, coverage_percent, coverage_by_file::text FROM project_baselines WHERE project_id = $1`, projectID).
		Scan(&fingerprints, &archIDs, &percent, &byFile))
	assert.False(t, percent.Valid)
	assert.False(t, byFile.Valid)
	assert.JSONEq(t, `["fp-1"]`, fingerprints)
	assert.JSONEq(t, `["arch-1"]`, archIDs)
}

func TestRunsFromBeforeSawTheirCommitWhenTheyStarted(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, commitSeenMigrationDatabase)
	_, err := provider.UpTo(ctx, 16)
	require.NoError(t, err)
	tenantID := uuid.MustParse("dddddddd-0000-0000-0000-000000000001")
	projectID := uuid.MustParse("dddddddd-0000-0000-0000-0000000000d1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "d")
	started := map[uuid.UUID]string{
		uuid.MustParse("dddddddd-0000-0000-0000-00000000aaa1"): "2026-01-01T10:00:00Z",
		uuid.MustParse("dddddddd-0000-0000-0000-00000000aaa2"): "2026-01-03T11:30:05Z",
	}
	for id, startedAt := range started {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at) VALUES ($1, $2, $3, 'abc', 'main', $4)`,
			id, projectID, tenantID, startedAt)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 17)
	require.NoError(t, err)

	for id, startedAt := range started {
		var seen string
		require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT commit_seen_at FROM casefiles WHERE id = $1`, id).Scan(&seen))
		assert.Equal(t, startedAt, seen)
	}
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at) VALUES ($1, $2, $3, 'def', 'main', $4)`,
		uuid.New(), projectID, tenantID, "2026-02-01T00:00:00Z")
	assert.Error(t, err, "a run always says when its commit was first seen")
}

func TestBaselineAggregateMigrationBackfillsExistingRows(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, baselineMigrationDatabase)

	_, err := provider.UpTo(ctx, 6)
	require.NoError(t, err)

	tenantA := uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000001")
	tenantB := uuid.MustParse("bbbbbbbb-0000-0000-0000-000000000002")
	projectA := uuid.MustParse("aaaaaaaa-0000-0000-0000-0000000000a1")
	projectB := uuid.MustParse("bbbbbbbb-0000-0000-0000-0000000000b1")
	insertTenantWithProject(t, migrated.DB, tenantA, projectA, "a")
	insertTenantWithProject(t, migrated.DB, tenantB, projectB, "b")
	byFile := `[{"file_path":"a.go","covered":[1,2],"uncovered":[3]}]`
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO project_baselines (project_id, branch, fingerprints, arch_ids, coverage_percent, coverage_by_file)
		 VALUES ($1, 'main', '["fp-a1","fp-a2"]', '["arch-a"]', 66.5, $2)`, projectA, byFile)
	require.NoError(t, err)
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO project_baselines (project_id, branch, fingerprints, arch_ids)
		 VALUES ($1, 'main', '["fp-b1"]', '[]')`, projectB)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 7)
	require.NoError(t, err)

	type row struct {
		tenant       uuid.UUID
		version      int
		fingerprints string
		archIDs      string
		percent      sql.NullFloat64
		byFile       sql.NullString
	}
	read := func(projectID uuid.UUID) row {
		var got row
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`SELECT tenant_id, version, fingerprints::text, arch_ids::text, coverage_percent, coverage_by_file::text
			 FROM project_baselines WHERE project_id = $1 AND branch = 'main'`, projectID).
			Scan(&got.tenant, &got.version, &got.fingerprints, &got.archIDs, &got.percent, &got.byFile))
		return got
	}

	first := read(projectA)
	assert.Equal(t, tenantA, first.tenant)
	assert.Equal(t, 1, first.version)
	assert.JSONEq(t, `["fp-a1","fp-a2"]`, first.fingerprints)
	assert.JSONEq(t, `["arch-a"]`, first.archIDs)
	assert.True(t, first.percent.Valid)
	assert.InDelta(t, 66.5, first.percent.Float64, 0.001)
	assert.JSONEq(t, byFile, first.byFile.String)

	second := read(projectB)
	assert.Equal(t, tenantB, second.tenant)
	assert.Equal(t, 1, second.version)
	assert.JSONEq(t, `["fp-b1"]`, second.fingerprints)
	assert.JSONEq(t, `[]`, second.archIDs)
	assert.False(t, second.percent.Valid)
	assert.False(t, second.byFile.Valid)

	_, err = provider.Up(ctx)
	require.NoError(t, err)

	repo := casefilepostgres.NewBaselineRepository(migrated)
	main, err := casefilevo.NewBranch("main")
	require.NoError(t, err)

	loaded, err := repo.FindByBranch(ctx, tenant.NewTenantID(tenantA), projectvo.NewProjectID(projectA), main)
	require.NoError(t, err)
	assert.Equal(t, 1, loaded.Version())
	assert.Equal(t, []string{"fp-a1", "fp-a2"}, loaded.Standing().Fingerprints())
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp-a1", "fp-a2"}}, loaded.Standing().Findings().BySubtype())
	assert.False(t, loaded.Standing().Coverage().IsMeasured(), "the coverage of that time did not count the files without tests")

	_, err = repo.FindByBranch(ctx, tenant.NewTenantID(tenantA), projectvo.NewProjectID(projectB), main)
	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)

	loaded.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings([]string{"fp-new"}), standing.UnknownViolations(), standing.Unmeasured()), time.Time{}))
	require.NoError(t, repo.Save(ctx, loaded))

	saved, err := repo.FindByBranch(ctx, tenant.NewTenantID(tenantA), projectvo.NewProjectID(projectA), main)
	require.NoError(t, err)
	assert.Equal(t, 2, saved.Version())
	assert.Equal(t, []string{"fp-new"}, saved.Standing().Fingerprints())
	assert.Equal(t, []string{"fp-b1"}, loadFingerprints(t, repo, tenantB, projectB, main))
}

func loadFingerprints(t *testing.T, repo *casefilepostgres.BaselineRepository, tenantID, projectID uuid.UUID, branch casefilevo.Branch) []string {
	t.Helper()
	found, err := repo.FindByBranch(t.Context(), tenant.NewTenantID(tenantID), projectvo.NewProjectID(projectID), branch)
	require.NoError(t, err)
	return found.Standing().Fingerprints()
}

func insertTenantWithProject(t *testing.T, db *sql.DB, tenantID, projectID uuid.UUID, slug string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, $2, $2, 'active', now())`, tenantID, slug)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(),
		`INSERT INTO projects (id, key, name, tenant_id) VALUES ($1, $2, $2, $3)`, projectID, slug, tenantID)
	require.NoError(t, err)
}

func TestFindingsOfRunsThatWereNotComparedAreMarkedNotCompared(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, notComparedMigrationDatabase)
	_, err := provider.UpTo(ctx, 18)
	require.NoError(t, err)
	tenantID := uuid.MustParse("eeeeeeee-0000-0000-0000-000000000001")
	projectID := uuid.MustParse("eeeeeeee-0000-0000-0000-0000000000e1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "e")
	runs := map[string]struct {
		id      uuid.UUID
		verdict any
		fresh   bool
		want    string
	}{
		"compared":   {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000aaa1"), "pass", false, "new"},
		"absolute":   {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000aaa2"), "pass", true, "not_compared"},
		"not judged": {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000aaa3"), nil, false, "not_compared"},
	}
	for name, run := range runs {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at, verdict_outcome, is_fresh_evaluation, compared)
			 VALUES ($1, $2, $3, $4, 'main', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z', $5, $6, $7)`,
			run.id, projectID, tenantID, name, run.verdict, run.fresh, run.verdict != nil && !run.fresh)
		require.NoError(t, err)
		evidenceID := uuid.New()
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES ($1, $2, 'code_quality', 'pmd', '2026-01-01T10:00:00Z')`, evidenceID, run.id)
		require.NoError(t, err)
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO findings (evidence_id, casefile_id, project_id, tool, rule_id, severity, file_path, fingerprint, status)
			 VALUES ($1, $2, $3, 'pmd', 'r', 'error', 'a.go', 'fp', 'new')`, evidenceID, run.id, projectID)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 19)
	require.NoError(t, err)

	for name, run := range runs {
		var status string
		require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT status FROM findings WHERE casefile_id = $1`, run.id).Scan(&status))
		assert.Equal(t, run.want, status, name)
	}
}

func TestBaselineFingerprintsAreFiledUnderTheSubtypeOfTheirLatestFinding(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, bySubtypeMigrationDatabase)
	_, err := provider.UpTo(ctx, 19)
	require.NoError(t, err)
	tenantOne := uuid.MustParse("ffffffff-0000-0000-0000-000000000001")
	projectOne := uuid.MustParse("ffffffff-0000-0000-0000-0000000000f1")
	tenantTwo := uuid.MustParse("ffffffff-0000-0000-0000-000000000002")
	projectTwo := uuid.MustParse("ffffffff-0000-0000-0000-0000000000f2")
	insertTenantWithProject(t, migrated.DB, tenantOne, projectOne, "f1")
	insertTenantWithProject(t, migrated.DB, tenantTwo, projectTwo, "f2")
	reported := func(tenantID, projectID uuid.UUID, commit, startedAt, subtype, fingerprint string) {
		runID, evidenceID := uuid.New(), uuid.New()
		_, execErr := migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at, verdict_outcome, compared)
			 VALUES ($1, $2, $3, $4, 'main', $5, $5, 'pass', true)`, runID, projectID, tenantID, commit, startedAt)
		require.NoError(t, execErr)
		_, execErr = migrated.DB.ExecContext(ctx,
			`INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES ($1, $2, $3, 'tool', $4)`, evidenceID, runID, subtype, startedAt)
		require.NoError(t, execErr)
		_, execErr = migrated.DB.ExecContext(ctx,
			`INSERT INTO findings (evidence_id, casefile_id, project_id, tool, rule_id, severity, file_path, fingerprint, status)
			 VALUES ($1, $2, $3, 'tool', 'r', 'error', 'a.go', $4, 'new')`, evidenceID, runID, projectID, fingerprint)
		require.NoError(t, execErr)
	}
	reported(tenantOne, projectOne, "c1", "2026-01-01T10:00:00Z", "code_quality", "q1")
	reported(tenantOne, projectOne, "c1b", "2026-01-01T10:00:00Z", "code_quality", "moved")
	reported(tenantOne, projectOne, "c2", "2026-01-02T10:00:00Z", "sast", "s1")
	reported(tenantOne, projectOne, "c3", "2026-01-03T10:00:00Z", "sast", "moved")
	reported(tenantTwo, projectTwo, "c4", "2026-01-01T10:00:00Z", "secrets", "q1")
	baselines := []struct {
		project uuid.UUID
		tenant  uuid.UUID
		branch  string
		stored  string
		want    string
	}{
		{projectOne, tenantOne, "main", `["q1","s1","moved","never-reported"]`, `{"code_quality":["never-reported","q1"],"sast":["moved","s1"]}`},
		{projectOne, tenantOne, "clean", `[]`, `{"code_quality":[]}`},
		{projectOne, tenantOne, "unknown", `null`, `{}`},
		{projectTwo, tenantTwo, "main", `["q1","s1"]`, `{"code_quality":["s1"],"secrets":["q1"]}`},
	}
	for _, each := range baselines {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO project_baselines (project_id, branch, tenant_id, fingerprints, arch_ids) VALUES ($1, $2, $3, $4::jsonb, '[]')`,
			each.project, each.branch, each.tenant, each.stored)
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 20)
	require.NoError(t, err)

	for _, each := range baselines {
		var got string
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`SELECT fingerprints::text FROM project_baselines WHERE project_id = $1 AND branch = $2`, each.project, each.branch).Scan(&got))
		assert.JSONEq(t, each.want, got, each.branch)
	}
}

func TestStoredNamesAndLanguagesWithControlCharactersAreCleanedAndTheProjectLoads(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, storedNamesMigrationDatabase)
	_, err := provider.UpTo(ctx, 20)
	require.NoError(t, err)
	readableByTheCurrentRepository(t, migrated.DB)
	repository := projectpostgres.NewRepository(migrated)
	const untouched = "2026-01-01T10:00:00Z"
	cases := []struct {
		slug          string
		tenant        uuid.UUID
		project       uuid.UUID
		storedName    string
		wantName      string
		storedLangs   []string
		wantLanguages []string
	}{
		{"n1", uuid.MustParse("99999999-0000-0000-0000-000000000001"), uuid.MustParse("99999999-0000-0000-0000-0000000000a1"),
			"My service\n", "My service", []string{"go"}, []string{"go"}},
		{"n2", uuid.MustParse("99999999-0000-0000-0000-000000000002"), uuid.MustParse("99999999-0000-0000-0000-0000000000a2"),
			"Tab\tinside\r\n\x0b\x01after", "Tab inside after", []string{"ru\tst", "c\u0085++"}, []string{"c ++", "ru st"}},
		{"n3", uuid.MustParse("99999999-0000-0000-0000-000000000003"), uuid.MustParse("99999999-0000-0000-0000-0000000000a3"),
			"\x01\x1f\x7f\u0085\u009f", "n3", []string{"\x01\u0085", "\t\n", "go"}, []string{"go"}},
		{"n4", uuid.MustParse("99999999-0000-0000-0000-000000000004"), uuid.MustParse("99999999-0000-0000-0000-0000000000a4"),
			"Café ☕ 🚀 ñandú", "Café ☕ 🚀 ñandú", []string{"zig", "go", "go\n", "go\t\t", "ts\r\n", "ts\n", "\x7fjava"}, []string{"go", "java", "ts", "zig"}},
	}
	for _, each := range cases {
		insertTenantWithProject(t, migrated.DB, each.tenant, each.project, each.slug)
		_, err = migrated.DB.ExecContext(ctx, `UPDATE projects SET name = $1, updated_at = $2, target_pattern = '//...' WHERE id = $3`, each.storedName, untouched, each.project)
		require.NoError(t, err)
		for _, stored := range each.storedLangs {
			_, err = migrated.DB.ExecContext(ctx, `INSERT INTO project_languages (project_id, language) VALUES ($1, $2)`, each.project, stored)
			require.NoError(t, err)
		}
	}
	_, err = repository.FindByID(ctx, tenant.NewTenantID(cases[0].tenant), projectvo.NewProjectID(cases[0].project))
	require.ErrorContains(t, err, "name:", "the stored name cannot be read before the migration")

	_, err = provider.UpTo(ctx, 21)
	require.NoError(t, err)

	for _, each := range cases {
		var name, updatedAt string
		require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT name, updated_at FROM projects WHERE id = $1`, each.project).Scan(&name, &updatedAt))
		assert.Equal(t, each.wantName, name, each.slug)
		assert.Equal(t, untouched, updatedAt, each.slug)

		languages := storedLanguages(t, migrated.DB, each.project)
		assert.Equal(t, each.wantLanguages, languages, each.slug)

		loaded, findErr := repository.FindByID(ctx, tenant.NewTenantID(each.tenant), projectvo.NewProjectID(each.project))
		require.NoError(t, findErr, each.slug)
		assert.Equal(t, each.wantName, loaded.Name().String(), each.slug)
		assert.Len(t, loaded.Languages(), len(each.wantLanguages), each.slug)
	}
}

func storedLanguages(t *testing.T, db *sql.DB, projectID uuid.UUID) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `SELECT language FROM project_languages WHERE project_id = $1 ORDER BY language`, projectID)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var languages []string
	for rows.Next() {
		var stored string
		require.NoError(t, rows.Scan(&stored))
		languages = append(languages, stored)
	}
	require.NoError(t, rows.Err())
	return languages
}

func TestStoredDefaultBranchesLoseTheCharactersThatAreNotPrintableAndTheProjectLoads(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, storedBranchesMigrationDatabase)
	_, err := provider.UpTo(ctx, 21)
	require.NoError(t, err)
	readableByTheCurrentRepository(t, migrated.DB)
	repository := projectpostgres.NewRepository(migrated)
	cases := []struct {
		slug   string
		stored string
		want   string
	}{
		{"b01", "main", "main"},
		{"b02", "feature/año-🚀", "feature/año-🚀"},
		{"b03", "release/1.0", "release/1.0"},
		{"b04", "main\u200b", "main"},
		{"b05", "\ufeffmain", "main"},
		{"b06", "re\u0085lease/1.0", "release/1.0"},
		{"b07", "ma\u00adin", "main"},
		{"b08", "dev\u2028\u2029", "dev"},
		{"b09", "x\ue000y\uf8ffz", "xyz"},
		{"b10", "a\U000F0000b\U0010FFFDc", "abc"},
		{"b11", "a\U000E0020b\U000E007Fc\U000E0001", "abc"},
		{"b12", "tag\u202e/\u2066x\u2069", "tag/x"},
		{"b13", "k\u200b\u200c\u200d\u200e\u200f", "k"},
		{"b14", "w\u2060\u2064z", "wz"},
		{"b15", "f\u0600\u061c\u06dd\u070f\u180e", "f"},
		{"b16", "re\x01l\x7f", "rel"},
		{"b17", "\u200b\u200b", "main"},
		{"b18", "\u200b-x", "main"},
		{"b19", "\u200b/", "main"},
		{"b20", "a\u200b..b", "main"},
		{"b21", "a\u200b b", "main"},
		{"b22", "x/\u200b.y", "main"},
		{"b23", "\u200bHEAD", "main"},
	}
	for index, each := range cases {
		tenantID, projectID := storedBranchIDs(index)
		insertTenantWithProject(t, migrated.DB, tenantID, projectID, each.slug)
		_, err = migrated.DB.ExecContext(ctx, `UPDATE projects SET default_branch = $1, target_pattern = '//...' WHERE id = $2`, each.stored, projectID)
		require.NoError(t, err)
	}
	unreadableTenant, unreadableProject := storedBranchIDs(3)
	_, err = repository.FindByID(ctx, tenant.NewTenantID(unreadableTenant), projectvo.NewProjectID(unreadableProject))
	require.ErrorContains(t, err, "branch", "the stored branch cannot be read before the migration")

	_, err = provider.UpTo(ctx, 22)
	require.NoError(t, err)

	for index, each := range cases {
		tenantID, projectID := storedBranchIDs(index)
		var stored string
		require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT default_branch FROM projects WHERE id = $1`, projectID).Scan(&stored))
		assert.Equal(t, each.want, stored, each.slug)

		loaded, findErr := repository.FindByID(ctx, tenant.NewTenantID(tenantID), projectvo.NewProjectID(projectID))
		require.NoError(t, findErr, each.slug)
		assert.Equal(t, each.want, loaded.DefaultBranch().String(), each.slug)
	}
}

func storedBranchIDs(index int) (uuid.UUID, uuid.UUID) {
	suffix := fmt.Sprintf("%012d", index+1)
	return uuid.MustParse("88888888-0000-0000-0001-" + suffix), uuid.MustParse("88888888-0000-0000-0002-" + suffix)
}

func TestRulingsOfBeforeTheyHadAStateGetTheStateTheirTextTold(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, whatARunLookedAtDatabase)
	_, err := provider.UpTo(ctx, 22)
	require.NoError(t, err)
	tenantID := uuid.MustParse("dddddddd-0000-0000-0000-000000000001")
	projectID := uuid.MustParse("dddddddd-0000-0000-0000-0000000000d1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "d")
	caseFileID := uuid.MustParse("dddddddd-0000-0000-0000-00000000aaa1")
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at, verdict_outcome)
		 VALUES ($1, $2, $3, 'abc', 'main', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z', 'fail')`, caseFileID, projectID, tenantID)
	require.NoError(t, err)
	rulings := []struct {
		subtype, detail string
		passed          int
		want            string
	}{
		{"code_quality", "2 errors (max 0)", 0, "failed"},
		{"coverage", "", 1, "passed"},
		{"tool_execution", "incomplete analysis: eslint analysed part of its targets", 1, "incomplete"},
		{"tests", "", 1, "passed"},
	}
	for order, ruling := range rulings {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO rulings (casefile_id, subtype, passed, detail, sort_order) VALUES ($1, $2, $3, $4, $5)`,
			caseFileID, ruling.subtype, ruling.passed, ruling.detail, order)
		require.NoError(t, err)
	}
	_, err = migrated.DB.ExecContext(ctx,
		`INSERT INTO project_baselines (project_id, branch, tenant_id, fingerprints, arch_ids) VALUES ($1, 'main', $2, '{"code_quality":["fp-1"]}', '["arch-1"]')`, projectID, tenantID)
	require.NoError(t, err)

	_, err = provider.UpTo(ctx, 23)
	require.NoError(t, err)

	for _, ruling := range rulings {
		var state string
		require.NoError(t, migrated.DB.QueryRowContext(ctx,
			`SELECT state FROM rulings WHERE casefile_id = $1 AND subtype = $2`, caseFileID, ruling.subtype).Scan(&state))
		assert.Equal(t, ruling.want, state, ruling.subtype)
	}
	var pattern, excludes sql.NullString
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT scope_pattern, scope_excludes::text FROM casefiles WHERE id = $1`, caseFileID).Scan(&pattern, &excludes))
	assert.False(t, pattern.Valid, "a run that never said its scope looked at everything")
	assert.False(t, excludes.Valid)
	var findingOrigins, violationOrigins string
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT finding_origins::text, violation_origins::text FROM project_baselines WHERE project_id = $1`, projectID).Scan(&findingOrigins, &violationOrigins))
	assert.JSONEq(t, `{}`, findingOrigins)
	assert.JSONEq(t, `{}`, violationOrigins)
}

func readableByTheCurrentRepository(t *testing.T, db *sql.DB) {
	t.Helper()
	_, err := db.ExecContext(context.Background(), `ALTER TABLE projects ADD COLUMN IF NOT EXISTS former_default_branches JSONB NOT NULL DEFAULT '[]'`)
	require.NoError(t, err)
	_, err = db.ExecContext(context.Background(), `ALTER TABLE projects ADD COLUMN IF NOT EXISTS quality_gate_decided BOOLEAN NOT NULL DEFAULT FALSE`)
	require.NoError(t, err)
}

func TestProjectsFromBeforeTheyRememberedTheirFormerBranchesHaveNone(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, formerBranchesMigrationDatabase)
	_, err := provider.UpTo(ctx, 23)
	require.NoError(t, err)
	tenantID, projectID := uuid.MustParse("77777777-0000-0000-0000-000000000001"), uuid.MustParse("77777777-0000-0000-0000-0000000000a1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "f1")
	_, err = migrated.DB.ExecContext(ctx, `UPDATE projects SET default_branch = 'trunk', target_pattern = '//...' WHERE id = $1`, projectID)
	require.NoError(t, err)

	_, err = provider.Up(ctx)
	require.NoError(t, err)

	loaded, err := projectpostgres.NewRepository(migrated).FindByID(ctx, tenant.NewTenantID(tenantID), projectvo.NewProjectID(projectID))
	require.NoError(t, err)
	assert.Equal(t, "trunk", loaded.DefaultBranch().String())
	assert.Empty(t, loaded.FormerDefaultBranches())
}

func TestFindingsOfRunsStoredBeforeTheyWereComparedOneByOneAreNotCompared(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, "findings_stored_as_new")
	_, err := provider.UpTo(ctx, 40)
	require.NoError(t, err)
	tenantID := uuid.MustParse("eeeeeeee-0000-0000-0000-000000000002")
	projectID := uuid.MustParse("eeeeeeee-0000-0000-0000-0000000000e2")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "e2")
	runs := map[string]struct {
		id       uuid.UUID
		total    int
		newOnes  int
		existing int
		statuses []string
		want     []string
	}{
		"everything new":        {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000bbb1"), 2, 2, 0, []string{"new", "new"}, []string{"new", "new"}},
		"counters say existing": {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000bbb2"), 2, 0, 2, []string{"new", "new"}, []string{"not_compared", "not_compared"}},
		"counters say a mix":    {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000bbb3"), 2, 1, 1, []string{"new", "new"}, []string{"not_compared", "not_compared"}},
		"stored one by one":     {uuid.MustParse("eeeeeeee-0000-0000-0000-00000000bbb4"), 2, 1, 1, []string{"new", "existing"}, []string{"new", "existing"}},
	}
	for name, run := range runs {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at, verdict_outcome, verdict_evaluated_at, is_fresh_evaluation, compared, total_findings, new_findings, existing_findings)
			 VALUES ($1, $2, $3, $4, 'main', '2026-01-01T10:00:00Z', '2026-01-01T10:00:00Z', 'pass', '2026-01-01T10:05:00Z', false, true, $5, $6, $7)`,
			run.id, projectID, tenantID, name, run.total, run.newOnes, run.existing)
		require.NoError(t, err)
		evidenceID := uuid.New()
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO evidences (id, casefile_id, subtype, source, collected_at) VALUES ($1, $2, 'code_quality', 'pmd', '2026-01-01T10:00:00Z')`, evidenceID, run.id)
		require.NoError(t, err)
		for index, status := range run.statuses {
			_, err = migrated.DB.ExecContext(ctx,
				`INSERT INTO findings (evidence_id, casefile_id, project_id, tool, rule_id, severity, file_path, fingerprint, status)
				 VALUES ($1, $2, $3, 'pmd', 'r', 'error', 'a.go', $4, $5)`, evidenceID, run.id, projectID, fmt.Sprintf("fp-%d", index), status)
			require.NoError(t, err)
		}
	}

	_, err = provider.UpTo(ctx, 41)
	require.NoError(t, err)
	_, err = provider.Up(ctx)
	require.NoError(t, err)

	caseFiles := casefilepostgres.NewRepository(migrated)
	for name, run := range runs {
		assert.Equal(t, run.want, statusesOf(ctx, t, migrated.DB, run.id), name)
		held, readErr := caseFiles.FindByID(ctx, tenant.NewTenantID(tenantID), casefilevo.NewCaseFileID(run.id))
		require.NoError(t, readErr, name)
		_, compared := held.Changes()
		assert.Equal(t, run.want[0] != "not_compared", compared, name)
		require.NoError(t, caseFiles.Save(ctx, held), name)
	}
}

func statusesOf(ctx context.Context, t *testing.T, db *sql.DB, id uuid.UUID) []string {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SELECT status FROM findings WHERE casefile_id = $1 ORDER BY fingerprint`, id)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var got []string
	for rows.Next() {
		var status string
		require.NoError(t, rows.Scan(&status))
		got = append(got, status)
	}
	require.NoError(t, rows.Err())
	return got
}
