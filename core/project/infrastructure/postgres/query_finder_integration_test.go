package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestProjectQueryList(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	projectAlpha, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "alpha"), projecttest.Name(t, "Alpha"), projecttest.TargetPattern(t, "//alpha/..."))
	require.NoError(t, err)
	p2, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "beta"), projecttest.Name(t, "Beta"), projecttest.TargetPattern(t, "//beta/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, projectAlpha))
	require.NoError(t, projRepo.Save(ctx, p2))

	caseFile := newTestCaseFile(t, projectAlpha.ID(), "abc", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	verdict := newTestVerdict(t)
	require.NoError(t, cfRepo.Save(ctx, caseFile))
	caseFile, err = casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(), caseFile.StartedAt(), caseFile.Evidences(), &verdict, false, 1)
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := query.List(ctx, testTenantID, 10, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 2)
	assert.GreaterOrEqual(t, len(items), 2)

	found := false
	for _, item := range items {
		if item.Key == "alpha" {
			assert.Equal(t, "pass", item.LatestVerdict)
			assert.Equal(t, 2, item.TotalFindings)
			found = true
		}
	}
	assert.True(t, found)
}

func TestProjectQueryGetByID(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)
	qualityGate := zeroToleranceCodeQualityPolicy(t)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "detailed"), projecttest.Name(t, "Detailed Project"), projecttest.TargetPattern(t, "//detailed/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java}, time.Now().UTC())
	project.EnforceGate(qualityGate, time.Now().UTC())
	require.NoError(t, projRepo.Save(ctx, project))

	caseFile := newTestCaseFile(t, project.ID(), "abc123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	verdict := newTestVerdict(t)
	require.NoError(t, cfRepo.Save(ctx, caseFile))
	caseFile, err = casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(), caseFile.StartedAt(), caseFile.Evidences(), &verdict, false, 1)
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	detail, err := query.GetByID(ctx, testTenantID, project.ID().String())
	require.NoError(t, err)
	assert.Equal(t, "detailed", detail.Key)
	assert.Equal(t, "Detailed Project", detail.Name)
	assert.Equal(t, "//detailed/...", detail.TargetPattern)
	require.Len(t, detail.Languages, 1)
	assert.Equal(t, "java", detail.Languages[0])
	require.Len(t, detail.QualityGateRules, 1)
	assert.Equal(t, "code_quality", detail.QualityGateRules[0].Subtype)
	assert.Equal(t, "zero_tolerance", detail.QualityGateRules[0].StrategyType)

	assert.Equal(t, 1, detail.SeverityCounts["error"])
	assert.Equal(t, 1, detail.SeverityCounts["warning"])
	assert.Equal(t, "pass", detail.LatestVerdict)
	assert.Equal(t, 2, detail.TotalFindings)
}

func TestProjectQueryGetByKey(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "by-key"), projecttest.Name(t, "By Key"), projecttest.TargetPattern(t, "//key/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByKey(ctx, testTenantID, "by-key")
	require.NoError(t, err)
	assert.Equal(t, project.ID().String(), detail.ID)
	assert.Equal(t, "By Key", detail.Name)
}

func TestProjectQueryReturnsEmptySlicesNotNil(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "no-extras"), projecttest.Name(t, "No Extras"), projecttest.TargetPattern(t, "//bare/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	t.Run("GetByKey", func(t *testing.T) {
		detail, err := query.GetByKey(ctx, testTenantID, "no-extras")
		require.NoError(t, err)

		assert.NotNil(t, detail.Languages, "Languages must be empty slice, not nil")
		assert.Empty(t, detail.Languages)
		assert.NotNil(t, detail.QualityGateRules, "QualityGateRules must be empty slice, not nil")
		assert.Empty(t, detail.QualityGateRules)
	})

	t.Run("GetByID", func(t *testing.T) {
		detail, err := query.GetByID(ctx, testTenantID, project.ID().String())
		require.NoError(t, err)

		assert.NotNil(t, detail.Languages, "Languages must be empty slice, not nil")
		assert.Empty(t, detail.Languages)
		assert.NotNil(t, detail.QualityGateRules, "QualityGateRules must be empty slice, not nil")
		assert.Empty(t, detail.QualityGateRules)
	})
}

func TestProjectQueryGetByIDNotFound(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)

	_, err := query.GetByID(context.Background(), testTenantID, "nonexistent-id")
	assert.Error(t, err)
}

func TestProjectQueryGetByKeyNotFound(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)

	_, err := query.GetByKey(context.Background(), testTenantID, "nonexistent-key")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestProjectQueryListReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := query.List(ctx, testTenantID, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "count projects")
}

func TestProjectQueryGetByIDReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ctx-get-id"), projecttest.Name(t, "Ctx Get ID"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = query.GetByID(cancelledCtx, testTenantID, project.ID().String())
	assert.Error(t, err)
}

func TestProjectQueryGetByKeyReturnsErrorOnCancelledContext(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "ctx-get-key"), projecttest.Name(t, "Ctx Get Key"), projecttest.TargetPattern(t, "//ctx/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = query.GetByKey(cancelledCtx, testTenantID, "ctx-get-key")
	assert.Error(t, err)
}

func TestProjectQueryListPagination(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	for i := range 3 {
		key := fmt.Sprintf("page-%d", i)
		p, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//page/..."))
		require.NoError(t, err)
		require.NoError(t, projRepo.Save(ctx, p))
	}

	items, total, err := query.List(ctx, testTenantID, 2, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 3)
	assert.Len(t, items, 2)

	items2, total2, err := query.List(ctx, testTenantID, 2, 2)
	require.NoError(t, err)
	assert.Equal(t, total, total2)
	assert.GreaterOrEqual(t, len(items2), 1)
}

func TestProjectQueryGetByKeyWithQualityGateRules(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	qualityGate := zeroToleranceCodeQualityPolicy(t)

	java, err := language.NewLanguage("java")
	require.NoError(t, err)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "qg-key"), projecttest.Name(t, "QG Key Project"), projecttest.TargetPattern(t, "//qg/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java}, time.Now().UTC())
	project.EnforceGate(qualityGate, time.Now().UTC())
	require.NoError(t, projRepo.Save(ctx, project))

	caseFile := newTestCaseFile(t, project.ID(), "qgkey123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	verdict := newTestVerdict(t)
	require.NoError(t, cfRepo.Save(ctx, caseFile))
	caseFile, err = casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(), caseFile.StartedAt(), caseFile.Evidences(), &verdict, false, 1)
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	detail, err := query.GetByKey(ctx, testTenantID, "qg-key")
	require.NoError(t, err)
	assert.Equal(t, "QG Key Project", detail.Name)
	require.Len(t, detail.QualityGateRules, 1)
	assert.Equal(t, "code_quality", detail.QualityGateRules[0].Subtype)
	assert.Equal(t, "zero_tolerance", detail.QualityGateRules[0].StrategyType)
	assert.Equal(t, 1, detail.SeverityCounts["error"])
	assert.Equal(t, "pass", detail.LatestVerdict)
}

func TestProjectQueryGetByIDWithoutCasefiles(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	java, err := language.NewLanguage("java")
	require.NoError(t, err)
	qualityGate := zeroToleranceCodeQualityPolicy(t)

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "no-cases"), projecttest.Name(t, "No CaseFiles"), projecttest.TargetPattern(t, "//nocase/..."))
	require.NoError(t, err)
	project.AdoptLanguages([]language.Language{java}, time.Now().UTC())
	project.EnforceGate(qualityGate, time.Now().UTC())
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByID(ctx, testTenantID, project.ID().String())
	require.NoError(t, err)
	assert.Equal(t, "no-cases", detail.Key)
	assert.Equal(t, "No CaseFiles", detail.Name)
	assert.Equal(t, "", detail.LatestVerdict)
	assert.Equal(t, 0, detail.TotalFindings)
	assert.Empty(t, detail.SeverityCounts)
	require.Len(t, detail.Languages, 1)
	assert.Equal(t, "java", detail.Languages[0])
	require.Len(t, detail.QualityGateRules, 1)
	assert.Equal(t, "code_quality", detail.QualityGateRules[0].Subtype)
}

func TestProjectQueryGetByKeyWithoutCasefiles(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "no-cases-key"), projecttest.Name(t, "No CaseFiles Key"), projecttest.TargetPattern(t, "//nocase/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	detail, err := query.GetByKey(ctx, testTenantID, "no-cases-key")
	require.NoError(t, err)
	assert.Equal(t, "", detail.LatestVerdict)
	assert.Equal(t, 0, detail.TotalFindings)
	assert.Empty(t, detail.SeverityCounts)
}

func TestProjectQueryGetByIDSeverityCountsAllTypes(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "sev-counts"), projecttest.Name(t, "Severity Counts"), projecttest.TargetPattern(t, "//sev/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	caseFile := newTestCaseFile(t, project.ID(), "sev123", "main")
	ev := newMultiSeverityEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))

	verdict := newTestVerdict(t)
	require.NoError(t, cfRepo.Save(ctx, caseFile))
	caseFile, err = casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(), caseFile.StartedAt(), caseFile.Evidences(), &verdict, false, 1)
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	detail, err := query.GetByID(ctx, testTenantID, project.ID().String())
	require.NoError(t, err)
	assert.Equal(t, 1, detail.SeverityCounts["error"])
	assert.Equal(t, 2, detail.SeverityCounts["warning"])
	assert.Equal(t, 1, detail.SeverityCounts["note"])
	assert.Equal(t, "pass", detail.LatestVerdict)
	assert.Equal(t, 4, detail.TotalFindings)
}

