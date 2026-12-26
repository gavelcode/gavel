package listmytokens_test

import (
	"context"

	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type fakeFinder struct {
	records []listmytokens.TokenRecord
	total   int
	err     error

	userID user.UserID
	limit  int
	offset int
}

func (f *fakeFinder) ListOfUser(_ context.Context, userID user.UserID, limit, offset int) ([]listmytokens.TokenRecord, int, error) {
	f.userID, f.limit, f.offset = userID, limit, offset
	if f.err != nil {
		return nil, 0, f.err
	}
	return f.records, f.total, nil
}
