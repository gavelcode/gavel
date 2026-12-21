package v1

import (
	casefile "github.com/usegavel/gavel/core/casefile/userinterface/api"
	gavelspace "github.com/usegavel/gavel/core/gavelspace/userinterface/api"
	iam "github.com/usegavel/gavel/core/iam/userinterface/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	"github.com/usegavel/gavel/core/platform/userinterface/api/ops"
	pleading "github.com/usegavel/gavel/core/pleading/userinterface/api"
	project "github.com/usegavel/gavel/core/project/userinterface/api"
	"github.com/usegavel/gavel/core/supporting/userinterface/api/search"
	"github.com/usegavel/gavel/core/supporting/userinterface/api/source"
)

var _ gen.StrictServerInterface = (*Server)(nil)

type (
	CaseFileHandler   = casefile.Handler
	GavelspaceHandler = gavelspace.Handler
	IAMHandler        = iam.Handler
	OpsHandler        = ops.Handler
	PleadingHandler   = pleading.Handler
	ProjectHandler    = project.Handler
	SearchHandler     = search.Handler
	SourceHandler     = source.Handler
)

type Server struct {
	*CaseFileHandler
	*GavelspaceHandler
	*IAMHandler
	*OpsHandler
	*PleadingHandler
	*ProjectHandler
	*SearchHandler
	*SourceHandler
}
