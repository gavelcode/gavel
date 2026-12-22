package createcasefile

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type stubCaseFileRepo struct {
	saveErr error
}

func (s *stubCaseFileRepo) Save(_ context.Context, _ casefileagg.CaseFile) error { return s.saveErr }
func (s *stubCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	return casefileagg.CaseFile{}, nil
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

type stubPolicies struct {
	findErr error
}

func (s *stubPolicies) ForProject(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID) (judgingpolicy.Policy, error) {
	return judgingpolicy.Policy{}, s.findErr
}

func TestExecuteNewCaseFileDomainError(t *testing.T) {
	handler := &Handler{
		caseFiles: &stubCaseFileRepo{},
		policies:  &stubPolicies{},
	}

	cmd := Command{
		tenantID:  testTenant.String(),
		projectID: uuid.NewString(),
		commitSHA: "abc",
		branch:    "main",
		startedAt: time.Time{},
	}

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "new case file")
}

func TestExecuteSaveError(t *testing.T) {
	handler := &Handler{
		caseFiles: &stubCaseFileRepo{saveErr: errors.New("disk full")},
		policies:  &stubPolicies{},
	}

	cmd := Command{
		tenantID:  testTenant.String(),
		projectID: uuid.NewString(),
		commitSHA: "abc",
		branch:    "main",
		startedAt: time.Now().UTC(),
	}

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "save case file")
}
