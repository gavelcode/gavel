package provision

import (
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	ErrInvalidCommand = failure.New("invalid provision tenant command", failure.Validation)
	ErrSlugTaken      = tenant.ErrSlugTaken
)
