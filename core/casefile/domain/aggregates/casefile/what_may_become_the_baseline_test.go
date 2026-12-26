package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func judgedUnder(t *testing.T, circumstance circumstances.Circumstances) *casefileagg.CaseFile {
	t.Helper()
	caseF := mustNewCaseFile(t)
	require.NoError(t, caseF.AddEvidence(mustCodeQualityEvidenceWithFindings(t, "tool", testTime, []finding.Finding{}), testTime))
	_, _, err := caseF.Judge(gateOf(t), circumstance, testTime)
	require.NoError(t, err)
	return caseF
}

func TestAJudgedCaseFileOfTheWholeProjectMayBecomeTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().WithTests(casefilevo.TestsPassed))

	assert.True(t, caseF.WhatWasSeenMayBecomeTheBaseline())
	assert.True(t, caseF.CoverageMayBecomeTheBaseline())
}

func TestAJudgedCaseFileOverPartOfTheProjectGivesNothingToTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().OverPartOfTheProject())

	assert.False(t, caseF.WhatWasSeenMayBecomeTheBaseline())
}

func TestAJudgedCaseFileWithoutCoverageGivesNoCoverageToTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().WithTests(casefilevo.TestsPassed).WithoutCoverage(casefilevo.CoverageNoData))

	assert.True(t, caseF.WhatWasSeenMayBecomeTheBaseline())
	assert.False(t, caseF.CoverageMayBecomeTheBaseline())
}

func TestAJudgedCaseFileWhoseTestsFailedGivesNoCoverageToTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().WithTests(casefilevo.TestsFailed))

	assert.False(t, caseF.CoverageMayBecomeTheBaseline())
}

func TestAReconstitutedCaseFileKeepsWhatMayBecomeTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New().OverPartOfTheProject().WithoutCoverage(casefilevo.CoverageNoData))
	judged, _ := caseF.Verdict()

	again, err := casefileagg.ReconstituteCaseFile(caseF.ID(), caseF.TenantID(), caseF.ProjectID(), caseF.CommitSHA(), caseF.Branch(), caseF.StartedAt(), caseF.CommitSeenAt(), caseF.Evidences(), &judged, nil, caseF.IsAbsolute(), 2,
		casefileagg.WithWhatMayBecomeTheBaseline(caseF.WhatWasSeenMayBecomeTheBaseline(), caseF.CoverageMayBecomeTheBaseline()))

	require.NoError(t, err)
	assert.False(t, again.WhatWasSeenMayBecomeTheBaseline())
	assert.False(t, again.CoverageMayBecomeTheBaseline())
}

func TestAReconstitutedCaseFileThatSaidNothingMayGiveEverythingToTheBaseline(t *testing.T) {
	caseF := judgedUnder(t, circumstances.New())
	judged, _ := caseF.Verdict()

	again, err := casefileagg.ReconstituteCaseFile(caseF.ID(), caseF.TenantID(), caseF.ProjectID(), caseF.CommitSHA(), caseF.Branch(), caseF.StartedAt(), caseF.CommitSeenAt(), caseF.Evidences(), &judged, nil, caseF.IsAbsolute(), 2)

	require.NoError(t, err)
	assert.True(t, again.WhatWasSeenMayBecomeTheBaseline())
	assert.True(t, again.CoverageMayBecomeTheBaseline())
}
