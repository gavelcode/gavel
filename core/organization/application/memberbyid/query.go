package memberbyid

import (
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Query struct {
	userID user.UserID
}

func NewQuery(userID string) (Query, error) {
	parsed, err := user.ParseUserID(userID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: user id: %w", ErrInvalidQuery, err)
	}
	return Query{userID: parsed}, nil
}

func (q Query) UserID() user.UserID { return q.userID }
