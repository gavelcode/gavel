package casefileanalyses_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/infrastructure/casefileanalyses"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	analyses map[string]latestanalyses.Analysis
	err      error
	asked    []string
}

func (f *fakeFinder) LatestAnalyses(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]latestanalyses.Analysis, error) {
	f.asked = nil
	for _, projectID := range projectIDs {
		f.asked = append(f.asked, projectID.String())
	}
	return f.analyses, f.err
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { casefileanalyses.New(nil) })
}

func TestOfProjectsTranslatesTheAnswerOfTheCaseFileContext(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{analyses: map[string]latestanalyses.Analysis{
		first: {Verdict: "fail", TotalFindings: 4, SeverityCounts: map[string]int{"error": 1, "warning": 3}},
	}}
	resolver := casefileanalyses.New(latestanalyses.NewHandler(finder))

	analyses, err := resolver.OfProjects(context.Background(), testTenant, []string{first, second})

	require.NoError(t, err)
	require.Len(t, analyses, 1)
	assert.Equal(t, "fail", analyses[first].Verdict)
	assert.Equal(t, 4, analyses[first].TotalFindings)
	assert.Equal(t, map[string]int{"error": 1, "warning": 3}, analyses[first].SeverityCounts)
	assert.Equal(t, []string{first, second}, finder.asked)
}

func TestOfProjectsReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := casefileanalyses.New(latestanalyses.NewHandler(&fakeFinder{err: boom}))

	_, err := resolver.OfProjects(context.Background(), testTenant, []string{uuid.NewString()})

	require.ErrorIs(t, err, boom)
}

func TestOfProjectsRejectsAnIdThatIsNotAUUID(t *testing.T) {
	resolver := casefileanalyses.New(latestanalyses.NewHandler(&fakeFinder{}))

	_, err := resolver.OfProjects(context.Background(), testTenant, []string{"nope"})

	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
}
