package unfinishedmember

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrNotUnfinished         = failure.New("the member is not waiting for a password", failure.Conflict)
	ErrMemberWithoutPassword = failure.New("a member with this email exists without a password", failure.Conflict)
)

type memberWithoutPasswordError struct {
	role string
	name string
}

func (e *memberWithoutPasswordError) Error() string {
	return fmt.Sprintf("%s, as %s named %s: repeat the request with that role and name to complete it",
		ErrMemberWithoutPassword.Error(), e.role, e.name)
}

func (e *memberWithoutPasswordError) Kind() failure.Kind { return failure.Conflict }

func (e *memberWithoutPasswordError) Is(target error) bool { return target == ErrMemberWithoutPassword }
