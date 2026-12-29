package setpassword

import (
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/tokenstanding"
	"github.com/usegavel/gavel/core/platform/application/event"
)

type Result struct {
	UserID         string
	TenantID       string
	PasswordStored bool
	Events         []event.Event
	Revoked        int
	NotRevoked     []revokealltokens.NotRevoked
	Standing       tokenstanding.Result
	StandingKnown  bool
}
