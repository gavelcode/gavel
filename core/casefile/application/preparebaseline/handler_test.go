package preparebaseline_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

func command(t *testing.T, name string) preparebaseline.Command {
	t.Helper()
	return mustCommand(t, []preparebaseline.ProjectInput{{ID: testProjectID.String(), Key: name, Name: name, DefaultBranch: "main"}}, testTenant.String())
}

func TestExecuteFetchesBaselineFromServer(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-1", "fp-2"), ArchViolationIDs: []string{"arch-1"}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "core", result.Baselines[0].ProjectName)
	assert.Equal(t, 2, result.Baselines[0].FingerprintCount)
	assert.Equal(t, []string{"arch-1"}, result.Baselines[0].ArchIDs)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "server", result.Baselines[0].Source)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-1", "fp-2"}, stored.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-1"}, stored.Standing().ViolationIDs())
}

func TestExecuteSaysWhichKindsTheBaselineOfTheServerKnows(t *testing.T) {
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-1"), HasPrevious: true},
			"web":  {Fingerprints: filedAsQuality("fp-1"), ArchViolationIDs: []string{"arch-1"}, HasPrevious: true},
		},
	}
	handler := preparebaseline.NewHandler(casefiletest.NewBaselines(), preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)
	assert.True(t, result.Baselines[0].FindingsKnown)
	assert.False(t, result.Baselines[0].ViolationsKnown, "a baseline that never saw the architecture does not hold 0 violations")

	result, err = handler.Execute(context.Background(), command(t, "web"))
	require.NoError(t, err)
	assert.True(t, result.Baselines[0].ViolationsKnown)
}

func TestExecuteKeepsWhereTheServerSawEachFindingAndViolation(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {
				Fingerprints:     filedAsQuality("fp-1", "fp-2"),
				ArchViolationIDs: []string{"arch-1"},
				HasPrevious:      true,
				FindingOrigins:   map[string]preparebaseline.Origin{"fp-1": {Source: "eslint", Place: "frontend/app.ts"}, "fp-2": {Place: "backend/main.go"}},
				ViolationOrigins: map[string]preparebaseline.Origin{"arch-1": {Source: "archtest", Place: "frontend/src"}},
			},
		},
	}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	tool := casefiletest.Source(t, "eslint")
	checker := casefiletest.Source(t, "archtest")
	assert.Equal(t, map[string]standing.Origin{
		"fp-1": standing.NewOrigin(tool, "frontend/app.ts"),
		"fp-2": standing.NewOrigin(evidence.Source{}, "backend/main.go"),
	}, stored.Standing().Findings().Origins())
	assert.Equal(t, map[string]standing.Origin{"arch-1": standing.NewOrigin(checker, "frontend/src")}, stored.Standing().Violations().Origins())
}

func TestExecuteRefusesAnOriginTheServerNamesWithoutASource(t *testing.T) {
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-1"), HasPrevious: true, FindingOrigins: map[string]preparebaseline.Origin{"fp-1": {Source: "  "}}},
		},
	}

	_, err := preparebaseline.NewHandler(casefiletest.NewBaselines(), preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline()).Execute(context.Background(), command(t, "core"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "origin")
}

func TestExecuteAdoptingTheServerBaselineReplacesTheLocalOne(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-server"}, stored.Standing().Fingerprints())
	assert.Equal(t, 2, int(stored.Version()))
}

func TestExecuteAdoptingAServerBaselineWithoutViolationsDoesNotKeepTheOwnOnes(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, "server", result.Baselines[0].Source)
	assert.Equal(t, 1, result.Baselines[0].FingerprintCount)
	assert.Empty(t, result.Baselines[0].ArchIDs)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-server"}, stored.Standing().Fingerprints())
	assert.False(t, stored.Standing().Violations().IsKnown())
}

func TestExecuteAdoptingAServerBaselineThatKnowsNoViolationsReplacesTheOwnOnes(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), ArchViolationsKnown: true, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Empty(t, result.Baselines[0].ArchIDs)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.True(t, stored.Standing().Violations().IsKnown())
	assert.Empty(t, stored.Standing().ViolationIDs())
}

func TestExecuteACleanServerBaselineWinsOverALocalOneThatStillListsAViolation(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {ArchViolationsKnown: true, HasPrevious: true},
		},
	}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, "server", result.Baselines[0].Source)
	assert.Empty(t, result.Baselines[0].ArchIDs)
}

