package api

import "github.com/usegavel/gavel/core/authentication/domain/services"

const (
	ReadOwnProfile    = string(services.ReadOwnProfile)
	ChangeOwnPassword = string(services.ChangeOwnPassword)
	EndOwnSession     = string(services.EndOwnSession)
)

type PasswordChangeGate struct{}

func (PasswordChangeGate) Permits(operation string) bool {
	return services.PermittedWhileChangingPassword(services.Operation(operation))
}
