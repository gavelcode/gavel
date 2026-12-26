package baselinefinder_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
)

func TestFindPublishesWhereTheBaselineSawEachFindingAndViolation(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	tool := casefiletest.Source(t, "eslint")
	checker := casefiletest.Source(t, "archtest")
	stored := standing.New(
		casefiletest.KnownFindings([]string{"fp1", "fp2", "fp3"}).WithOrigins(map[string]standing.Origin{
			"fp1": standing.NewOrigin(tool, "frontend/app.ts"),
			"fp2": standing.NewOrigin(evidence.Source{}, "backend/main.go"),
		}),
		standing.KnownViolations([]string{"v1", "v2"}).WithOrigins(map[string]standing.Origin{"v1": standing.NewOrigin(checker, "frontend/src")}),
		standing.Unmeasured())
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", stored)

	found, ok, err := baselinefinder.New(baselines).Find(context.Background(), testTenant, testProjectID, casefiletest.Branch(t, "main"))

	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, map[string]getbaseline.Origin{
		"fp1": {Source: "eslint", Place: "frontend/app.ts"},
		"fp2": {Place: "backend/main.go"},
	}, found.FindingOrigins)
	assert.Equal(t, map[string]getbaseline.Origin{"v1": {Source: "archtest", Place: "frontend/src"}}, found.ViolationOrigins)
}