func TestExecuteEveryViolationIsNewBeforeAndAfterAFailingRunWhenTheServerDoesNotKnowThem(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp"}, []string{"v1", "v2"}))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp"), HasPrevious: true},
		},
	}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))
	currentRun := []string{"v1", "v2", "v3"}

	before, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)
	assert.Equal(t, 3, newViolations(t, currentRun, before.Baselines[0].ArchIDs))

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	failed, err := verdict.ReconstituteResult("fail", nil, time.Now())
	require.NoError(t, err)
	stored.ApplyVerdict(offer.Of(failed, standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations(currentRun), standing.Unmeasured()), time.Time{}))
	require.NoError(t, baselines.Save(context.Background(), stored))

	after, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)
	assert.Equal(t, 3, newViolations(t, currentRun, after.Baselines[0].ArchIDs))
}

func newViolations(t *testing.T, current, previous []string) int {
	t.Helper()
	return tracking.ClassifyIdentifiers(current, previous).NewCount()
}

func TestExecuteAdoptingAServerBaselineWithAListedViolationTakesItAsKnown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), ArchViolationIDs: []string{"arch-server"}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.True(t, stored.Standing().Violations().IsKnown())
}

func TestExecuteAdoptingAServerBaselineWithoutTheFlagAndWithoutViolationsLeavesThemUnknown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.False(t, stored.Standing().Violations().IsKnown())
}

func TestExecuteAdoptingAServerBaselineWithViolationsReplacesTheOwnOnes(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), ArchViolationIDs: []string{"arch-server"}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, []string{"arch-server"}, result.Baselines[0].ArchIDs)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"arch-server"}, stored.Standing().ViolationIDs())
}

func TestExecuteAdoptingAServerBaselineDropsTheOwnCoverage(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	own := standing.New(casefiletest.KnownFindings([]string{"fp-local"}), standing.UnknownViolations(), casefiletest.Measured(t, 70))
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", own)
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	_, measured := stored.Standing().Coverage().Percent()
	assert.False(t, measured, "a run with a server never compares coverage with the local baseline")
}

func TestExecuteAdoptingAServerBaselineStagesItsCoverage(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	percent := 82.5
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), CoveragePercent: &percent, HasPrevious: true},
		},
	}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	got, measured := stored.Standing().Coverage().Percent()
	require.True(t, measured)
	assert.InDelta(t, 82.5, got, 0.001)
}

func TestExecuteAdoptingAServerBaselineStagesTheScopeOfItsCoverage(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	percent := 82.5
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), CoveragePercent: &percent, HasPrevious: true,
				CoverageScope: &preparebaseline.CoverageScope{Pattern: "//core/...", Excludes: []string{"//core/gen/..."}}},
		},
	}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	scope, known := stored.Standing().Coverage().Scope()
	require.True(t, known)
	assert.Equal(t, "//core/...", scope.Pattern().String())
	require.Len(t, scope.Excludes(), 1)
	assert.Equal(t, "//core/gen/...", scope.Excludes()[0].String())
}

func TestExecuteFailsWhenTheServerPublishedACoverageThatIsNotAPercentage(t *testing.T) {
	for _, percent := range []float64{-1, 100.5} {
		baselines := casefiletest.NewBaselines()
		fetcher := &fakeFetcher{
			baselines: map[string]*preparebaseline.RemoteBaseline{
				"core": {Fingerprints: filedAsQuality("fp-server"), CoveragePercent: &percent, HasPrevious: true},
			},
		}

		_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

		require.Error(t, err)
		require.ErrorContains(t, err, "core")
		assert.Zero(t, baselines.StageCalls["main"])
	}
}

func TestExecuteFailsWhenTheServerBaselineCannotBeStaged(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	baselines.StageErr = errors.New("disk full")
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

	require.Error(t, err)
	require.ErrorContains(t, err, "core")
	assert.ErrorContains(t, err, "disk full")
}

func TestExecuteFailsWhenTheServerFiledFingerprintsUnderASubtypeThatCarriesNone(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: map[evidence.Subtype][]string{evidence.SubtypeArchitecture: {"x"}}, HasPrevious: true},
		},
	}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

	require.Error(t, err)
	assert.Zero(t, baselines.StageCalls["main"])
}

func TestExecuteFailsWhenTheEmptyBaselineOfARunWithAServerCannotBeStaged(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.StageErr = errors.New("disk full")
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(&fakeFetcher{}), preparebaseline.WithOnlyTheServerBaseline())

	_, err := handler.Execute(context.Background(), command(t, "core"))

	require.Error(t, err)
	assert.ErrorContains(t, err, "disk full")
}

