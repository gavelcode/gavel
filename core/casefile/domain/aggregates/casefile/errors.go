package casefile

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrCaseFileNotFound = failure.New("case file not found", failure.NotFound)
	ErrNotJudged        = failure.New("case file is not judged yet", failure.Conflict)
	ErrNothingToJudge   = failure.New("case file has no evidence to judge", failure.Conflict)
	ErrAlreadyJudged    = failure.New("case file already judged", failure.Conflict)
	ErrConcurrentUpdate = failure.New("the case file was changed by another request at the same time: sending it again is safe", failure.Conflict)
	ErrEvidenceTaken    = failure.New("evidence id belongs to another case file", failure.Conflict)
	ErrEvidenceDiffers  = failure.New("evidence id was already received with other content", failure.Conflict)
)
