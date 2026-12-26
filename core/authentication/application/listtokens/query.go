package listtokens

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Query struct {
	tenantID tenant.TenantID
	userID   user.UserID
	now      time.Time
	limit    int
	offset   int
}

func NewQuery(tenantID, userID string, now time.Time, limit, offset int) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	parsedTenant, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(userID) == "" {
		return Query{}, fmt.Errorf("%w: userID must not be empty", ErrInvalidQuery)
	}
	parsedUser, err := user.ParseUserID(userID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: user id: %w", ErrInvalidQuery, err)
	}
	if now.IsZero() {
		return Query{}, fmt.Errorf("%w: now must not be zero", ErrInvalidQuery)
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: parsedTenant, userID: parsedUser, now: now, limit: limit, offset: offset}, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) UserID() user.UserID       { return q.userID }
func (q Query) Now() time.Time            { return q.now }
func (q Query) Limit() int                { return q.limit }
func (q Query) Offset() int               { return q.offset }
