package memory

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/application/projectids"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	_ checkgavelspace.Checker = LocalRegistry{}
	_ projectids.ProjectIDs   = LocalRegistry{}
)

var errNoProjectKeys = failure.New("a local run has no registry of projects to find a key in", failure.NotFound)

type LocalRegistry struct{}

func (LocalRegistry) Execute(context.Context, checkgavelspace.Query) error { return nil }

func (LocalRegistry) IDOf(context.Context, tenant.TenantID, projectvo.Key) (projectvo.ProjectID, error) {
	return projectvo.ProjectID{}, errNoProjectKeys
}
