package judgingpolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestNewExposesBranchAndGate(t *testing.T) {
	branch, err := casefilevo.NewBranch("trunk")
	require.NoError(t, err)
	rule, err := qualitygate.NewRule(evidence.SubtypeCodeQuality, qualitygate.NewZeroTolerance())
	require.NoError(t, err)
	gate, err := qualitygate.NewGate([]qualitygate.Rule{rule})
	require.NoError(t, err)

	policy, err := judgingpolicy.New(branch, gate)

	require.NoError(t, err)
	assert.True(t, branch.Equal(policy.DefaultBranch()))
	assert.Len(t, policy.Gate().Rules(), 1)
}

func TestNewRejectsZeroBranch(t *testing.T) {
	_, err := judgingpolicy.New(casefilevo.Branch{}, qualitygate.Gate{})

	require.ErrorIs(t, err, judgingpolicy.ErrInvalidPolicy)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func branches(t *testing.T, names ...string) []casefilevo.Branch {
	t.Helper()
	made := make([]casefilevo.Branch, 0, len(names))
	for _, name := range names {
		branch, err := casefilevo.NewBranch(name)
		require.NoError(t, err)
		made = append(made, branch)
	}
	return made
}

func names(found []casefilevo.Branch) []string {
	listed := make([]string, 0, len(found))
	for _, branch := range found {
		listed = append(listed, branch.String())
	}
	return listed
}

func TestReferenceBranchesAreTheDefaultOneAloneWhenTheProjectFollowedNoOther(t *testing.T) {
	policy, err := judgingpolicy.New(branches(t, "main")[0], qualitygate.Gate{})

	require.NoError(t, err)
	assert.Equal(t, []string{"main"}, names(policy.ReferenceBranches()))
	assert.Empty(t, policy.FormerDefaultBranches())
}

func TestReferenceBranchesAreTheDefaultOneThenTheFormerOnesInOrder(t *testing.T) {
	policy, err := judgingpolicy.New(branches(t, "release")[0], qualitygate.Gate{},
		judgingpolicy.WithFormerDefaultBranches(branches(t, "dev", "trunk", "main")))

	require.NoError(t, err)
	assert.Equal(t, []string{"release", "dev", "trunk", "main"}, names(policy.ReferenceBranches()))
	assert.Equal(t, []string{"dev", "trunk", "main"}, names(policy.FormerDefaultBranches()))
}

func TestReferenceBranchesAreACopy(t *testing.T) {
	former := branches(t, "dev")
	policy, err := judgingpolicy.New(branches(t, "main")[0], qualitygate.Gate{}, judgingpolicy.WithFormerDefaultBranches(former))
	require.NoError(t, err)

	former[0] = branches(t, "tampered")[0]
	policy.ReferenceBranches()[1] = branches(t, "tampered")[0]
	policy.FormerDefaultBranches()[0] = branches(t, "tampered")[0]

	assert.Equal(t, []string{"main", "dev"}, names(policy.ReferenceBranches()))
}

func TestNewRejectsFormerBranchesThatCannotBeReferences(t *testing.T) {
	tests := map[string][]casefilevo.Branch{
		"a zero branch":      {{}},
		"the default branch": branches(t, "main"),
		"a branch twice":     branches(t, "dev", "dev"),
	}
	for name, former := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := judgingpolicy.New(branches(t, "main")[0], qualitygate.Gate{}, judgingpolicy.WithFormerDefaultBranches(former))

			require.ErrorIs(t, err, judgingpolicy.ErrInvalidPolicy)
		})
	}
}

func TestAFollowedBranchIsShownOnItsOwnWhenItHasARun(t *testing.T) {
	followed, err := judgingpolicy.Follow(branches(t, "main")[0], branches(t, "master", "dev")...)
	require.NoError(t, err)

	shown, found := followed.Showing(branches(t, "master", "main"))

	require.True(t, found)
	assert.Equal(t, "main", shown.Branch().String())
	assert.False(t, shown.StandsIn())
}

func TestUntilTheFollowedBranchHasARunTheMostRecentFormerOneStandsIn(t *testing.T) {
	followed, err := judgingpolicy.Follow(branches(t, "main")[0], branches(t, "master", "dev")...)
	require.NoError(t, err)

	shown, found := followed.Showing(branches(t, "dev", "master"))

	require.True(t, found)
	assert.Equal(t, "master", shown.Branch().String())
	assert.True(t, shown.StandsIn())
}

func TestNothingIsShownWhenNoFollowedNorFormerBranchHasARun(t *testing.T) {
	followed, err := judgingpolicy.Follow(branches(t, "main")[0], branches(t, "master")...)
	require.NoError(t, err)

	_, found := followed.Showing(branches(t, "feature/x"))

	assert.False(t, found)
}

func TestTheReferenceBranchesOfAPolicyAreTheOnesItFollows(t *testing.T) {
	policy, err := judgingpolicy.New(branches(t, "main")[0], qualitygate.Gate{}, judgingpolicy.WithFormerDefaultBranches(branches(t, "master")))
	require.NoError(t, err)

	assert.Equal(t, names(policy.Followed().Branches()), names(policy.ReferenceBranches()))
}
