package v1

import (
	searchv1 "github.com/usegavel/gavel/apps/server/internal/search/api"
	authapi "github.com/usegavel/gavel/core/authentication/userinterface/api"
	casefile "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/casefile/userinterface/api/source"
	organization "github.com/usegavel/gavel/core/organization/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/ops"
	pleading "github.com/usegavel/gavel/core/pleading/userinterface/api"
	project "github.com/usegavel/gavel/core/project/userinterface/api"
	gavelspace "github.com/usegavel/gavel/core/project/userinterface/api/gavelspace"
)

var _ gen.StrictServerInterface = (*Server)(nil)

type (
	CaseFileHandler       = casefile.Handler
	GavelspaceHandler     = gavelspace.Handler
	AuthenticationHandler = authapi.Handler
	OpsHandler            = ops.Handler
	OrganizationHandler   = organization.Handler
	PleadingHandler       = pleading.Handler
	ProjectHandler        = project.Handler
	SearchHandler         = searchv1.Handler
	SourceHandler         = source.Handler
)

type Server struct {
	*CaseFileHandler
	*GavelspaceHandler
	*AuthenticationHandler
	*OpsHandler
	*OrganizationHandler
	*PleadingHandler
	*ProjectHandler
	*SearchHandler
	*SourceHandler
}
