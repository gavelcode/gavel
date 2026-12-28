package getbaseline_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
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
		{name: "validQuery", tenantID: testTenant.String(), projectID: testProjectID.String(), branch: "main"},
		{name: "validEmptyBranch", tenantID: testTenant.String(), projectID: testProjectID.String(), branch: ""},
		{name: "emptyTenant", tenantID: "", projectID: testProjectID.String(), branch: "main", wantErr: true},
		{name: "emptyProject", tenantID: testTenant.String(), projectID: "", branch: "main", wantErr: true},
		{name: "whitespaceProject", tenantID: testTenant.String(), projectID: "  ", branch: "main", wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := getbaseline.NewQuery(testCase.tenantID, testCase.projectID, testCase.branch)
			if testCase.wantErr {
				assert.ErrorIs(t, err, getbaseline.ErrInvalidQuery)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID, query.ProjectID().String())
			assert.Equal(t, testCase.branch, query.Branch())
		})
	}
}

func TestNewHandlerPanicsOnNilDeps(t *testing.T) {
	policies := &fakePolicies{t: t, defaultBranch: "main"}
	assert.Panics(t, func() {
		getbaseline.NewHandler(nil, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, &fakeCheck{})
	})
	assert.Panics(t, func() { getbaseline.NewHandler(policies, nil, &fakeProjects{}, &fakeCheck{}) })
	assert.Panics(t, func() {
		getbaseline.NewHandler(policies, baselinefinder.New(casefiletest.NewBaselines()), nil, &fakeCheck{})
	})
	assert.Panics(t, func() {
		getbaseline.NewHandler(policies, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, nil)
	})
}

func TestExecuteReturnsBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1", "fp2"}, []string{"a1"}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp1", "fp2"}, res.Fingerprints)
	assert.Equal(t, []string{"a1"}, res.ArchIDs)
	assert.True(t, res.HasPrevious)
}

func TestExecuteReportsKnownViolationsAsKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, []string{"a1"}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.True(t, res.ArchKnown)
}

func TestExecuteReportsAnEvaluatedEmptyListAsKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, []string{}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.ArchIDs)
	assert.True(t, res.ArchKnown)
}

func TestExecuteACleanBaselineWithKnownViolationsHasAPrevious(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing(nil, []string{}))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.True(t, res.HasPrevious)
	assert.True(t, res.ArchKnown)
	assert.Equal(t, []string{}, res.ArchIDs)
}

func TestExecuteReportsUnknownViolationsAsNotKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.ArchIDs)
	assert.False(t, res.ArchKnown)
}

func TestExecuteWithoutABaselineDoesNotKnowTheViolations(t *testing.T) {
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.False(t, res.ArchKnown)
}

func TestExecuteProjectNotFound(t *testing.T) {
	policies := &fakePolicies{t: t, defaultBranch: "main", err: failure.New("not found", failure.NotFound)}
	handler := getbaseline.NewHandler(policies, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, &fakeCheck{})

	_, err := handler.Execute(context.Background(), newQuery(t, "main"))

	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteEmptyBaselineReturnsEmptyResult(t *testing.T) {
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.Fingerprints)
	assert.Equal(t, []string{}, res.ArchIDs)
	assert.False(t, res.HasPrevious)
}

func TestExecuteStoredEmptyStandingHasNoPrevious(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing(nil, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, []string{}, res.Fingerprints)
	assert.False(t, res.HasPrevious)
}

func TestExecuteUsesDefaultBranchWhenQueryBranchEmpty(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "develop", casefiletest.Standing([]string{"fp-dev"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "develop"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, ""))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-dev"}, res.Fingerprints)
}

func TestExecuteFallsBackToTheDefaultBranchBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "feature"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, res.Fingerprints)
}

func TestExecutePrefersTheBaselineOfTheRequestedBranch(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "feature", casefiletest.Standing([]string{"fp-feature"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "feature"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-feature"}, res.Fingerprints)
}

func TestExecuteReportsRepositoryFailures(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = errors.New("db down")
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	_, err := handler.Execute(context.Background(), newQuery(t, "main"))

	assert.ErrorContains(t, err, "db down")
}

func TestExecuteTreatsABlankBranchAsNotGiven(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "   "))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-main"}, res.Fingerprints)
}

func TestExecuteReturnsTheFingerprintsBySubtype(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", standing.New(
		casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1", "s2"}, evidence.SubtypeSecrets: nil}),
		standing.UnknownViolations(), standing.Unmeasured()))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"code_quality": {"q1"}, "sast": {"s1", "s2"}, "secrets": {}}, res.FingerprintsBySubtype)
	assert.Equal(t, []string{"q1", "s1", "s2"}, res.Fingerprints)
}

func TestExecuteReturnsNoSubtypesWhenTheBaselineDoesNotKnowItsFindings(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", standing.New(standing.UnknownFindings(), standing.KnownViolations([]string{"a1"}), standing.Unmeasured()))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{}, res.FingerprintsBySubtype)
}

func TestExecuteReturnsNoSubtypesWhenThereIsNoBaseline(t *testing.T) {
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{}, res.FingerprintsBySubtype)
}

