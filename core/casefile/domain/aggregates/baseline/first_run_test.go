package baseline_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

var firstRunPlace = time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC)

func TestAFirstRunOnTheDefaultBranchStartsOnlyTheBaselineOfThatBranch(t *testing.T) {
	observed := snap([]string{"fp-1"}, []string{"arch-1"}, coverageOf(t, 80))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"), observed, standing.Standing{}, firstRunPlace)

	require.NoError(t, err)
	own := started.Own()
	assert.Equal(t, branchOf(t, "main"), own.Branch())
	assert.Equal(t, observed, own.Standing())
	assert.Equal(t, firstRunPlace, own.StandsFor())
	_, startsTheDefault := started.Default()
	assert.False(t, startsTheDefault)
}

func TestAFirstRunOnAnotherBranchAlsoStartsTheBaselineOfTheDefaultBranch(t *testing.T) {
	observed := snap([]string{"fp-1"}, nil, standing.Unmeasured())

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), observed, standing.Standing{}, firstRunPlace)

	require.NoError(t, err)
	own := started.Own()
	assert.Equal(t, branchOf(t, "feature"), own.Branch())
	defaultBranch, startsTheDefault := started.Default()
	require.True(t, startsTheDefault)
	assert.Equal(t, branchOf(t, "main"), defaultBranch.Branch())
	assert.Equal(t, own.Standing(), defaultBranch.Standing())
	assert.Equal(t, firstRunPlace, defaultBranch.StandsFor())
	assert.True(t, defaultBranch.TenantID().Equal(testTenant))
	assert.True(t, defaultBranch.ProjectID().Equal(testProject))
}

func TestAFirstRunKeepsWhatTheReferenceKnewWhereItObservedNothing(t *testing.T) {
	observed := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), standing.Unmeasured())
	reference := snap([]string{"fp-ref"}, []string{"arch-ref"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), branchOf(t, "main"), observed, reference, firstRunPlace)

	require.NoError(t, err)
	assert.Equal(t, observed.KeepingUnknownOf(reference), started.Own().Standing())
	defaultBranch, _ := started.Default()
	assert.Equal(t, observed.KeepingUnknownOf(reference), defaultBranch.Standing())
}

func TestAFirstRunPrefersWhatItObservedToWhatTheReferenceKnew(t *testing.T) {
	observed := snap([]string{"fp-1"}, []string{"arch-1"}, coverageOf(t, 90))
	reference := snap([]string{"fp-ref"}, []string{"arch-ref"}, coverageOf(t, 70))

	started, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "main"), branchOf(t, "main"), observed, reference, firstRunPlace)

	require.NoError(t, err)
	assert.Equal(t, observed, started.Own().Standing())
}

func TestAFirstRunNeedsATenantAProjectAndBothBranches(t *testing.T) {
	observed := snap([]string{"fp-1"}, nil, standing.Unmeasured())
	main := branchOf(t, "main")

	_, err := baseline.OfFirstRun(testTenant, testProject, main, main, observed, standing.Standing{}, firstRunPlace)
	require.NoError(t, err)

	for name, run := range map[string]func() error{
		"no own branch": func() error {
			_, err := baseline.OfFirstRun(testTenant, testProject, casefilevo.Branch{}, main, observed, standing.Standing{}, firstRunPlace)
			if err != nil {
				return fmt.Errorf("first run: %w", err)
			}
			return nil
		},
		"no default branch": func() error {
			_, err := baseline.OfFirstRun(testTenant, testProject, branchOf(t, "feature"), casefilevo.Branch{}, observed, standing.Standing{}, firstRunPlace)
			if err != nil {
				return fmt.Errorf("first run: %w", err)
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, run(), baseline.ErrInvalidBaseline)
		})
	}
}
