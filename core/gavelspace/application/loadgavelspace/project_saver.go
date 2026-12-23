package loadgavelspace

import (
	"context"

	"github.com/usegavel/gavel/core/project/domain/aggregates"
)

type ProjectSaver interface {
	Save(ctx context.Context, project aggregates.Project) error
}
