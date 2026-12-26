package getfilecoverage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getfilecoverage"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const (
	tenantID   = "22222222-2222-2222-2222-222222222222"
	caseFileID = "33333333-3333-3333-3333-333333333333"
)

type fakeFinder struct {
	result getfilecoverage.Result
	err    error
	asked  [3]string
}

func (f *fakeFinder) Find(_ context.Context, tenant tenant.TenantID, caseFile casefilevo.CaseFileID, path string) (getfilecoverage.Result, error) {
	f.asked = [3]string{tenant.String(), caseFile.String(), path}
	return f.result, f.err
}

func TestNewQueryRejectsAnEmptyTenant(t *testing.T) {
	_, err := getfilecoverage.NewQuery(" ", caseFileID, "a.go")

	require.ErrorIs(t, err, getfilecoverage.ErrInvalidQuery)
}

func TestNewQueryRejectsAnEmptyCaseFile(t *testing.T) {
	_, err := getfilecoverage.NewQuery(tenantID, "", "a.go")

	require.ErrorIs(t, err, getfilecoverage.ErrInvalidQuery)
}

func TestNewQueryRejectsAnEmptyPath(t *testing.T) {
	_, err := getfilecoverage.NewQuery(tenantID, caseFileID, "")

	require.ErrorIs(t, err, getfilecoverage.ErrInvalidQuery)
}

func TestExecuteAsksTheFinderWithTheTenantOfTheQuery(t *testing.T) {
	finder := &fakeFinder{result: getfilecoverage.Result{Found: true, Covered: []int{1}, Uncovered: []int{2}}}
	query, err := getfilecoverage.NewQuery(tenantID, caseFileID, "a.go")
	require.NoError(t, err)

	got, err := getfilecoverage.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, [3]string{tenantID, caseFileID, "a.go"}, finder.asked)
	assert.True(t, got.Found)
	assert.Equal(t, []int{1}, got.Covered)
}

func TestExecuteReportsTheFailureOfTheFinder(t *testing.T) {
	boom := errors.New("boom")
	query, err := getfilecoverage.NewQuery(tenantID, caseFileID, "a.go")
	require.NoError(t, err)

	_, err = getfilecoverage.NewHandler(&fakeFinder{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
}

func TestNewHandlerPanicsWithoutAFinder(t *testing.T) {
	assert.Panics(t, func() { getfilecoverage.NewHandler(nil) })
}
