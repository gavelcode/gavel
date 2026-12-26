package listmytokens

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Query struct {
	userID user.UserID
	now    time.Time
	limit  int
	offset int
}

func NewQuery(userID string, now time.Time, limit, offset int) (Query, error) {
	if strings.TrimSpace(userID) == "" {
		return Query{}, fmt.Errorf("%w: userID must not be empty", ErrInvalidQuery)
	}
	parsedID, err := user.ParseUserID(userID)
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
	return Query{userID: parsedID, now: now, limit: limit, offset: offset}, nil
}

func (q Query) UserID() user.UserID { return q.userID }
func (q Query) Now() time.Time      { return q.now }
func (q Query) Limit() int          { return q.limit }
func (q Query) Offset() int         { return q.offset }
