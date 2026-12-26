package casefilefindings_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
	"github.com/usegavel/gavel/core/supporting/infrastructure/casefilefindings"
)

var (
	testTenant   = tenant.NewTenantID(uuid.New())
	testCaseFile = uuid.New()
)

type fakeFinder struct {
	views    []listfindings.FindingView
	err      error
	tenantID string
	caseFile string
	filePath string
}

func (f *fakeFinder) ListByFile(_ context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, filePath string) ([]listfindings.FindingView, error) {
	f.tenantID, f.caseFile, f.filePath = tenantID.String(), caseFileID.String(), filePath
	return f.views, f.err
}

type fakeKeys struct{}

func (fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) (map[string]string, error) {
	return map[string]string{}, nil
}

func fetcher(finder *fakeFinder) *casefilefindings.Fetcher {
	return casefilefindings.New(listfindingsbyfile.NewHandler(finder, fakeKeys{}))
}

func TestFetchAsksTheCaseFileApplicationForTheFileOfTheCaseFile(t *testing.T) {
	finder := &fakeFinder{views: []listfindings.FindingView{
		{Tool: "golint", RuleID: "R1", Severity: "warning", FilePath: "a.go", Line: 2, Message: "bad", FingerprintID: "fp", Status: "new", Source: "golint", CommitSHA: "abc", CaseFileID: testCaseFile.String()},
	}}

	got, err := fetcher(finder).Fetch(context.Background(), testTenant, testCaseFile, "a.go")

	require.NoError(t, err)
	assert.Equal(t, []filefindings.Finding{
		{Tool: "golint", RuleID: "R1", Severity: "warning", FilePath: "a.go", Line: 2, Message: "bad", FingerprintID: "fp", Status: "new", Source: "golint", CommitSHA: "abc", CaseFileID: testCaseFile.String()},
	}, got)
	assert.Equal(t, testTenant.String(), finder.tenantID)
	assert.Equal(t, testCaseFile.String(), finder.caseFile)
	assert.Equal(t, "a.go", finder.filePath)
}

func TestFetchReportsTheFailure(t *testing.T) {
	boom := errors.New("boom")

	_, err := fetcher(&fakeFinder{err: boom}).Fetch(context.Background(), testTenant, testCaseFile, "a.go")

	require.ErrorIs(t, err, boom)
}

func TestNewPanicsWithoutTheHandler(t *testing.T) {
	assert.Panics(t, func() { casefilefindings.New(nil) })
}
