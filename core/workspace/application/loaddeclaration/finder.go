package loaddeclaration

import (
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
)

type Found struct {
	ConfigPath  string
	TenantID    tenant.TenantID
	Declaration declaration.Declaration
}

type Finder interface {
	Load(workspace, explicitConfig string) (Found, error)
}
