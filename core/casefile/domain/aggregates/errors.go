package aggregates

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrAlreadyJudged = failure.New("case file already judged", failure.Conflict)
