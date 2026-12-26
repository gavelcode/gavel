package api

import "github.com/usegavel/gavel/core/authentication/application/passwordgate"

const (
	ReadOwnProfile    = passwordgate.ReadOwnProfile
	ChangeOwnPassword = passwordgate.ChangeOwnPassword
	EndOwnSession     = passwordgate.EndOwnSession
)

type PasswordChangeGate = passwordgate.Gate
