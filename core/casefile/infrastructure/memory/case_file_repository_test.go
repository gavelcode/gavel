package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func TestCaseFileRepositorySaveAndFindByID(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	cf := newTestCaseFile(t, "abc123", "main")
	require.NoError(t, repo.Save(ctx, cf))

	found, err := repo.FindByID(ctx, testTenantID, cf.ID())
	require.NoError(t, err)
	assert.Equal(t, cf.ID(), found.ID())
}

func TestCaseFileRepositoryFindByIDNotFound(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	id := casefilevo.NewCaseFileID(uuid.New())

	_, err := repo.FindByID(ctx, testTenantID, id)
	assert.ErrorIs(t, err, memory.ErrCaseFileNotFound)
}

func TestCaseFileRepositoryFindByProject(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	projectID := mustGenerateProjectID(t)
	cf1 := newCaseFileWithProject(t, projectID, "abc123", "main", time.Now().UTC())
	cf2 := newCaseFileWithProject(t, projectID, "def456", "main", time.Now().UTC())
	require.NoError(t, repo.Save(ctx, cf1))
	require.NoError(t, repo.Save(ctx, cf2))

	results, err := repo.FindByProject(ctx, projectID)
	require.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestCaseFileRepositoryFindLatestByBranch(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	projectID := mustGenerateProjectID(t)
	earlier := newCaseFileWithProject(t, projectID, "aaa", "main", time.Now().Add(-time.Hour))
	later := newCaseFileWithProject(t, projectID, "bbb", "main", time.Now())

	require.NoError(t, repo.Save(ctx, earlier))
	require.NoError(t, repo.Save(ctx, later))

	found, err := repo.FindLatestByBranch(ctx, projectID, "main")
	require.NoError(t, err)
	assert.Equal(t, later.ID(), found.ID())
}

func TestCaseFileRepositoryFindLatestByBranchNotFound(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	_, err := repo.FindLatestByBranch(ctx, mustGenerateProjectID(t), "main")
	assert.ErrorIs(t, err, memory.ErrCaseFileNotFound)
}

func TestCaseFileRepositorySaveUpdatesExisting(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	caseFile := newTestCaseFile(t, "abc123", "main")
	require.NoError(t, repo.Save(ctx, caseFile))

	ev := newTestEvidence(t)
	require.NoError(t, caseFile.AddEvidence(ev, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Len(t, found.Evidences(), 1)
}

func mustGenerateProjectID(t *testing.T) projectvo.ProjectID {
	t.Helper()
	id := projectvo.NewProjectID(uuid.New())
	return id
}

func newTestCaseFile(t *testing.T, commitSHA, branch string) casefileagg.CaseFile {
	t.Helper()
	return newCaseFileWithProject(t, mustGenerateProjectID(t), commitSHA, branch, time.Now().UTC())
}

func newCaseFileWithProject(t *testing.T, projectID projectvo.ProjectID, commitSHA, branch string, startedAt time.Time) casefileagg.CaseFile {
	t.Helper()
	commitSHA1, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	branch1, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	cf, err := casefileagg.NewCaseFile(testTenantID, projectID, commitSHA1, branch1, startedAt, startedAt)
	require.NoError(t, err)
	return cf
}

func newTestEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	fp, err := finding.NewFingerprintID("test-fp-1")
	require.NoError(t, err)
	f, err := finding.NewFinding("pmd", "rule1", finding.SeverityError, "file.java", 10, "msg", fp)
	require.NoError(t, err)
	fc, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{f})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "pmd", fc, time.Now().UTC())
	require.NoError(t, err)
	return ev
}
