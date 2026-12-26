package api

import (
	"time"

	"github.com/usegavel/gavel/core/organization/application/changerole"
	"github.com/usegavel/gavel/core/organization/application/deactivateuser"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/application/reactivateuser"
)

type Deps struct {
	ListMembers *listmembers.Handler
	ChangeRole  *changerole.Handler
	Deactivate  *deactivateuser.Handler
	Reactivate  *reactivateuser.Handler
	Now         func() time.Time
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	if deps.ListMembers == nil || deps.ChangeRole == nil || deps.Deactivate == nil || deps.Reactivate == nil {
		panic("organization/api: every use case must be given")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return &Handler{deps: deps}
}
