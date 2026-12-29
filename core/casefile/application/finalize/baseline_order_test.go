package finalize_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

var orderEpoch = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func runOfTheSameCommit(t *testing.T, run openRun, startedAt time.Time, fingerprint string) casefileagg.CaseFile {
	t.Helper()
	commit, err := casefilevo.NewCommitSHA("abc123")
	require.NoError(t, err)
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	caseF, err := casefileagg.NewCaseFile(testTenant, run.project.ID(), commit, branch, startedAt, startedAt, casefileagg.CommitFirstSeenAt(orderEpoch))
	require.NoError(t, err)
	id, err := finding.NewFingerprintID(fingerprint)
	require.NoError(t, err)
	found, err := finding.NewFinding("tool", "rule1", finding.SeverityWarning, "file.go", 1, "msg", id)
	require.NoError(t, err)
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{found})
	require.NoError(t, err)
	held, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "test"), content, startedAt)
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(held, startedAt))
	require.NoError(t, run.cfRepo.Save(context.Background(), caseF))
	return caseF
}

func TestTheBaselineOfACommitIsThatOfTheCompleteRunThatStartedLast(t *testing.T) {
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
			run := openRunWithFindings(t, "unused")
			earlier := runOfTheSameCommit(t, run, orderEpoch, "earlier")
			later := runOfTheSameCommit(t, run, orderEpoch.Add(time.Hour), "later")
			finalizeRun := func(caseF casefileagg.CaseFile, opts ...finalize.Option) {
				cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"}, opts...)
				require.NoError(t, err)
				result, err := newHandler(run.cfRepo, run.env).Execute(context.Background(), cmd)
				require.NoError(t, err)
				require.NoError(t, result.BaselineFailure)
			}
			var laterOptions []finalize.Option
			if !scenario.laterIsComplete {
				laterOptions = append(laterOptions, finalize.OverPartOfTheProject())
			}

			if scenario.laterFirst {
				finalizeRun(later, laterOptions...)
				finalizeRun(earlier)
			} else {
				finalizeRun(earlier)
				finalizeRun(later, laterOptions...)
			}

			assert.Equal(t, scenario.want, run.env.loaded(t, run.project, "main").Standing().Fingerprints())
		})
	}
}
