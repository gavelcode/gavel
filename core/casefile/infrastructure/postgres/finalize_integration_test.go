package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var finalizeEpoch = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func insertProjectAcceptingFindings(t *testing.T, testDB *dbpkg.DB, key string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 1000000),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 1000000),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 1000000))
	require.NoError(t, err)
	policy, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, policy, time.Now())
	require.NoError(t, projectpostgres.NewRepository(testDB).Save(context.Background(), project))
	return project
}

func finalizerOver(testDB *dbpkg.DB) *finalize.Handler {
	caseFiles := casefilepostgres.NewRepository(testDB)
	baselines := casefilepostgres.NewBaselineRepository(testDB)
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectpostgres.NewPolicyFinder(testDB)))
	return finalize.NewHandler(caseFiles, policies, baselines, recordbaseline.NewHandler(caseFiles, policies, baselines))
}

func openRunOfTheCommit(t *testing.T, caseFiles *casefilepostgres.Repository, projectID projectvo.ProjectID, startedAt time.Time, fingerprint string) casefileagg.CaseFile {
	t.Helper()
	commit, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	run, err := casefileagg.NewCaseFile(testTenantID, projectID, commit, casefiletest.Branch(t, "main"), startedAt, startedAt, casefileagg.CommitFirstSeenAt(finalizeEpoch))
	require.NoError(t, err)
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	found, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", 1, "msg", id)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{found})
	require.NoError(t, err)
	held, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "tool"), content, startedAt)
	require.NoError(t, err)
	require.NoError(t, run.AddEvidence(held, startedAt))
	require.NoError(t, caseFiles.Save(context.Background(), run))
	return run
}

func finalizeRun(t *testing.T, handler *finalize.Handler, run casefileagg.CaseFile, opts ...finalize.Option) {
	t.Helper()
	cmd, err := finalize.NewCommand(testTenantID.String(), run.ID().String(), finalize.Reported{Tests: "not_run"}, opts...)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	require.NoError(t, result.BaselineFailure)
}

func isStored(t *testing.T, caseFiles *casefilepostgres.Repository, run casefileagg.CaseFile) bool {
	t.Helper()
	_, err := caseFiles.FindByID(context.Background(), testTenantID, run.ID())
	if errors.Is(err, casefileagg.ErrCaseFileNotFound) {
		return false
	}
	require.NoError(t, err)
	return true
}

func TestTheFirstFinalizeOverPostgresDeletesTheEarlierRunOfTheCommit(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	caseFiles := casefilepostgres.NewRepository(testDB)
	finalizing := finalizerOver(testDB)
	earlier := openRunOfTheCommit(t, caseFiles, project.ID(), finalizeEpoch, "earlier")
	later := openRunOfTheCommit(t, caseFiles, project.ID(), finalizeEpoch.Add(time.Hour), "later")

	finalizeRun(t, finalizing, earlier)
	finalizeRun(t, finalizing, later)

	assert.False(t, isStored(t, caseFiles, earlier))
	assert.True(t, isStored(t, caseFiles, later))
}

func TestTheBaselineOfACommitOverPostgresIsThatOfTheCompleteRunThatStartedLast(t *testing.T) {
	cases := map[string]struct {
		laterIsComplete bool
		laterFirst      bool
		want            []string
	}{
		"earlier then a later complete run":       {laterIsComplete: true, want: []string{"later"}},
		"a later complete run then the earlier":   {laterIsComplete: true, laterFirst: true, want: []string{"later"}},
		"earlier then a later incomplete run":     {want: []string{"earlier"}},
		"a later incomplete run then the earlier": {laterFirst: true, want: []string{"earlier"}},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			testDB := setupDB(t)
			project := insertProjectAcceptingFindings(t, testDB, "alpha")
			caseFiles := casefilepostgres.NewRepository(testDB)
			finalizing := finalizerOver(testDB)
			earlier := openRunOfTheCommit(t, caseFiles, project.ID(), finalizeEpoch, "earlier")
			later := openRunOfTheCommit(t, caseFiles, project.ID(), finalizeEpoch.Add(time.Hour), "later")
			var laterOptions []finalize.Option
			if !scenario.laterIsComplete {
				laterOptions = append(laterOptions, finalize.OverPartOfTheProject())
			}

			if scenario.laterFirst {
				finalizeRun(t, finalizing, later, laterOptions...)
				finalizeRun(t, finalizing, earlier)
			} else {
				finalizeRun(t, finalizing, earlier)
				finalizeRun(t, finalizing, later, laterOptions...)
			}

			stored, err := casefilepostgres.NewBaselineRepository(testDB).FindByBranch(context.Background(), testTenantID, project.ID(), casefiletest.Branch(t, "main"))
			require.NoError(t, err)
			assert.Equal(t, scenario.want, stored.Standing().Fingerprints())
		})
	}
}