func TestExecuteWithoutABranchAnswersTheBaselineOfTheBranchTheProjectFollowedBefore(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"a", "b"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "trunk", former: []string{"main"}}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, ""))

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, res.Fingerprints)
	assert.True(t, res.HasPrevious)
}

func TestExecuteAnswersTheBaselineOfTheNewDefaultBranchOnceItHasOne(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"a", "b"}, nil))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "trunk", casefiletest.Standing([]string{"a"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "trunk", former: []string{"main"}}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, ""))

	require.NoError(t, err)
	assert.Equal(t, []string{"a"}, res.Fingerprints)
}

func TestExecuteFallsBackToTheReferenceOfTheProjectForABranchWithoutABaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "trunk", casefiletest.Standing([]string{"fp-trunk"}, nil))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "release", former: []string{"dev", "trunk", "main"}}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "feature"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-trunk"}, res.Fingerprints)
}

func TestExecuteKeepsTheOwnBaselineOfARequestedBranchOverTheReference(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-main"}, nil))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "feature", casefiletest.Standing([]string{"fp-feature"}, nil))
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "trunk", former: []string{"main"}}, baselinefinder.New(baselines), &fakeProjects{}, &fakeCheck{})

	res, err := handler.Execute(context.Background(), newQuery(t, "feature"))

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-feature"}, res.Fingerprints)
}

func TestExecuteByKeyResolvesTheProjectThroughTheContextThatOwnsIt(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, []string{"a1"}))
	projects := &fakeProjects{id: testProjectID}
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), projects, &fakeCheck{})
	key, err := projectvo.NewKey("core")
	require.NoError(t, err)
	query, err := getbaseline.NewQueryByKey(testTenant.String(), key, "main")
	require.NoError(t, err)

	res, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"core"}, projects.asked)
	assert.Equal(t, []string{"fp1"}, res.Fingerprints)
}

func TestExecuteByAKeyThatDoesNotExistIsNotFound(t *testing.T) {
	projects := &fakeProjects{err: failure.New("project not found", failure.NotFound)}
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), projects, &fakeCheck{})
	key, err := projectvo.NewKey("ghost")
	require.NoError(t, err)
	query, err := getbaseline.NewQueryByKey(testTenant.String(), key, "main")
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteByIdDoesNotResolveAnyKey(t *testing.T) {
	projects := &fakeProjects{}
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), projects, &fakeCheck{})

	_, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Empty(t, projects.asked)
}

func TestNewQueryByKeyRefusesWhatIsNotATenantNorAKey(t *testing.T) {
	key, err := projectvo.NewKey("core")
	require.NoError(t, err)

	_, err = getbaseline.NewQueryByKey("x", key, "main")
	require.ErrorIs(t, err, getbaseline.ErrInvalidQuery)

	_, err = getbaseline.NewQueryByKey(testTenant.String(), projectvo.Key{}, "main")
	require.ErrorIs(t, err, getbaseline.ErrInvalidQuery)
}

func TestExecuteChecksTheGavelspaceTheClientSaysBeforeAnswering(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, nil))
	check := &fakeCheck{}
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(baselines), &fakeProjects{}, check)
	query, err := getbaseline.NewQuery(testTenant.String(), testProjectID.String(), "main", getbaseline.WithGavelspace(" shop "))
	require.NoError(t, err)

	res, err := handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"shop"}, check.asked)
	assert.Equal(t, testProjectID.String(), check.project)
	assert.Equal(t, []string{"fp1"}, res.Fingerprints)
}

func TestExecuteChecksTheGavelspaceOfTheProjectAKeyNames(t *testing.T) {
	check := &fakeCheck{}
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{id: testProjectID}, check)
	key, err := projectvo.NewKey("core")
	require.NoError(t, err)
	query, err := getbaseline.NewQueryByKey(testTenant.String(), key, "main", getbaseline.WithGavelspace("shop"))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, testProjectID.String(), check.project)
}

func TestExecuteRefusesAProjectOfAnotherGavelspaceAndReadsNoBaseline(t *testing.T) {
	refusal := failure.New("the project core belongs to the gavelspace shop", failure.Conflict)
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main", err: errors.New("must not be read")}, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, &fakeCheck{err: refusal})
	query, err := getbaseline.NewQuery(testTenant.String(), testProjectID.String(), "main", getbaseline.WithGavelspace("store"))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	require.ErrorIs(t, err, refusal)
	assert.Equal(t, failure.Conflict, failure.Of(err))
}

func TestExecuteWithoutAGavelspaceChecksNothing(t *testing.T) {
	check := &fakeCheck{}
	handler := getbaseline.NewHandler(&fakePolicies{t: t, defaultBranch: "main"}, baselinefinder.New(casefiletest.NewBaselines()), &fakeProjects{}, check)

	_, err := handler.Execute(context.Background(), newQuery(t, "main"))

	require.NoError(t, err)
	assert.Empty(t, check.asked)
}

func TestNewQueryRefusesABlankGavelspace(t *testing.T) {
	_, err := getbaseline.NewQuery(testTenant.String(), testProjectID.String(), "main", getbaseline.WithGavelspace("  "))

	require.ErrorIs(t, err, getbaseline.ErrInvalidQuery)
}
