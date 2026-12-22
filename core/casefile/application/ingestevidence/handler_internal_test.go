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
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type stubCaseFileRepo struct {
	cf      casefileagg.CaseFile
	findErr error
	saveErr error
}

func (s *stubCaseFileRepo) Save(_ context.Context, _ casefileagg.CaseFile) error { return s.saveErr }
func (s *stubCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	if s.findErr != nil {
		return casefileagg.CaseFile{}, s.findErr
	}
	return s.cf, nil
}
func (s *stubCaseFileRepo) FindLatestByBranch(_ context.Context, _ projectvo.ProjectID, _ string) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, nil
}
func (s *stubCaseFileRepo) FindByProject(_ context.Context, _ projectvo.ProjectID) ([]casefileagg.CaseFile, error) {
	return nil, nil
}
func (s *stubCaseFileRepo) FindFingerprintIDsByBranch(_ context.Context, _ projectvo.ProjectID, _ string) ([]finding.FingerprintID, error) {
	return nil, nil
}

func TestNewHandlerPanicsOnNilRepo(t *testing.T) {
	assert.Panics(t, func() { NewHandler(nil) })
}

func TestExecuteParseCaseFileIDError(t *testing.T) {
	handler := &Handler{caseFiles: &stubCaseFileRepo{}}

	cmd := Command{tenantID: testTenant.String(), caseFileID: "not-a-uuid", evidences: []evidencedto.Evidence{{
		Subtype: "code_quality", Source: "test", CollectedAt: time.Now(),
	}}}

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "case file id")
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

	handler := &Handler{caseFiles: &stubCaseFileRepo{cf: cf}}

	cmd := Command{tenantID: testTenant.String(), caseFileID: cf.ID().String(), evidences: []evidencedto.Evidence{{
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

	_, err = caseFile.Judge(qualitygate.Gate{}, nil, now, nil)
	require.NoError(t, err)

	handler := &Handler{caseFiles: &stubCaseFileRepo{cf: caseFile}}

	cmd := Command{tenantID: testTenant.String(), caseFileID: caseFile.ID().String(), evidences: []evidencedto.Evidence{{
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

	handler := &Handler{caseFiles: &stubCaseFileRepo{cf: cf, saveErr: errors.New("disk full")}}

	cmd := Command{tenantID: testTenant.String(), caseFileID: cf.ID().String(), evidences: []evidencedto.Evidence{{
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