func TestExecuteWithAServerNeverLoadsTheLocalBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = errors.New("must not be read")
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true}}}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
}

func TestExecuteAdoptingAServerBaselineStagesItAndNeverSavesIt(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	baselines.SaveAttempts = map[string]int{}
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, 1, baselines.StageCalls["main"])
	assert.Zero(t, baselines.SaveAttempts["main"])
}

func TestExecuteSeedingFromTheServerBaselineStagesItAndNeverSavesIt(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, 1, baselines.StageCalls["main"])
	assert.Zero(t, baselines.SaveAttempts["main"])
}

func TestExecuteUsesLocalBaselineWhenNoFetcher(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-1"}))

	handler := preparebaseline.NewHandler(baselines)

	result, err := handler.Execute(context.Background(), command(t, "local"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, 1, result.Baselines[0].FingerprintCount)
	assert.Equal(t, []string{"arch-1"}, result.Baselines[0].ArchIDs)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "local", result.Baselines[0].Source)
}

func TestExecuteFallsBackToLocalWhenTheServerHasNoBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{}}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, "local", result.Baselines[0].Source)
}

func TestExecuteNeverFallsBackToTheLocalBaselineWhenOnlyTheServerBaselineCounts(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	baselines.SaveAttempts = map[string]int{}
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{}}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.False(t, result.Baselines[0].HasPrevious)
	assert.Empty(t, result.Baselines[0].ArchIDs)
	assert.Empty(t, result.Baselines[0].Source)
	mainBranch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	staged, err := baselines.FindByBranch(context.Background(), testTenant, testProjectID, mainBranch)
	require.NoError(t, err)
	assert.True(t, staged.Standing().IsEmpty(), "the judgement that follows must not read the local baseline")
	assert.Zero(t, baselines.SaveAttempts["main"])
}

func TestExecuteNoBaselineFirstRun(t *testing.T) {
	baselines := casefiletest.NewBaselines()

	handler := preparebaseline.NewHandler(baselines)

	result, err := handler.Execute(context.Background(), command(t, "new"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.Zero(t, result.Baselines[0].FingerprintCount)
	assert.Equal(t, 0, baselines.SaveAttempts["main"])
}

func TestExecuteRemoteBaselineSkipsInvalidFingerprints(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("valid-fp", "", "  "), HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, 1, result.Baselines[0].FingerprintCount)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"valid-fp"}, stored.Standing().Fingerprints())
}

func TestNewCommandRefusesAProjectWhoseIdIsNotAnIdAndSaysWhich(t *testing.T) {
	_, err := preparebaseline.NewCommand(testTenant.String(), []preparebaseline.ProjectInput{
		{ID: testProjectID.String(), Key: "web", Name: "web", DefaultBranch: "main"},
		{ID: "not-a-uuid", Key: "core", Name: "core", DefaultBranch: "main"},
	})

	require.ErrorIs(t, err, preparebaseline.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "core")
}

func TestExecuteReportsNoBaselineForAnInvalidDefaultBranch(t *testing.T) {
	handler := preparebaseline.NewHandler(casefiletest.NewBaselines())
	cmd := mustCommand(t, []preparebaseline.ProjectInput{{ID: testProjectID.String(), Key: "core", Name: "core", DefaultBranch: ""}}, testTenant.String())

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.False(t, result.Baselines[0].HasPrevious)
}

func TestExecuteStopsWhenTheStoredBaselineCannotBeRead(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = fmt.Errorf("coverage.json: %w", baseline.ErrBaselineUnreadable)
	handler := preparebaseline.NewHandler(baselines)

	_, err := handler.Execute(context.Background(), command(t, "core"))

	require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
	assert.Contains(t, err.Error(), "core")
}

func TestExecuteStopsWhenTheStoredBaselineFailsToLoadForAnyOtherReason(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	cause := errors.New("db down")
	baselines.FindErr = cause
	handler := preparebaseline.NewHandler(baselines)

	_, err := handler.Execute(context.Background(), command(t, "core"))

	require.ErrorIs(t, err, cause)
}

func TestExecuteWithAServerSeedsFromWhatWasPublishedWhenTheLocalBaselineIsUnreadable(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = fmt.Errorf("findings: %w", baseline.ErrBaselineUnreadable)
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{"core": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true}}}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "server", result.Baselines[0].Source)
	assert.Equal(t, 1, result.Baselines[0].FingerprintCount)
	baselines.FindErr = nil
	staged := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-server"}, staged.Standing().Fingerprints())
}

