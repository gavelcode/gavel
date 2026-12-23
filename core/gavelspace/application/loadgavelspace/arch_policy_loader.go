package loadgavelspace

import "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"

type ArchPolicyLoader interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
}
