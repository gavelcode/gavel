package getbaseline_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

func newQuery(t *testing.T, branch string) getbaseline.Query {
	t.Helper()
	query, err := getbaseline.NewQuery(testTenant.String(), testProjectID.String(), branch)
	require.NoError(t, err)
	return query
}

func TestNewQuery(t *testing.T) {
	tests := []struct {
		name      string
		tenantID  string
		projectID string
		branch    string
		wantErr   bool
	}{
		{name: "validQuery", tenantID: "t", projectID: "p", branch: "main"},
		{name: "validEmptyBranch", tenantID: "t", projectID: "p", branch: ""},
		{name: "emptyTenant", tenantID: "", projectID: "p", branch: "main", wantErr: true},
		{name: "emptyProject", tenantID: "t", projectID: "", branch: "main", wantErr: true},
		{name: "whitespaceProject", tenantID: "t", projectID: "  ", branch: "main", wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := getbaseline.NewQuery(testCase.tenantID, testCase.projectID, testCase.branch)
			if testCase.wantErr {
				assert.ErrorIs(t, err, getbaseline.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID, query.ProjectID())
			assert.Equal(t, testCase.branch, query.Branch())
		})
	}
}

func TestNewHandlerPanicsOnNilDeps(t *testing.T) {
	policies := &fakePolicies{t: t, defaultBranch: "main"}
	assert.Panics(t, func() { getbaseline.NewHandler(nil, casefiletest.NewBaselines()) })
	assert.Panics(t, func() { getbaseline.NewHandler(policies, nil) })
}

func TestExecuteReturnsBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1", "fp2"}, []string{"a1"}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp1", "fp2"}, res.Fingerprints)
	assert.Equal(t, []string{"a1"}, res.ArchIDs)
	assert.True(t, res.HasPrevious)
}

func TestExecuteReportsKnownViolationsAsKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, []string{"a1"}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.True(t, res.ArchKnown)
}

func TestExecuteReportsAnEvaluatedEmptyListAsKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, []string{}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.ArchIDs)
	assert.True(t, res.ArchKnown)
}

func TestExecuteACleanBaselineWithKnownViolationsHasAPrevious(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing(nil, []string{}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.True(t, res.HasPrevious)
	assert.True(t, res.ArchKnown)
	assert.Equal(t, []string{}, res.ArchIDs)
}

func TestExecuteReportsUnknownViolationsAsNotKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.ArchIDs)
	assert.False(t, res.ArchKnown)
}

func TestExecuteWithoutABaselineDoesNotKnowTheViolations(t *testing.T) {
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, casefiletest.NewBaselines())

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.False(t, res.ArchKnown)
}

func TestExecuteProjectNotFound(t *testing.T) {
	policies := &fakePolicies{t: t, defaultBranch: "main", err: failure.New("not found", failure.NotFound)}
	handler := getbaseline.NewHandler(policies, casefiletest.NewBaselines())

	_, err := handler.Execute(context.Background(), newQuery(t, "main"))

	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteEmptyBaselineReturnsEmptyResult(t *testing.T) {
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, casefiletest.NewBaselines())

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.Fingerprints)
	assert.Equal(t, []string{}, res.ArchIDs)
	assert.False(t, res.HasPrevious)
}

func TestExecuteStoredEmptyStandingHasNoPrevious(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing(nil, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.Fingerprints)
	assert.False(t, res.HasPrevious)
}

func TestExecuteInvalidIdentifiers(t *testing.T) {
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, casefiletest.NewBaselines())

	badTenant, err := getbaseline.NewQuery("not-a-uuid", testProjectID.String(), "main")
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), badTenant)
	require.ErrorContains(t, err, "tenant id")

	badProject, err := getbaseline.NewQuery(testTenant.String(), "not-a-uuid", "main")
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), badProject)
	require.ErrorContains(t, err, "project id")
}

func TestExecuteUsesDefaultBranchWhenQueryBranchEmpty(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "develop", casefiletest.Standing([]string{"fp-dev"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "develop"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, ""))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-dev"}, res.Fingerprints)
}

func TestExecuteFallsBackToTheDefaultBranchBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "feature"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, res.Fingerprints)
}

func TestExecutePrefersTheBaselineOfTheRequestedBranch(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "feature", casefiletest.Standing([]string{"fp-feature"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "feature"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-feature"}, res.Fingerprints)
}

func TestExecuteReportsRepositoryFailures(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = errors.New("db down")
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	_, err := handler.Execute(context.Background(), newQuery(t, "main"))

	assert.ErrorContains(t, err, "db down")
}

func TestExecuteTreatsABlankBranchAsNotGiven(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselines)

	res, err := handler.Execute(context.Background(), newQuery(t, "   "))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, res.Fingerprints)
}
