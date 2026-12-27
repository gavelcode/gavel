package casefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
)

func storedWith(t *testing.T, held ...casefileagg.Evidence) casefileagg.CaseFile {
	t.Helper()
	opened := mustNewCaseFile(t)
	stored, err := casefileagg.ReconstituteCaseFile(opened.ID(), opened.TenantID(), opened.ProjectID(), opened.CommitSHA(), opened.Branch(), opened.StartedAt(), opened.CommitSeenAt(), held, nil, nil, false, 1)
	require.NoError(t, err)
	return stored
}

func TestANewCaseFileHasEveryEvidenceItHoldsUnsaved(t *testing.T) {
	opened := mustNewCaseFile(t)
	first := mustCodeQualityEvidence(t, "pmd", testTime)
	second := mustCodeQualityEvidence(t, "revive", testTime)
	require.NoError(t, opened.AddEvidence(first, testTime))
	require.NoError(t, opened.AddEvidence(second, testTime))

	unsaved := opened.UnsavedEvidences()

	require.Len(t, unsaved, 2)
	assert.True(t, first.ID().Equal(unsaved[0].ID()))
}

func TestAStoredCaseFileHasUnsavedOnlyWhatItWasGivenAfterItWasLoaded(t *testing.T) {
	held := mustCodeQualityEvidence(t, "pmd", testTime)
	stored := storedWith(t, held)
	added := mustCodeQualityEvidence(t, "revive", testTime)

	require.NoError(t, stored.AddEvidence(held, testTime))
	require.NoError(t, stored.AddEvidence(added, testTime))

	unsaved := stored.UnsavedEvidences()
	require.Len(t, unsaved, 1)
	assert.True(t, added.ID().Equal(unsaved[0].ID()))
	assert.Len(t, stored.Evidences(), 2)
}

func TestAStoredCaseFileWithNothingNewHasNothingUnsaved(t *testing.T) {
	stored := storedWith(t, mustCodeQualityEvidence(t, "pmd", testTime))

	assert.Empty(t, stored.UnsavedEvidences())
}
