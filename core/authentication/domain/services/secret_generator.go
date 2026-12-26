package services

import (
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/authentication/domain/valueobjects/session"
)

type SecretGenerator interface {
	NewSessionToken() (session.Token, error)
	NewAPITokenSecret() (apitoken.Secret, error)
}
