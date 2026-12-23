package valueobjects_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

func TestBaselineRecordingReportsWhatWasSeeded(t *testing.T) {
	failure := errors.New("disk full")

	recording := valueobjects.NewBaselineRecording(true, false, failure)

	assert.True(t, recording.OwnBranchSeeded())
	assert.False(t, recording.DefaultBranchSeeded())
	require.ErrorIs(t, recording.DefaultBranchFailure(), failure)
}

func TestBaselineRecordingOfNothingSeededNothing(t *testing.T) {
	recording := valueobjects.BaselineRecording{}

	assert.False(t, recording.OwnBranchSeeded())
	assert.False(t, recording.DefaultBranchSeeded())
	require.NoError(t, recording.DefaultBranchFailure())
}
