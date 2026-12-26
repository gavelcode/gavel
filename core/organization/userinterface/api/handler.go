package api

import (
	"time"

	"github.com/usegavel/gavel/core/organization/application/changemember"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
)

type Deps struct {
	ListMembers  *listmembers.Handler
	ChangeMember *changemember.Handler
	Now          func() time.Time
}

type Handler struct {
	deps Deps
}

func New(deps Deps) *Handler {
	if deps.ListMembers == nil || deps.ChangeMember == nil {
		panic("organization/api: every use case must be given")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return &Handler{deps: deps}
}
