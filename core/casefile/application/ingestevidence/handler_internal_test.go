package ingestevidence

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type stubCaseFileRepo struct {
	cf      casefileagg.CaseFile
	findErr error
	saveErr error
}

func (s *stubCaseFileRepo) Save(_ context.Context, _ casefileagg.CaseFile) error { return s.saveErr }
func (s *stubCaseFileRepo) DeleteAbandonedRuns(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.AbandonmentDeadline) error {
	return nil
}

func (s *stubCaseFileRepo) CommitSeenAt(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.CommitSHA, _ casefilevo.Branch) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (s *stubCaseFileRepo) ReplaceEarlierRuns(_ context.Context, _ casefileagg.CaseFile) error {
	return nil
}
func (s *stubCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	if s.findErr != nil {
		return casefileagg.CaseFile{}, s.findErr
	}
	return s.cf, nil
}
func TestNewHandlerPanicsOnNilRepo(t *testing.T) {
	assert.Panics(t, func() { NewHandler(nil, DiscardedFileCoverage{}) })
}

func TestNewHandlerPanicsWithoutAStoreOfFileCoverage(t *testing.T) {
	assert.Panics(t, func() { NewHandler(&stubCaseFileRepo{}, nil) })
}

func TestExecuteEvidenceToDomainError(t *testing.T) {
	now := time.Now().UTC()
	projectID := projectvo.NewProjectID(uuid.New())
	commitSHA1, err := casefilevo.NewCommitSHA("sha")
	require.NoError(t, err)
	branch1, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	cf, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA1, branch1, now, now)
	require.NoError(t, err)

	handler := NewHandler(&stubCaseFileRepo{cf: cf}, DiscardedFileCoverage{})

	cmd := Command{tenantID: testTenant, caseFileID: cf.ID(), evidences: []evidencedto.Evidence{{
		Subtype: "INVALID", Source: "test", CollectedAt: now,
	}}}

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "evidence[0]")
}

func TestExecuteAddEvidenceErrorAlreadyJudged(t *testing.T) {
	now := time.Now().UTC()
	projectID := projectvo.NewProjectID(uuid.New())
	commitSHA2, err := casefilevo.NewCommitSHA("sha")
	require.NoError(t, err)
	branch2, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA2, branch2, now, now)
	require.NoError(t, err)

	held, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
	require.NoError(t, err)
	submitted, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), held, now)
	require.NoError(t, err)
	require.NoError(t, caseFile.AddEvidence(submitted, now))

	_, _, err = caseFile.Judge(qualitygate.Gate{}, circumstances.New(), now)
	require.NoError(t, err)

	handler := NewHandler(&stubCaseFileRepo{cf: caseFile}, DiscardedFileCoverage{})

	cmd := Command{tenantID: testTenant, caseFileID: caseFile.ID(), evidences: []evidencedto.Evidence{{
		Subtype:     "code_quality",
		Source:      "test",
		CollectedAt: now,
		Findings: []evidencedto.Finding{{
			Tool: "t", RuleID: "r", Severity: "warning",
			FilePath: "f.go", Line: 1, Message: "m", FingerprintID: uuid.NewString(),
		}},
	}}}

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "evidence[0]")
}

func TestExecuteSaveError(t *testing.T) {
	now := time.Now().UTC()
	projectID := projectvo.NewProjectID(uuid.New())
	commitSHA3, err := casefilevo.NewCommitSHA("sha")
	require.NoError(t, err)
	branch3, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	cf, err := casefileagg.NewCaseFile(testTenant, projectID, commitSHA3, branch3, now, now)
	require.NoError(t, err)

	handler := NewHandler(&stubCaseFileRepo{cf: cf, saveErr: errors.New("disk full")}, DiscardedFileCoverage{})

	cmd := Command{tenantID: testTenant, caseFileID: cf.ID(), evidences: []evidencedto.Evidence{{
		Subtype:     "code_quality",
		Source:      "test",
		CollectedAt: now,
		Findings: []evidencedto.Finding{{
			Tool: "t", RuleID: "r", Severity: "warning",
			FilePath: "f.go", Line: 1, Message: "m", FingerprintID: uuid.NewString(),
		}},
	}}}

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save case file")
}
