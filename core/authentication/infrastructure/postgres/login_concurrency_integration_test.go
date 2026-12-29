package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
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
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
)

const crossingWrong = 5

func loginAgainstPostgres(t *testing.T) (*login.Handler, func(plain string) (login.Result, error)) {
	t.Helper()
	database := setupDB(t)
	tenant := seedTenant(t, database, "acme")
	member := seedUser(t, database, tenant.ID(), "alice@example.com")
	hasher := memauth.NewFakeHasher()
	credentials := pgauth.NewPasswordCredentialRepo(database)
	tenants, users := pgorg.NewTenantRepo(database), pgorg.NewUserRepo(database)
	lookup := pgorg.NewMemberLookup(database)
	authenticationtest.Credential(t, credentials, hasher, member.ID(), "hunter22", false, testTime)
	handler := login.NewHandler(context.Background(),
		organizationmembers.New(
			adduser.NewHandler(tenants, users), memberbyemail.NewHandler(lookup), memberbyid.NewHandler(lookup),
			memberbyslug.NewHandler(lookup), provision.NewHandler(pgorg.NewTenantProvisioner(database)),
			admituser.NewHandler(users), population.NewHandler(lookup),
		),
		credentials, pgauth.NewSessionRepo(database), hasher, memauth.NewFakeSecretGenerator(), time.Now,
	)
	attempt := func(plain string) (login.Result, error) {
		cmd, err := login.NewCommand("acme", "alice@example.com", plain, testTime.Add(time.Hour), time.Hour)
		require.NoError(t, err)
		return handler.Execute(context.Background(), cmd)
	}
	return handler, attempt
}

func TestFiveLoginsAtOnceWithTheRightPasswordAllEnter(t *testing.T) {
	_, attempt := loginAgainstPostgres(t)
	var group sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		group.Add(1)
		go func() {
			defer group.Done()
			_, errs[i] = attempt("hunter22")
		}()
	}
	group.Wait()

	for i, err := range errs {
		assert.NoError(t, err, "login %d", i)
	}
}

func TestThirtyLoginsAtOnceWithTheRightPasswordAllEnterOnPostgres(t *testing.T) {
	_, attempt := loginAgainstPostgres(t)
	var group sync.WaitGroup
	errs := make([]error, 30)
	for i := range errs {
		group.Add(1)
		go func() {
			defer group.Done()
			_, errs[i] = attempt("hunter22")
		}()
	}
	group.Wait()

	for i, err := range errs {
		assert.NoError(t, err, "login %d", i)
	}
}

func TestARightLoginEntersWhileWrongOnesCross(t *testing.T) {
	_, attempt := loginAgainstPostgres(t)
	var group sync.WaitGroup
	for i := 0; i < crossingWrong; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := attempt("wrong-pass")
			assert.ErrorIs(t, err, login.ErrInvalidCredentials)
		}()
	}
	var rightErr error
	group.Add(1)
	go func() {
		defer group.Done()
		_, rightErr = attempt("hunter22")
	}()
	group.Wait()

	require.NoError(t, rightErr)
}
