package service

import (
	"github.com/usegavel/gavel/core/iam/domain/model/apitoken"
	"github.com/usegavel/gavel/core/iam/domain/model/session"
)

type SecretGenerator interface {
	NewSessionToken() (session.Token, error)
	NewAPITokenSecret() (apitoken.Secret, error)
}
