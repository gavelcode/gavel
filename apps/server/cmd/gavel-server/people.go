package main

import (
	"github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/authentication/application/listtokens"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/resetpassword"
	"github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	"github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/domain/repositories"
	"github.com/usegavel/gavel/core/authentication/domain/services"
	"github.com/usegavel/gavel/core/organization/application/changerole"
	"github.com/usegavel/gavel/core/organization/application/deactivateuser"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/application/reactivateuser"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	organizationv1 "github.com/usegavel/gavel/core/organization/userinterface/api"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type peopleUseCases struct {
	organization *organizationv1.Handler
	reset        *resetpassword.Handler
	listTokens   *listtokens.Handler
	revokeTokens *revokealltokens.Handler
}

func newPeopleUseCases(
	dbConn *database.DB, organization members.Members, credentials repositories.PasswordCredentialRepository,
	sessions repositories.SessionRepository, tokens repositories.APITokenRepository, hasher services.PasswordHasher,
	lister *listmytokens.Handler,
) peopleUseCases {
	users := pgorg.NewUserRepo(dbConn)
	return peopleUseCases{
		organization: organizationv1.New(organizationv1.Deps{
			ListMembers: listmembers.NewHandler(pgorg.NewMemberFinder(dbConn)),
			ChangeRole:  changerole.NewHandler(users),
			Deactivate:  deactivateuser.NewHandler(users),
			Reactivate:  reactivateuser.NewHandler(users),
		}),
		reset:        resetpassword.NewHandler(organization, credentials, sessions, hasher),
		listTokens:   listtokens.NewHandler(organization, lister),
		revokeTokens: revokealltokens.NewHandler(organization, lister, revoketoken.NewHandler(tokens)),
	}
}
