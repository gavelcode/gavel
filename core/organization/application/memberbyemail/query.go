package memberbyemail

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	email    string
}

func NewQuery(tenantID, email string) (Query, error) {
	parsedID, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(email) == "" {
		return Query{}, fmt.Errorf("%w: email must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: parsedID, email: email}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Email() string             { return q.email }
