package baselinefinder_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant    = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProjectID = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { baselinefinder.New(nil) })
}

func TestFindDescribesTheStoredBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1", "fp2"}, []string{"a1"}))

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, []string{"fp1", "fp2"}, found.Fingerprints)
	assert.Equal(t, []string{"a1"}, found.ArchIDs)
	assert.True(t, found.ArchKnown)
	assert.True(t, found.FindingsKnown)
	assert.True(t, found.HasPrevious)
}

func TestFindSaysWhenTheFindingsWereNeverEvaluated(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	stored := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), casefiletest.Measured(t, 82.5))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", stored)

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	assert.False(t, found.FindingsKnown)
	assert.False(t, found.ArchKnown)
}

func TestFindSaysWhenTheViolationsWereNeverEvaluated(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, nil))

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, []string{}, found.ArchIDs)
	assert.False(t, found.ArchKnown)
}

func TestFindPublishesTheCoverageOfTheBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	stored := standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), casefiletest.Measured(t, 82.5))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", stored)

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, found.CoveragePercent)
	assert.InDelta(t, 82.5, *found.CoveragePercent, 0.001)
}

func TestFindPublishesNoCoverageWhenTheBaselineDoesNotKnowIt(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, nil))

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	assert.Nil(t, found.CoveragePercent)
}

func TestFindReportsNothingStoredWithoutAnError(t *testing.T) {
	_, ok, err := baselinefinder.New(casefiletest.NewBaselines()).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	assert.False(t, ok)
}

func TestFindReportsAFailureOfTheStore(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = errors.New("db down")

	_, _, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	assert.ErrorContains(t, err, "db down")
}

func TestFindDescribesTheFingerprintsBySubtype(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", standing.New(
		casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: nil}),
		standing.UnknownViolations(), standing.Unmeasured()))

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, map[string][]string{"code_quality": {"q1"}, "sast": {}}, found.FingerprintsBySubtype)
}

func TestFindSaysFromWhichBranchTheBaselineIs(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp1"}, nil))

	own, found, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "main", own.Branch)

	borrowed, found, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "feature/x"), casefiletest.Branch(t, "main"))
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "main", borrowed.Branch, "a branch without a baseline is answered with the one of the reference branch, and says so")
}

func TestFindPublishesTheScopeTheCoverageWasMeasuredOver(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	pattern, err := projectvo.NewTargetPattern("//core/...")
	require.NoError(t, err)
	exclude, err := projectvo.NewTargetPattern("//core/gen/...")
	require.NoError(t, err)
	scope, err := projectvo.NewScope(pattern, []projectvo.TargetPattern{exclude})
	require.NoError(t, err)
	stored := standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), casefiletest.Measured(t, 82.5).MeasuredOver(scope))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", stored)

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	require.NotNil(t, found.CoverageScope)
	assert.Equal(t, "//core/...", found.CoverageScope.Pattern)
	assert.Equal(t, []string{"//core/gen/..."}, found.CoverageScope.Excludes)
}

func TestFindPublishesWhetherTheCoverageOfTheBaselineHasItsFiles(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), casefiletest.Measured(t, 82.5, casefiletest.File(t, "a.go", []int{1}, []int{2}))))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "bare", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), casefiletest.Measured(t, 82.5)))

	detailed, _, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))
	require.NoError(t, err)
	bare, _, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "bare"))
	require.NoError(t, err)

	assert.True(t, detailed.CoverageHasFiles)
	assert.False(t, bare.CoverageHasFiles)
}
