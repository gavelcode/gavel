package services

import (
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/session"
)

type SecretGenerator interface {
	NewSessionToken() (session.Token, error)
	NewAPITokenSecret() (apitoken.Secret, error)
}
