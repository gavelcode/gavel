package api

import "github.com/usegavel/gavel/core/authentication/domain/services"

type PasswordChangeGate struct{}

var ownOperations = map[string]services.Operation{
	"GET /me":                  services.ReadOwnProfile,
	"POST /me/password":        services.ChangeOwnPassword,
	"DELETE /sessions/current": services.EndOwnSession,
}

func (PasswordChangeGate) Permits(method, routePattern string) bool {
	return services.PermittedWhileChangingPassword(ownOperations[method+" "+routePattern])
}
