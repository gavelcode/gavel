package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/createuser"
	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/application/members"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/admituser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/population"
	provision "github.com/usegavel/gavel/core/organization/application/tenant/provision"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
)

func creatingOverPostgres(t *testing.T) (create func(email, plain string) error, signIn func(email, plain string) error) {
	t.Helper()
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	tenants, users := pgorg.NewTenantRepo(database), pgorg.NewUserRepo(database)
	lookup := pgorg.NewMemberLookup(database)
	organization := organizationmembers.New(
		adduser.NewHandler(tenants, users), memberbyemail.NewHandler(lookup), memberbyid.NewHandler(lookup),
		memberbyslug.NewHandler(lookup), provision.NewHandler(pgorg.NewTenantProvisioner(database)),
		admituser.NewHandler(users), population.NewHandler(lookup),
	)
	hasher := memauth.NewFakeHasher()
	credentials, sessions := pgauth.NewPasswordCredentialRepo(database), pgauth.NewSessionRepo(database)
	giver := temporarypassword.NewGiver(organization, credentials, hasher)
	creator := createuser.NewHandler(organization, unfinishedmember.NewFinder(organization), giver)
	signer := login.NewHandler(context.Background(), organization, credentials, sessions, hasher, memauth.NewFakeSecretGenerator(), time.Now)
	create = func(email, plain string) error {
		cmd, err := createuser.NewCommand(tenant.ID().String(), email, "Alice", "viewer", plain, uservo.RoleAdmin.Permissions().Strings(), testTime)
		require.NoError(t, err)
		_, err = creator.Execute(context.Background(), cmd)
		if err != nil {
			return fmt.Errorf("create %s: %w", email, err)
		}
		return nil
	}
	signIn = func(email, plain string) error {
		cmd, err := login.NewCommand("acme", email, plain, testTime.Add(time.Hour), time.Hour)
		require.NoError(t, err)
		_, err = signer.Execute(context.Background(), cmd)
		if err != nil {
			return fmt.Errorf("sign in %s: %w", email, err)
		}
		return nil
	}
	return create, signIn
}

func TestTwoPasswordsAtOnceForTheSamePersonLeaveOneWinnerAndTellTheOtherThePersonExists(t *testing.T) {
	create, signIn := creatingOverPostgres(t)
	for round := range 8 {
		email := fmt.Sprintf("alice%d@example.com", round)
		passwords := []string{"first-password-1", "second-password-2"}
		results := make([]error, len(passwords))
		var group sync.WaitGroup
		start := make(chan struct{})
		for index := range passwords {
			group.Add(1)
			go func() {
				defer group.Done()
				<-start
				results[index] = create(email, passwords[index])
			}()
		}
		close(start)
		group.Wait()

		winners := 0
		for index, err := range results {
			if err == nil {
				winners++
				require.NoError(t, signIn(email, passwords[index]), "round %d: whoever was told 201 must be able to enter with their password", round)
				continue
			}
			require.ErrorIs(t, err, members.ErrEmailTaken, "round %d: the other must be told the person exists", round)
		}
		assert.Equal(t, 1, winners, "round %d", round)
	}
}

func TestTwelveIdenticalRequestsAtOnceAnswerOneCreatedAndTheOthersExists(t *testing.T) {
	create, signIn := creatingOverPostgres(t)
	results := make([]error, 12)
	var group sync.WaitGroup
	start := make(chan struct{})
	for index := range results {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			results[index] = create("alice@example.com", "same-password-1")
		}()
	}
	close(start)
	group.Wait()

	created := 0
	for _, err := range results {
		if err == nil {
			created++
			continue
		}
		require.ErrorIs(t, err, members.ErrEmailTaken)
	}
	assert.Equal(t, 1, created)
	require.NoError(t, signIn("alice@example.com", "same-password-1"))
}