func TestExecuteWithAServerThatHasNoBaselineStagesAnEmptyOneWhenTheLocalBaselineIsUnreadable(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = fmt.Errorf("findings: %w", baseline.ErrBaselineUnreadable)
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(&fakeFetcher{}), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.False(t, result.Baselines[0].HasPrevious)
	baselines.FindErr = nil
	staged := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.True(t, staged.Standing().IsEmpty())
}

func TestNewHandlerPanicsOnNilRepository(t *testing.T) {
	assert.Panics(t, func() { preparebaseline.NewHandler(nil) })
}

func TestNewCommandRejectsEmptyProjectName(t *testing.T) {
	_, err := preparebaseline.NewCommand(testTenant.String(), []preparebaseline.ProjectInput{{Key: "core", Name: "", DefaultBranch: "main"}})
	assert.ErrorIs(t, err, preparebaseline.ErrInvalidCommand)
}

func mustCommand(t *testing.T, projects []preparebaseline.ProjectInput, tenantID string) preparebaseline.Command {
	t.Helper()
	cmd, err := preparebaseline.NewCommand(tenantID, projects)
	require.NoError(t, err)
	return cmd
}

func TestExecuteAsksTheServerForTheBaselineOfTheKeyNotOfTheName(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{
		"my-service": {Fingerprints: filedAsQuality("fp-1"), HasPrevious: true},
	}}
	cmd := mustCommand(t, []preparebaseline.ProjectInput{{ID: testProjectID.String(), Key: "my-service", Name: "My Service", DefaultBranch: "main"}}, testTenant.String())

	result, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "My Service", result.Baselines[0].ProjectName)
	assert.Equal(t, "server", result.Baselines[0].Source)
}

func TestNewCommandRejectsAProjectWithoutKey(t *testing.T) {
	_, err := preparebaseline.NewCommand(testTenant.String(), []preparebaseline.ProjectInput{{ID: testProjectID.String(), Key: " ", Name: "core", DefaultBranch: "main"}})

	require.ErrorIs(t, err, preparebaseline.ErrInvalidCommand)
}

func debugLogger(logs *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestExecuteSaysAtDebugLevelThatTheServerHasNoBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	logs := &bytes.Buffer{}
	fetcher := &fakeFetcher{}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline(), preparebaseline.WithBaselineLogger(debugLogger(logs)))

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.NotContains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "level=DEBUG")
}

func TestExecuteSaysAtDebugLevelThatTheServerBaselineHasNoPreviousRun(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	logs := &bytes.Buffer{}
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{"core": {HasPrevious: false}}}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline(), preparebaseline.WithBaselineLogger(debugLogger(logs)))

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.NotContains(t, logs.String(), "level=WARN")
	assert.Contains(t, logs.String(), "level=DEBUG")
}

func TestExecuteFailsNamingTheProjectWhenTheServerBaselineCannotBeReadAndTheRunNeedsIt(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	cause := errors.New("status 503")
	fetcher := &fakeFetcher{failures: map[string]error{"core": cause}}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline())

	_, err := handler.Execute(context.Background(), command(t, "core"))

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "core")
}

func TestExecuteDoesNotFailWhenTheServerHasNoBaselineAndTheRunNeedsIt(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.False(t, result.Baselines[0].HasPrevious)
}

func filedAsQuality(fingerprints ...string) map[evidence.Subtype][]string {
	return map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: fingerprints}
}

func TestExecuteAdoptsTheFingerprintsUnderTheSubtypesTheServerFiledThem(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{
		"core": {Fingerprints: map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}, evidence.SubtypeSecrets: nil}, HasPrevious: true},
	}}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main").Standing()
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}, evidence.SubtypeSecrets: nil}, stored.Findings().BySubtype())
}

func TestExecuteAdoptsABaselineWhoseFindingsTheServerDoesNotKnowAsUnknown(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{
		"core": {ArchViolationIDs: []string{"arch-server"}, ArchViolationsKnown: true, HasPrevious: true},
	}}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main").Standing()
	assert.False(t, stored.Findings().IsKnown())
	assert.Equal(t, []string{"arch-server"}, stored.ViolationIDs())
}

func TestExecuteAdoptingAServerBaselineKnowsWhetherItsCoverageHasFiles(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	percent := 82.5
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core": {Fingerprints: filedAsQuality("fp-server"), CoveragePercent: &percent, CoverageHasFiles: true, HasPrevious: true},
		},
	}

	_, err := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher)).Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.True(t, stored.Standing().Coverage().HasFiles())
}
