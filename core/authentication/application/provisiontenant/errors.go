package provisiontenant

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidCommand    = failure.New("invalid provision tenant command", failure.Validation)
	ErrOrganizationNamed = failure.New("an organization with this slug exists without the password of its administrator", failure.Conflict)
)

type organizationNamedError struct {
	name string
}

func (e *organizationNamedError) Error() string {
	return fmt.Sprintf("%s, as the organization named %s: repeat the request with that name to complete it",
		ErrOrganizationNamed.Error(), e.name)
}

func (e *organizationNamedError) Kind() failure.Kind { return failure.Conflict }

func (e *organizationNamedError) Is(target error) bool { return target == ErrOrganizationNamed }
