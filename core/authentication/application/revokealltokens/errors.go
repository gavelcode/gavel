package revokealltokens

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid revoke all tokens command", failure.Validation)
	ErrSomeNotRevoked = failure.New("some tokens could not be revoked", failure.Internal)
)
