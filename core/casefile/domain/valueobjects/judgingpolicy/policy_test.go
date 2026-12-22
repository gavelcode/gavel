package judgingpolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/judgingpolicy"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/qualitygate"
	"github.com/usegavel/gavel/core/shared/domain/failure"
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
