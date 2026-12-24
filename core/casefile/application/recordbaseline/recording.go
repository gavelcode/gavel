package recordbaseline

type recording struct {
	ownBranchSeeded     bool
	defaultBranchSeeded bool
	defaultBranchFailed error
}
