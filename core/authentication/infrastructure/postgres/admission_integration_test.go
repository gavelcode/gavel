package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/authentication/application/changepassword"
	"github.com/usegavel/gavel/core/authentication/application/login"
	"github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	"github.com/usegavel/gavel/core/authentication/domain/aggregates/apitoken"
	apitokenvo "github.com/usegavel/gavel/core/authentication/domain/valueobjects/apitoken"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	provision "github.com/usegavel/gavel/core/organization/application/tenant/provision"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

type admission struct {
	db          *database.DB
	login       *login.Handler
	change      *changepassword.Handler
	resolve     *resolveprincipal.Handler
	sessions    *pgauth.SessionRepo
	tokens      *pgauth.APITokenRepo
	credentials *pgauth.PasswordCredentialRepo
	hasher      *memauth.FakeHasher
}

func newAdmission(t *testing.T, pool *database.DB) admission {
	t.Helper()
	tenants, users := pgorg.NewTenantRepo(pool), pgorg.NewUserRepo(pool)
	members := organizationmembers.New(
		adduser.NewHandler(tenants, users), memberbyemail.NewHandler(tenants, users), memberbyid.NewHandler(tenants, users),
		memberbyslug.NewHandler(tenants, users), provision.NewHandler(pgorg.NewTenantProvisioner(pool)),
	)
	hasher := memauth.NewFakeHasher()
	credentials, sessions, tokens := pgauth.NewPasswordCredentialRepo(pool), pgauth.NewSessionRepo(pool), pgauth.NewAPITokenRepo(pool)
	return admission{
		db: pool, hasher: hasher, sessions: sessions, tokens: tokens, credentials: credentials,
		login:   login.NewHandler(context.Background(), members, credentials, sessions, hasher, memauth.NewFakeSecretGenerator(), time.Now),
		change:  changepassword.NewHandler(credentials, sessions, hasher, time.Now),
		resolve: resolveprincipal.NewHandler(members, credentials, sessions, tokens),
	}
}

func (adm admission) logIn(t *testing.T, email, plain string, at time.Time) (login.Result, error) {
	t.Helper()
	cmd, err := login.NewCommand("acme", email, plain, at, time.Hour)
	require.NoError(t, err)
	result, err := adm.login.Execute(context.Background(), cmd)
	if err != nil {
		return login.Result{}, fmt.Errorf("log in %s: %w", email, err)
	}
	return result, nil
}

func TestTheOldPasswordNeverComesBackWhileItIsBeingChanged(t *testing.T) {
	pool := setupDB(t)
	tenant := seedTenant(t, pool, "acme")
	adm := newAdmission(t, pool)
	for round := 0; round < 10; round++ {
		email := "round" + string(rune('a'+round)) + "@example.com"
		member := seedUser(t, pool, tenant.ID(), email)
		authenticationtest.Credential(t, adm.credentials, adm.hasher, member.ID(), "old-password", false, testTime)
		var changed atomic.Bool
		var stop atomic.Bool
		var violations atomic.Int32
		var group sync.WaitGroup
		for worker := 0; worker < 4; worker++ {
			group.Add(1)
			go func() {
				defer group.Done()
				for !stop.Load() {
					afterTheChange := changed.Load()
					_, err := adm.logIn(t, email, "old-password", testTime.Add(time.Hour))
					if err == nil && afterTheChange {
						violations.Add(1)
					}
				}
			}()
		}
		time.Sleep(5 * time.Millisecond)
		cmd, err := changepassword.NewCommand(member.ID().String(), "old-password", "brand-new-password", testTime.Add(2*time.Hour))
		require.NoError(t, err)
		_, err = adm.change.Execute(context.Background(), cmd)
		for tries := 0; err != nil && tries < 20; tries++ {
			_, err = adm.change.Execute(context.Background(), cmd)
		}
		require.NoError(t, err)
		changed.Store(true)
		time.Sleep(20 * time.Millisecond)
		stop.Store(true)
		group.Wait()

		assert.Zero(t, violations.Load(), "round %d: the old password opened a session after the change", round)
		_, err = adm.logIn(t, email, "old-password", testTime.Add(3*time.Hour))
		require.ErrorIs(t, err, login.ErrInvalidCredentials, "round %d", round)
	}
}

func TestASuspendedTenantLosesItsLiveSessionAndTokenOnPostgres(t *testing.T) {
	pool := setupDB(t)
	tenant := seedTenant(t, pool, "acme")
	member := seedUser(t, pool, tenant.ID(), "alice@example.com")
	adm := newAdmission(t, pool)
	authenticationtest.Credential(t, adm.credentials, adm.hasher, member.ID(), "hunter22", false, testTime)
	opened, err := adm.logIn(t, "alice@example.com", "hunter22", testTime.Add(time.Minute))
	require.NoError(t, err)
	secret, err := apitokenvo.NewSecret("gav_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	require.NoError(t, err)
	issued, err := apitoken.NewAPIToken(secret, tenant.ID(), member.ID(), authenticationtest.APITokenName(t, "ci"),
		apitokenvo.Scopes{apitokenvo.ScopeRead}, testTime, time.Time{})
	require.NoError(t, err)
	require.NoError(t, adm.tokens.Save(context.Background(), issued))
	resolveAt := testTime.Add(2 * time.Minute)
	query := func(cookie, bearer string) (resolveprincipal.Principal, error) {
		q, qErr := resolveprincipal.NewQuery(cookie, bearer, resolveAt)
		require.NoError(t, qErr)
		return adm.resolve.Execute(context.Background(), q)
	}
	_, err = query(opened.SessionToken, "")
	require.NoError(t, err)
	_, err = query("", secret.Reveal())
	require.NoError(t, err)

	_, err = pool.ExecContext(context.Background(), `UPDATE iam_tenants SET status = 'suspended' WHERE id = ?`, tenant.ID().UUID())
	require.NoError(t, err)

	_, err = query(opened.SessionToken, "")
	require.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
	_, err = query("", secret.Reveal())
	assert.ErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}

func TestAStoreThatIsDownIsAnErrorNotAnUnauthenticated(t *testing.T) {
	private, err := database.Open(context.Background(), testkit.TestDSN(t))
	require.NoError(t, err)
	adm := newAdmission(t, private)
	require.NoError(t, private.Close())
	q, err := resolveprincipal.NewQuery("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "", testTime)
	require.NoError(t, err)

	_, err = adm.resolve.Execute(context.Background(), q)

	require.Error(t, err)
	assert.NotErrorIs(t, err, resolveprincipal.ErrUnauthenticated)
}
