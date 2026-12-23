package valueobjects

type BaselineRecording struct {
	ownBranchSeeded     bool
	defaultBranchSeeded bool
	defaultBranchFailed error
}

func NewBaselineRecording(ownBranchSeeded, defaultBranchSeeded bool, defaultBranchFailed error) BaselineRecording {
	return BaselineRecording{
		ownBranchSeeded:     ownBranchSeeded,
		defaultBranchSeeded: defaultBranchSeeded,
		defaultBranchFailed: defaultBranchFailed,
	}
}

func (recording BaselineRecording) OwnBranchSeeded() bool { return recording.ownBranchSeeded }

func (recording BaselineRecording) DefaultBranchSeeded() bool { return recording.defaultBranchSeeded }

func (recording BaselineRecording) DefaultBranchFailure() error { return recording.defaultBranchFailed }
