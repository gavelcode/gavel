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
	assert.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
}

func TestCaseFileRepositorySaveUpdatesExisting(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()

	created := newTestCaseFile(t, "abc123", "main")
	require.NoError(t, repo.Save(ctx, created))

	caseFile, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	assert.Equal(t, 1, caseFile.Version())
	require.NoError(t, caseFile.AddEvidence(newTestEvidence(t), time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, caseFile))

	found, err := repo.FindByID(ctx, testTenantID, caseFile.ID())
	require.NoError(t, err)
	assert.Len(t, found.Evidences(), 1)
	assert.Equal(t, 2, found.Version())
}

func TestCaseFileRepositorySaveRejectsANewCaseFileThatAlreadyExists(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()
	created := newTestCaseFile(t, "abc123", "main")
	require.NoError(t, repo.Save(ctx, created))

	err := repo.Save(ctx, created)

	assert.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
}

func TestCaseFileRepositorySaveRejectsAStaleCopy(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()
	created := newTestCaseFile(t, "abc123", "main")
	require.NoError(t, repo.Save(ctx, created))
	first, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	second, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, first))

	err = repo.Save(ctx, second)

	assert.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
}

func TestCaseFileRepositoryReplacesTheCaseFileOfTheSameCommit(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()
	projectID := mustGenerateProjectID(t)
	older := newCaseFileWithProject(t, projectID, "abc123", "main", time.Now().UTC())
	require.NoError(t, repo.Save(ctx, older))
	olderLoaded, err := repo.FindByID(ctx, testTenantID, older.ID())
	require.NoError(t, err)
	newer := newCaseFileWithProject(t, projectID, "abc123", "main", time.Now().UTC())
	require.NoError(t, repo.Save(ctx, newer))

	_, err = repo.FindByID(ctx, testTenantID, older.ID())
	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	require.ErrorIs(t, repo.Save(ctx, olderLoaded), casefileagg.ErrConcurrentUpdate)
	_, err = repo.FindByID(ctx, testTenantID, newer.ID())
	assert.NoError(t, err)
}

func TestCaseFileRepositoryRejectsAnEvidenceIdOfAnotherCaseFile(t *testing.T) {
	repo := memory.NewCaseFileRepository()
	ctx := context.Background()
	shared := newTestEvidence(t)
	owner := newTestCaseFile(t, "aaa", "main")
	require.NoError(t, owner.AddEvidence(shared, time.Now().UTC()))
	require.NoError(t, repo.Save(ctx, owner))
	other := newTestCaseFile(t, "bbb", "main")
	require.NoError(t, other.AddEvidence(shared, time.Now().UTC()))

	err := repo.Save(ctx, other)

	assert.ErrorIs(t, err, casefileagg.ErrEvidenceTaken)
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
