package loaddeclaration

import "github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"

type ArchPolicyLoader interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
}
