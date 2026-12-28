package loadgavelspace

import (
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Found struct {
	ConfigPath  string
	TenantID    tenant.TenantID
	Declaration declaration.Declaration
}

type Finder interface {
	Load(workspace, explicitConfig string) (Found, error)
}
