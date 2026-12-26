package get

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID tenant.TenantID
	id       casefilevo.CaseFileID
}

func NewQuery(rawTenantID, rawCaseFileID string) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(rawCaseFileID) == "" {
		return Query{}, fmt.Errorf("%w: id must not be empty", ErrInvalidQuery)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: case file id: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: tenantID, id: caseFileID}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) ID() casefilevo.CaseFileID { return q.id }
