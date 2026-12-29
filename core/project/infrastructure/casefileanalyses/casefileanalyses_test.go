package casefileanalyses_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/infrastructure/casefileanalyses"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	analyses map[string]latestanalyses.Analysis
	err      error
	asked    []string
	branches []string
}

func (f *fakeFinder) LatestAnalyses(_ context.Context, _ tenant.TenantID, followed []latestanalyses.ProjectBranch) (map[string]latestanalyses.Analysis, error) {
	f.asked, f.branches = nil, nil
	for _, pair := range followed {
		f.asked = append(f.asked, pair.ProjectID().String())
		f.branches = append(f.branches, pair.Branch().String())
	}
	return f.analyses, f.err
}

type noFormerBranches struct{}

func (noFormerBranches) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) ([]listfindings.ProjectBranch, error) {
	answered := make([]listfindings.ProjectBranch, 0, len(projectIDs))
	for _, id := range projectIDs {
		answered = append(answered, listfindings.ProjectBranch{ProjectID: id})
	}
	return answered, nil
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { casefileanalyses.New(nil) })
}

func TestOfProjectsTranslatesTheAnswerOfTheCaseFileContext(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{analyses: map[string]latestanalyses.Analysis{
		first: {Branch: "trunk", StandsIn: true, Verdict: "fail", TotalFindings: counted(4), SeverityCounts: map[string]int{"error": 1, "warning": 3}},
	}}
	resolver := casefileanalyses.New(latestanalyses.NewHandler(finder, noFormerBranches{}))

	analyses, err := resolver.OfProjects(context.Background(), testTenant, []latestanalysis.Followed{{ProjectID: first, Branch: "main"}, {ProjectID: second, Branch: "trunk"}})

	require.NoError(t, err)
	require.Len(t, analyses, 1)
	assert.Equal(t, "fail", analyses[first].Verdict)
	assert.Equal(t, "trunk", analyses[first].Branch)
	assert.Equal(t, "trunk", analyses[first].OtherBranch())
	require.NotNil(t, analyses[first].TotalFindings)
	assert.Equal(t, 4, *analyses[first].TotalFindings)
	assert.Equal(t, map[string]int{"error": 1, "warning": 3}, analyses[first].SeverityCounts)
	assert.Equal(t, []string{first, second}, finder.asked)
	assert.Equal(t, []string{"main", "trunk"}, finder.branches)
}

func TestOfProjectsReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := casefileanalyses.New(latestanalyses.NewHandler(&fakeFinder{err: boom}, noFormerBranches{}))

	_, err := resolver.OfProjects(context.Background(), testTenant, []latestanalysis.Followed{{ProjectID: uuid.NewString(), Branch: "main"}})

	require.ErrorIs(t, err, boom)
}

func TestOfProjectsRejectsAnIdThatIsNotAUUID(t *testing.T) {
	resolver := casefileanalyses.New(latestanalyses.NewHandler(&fakeFinder{}, noFormerBranches{}))

	_, err := resolver.OfProjects(context.Background(), testTenant, []latestanalysis.Followed{{ProjectID: "nope", Branch: "main"}})

	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
	assert.Equal(t, failure.Internal, failure.Of(err))
	assert.ErrorContains(t, err, "cannot be read")
}

func TestOfProjectsRejectsABlankBranch(t *testing.T) {
	resolver := casefileanalyses.New(latestanalyses.NewHandler(&fakeFinder{}, noFormerBranches{}))

	_, err := resolver.OfProjects(context.Background(), testTenant, []latestanalysis.Followed{{ProjectID: uuid.NewString(), Branch: ""}})

	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
}

func counted(count int) *int { return &count }

func TestOfProjectsKeepsWhetherAGateJudgedTheLatestRun(t *testing.T) {
	judged, ungated := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{analyses: map[string]latestanalyses.Analysis{
		judged:  {Verdict: "pass", JudgedByGate: true},
		ungated: {Verdict: "pass"},
	}}

	analyses, err := casefileanalyses.New(latestanalyses.NewHandler(finder, noFormerBranches{})).OfProjects(context.Background(), testTenant, []latestanalysis.Followed{{ProjectID: judged, Branch: "main"}, {ProjectID: ungated, Branch: "main"}})

	require.NoError(t, err)
	assert.True(t, analyses[judged].JudgedByGate)
	assert.False(t, analyses[ungated].JudgedByGate)
}
