package passwordgate

import "github.com/usegavel/gavel/core/authentication/domain/services"

const (
	ReadOwnProfile    = string(services.ReadOwnProfile)
	ChangeOwnPassword = string(services.ChangeOwnPassword)
	EndOwnSession     = string(services.EndOwnSession)
)

type Gate struct{}

func (Gate) Permits(operation string) bool {
	return services.PermittedWhileChangingPassword(services.Operation(operation))
}
