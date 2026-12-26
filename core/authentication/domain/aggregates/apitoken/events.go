package apitoken

import (
	"time"

	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

const (
	EventNameIssued  = "authentication.token_issued"
	EventNameRevoked = "authentication.token_revoked"
)

type Issued struct {
	tokenID    apitokenvo.APITokenID
	tenantID   tenant.TenantID
	userID     user.UserID
	name       apitokenvo.Name
	occurredAt time.Time
}

func NewIssued(tokenID apitokenvo.APITokenID, tenantID tenant.TenantID, userID user.UserID, name apitokenvo.Name, occurredAt time.Time) Issued {
	return Issued{tokenID: tokenID, tenantID: tenantID, userID: userID, name: name, occurredAt: occurredAt}
}

func (e Issued) EventName() string              { return EventNameIssued }
func (e Issued) OccurredAt() time.Time          { return e.occurredAt }
func (e Issued) TokenID() apitokenvo.APITokenID { return e.tokenID }
func (e Issued) TenantID() tenant.TenantID      { return e.tenantID }
func (e Issued) UserID() user.UserID            { return e.userID }
func (e Issued) Name() string                   { return e.name.String() }

type Revoked struct {
	tokenID    apitokenvo.APITokenID
	occurredAt time.Time
}

func NewRevoked(tokenID apitokenvo.APITokenID, occurredAt time.Time) Revoked {
	return Revoked{tokenID: tokenID, occurredAt: occurredAt}
}

func (e Revoked) EventName() string              { return EventNameRevoked }
func (e Revoked) OccurredAt() time.Time          { return e.occurredAt }
func (e Revoked) TokenID() apitokenvo.APITokenID { return e.tokenID }