func TestProjectQueryListWithCasefilesAndWithout(t *testing.T) {
	db := setupDB(t)
	projRepo := projectpostgres.NewRepository(db)
	cfRepo := casefilepostgres.NewRepository(db)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	withCF, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "with-cf"), projecttest.Name(t, "With CaseFile"), projecttest.TargetPattern(t, "//with/..."))
	require.NoError(t, err)
	withoutCF, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "without-cf"), projecttest.Name(t, "Without CaseFile"), projecttest.TargetPattern(t, "//without/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, withCF))
	require.NoError(t, projRepo.Save(ctx, withoutCF))

	caseFile := newTestCaseFile(t, withCF.ID(), "listcf123", "main")
	ev := newFindingsEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	verdict := newTestVerdict(t)
	require.NoError(t, cfRepo.Save(ctx, caseFile))
	caseFile, err = casefileagg.ReconstituteCaseFile(caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(), caseFile.StartedAt(), caseFile.Evidences(), &verdict, false, 1)
	require.NoError(t, err)
	require.NoError(t, cfRepo.Save(ctx, caseFile))

	items, total, err := query.List(ctx, testTenantID, 10, 0)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, 2)

	var foundWith, foundWithout bool
	for _, item := range items {
		if item.Key == "with-cf" {
			assert.Equal(t, "pass", item.LatestVerdict)
			assert.Equal(t, 2, item.TotalFindings)
			foundWith = true
		}
		if item.Key == "without-cf" {
			assert.Equal(t, "", item.LatestVerdict)
			assert.Equal(t, 0, item.TotalFindings)
			foundWithout = true
		}
	}
	assert.True(t, foundWith)
	assert.True(t, foundWithout)
}

func TestProjectQueryGetByIDReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-date-id"), projecttest.Name(t, "Bad Date"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE projects SET created_at = 'not-a-date' WHERE id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = query.GetByID(ctx, testTenantID, project.ID().String())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestProjectQueryGetByKeyReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-date-key"), projecttest.Name(t, "Bad Date Key"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE projects SET created_at = 'not-a-date' WHERE id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, err = query.GetByKey(ctx, testTenantID, "bad-date-key")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestProjectQueryListReturnsErrorOnCorruptedCreatedAt(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "bad-date-list"), projecttest.Name(t, "Bad Date List"), projecttest.TargetPattern(t, "//bad/..."))
	require.NoError(t, err)
	require.NoError(t, projRepo.Save(ctx, project))

	_, err = testDB.ExecContext(ctx,
		"UPDATE projects SET created_at = 'not-a-date' WHERE id = ?",
		project.ID().UUID())
	require.NoError(t, err)

	_, _, err = query.List(ctx, testTenantID, 10, 0)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "created_at")
}

func TestProjectQueryListWithNoProjects(t *testing.T) {
	db := setupDB(t)
	query := projectpostgres.NewProjectFinder(db)
	ctx := context.Background()

	items, total, err := query.List(ctx, testTenantID, 10, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, items)
}

func TestProjectQueryListPagesEveryProjectExactlyOnceWhenCreatedAtTies(t *testing.T) {
	testDB := setupDB(t)
	projRepo := projectpostgres.NewRepository(testDB)
	query := projectpostgres.NewProjectFinder(testDB)
	ctx := context.Background()

	const total = 60
	for i := range total {
		key := fmt.Sprintf("tie-%02d", i)
		p, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//tie/..."))
		require.NoError(t, err)
		require.NoError(t, projRepo.Save(ctx, p))
	}
	_, err := testDB.ExecContext(ctx, "UPDATE projects SET created_at = (SELECT MIN(created_at) FROM projects)")
	require.NoError(t, err)

	seen := make(map[string]int, total)
	const pageSize = 7
	for offset := 0; offset < total; offset += pageSize {
		items, count, err := query.List(ctx, testTenantID, pageSize, offset)
		require.NoError(t, err)
		require.Equal(t, total, count)
		for _, item := range items {
			seen[item.ID]++
		}
	}

	assert.Len(t, seen, total)
	for id, times := range seen {
		assert.Equal(t, 1, times, "project %s appeared %d times", id, times)
	}
}
