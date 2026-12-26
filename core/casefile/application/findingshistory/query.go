package findingshistory

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const (
	MinDays     = 1
	MaxDays     = 90
	DefaultDays = 7
)

type Query struct {
	tenantID   tenant.TenantID
	gavelspace string
	days       int
}

func NewQuery(rawTenantID, gavelspace string, days int) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(gavelspace) == "" {
		return Query{}, fmt.Errorf("%w: gavelspace must not be empty", ErrInvalidQuery)
	}
	if days < MinDays || days > MaxDays {
		return Query{}, fmt.Errorf("%w: days must be between %d and %d", ErrInvalidQuery, MinDays, MaxDays)
	}
	return Query{tenantID: tenantID, gavelspace: gavelspace, days: days}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Gavelspace() string        { return q.gavelspace }
func (q Query) Days() int                 { return q.days }
