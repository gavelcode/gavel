package casefilecoverage_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getfilecoverage"
	"github.com/usegavel/gavel/core/supporting/infrastructure/casefilecoverage"
)

const (
	tenantID   = "22222222-2222-2222-2222-222222222222"
	caseFileID = "33333333-3333-3333-3333-333333333333"
)

type fakeFinder struct {
	result getfilecoverage.Result
	err    error
	tenant string
}

func (f *fakeFinder) Find(_ context.Context, tenant, _, _ string) (getfilecoverage.Result, error) {
	f.tenant = tenant
	return f.result, f.err
}

func TestFetchAsksTheCaseFileApplicationWithTheTenant(t *testing.T) {
	finder := &fakeFinder{result: getfilecoverage.Result{Found: true, Covered: []int{1, 2}, Uncovered: []int{3}}}

	got, err := casefilecoverage.New(getfilecoverage.NewHandler(finder)).Fetch(context.Background(), tenantID, caseFileID, "a.go")

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, []int{1, 2}, got.Covered)
	assert.Equal(t, []int{3}, got.Uncovered)
	assert.Equal(t, tenantID, finder.tenant)
}

func TestFetchIsNilWhenTheCaseFileHasNoCoverageOfTheFile(t *testing.T) {
	got, err := casefilecoverage.New(getfilecoverage.NewHandler(&fakeFinder{})).Fetch(context.Background(), tenantID, caseFileID, "a.go")

	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestFetchReportsTheFailure(t *testing.T) {
	boom := errors.New("boom")

	_, err := casefilecoverage.New(getfilecoverage.NewHandler(&fakeFinder{err: boom})).Fetch(context.Background(), tenantID, caseFileID, "a.go")

	require.ErrorIs(t, err, boom)
}

func TestNewPanicsWithoutTheHandler(t *testing.T) {
	assert.Panics(t, func() { casefilecoverage.New(nil) })
}
