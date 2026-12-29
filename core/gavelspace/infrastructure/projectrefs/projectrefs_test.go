package projectrefs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectrefs"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/get"
	"github.com/usegavel/gavel/core/project/application/getsummaries"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	"github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	summaries []list.ProjectSummary
	err       error
	tenantID  tenant.TenantID
	asked     []string
}

func (f *fakeFinder) SummariesOrderedByName(_ context.Context, tenantID tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]list.ProjectSummary, error) {
	f.tenantID, f.asked = tenantID, nil
	for _, projectID := range projectIDs {
		f.asked = append(f.asked, projectID.String())
	}
	return f.summaries, f.err
}

type fakeAnalyses map[string]latestanalysis.Analysis

func (f fakeAnalyses) OfProjects(context.Context, tenant.TenantID, []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	return f, nil
}

func resolver(finder getsummaries.Finder, analyses latestanalysis.Finder) *projectrefs.Resolver {
	return projectrefs.New(getsummaries.NewHandler(finder, analyses))
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { projectrefs.New(nil) })
}

func TestRefsOfAsksTheProjectContextOnceAndKeepsItsOrder(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{summaries: []list.ProjectSummary{
		{ID: first, Key: "core", Name: "Core", DefaultBranch: "main"},
		{ID: second, Key: "web", Name: "Web", DefaultBranch: "trunk"},
	}}

	refs, err := resolver(finder, fakeAnalyses{first: {Verdict: "pass"}}).RefsOf(context.Background(), testTenant, []string{second, first})

	require.NoError(t, err)
	assert.Equal(t, []get.ProjectRefView{
		{ID: first, Key: "core", Name: "Core", DefaultBranch: "main", LatestVerdict: "pass"},
		{ID: second, Key: "web", Name: "Web", DefaultBranch: "trunk"},
	}, refs)
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Equal(t, []string{second, first}, finder.asked)
}

func TestRefsOfSayWhichBranchTheVerdictIsOfWhenItIsAFormerOne(t *testing.T) {
	former, followed := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{summaries: []list.ProjectSummary{{ID: former, Key: "core", DefaultBranch: "main"}, {ID: followed, Key: "web", DefaultBranch: "main"}}}

	refs, err := resolver(finder, fakeAnalyses{
		former:   {Branch: "master", StandsIn: true, Verdict: "pass"},
		followed: {Branch: "main", Verdict: "pass"},
	}).RefsOf(context.Background(), testTenant, []string{former, followed})

	require.NoError(t, err)
	assert.Equal(t, "master", refs[0].AnalysedBranch)
	assert.Empty(t, refs[1].AnalysedBranch)
}

func TestRefsOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")

	_, err := resolver(&fakeFinder{err: boom}, fakeAnalyses{}).RefsOf(context.Background(), testTenant, []string{uuid.NewString()})

	require.ErrorIs(t, err, boom)
}

func TestRefsOfRejectsAnIdThatIsNotAUUID(t *testing.T) {
	_, err := resolver(&fakeFinder{}, fakeAnalyses{}).RefsOf(context.Background(), testTenant, []string{"nope"})

	require.ErrorIs(t, err, getsummaries.ErrInvalidQuery)
}

func TestRefsOfSayWhetherAGateJudgedTheLatestRun(t *testing.T) {
	gated, ungated := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{summaries: []list.ProjectSummary{{ID: gated, Key: "core"}, {ID: ungated, Key: "web"}}}

	refs, err := resolver(finder, fakeAnalyses{gated: {Verdict: "pass", JudgedByGate: true}, ungated: {Verdict: "pass"}}).RefsOf(context.Background(), testTenant, []string{gated, ungated})

	require.NoError(t, err)
	assert.True(t, refs[0].JudgedByGate)
	assert.False(t, refs[1].JudgedByGate)
}
