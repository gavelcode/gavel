package tokenstanding

import (
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Query struct {
	userID user.UserID
	at     time.Time
}

func NewQuery(userID string, moment time.Time) (Query, error) {
	parsed, err := user.ParseUserID(userID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: user id: %w", ErrInvalidQuery, err)
	}
	if moment.IsZero() {
		return Query{}, fmt.Errorf("%w: at must not be zero", ErrInvalidQuery)
	}
	return Query{userID: parsed, at: moment}, nil
}

func (q Query) UserID() user.UserID { return q.userID }
func (q Query) At() time.Time       { return q.at }
