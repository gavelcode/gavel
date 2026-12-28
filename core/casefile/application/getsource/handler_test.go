package getsource_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getsource"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

const (
	testTenant   = "22222222-2222-2222-2222-222222222222"
	testCaseFile = "33333333-3333-3333-3333-333333333333"
)

type fakeFinder struct {
	result     getsource.Result
	err        error
	tenantID   tenant.TenantID
	caseFileID casefilevo.CaseFileID
	path       casefilevo.SourcePath
}

func (f *fakeFinder) Find(_ context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, path casefilevo.SourcePath) (getsource.Result, error) {
	f.tenantID, f.caseFileID, f.path = tenantID, caseFileID, path
	return f.result, f.err
}

func TestNewHandlerPanicsWithoutAFinder(t *testing.T) {
	assert.Panics(t, func() { getsource.NewHandler(nil) })
}

func TestNewQueryRefusesWhatCannotBeAsked(t *testing.T) {
	cases := map[string][3]string{
		"tenant id":    {"not-a-uuid", testCaseFile, "a.go"},
		"case file id": {testTenant, "not-a-uuid", "a.go"},
		"path":         {testTenant, testCaseFile, "../a.go"},
	}
	for field, raw := range cases {
		_, err := getsource.NewQuery(raw[0], raw[1], raw[2])

		require.ErrorIs(t, err, getsource.ErrInvalidQuery, field)
		assert.Contains(t, err.Error(), field)
		assert.Equal(t, failure.Validation, failure.Of(err))
	}
}

func TestNewQueryAsksForTheCleanPath(t *testing.T) {
	query, err := getsource.NewQuery(testTenant, testCaseFile, "./a/../b.go")

	require.NoError(t, err)
	assert.Equal(t, "b.go", query.Path().String())
}

func TestExecuteAnswersTheContentAndTheCoverageOfTheFileOfTheRun(t *testing.T) {
	finder := &fakeFinder{result: getsource.Result{Content: "package a\n", Coverage: &getsource.Coverage{Covered: []int{1}, Uncovered: []int{2}}}}
	query, err := getsource.NewQuery(testTenant, testCaseFile, "a.go")
	require.NoError(t, err)

	result, err := getsource.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "package a\n", result.Content)
	assert.Equal(t, []int{1}, result.Coverage.Covered)
	assert.Equal(t, []int{2}, result.Coverage.Uncovered)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, testCaseFile, finder.caseFileID.String())
	assert.Equal(t, "a.go", finder.path.String())
}

func TestExecuteKeepsAMissingCoverageMissing(t *testing.T) {
	finder := &fakeFinder{result: getsource.Result{Content: "x"}}
	query, err := getsource.NewQuery(testTenant, testCaseFile, "a.go")
	require.NoError(t, err)

	result, err := getsource.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Nil(t, result.Coverage)
}

func TestExecuteSaysWhichOfTheTwoIsNotFound(t *testing.T) {
	cases := map[string]error{
		"case file": casefileagg.ErrCaseFileNotFound,
		"source":    getsource.ErrSourceNotFound,
	}
	for name, notFound := range cases {
		finder := &fakeFinder{err: fmt.Errorf("find: %w", notFound)}
		query, err := getsource.NewQuery(testTenant, testCaseFile, "a.go")
		require.NoError(t, err)

		_, err = getsource.NewHandler(finder).Execute(context.Background(), query)

		require.ErrorIs(t, err, notFound, name)
		assert.Equal(t, failure.NotFound, failure.Of(err), name)
	}
}

func TestExecuteSaysWhatItWasDoingWhenTheStoreFails(t *testing.T) {
	finder := &fakeFinder{err: errors.New("the database is down")}
	query, err := getsource.NewQuery(testTenant, testCaseFile, "a.go")
	require.NoError(t, err)

	_, err = getsource.NewHandler(finder).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "find the source a.go of the case file")
	assert.Contains(t, err.Error(), "the database is down")
}
