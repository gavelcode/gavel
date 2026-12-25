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
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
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
	assert.True(t, found.HasPrevious)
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
