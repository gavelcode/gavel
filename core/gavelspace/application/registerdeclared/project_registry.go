package registerdeclared

import (
	"context"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
)

type Registered struct {
	ID  string
	Key string
}

type ProjectRegistry interface {
	Register(ctx context.Context, tenantID string, declared declaredproject.Project) (Registered, error)
}
