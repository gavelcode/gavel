package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/servertest"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const (
	waitFor      = 30 * time.Second
	pollInterval = 50 * time.Millisecond
)

type serverEnv struct {
	url      string
	dsn      string
	database *database.DB
}

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return address
}

func configured(t *testing.T) serverEnv {
	t.Helper()
	pool := servertest.SeededDB(t)
	address := freeAddress(t)
	t.Setenv("GAVEL_DATABASE_URL", testkit.TestDSN(t))
	t.Setenv("GAVEL_ADDR", address)
	t.Setenv("GAVEL_ADMIN_PASSWORD", "")
	return serverEnv{url: "http://" + address, dsn: testkit.TestDSN(t), database: pool}
}

func command(args ...string) (*cobra.Command, *bytes.Buffer) {
	root := newRootCmd()
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	root.SetArgs(args)
	return root, &output
}

func execute(args ...string) (string, error) {
	root, output := command(args...)
	err := root.ExecuteContext(context.Background())
	return output.String(), err
}

type running struct {
	stop func()
	done chan error
}

func (r running) shutDown(t *testing.T) error {
	t.Helper()
	r.stop()
	select {
	case err := <-r.done:
		return err
	case <-time.After(waitFor):
		t.Fatal("serve did not stop after its context was cancelled")
		return nil
	}
}

func serving(t *testing.T) running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	root, _ := command("serve")
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()
	started := running{stop: cancel, done: done}
	t.Cleanup(cancel)
	return started
}

type reply struct {
	status  int
	body    string
	cookies []*http.Cookie
}

func send(t *testing.T, method, url string, body []byte, cookies ...*http.Cookie) (reply, error) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, url, bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return reply{}, fmt.Errorf("send %s %s: %w", method, url, err)
	}
	defer func() { require.NoError(t, response.Body.Close()) }()
	payload, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return reply{status: response.StatusCode, body: string(payload), cookies: response.Cookies()}, nil
}

func waitHealthy(t *testing.T, env serverEnv, started running) {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for time.Now().Before(deadline) {
		select {
		case err := <-started.done:
			t.Fatalf("serve stopped before it was healthy: %v", err)
		default:
		}
		if answer, err := send(t, http.MethodGet, env.url+"/healthz", nil); err == nil && answer.status == http.StatusOK {
			return
		}
		time.Sleep(pollInterval)
	}
	t.Fatal("server never answered /healthz")
}

func startServer(t *testing.T, env serverEnv) running {
	t.Helper()
	started := serving(t)
	waitHealthy(t, env, started)
	return started
}

func login(t *testing.T, env serverEnv, tenant, email, password string) reply {
	t.Helper()
	body := map[string]string{"email": email, "password": password}
	if tenant != "" {
		body["tenant"] = tenant
	}
	encoded, err := json.Marshal(body)
	require.NoError(t, err)
	answer, err := send(t, http.MethodPost, env.url+"/api/v1/sessions", encoded)
	require.NoError(t, err)
	return answer
}

func get(t *testing.T, env serverEnv, path string, cookies ...*http.Cookie) reply {
	t.Helper()
	answer, err := send(t, http.MethodGet, env.url+path, nil, cookies...)
	require.NoError(t, err)
	return answer
}

func sessionOf(t *testing.T, answer reply) *http.Cookie {
	t.Helper()
	for _, cookie := range answer.cookies {
		if cookie.Name == "gavel_session" {
			return cookie
		}
	}
	t.Fatal("login did not set the session cookie")
	return nil
}

func TestServeAnswersHealthAndStopsWhenItsContextIsCancelled(t *testing.T) {
	env := configured(t)
	started := startServer(t, env)

	answer := get(t, env, "/healthz")
	assert.Equal(t, http.StatusOK, answer.status)
	assert.Equal(t, "ok", answer.body)

	require.NoError(t, started.shutDown(t))

	_, err := send(t, http.MethodGet, env.url+"/healthz", nil)
	assert.Error(t, err, "the port must be closed once the server stopped")
}

func TestServeSeedsTheFirstAdministratorWhoCanLogIn(t *testing.T) {
	env := configured(t)
	_, err := env.database.ExecContext(context.Background(), "TRUNCATE iam_tenants CASCADE")
	require.NoError(t, err)
	t.Setenv("GAVEL_ADMIN_PASSWORD", "first-admin-secret")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	wrong := login(t, env, "", bootstrap.DefaultAdminEmail, "not-the-password")
	right := login(t, env, "", bootstrap.DefaultAdminEmail, "first-admin-secret")

	assert.Equal(t, http.StatusUnauthorized, wrong.status)
	require.Equal(t, http.StatusOK, right.status, right.body)
	assert.NotNil(t, sessionOf(t, right))
	assert.Contains(t, right.body, bootstrap.DefaultAdminEmail)
}

func TestServeKeepsTheAdministratorThatAlreadyExists(t *testing.T) {
	env := configured(t)
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	answer := login(t, env, "", bootstrap.DefaultAdminEmail, servertest.SeedAdminPassword)

	assert.Equal(t, http.StatusOK, answer.status, answer.body)
}

func TestARouteOfTheApiNeedsASession(t *testing.T) {
	env := configured(t)
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	anonymous := get(t, env, "/api/v1/me")
	loggedIn := login(t, env, "", bootstrap.DefaultAdminEmail, servertest.SeedAdminPassword)
	withSession := get(t, env, "/api/v1/me", sessionOf(t, loggedIn))

	assert.Equal(t, http.StatusUnauthorized, anonymous.status)
	assert.Equal(t, http.StatusOK, withSession.status)
}

func TestAPathOfTheApiThatDoesNotExistIsNotFound(t *testing.T) {
	env := configured(t)
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	assert.Equal(t, http.StatusNotFound, get(t, env, "/api/v0/nothing").status)
}

func TestServeFailsWhenTheDatabaseIsNotReachable(t *testing.T) {
	configured(t)
	t.Setenv("GAVEL_DATABASE_URL", "postgres://gavel:s3cr3t-pass@127.0.0.1:1/gavel?sslmode=disable&connect_timeout=2")

	_, err := execute("serve")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GAVEL_DATABASE_URL")
	assert.NotContains(t, err.Error(), "s3cr3t-pass")
}

func TestADatabaseURLThatCannotBeReadIsNamedWithoutItsPassword(t *testing.T) {
	t.Setenv("GAVEL_DATABASE_URL", "postgres://gavel:s3cr3t-pass@bad host:5432/gavel")

	_, err := execute("migrate")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GAVEL_DATABASE_URL")
	assert.NotContains(t, err.Error(), "s3cr3t-pass")
}

func TestWhatTheServerDoesNotUnderstandIsAnError(t *testing.T) {
	for _, arguments := range [][]string{{"user", "nope"}, {"tenant", "nope"}, {"serve", "extra"}, {"migrate", "extra"}, {"nope"}} {
		t.Run(strings.Join(arguments, " "), func(t *testing.T) {
			_, err := execute(arguments...)

			require.Error(t, err)
		})
	}
}

func TestAGroupOfCommandsWithoutAWordPrintsItsHelp(t *testing.T) {
	output, err := execute("user")

	require.NoError(t, err)
	assert.Contains(t, output, "change-email")
}

func TestServeFailsWhenItCannotListenOnItsAddress(t *testing.T) {
	configured(t)
	t.Setenv("GAVEL_ADDR", "not-an-address")

	_, err := execute("serve")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GAVEL_ADDR")
}

func TestServeFailsNamingTheAddressWhenThePortIsInUse(t *testing.T) {
	env := configured(t)
	taken, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { require.NoError(t, taken.Close()) }()
	t.Setenv("GAVEL_ADDR", taken.Addr().String())
	require.NotEmpty(t, env.url)

	_, err = execute("serve")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GAVEL_ADDR")
}

func scratchDatabase(t *testing.T, env serverEnv, purpose string) *database.DB {
	t.Helper()
	ctx := context.Background()
	name := testkit.OwnDatabaseName(purpose)
	_, err := env.database.ExecContext(ctx, "CREATE DATABASE "+name)
	require.NoError(t, err)
	scratchDSN := strings.Replace(env.dsn, "/gaveltest?", "/"+name+"?", 1)
	scratch, err := database.Open(ctx, scratchDSN)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, scratch.Close())
		_, dropErr := env.database.ExecContext(context.Background(), "DROP DATABASE "+name)
		require.NoError(t, dropErr)
	})
	t.Setenv("GAVEL_DATABASE_URL", scratchDSN)
	return scratch
}

func migratedScratchDatabase(t *testing.T, env serverEnv, name string) *database.DB {
	t.Helper()
	scratch := scratchDatabase(t, env, name)
	_, err := execute("migrate")
	require.NoError(t, err)
	return scratch
}

func TestMigrateCreatesTheSchemaOfAnEmptyDatabaseAndCanRunAgain(t *testing.T) {
	env := configured(t)
	scratch := scratchDatabase(t, env, "test_serve_migrate")

	_, first := execute("migrate")
	_, second := execute("migrate")

	require.NoError(t, first)
	require.NoError(t, second)
	var tables int
	require.NoError(t, scratch.QueryRowContext(context.Background(),
		"SELECT count(*) FROM information_schema.tables WHERE table_name IN ('casefiles', 'iam_tenants', 'goose_db_version')").Scan(&tables))
	assert.Equal(t, 3, tables)
}

func TestACommandThatNeedsTheSchemaFailsWhenTheDatabaseCannotBeMigrated(t *testing.T) {
	env := configured(t)
	scratch := scratchDatabase(t, env, "test_serve_conflict")
	_, err := scratch.ExecContext(context.Background(), "CREATE TABLE casefiles (id integer)")
	require.NoError(t, err)

	for _, args := range [][]string{
		{"migrate"},
		{"serve"},
		{"tenant", "suspend", "--slug", "acme"},
	} {
		_, runErr := execute(args...)
		require.Error(t, runErr, strings.Join(args, " "))
	}
}

func TestServeFailsWhenItCannotTellWhetherTheDefaultTenantExists(t *testing.T) {
	env := configured(t)
	scratch := migratedScratchDatabase(t, env, "test_serve_no_tenants")
	_, err := scratch.ExecContext(context.Background(), "DROP TABLE iam_tenants CASCADE")
	require.NoError(t, err)

	_, runErr := execute("serve")

	require.ErrorContains(t, runErr, "iam_tenants")
}

func TestServeFailsWhenItCannotCheckTheDefaultAdministrator(t *testing.T) {
	env := configured(t)
	scratch := migratedScratchDatabase(t, env, "test_serve_no_users")
	require.NoError(t, provision(t, bootstrap.DefaultTenantSlug, "someone@default.test", "someone-secret-1"))
	_, err := scratch.ExecContext(context.Background(), "DROP TABLE iam_users CASCADE")
	require.NoError(t, err)

	_, runErr := execute("serve")

	require.ErrorContains(t, runErr, "seed the first administrator")
}

func TestServeFailsWhenTheDefaultTenantCannotBeProvisioned(t *testing.T) {
	env := configured(t)
	scratch := migratedScratchDatabase(t, env, "test_serve_no_provision")
	_, err := scratch.ExecContext(context.Background(), "DROP TABLE iam_users CASCADE")
	require.NoError(t, err)

	_, runErr := execute("serve")

	require.Error(t, runErr)
}

func TestServeRefusesAnAdministratorPasswordThatIsTooShort(t *testing.T) {
	env := configured(t)
	_, err := env.database.ExecContext(context.Background(), "TRUNCATE iam_users CASCADE")
	require.NoError(t, err)
	t.Setenv("GAVEL_ADMIN_PASSWORD", "short")

	_, runErr := execute("serve")

	require.Error(t, runErr)
}

func TestServeCleansTheSessionsThatExpired(t *testing.T) {
	env := configured(t)
	previous := cleanupInterval
	cleanupInterval = 20 * time.Millisecond
	t.Cleanup(func() { cleanupInterval = previous })
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	_, err := env.database.ExecContext(context.Background(), `INSERT INTO iam_sessions (id, token_hash, user_id, created_at, expires_at, password_set_at)
		SELECT gen_random_uuid(), 'expired-token', id, now() - interval '2 days', now() - interval '1 day', now() - interval '2 days' FROM iam_users LIMIT 1`)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		var sessions int
		queryErr := env.database.QueryRowContext(context.Background(), "SELECT count(*) FROM iam_sessions WHERE token_hash = 'expired-token'").Scan(&sessions)
		return queryErr == nil && sessions == 0
	}, waitFor, pollInterval)
}

func TestMigrateFailsWhenTheDatabaseIsNotReachable(t *testing.T) {
	configured(t)
	t.Setenv("GAVEL_DATABASE_URL", "postgres://gavel:gavel@127.0.0.1:1/gavel?sslmode=disable&connect_timeout=2")

	_, err := execute("migrate")

	require.Error(t, err)
}

func provision(t *testing.T, slug, email, password string) error {
	t.Helper()
	_, err := execute("tenant", "provision",
		"--slug", slug, "--display-name", "Display "+slug, "--admin-email", email, "--admin-password", password)
	return err
}

func TestAProvisionedTenantCanLogInASuspendedOneCannotAndAnActivatedOneCanAgain(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	provisioned := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	require.Equal(t, http.StatusOK, provisioned.status, provisioned.body)

	_, err := execute("tenant", "suspend", "--slug", "acme")
	require.NoError(t, err)
	suspended := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	assert.NotEqual(t, http.StatusOK, suspended.status)

	_, err = execute("tenant", "activate", "--slug", "acme")
	require.NoError(t, err)
	activated := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	assert.Equal(t, http.StatusOK, activated.status, activated.body)
}

func TestProvisioningNeedsADisplayName(t *testing.T) {
	configured(t)

	_, err := execute("tenant", "provision", "--slug", "blank", "--display-name", " ", "--admin-email", "owner@blank.test")

	require.Error(t, err)
}

func TestSuspendingASuspendedTenantOrActivatingAnActiveOneFails(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	_, activateActive := execute("tenant", "activate", "--slug", "acme")
	_, suspend := execute("tenant", "suspend", "--slug", "acme")
	_, suspendAgain := execute("tenant", "suspend", "--slug", "acme")

	require.Error(t, activateActive)
	require.NoError(t, suspend)
	require.Error(t, suspendAgain)
}

func TestProvisioningAnExistingSlugFails(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	require.Error(t, provision(t, "acme", "other@acme.test", "acme-secret-2"))
}

func TestProvisioningWithoutAPasswordGeneratesOne(t *testing.T) {
	configured(t)

	_, err := execute("tenant", "provision",
		"--slug", "generated", "--display-name", "Generated", "--admin-email", "owner@generated.test")

	require.NoError(t, err)
}

func TestTenantCommandsNeedTheirRequiredFlags(t *testing.T) {
	configured(t)
	for _, args := range [][]string{
		{"tenant", "provision", "--slug", "x"},
		{"tenant", "suspend"},
		{"tenant", "activate"},
	} {
		_, err := execute(args...)
		require.Error(t, err, fmt.Sprint(args))
	}
}

func TestSuspendingOrActivatingATenantThatDoesNotExistFails(t *testing.T) {
	configured(t)

	_, suspendErr := execute("tenant", "suspend", "--slug", "ghost")
	_, activateErr := execute("tenant", "activate", "--slug", "ghost")

	require.Error(t, suspendErr)
	require.Error(t, activateErr)
}

func TestTenantCommandsRejectAnInvalidSlug(t *testing.T) {
	configured(t)

	_, suspendErr := execute("tenant", "suspend", "--slug", "Not A Slug!")

	require.Error(t, suspendErr)
}

func TestTenantCommandsFailWhenTheDatabaseIsNotReachable(t *testing.T) {
	configured(t)
	t.Setenv("GAVEL_DATABASE_URL", "postgres://gavel:gavel@127.0.0.1:1/gavel?sslmode=disable&connect_timeout=2")

	require.Error(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	_, suspendErr := execute("tenant", "suspend", "--slug", "acme")
	_, activateErr := execute("tenant", "activate", "--slug", "acme")
	require.Error(t, suspendErr)
	require.Error(t, activateErr)
}

func TestServeAddsTheFirstAdministratorToATenantThatLostIt(t *testing.T) {
	env := configured(t)
	_, err := env.database.ExecContext(context.Background(), "TRUNCATE iam_users CASCADE")
	require.NoError(t, err)
	t.Setenv("GAVEL_ADMIN_PASSWORD", "restored-admin-secret")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	answer := login(t, env, "", bootstrap.DefaultAdminEmail, "restored-admin-secret")

	assert.Equal(t, http.StatusOK, answer.status, answer.body)
}

func TestServeGeneratesAnAdministratorPasswordWhenNoneIsConfigured(t *testing.T) {
	env := configured(t)
	_, err := env.database.ExecContext(context.Background(), "TRUNCATE iam_tenants CASCADE")
	require.NoError(t, err)
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	guessed := login(t, env, "", bootstrap.DefaultAdminEmail, servertest.SeedAdminPassword)

	assert.Equal(t, http.StatusUnauthorized, guessed.status)
}

func TestSettingAPasswordLetsThePersonInWithItAndNotWithTheOldOne(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	_, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")
	require.NoError(t, err)

	old := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	assert.Equal(t, http.StatusUnauthorized, old.status, old.body)
	fresh := login(t, env, "acme", "owner@acme.test", "temporary-pass-9")
	assert.Equal(t, http.StatusOK, fresh.status, fresh.body)
	assert.Contains(t, fresh.body, `"must_change_password":true`)
}

func TestSettingAPasswordWithoutOneGeneratesIt(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	_, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test")

	require.NoError(t, err)
}

func TestSettingAPasswordForSomeoneWhoIsNotAMemberFails(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	_, err := execute("user", "set-password", "--tenant", "acme", "--email", "nobody@acme.test", "--password", "temporary-pass-9")

	require.Error(t, err)
}

func TestACommandRefusedBySomethingTrueSaysTheReasonAndNotThePathInsideTheProgram(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	_, unknownMember := execute("user", "set-password", "--tenant", "acme", "--email", "nobody@acme.test", "--password", "temporary-pass-9")
	_, unknownTenant := execute("tenant", "suspend", "--slug", "ghost")

	require.EqualError(t, unknownMember, "member not found")
	require.Error(t, unknownTenant)
	assert.NotContains(t, unknownTenant.Error(), ": find ")
	assert.NotContains(t, unknownTenant.Error(), "tenant repo")
}

func TestSettingAPasswordThatBreaksTheRuleFails(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	_, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "short")

	require.Error(t, err)
}

func personWithAToken(t *testing.T, env serverEnv) string {
	t.Helper()
	first := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	require.Equal(t, http.StatusOK, first.status, first.body)
	changed, err := send(t, http.MethodPost, env.url+"/api/v1/me/password",
		[]byte(`{"current_password":"acme-secret-1","new_password":"acme-secret-2"}`), sessionOf(t, first))
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, changed.status, changed.body)
	second := login(t, env, "acme", "owner@acme.test", "acme-secret-2")
	require.Equal(t, http.StatusOK, second.status, second.body)
	created, err := send(t, http.MethodPost, env.url+"/api/v1/me/tokens",
		[]byte(`{"name":"ci-bot","scopes":["read"],"expires_in_days":30}`), sessionOf(t, second))
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, created.status, created.body)
	var issued struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal([]byte(created.body), &issued))
	require.NotEmpty(t, issued.Token)
	return issued.Token
}

func statusWithToken(t *testing.T, env serverEnv, token string) int {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, env.url+"/api/v1/me", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	return response.StatusCode
}

func changeThePasswordFromTheTemporaryOne(t *testing.T, env serverEnv, temporary string) {
	t.Helper()
	opened := login(t, env, "acme", "owner@acme.test", temporary)
	require.Equal(t, http.StatusOK, opened.status, opened.body)
	changed, err := send(t, http.MethodPost, env.url+"/api/v1/me/password",
		[]byte(`{"current_password":"`+temporary+`","new_password":"acme-secret-3"}`), sessionOf(t, opened))
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, changed.status, changed.body)
}

func TestSettingAPasswordSaysThatTheTokensAreOnHoldUntilItIsChanged(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	personWithAToken(t, env)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")

	require.NoError(t, err)
	assert.Contains(t, output, "ci-bot")
	assert.Contains(t, output, "read")
	assert.Contains(t, output, "ends ")
	assert.Contains(t, output, "1 token is on hold")
	assert.Contains(t, output, "work again once the password is changed")
	assert.NotContains(t, output, "still works")
	assert.Contains(t, output, "--revoke-tokens")
}

func TestSettingAPasswordWithRevokeTokensRevokesThemAndSaysHowMany(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	personWithAToken(t, env)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test",
		"--password", "temporary-pass-9", "--revoke-tokens")

	require.NoError(t, err)
	assert.Contains(t, output, "revoked 1 token")
	again, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-8")
	require.NoError(t, err)
	assert.Contains(t, again, "no token on hold or working")
}

func TestSettingAPasswordWithRevokeTokensRevokesThemOfADeactivatedPerson(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	personWithAToken(t, env)
	_, err := env.database.ExecContext(context.Background(), `UPDATE iam_users SET is_active = false`)
	require.NoError(t, err)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test",
		"--password", "temporary-pass-9", "--revoke-tokens")

	require.NoError(t, err)
	assert.Contains(t, output, "revoked 1 token")
	var revoked int
	require.NoError(t, env.database.QueryRowContext(context.Background(), `SELECT count(*) FROM iam_api_tokens WHERE is_revoked`).Scan(&revoked))
	assert.Equal(t, 1, revoked)
}

func TestSettingAPasswordWithRevokeTokensRevokesThemOfASuspendedOrganization(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	personWithAToken(t, env)
	_, err := execute("tenant", "suspend", "--slug", "acme")
	require.NoError(t, err)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test",
		"--password", "temporary-pass-9", "--revoke-tokens")

	require.NoError(t, err)
	assert.Contains(t, output, "revoked 1 token")
	var revoked int
	require.NoError(t, env.database.QueryRowContext(context.Background(), `SELECT count(*) FROM iam_api_tokens WHERE is_revoked`).Scan(&revoked))
	assert.Equal(t, 1, revoked)
}

func TestSettingAPasswordSaysWhatTheTokensOfADeactivatedPersonWaitForAndTheyWorkThen(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	token := personWithAToken(t, env)
	_, err := env.database.ExecContext(context.Background(), `UPDATE iam_users SET is_active = false`)
	require.NoError(t, err)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")

	require.NoError(t, err)
	assert.Contains(t, output, "ci-bot")
	assert.Contains(t, output, "1 token is refused while the person or the organization is not active")
	assert.Contains(t, output, "they will work again when the person is active and the password has been changed")
	assert.NotContains(t, output, "the organization is active")
	assert.Contains(t, output, "--revoke-tokens")
	assert.Equal(t, http.StatusUnauthorized, statusWithToken(t, env, token))
	_, err = env.database.ExecContext(context.Background(), `UPDATE iam_users SET is_active = true`)
	require.NoError(t, err)
	changeThePasswordFromTheTemporaryOne(t, env, "temporary-pass-9")
	assert.Equal(t, http.StatusOK, statusWithToken(t, env, token))
}

func TestSettingAPasswordSaysWhatTheTokensOfASuspendedOrganizationWaitForAndTheyWorkThen(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	token := personWithAToken(t, env)
	_, err := execute("tenant", "suspend", "--slug", "acme")
	require.NoError(t, err)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")

	require.NoError(t, err)
	assert.Contains(t, output, "they will work again when the organization is active and the password has been changed")
	assert.NotContains(t, output, "the person is active")
	assert.Equal(t, http.StatusUnauthorized, statusWithToken(t, env, token))
	_, err = execute("tenant", "activate", "--slug", "acme")
	require.NoError(t, err)
	changeThePasswordFromTheTemporaryOne(t, env, "temporary-pass-9")
	assert.Equal(t, http.StatusOK, statusWithToken(t, env, token))
}

func TestSettingAPasswordForSomeoneWithoutTokensSaysSo(t *testing.T) {
	configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")

	require.NoError(t, err)
	assert.Contains(t, output, "no token on hold or working")
}

func TestSettingAPasswordPrintsTheNameOfATokenQuotedSoItCannotMoveTheCursor(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	personWithAToken(t, env)
	_, err := env.database.ExecContext(context.Background(), `UPDATE iam_api_tokens SET name = $1`, "ci\u202ebot")
	require.NoError(t, err)

	output, err := execute("user", "set-password", "--tenant", "acme", "--email", "owner@acme.test", "--password", "temporary-pass-9")

	require.NoError(t, err)
	assert.NotContains(t, output, "\u202e")
	assert.Contains(t, output, `"ci\u202ebot"`)
}

func TestServeDoesNotAddAnAdministratorToATenantThatAlreadyHasPeople(t *testing.T) {
	env := configured(t)
	_, err := env.database.ExecContext(context.Background(), "TRUNCATE iam_tenants CASCADE")
	require.NoError(t, err)
	require.NoError(t, provision(t, bootstrap.DefaultTenantSlug, "someone@default.test", "someone-secret-1"))
	t.Setenv("GAVEL_ADMIN_PASSWORD", "surprise-admin-secret")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	surprise := login(t, env, "", bootstrap.DefaultAdminEmail, "surprise-admin-secret")
	owner := login(t, env, "", "someone@default.test", "someone-secret-1")

	assert.Equal(t, http.StatusUnauthorized, surprise.status, "no administrator nobody asked for")
	assert.Equal(t, http.StatusOK, owner.status, owner.body)
}

func emptyOrganization(t *testing.T, env serverEnv) {
	t.Helper()
	_, err := env.database.ExecContext(context.Background(), "TRUNCATE iam_tenants CASCADE")
	require.NoError(t, err)
}

func defaultAdminWithoutCredential(t *testing.T, env serverEnv, role string) {
	t.Helper()
	emptyOrganization(t, env)
	require.NoError(t, provision(t, bootstrap.DefaultTenantSlug, bootstrap.DefaultAdminEmail, "original-secret-1"))
	_, err := env.database.ExecContext(context.Background(), "DELETE FROM authentication_password_credentials")
	require.NoError(t, err)
	_, err = env.database.ExecContext(context.Background(), "UPDATE iam_users SET is_active = false, pending = true, role = '"+role+"'")
	require.NoError(t, err)
}

func TestServeCompletesTheDefaultAdministratorLeftWithoutAPassword(t *testing.T) {
	env := configured(t)
	defaultAdminWithoutCredential(t, env, "admin")
	t.Setenv("GAVEL_ADMIN_PASSWORD", "completed-secret-1")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	answer := login(t, env, "", bootstrap.DefaultAdminEmail, "completed-secret-1")

	assert.Equal(t, http.StatusOK, answer.status, answer.body)
}

func TestServeLeavesTheDefaultAdministratorWhoHasAPasswordAsItIs(t *testing.T) {
	env := configured(t)
	emptyOrganization(t, env)
	require.NoError(t, provision(t, bootstrap.DefaultTenantSlug, bootstrap.DefaultAdminEmail, "original-secret-1"))
	t.Setenv("GAVEL_ADMIN_PASSWORD", "other-secret-1")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	original := login(t, env, "", bootstrap.DefaultAdminEmail, "original-secret-1")
	replaced := login(t, env, "", bootstrap.DefaultAdminEmail, "other-secret-1")

	assert.Equal(t, http.StatusOK, original.status, original.body)
	assert.Equal(t, http.StatusUnauthorized, replaced.status)
}

func TestServeDoesNotMakeAnAdministratorOfADefaultMemberWhoIsNotOne(t *testing.T) {
	env := configured(t)
	defaultAdminWithoutCredential(t, env, "viewer")
	t.Setenv("GAVEL_ADMIN_PASSWORD", "completed-secret-1")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	answer := login(t, env, "", bootstrap.DefaultAdminEmail, "completed-secret-1")

	assert.Equal(t, http.StatusUnauthorized, answer.status)
	var credentials int
	require.NoError(t, env.database.QueryRowContext(context.Background(), "SELECT count(*) FROM authentication_password_credentials").Scan(&credentials))
	assert.Zero(t, credentials)
}

func withStoredEmail(t *testing.T, env serverEnv, from, stored string) {
	t.Helper()
	_, err := env.database.ExecContext(context.Background(), "UPDATE iam_users SET email = $1 WHERE email = $2", stored, from)
	require.NoError(t, err)
}

func TestChangingAnEmailLetsThePersonInWithTheNewOneAndKeepsTheirSessions(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	opened := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	require.Equal(t, http.StatusOK, opened.status, opened.body)

	_, err := execute("user", "change-email", "--tenant", "acme", "--email", "owner@acme.test", "--new-email", "boss@acme.test")

	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, login(t, env, "acme", "owner@acme.test", "acme-secret-1").status)
	fresh := login(t, env, "acme", "boss@acme.test", "acme-secret-1")
	assert.Equal(t, http.StatusOK, fresh.status, fresh.body)
	kept := get(t, env, "/api/v1/me", sessionOf(t, opened))
	assert.Equal(t, http.StatusOK, kept.status, kept.body)
	assert.Contains(t, kept.body, "boss@acme.test")
}

func TestChangingAnEmailWorksOnOneStoredBeforeTheRuleOfTheContract(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	withStoredEmail(t, env, "owner@acme.test", "owner@acme.test,")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	assert.Equal(t, http.StatusBadRequest, login(t, env, "acme", "owner@acme.test,", "acme-secret-1").status, "it could never enter as it was")

	_, err := execute("user", "change-email", "--tenant", "acme", "--email", "owner@acme.test,", "--new-email", "owner@acme.test")

	require.NoError(t, err)
	entered := login(t, env, "acme", "owner@acme.test", "acme-secret-1")
	assert.Equal(t, http.StatusOK, entered.status, entered.body)
}

func TestChangingAnEmailRefusesWhatCannotBeDone(t *testing.T) {
	env := configured(t)
	require.NoError(t, provision(t, "acme", "owner@acme.test", "acme-secret-1"))
	_, err := env.database.ExecContext(context.Background(),
		`INSERT INTO iam_users (id, tenant_id, email, display_name, role, is_active, created_at, active_since)
		 SELECT gen_random_uuid(), tenant_id, 'other@acme.test', 'Other', 'viewer', true, now(), now() FROM iam_users WHERE email = 'owner@acme.test'`)
	require.NoError(t, err)
	cases := []struct {
		name string
		args []string
	}{
		{"an address that is taken", []string{"--email", "owner@acme.test", "--new-email", "other@acme.test"}},
		{"an address the server would refuse", []string{"--email", "owner@acme.test", "--new-email", "boss@acme..test"}},
		{"nobody with that email", []string{"--email", "nobody@acme.test", "--new-email", "boss@acme.test"}},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			_, err := execute(append([]string{"user", "change-email", "--tenant", "acme"}, each.args...)...)

			require.Error(t, err)
		})
	}
	_, err = execute("user", "change-email", "--tenant", "elsewhere", "--email", "owner@acme.test", "--new-email", "boss@acme.test")
	require.Error(t, err)
}

func TestChangingAnEmailNeedsItsRequiredFlags(t *testing.T) {
	configured(t)

	_, err := execute("user", "change-email", "--tenant", "acme", "--email", "owner@acme.test")

	require.Error(t, err)
}

func TestProvisioningOverAnAdministratorWithOtherNamesSaysSoInsteadOfProvisioning(t *testing.T) {
	env := configured(t)
	defaultAdminWithoutCredential(t, env, "admin")
	_, err := env.database.ExecContext(context.Background(), "UPDATE iam_users SET display_name = 'Somebody Else'")
	require.NoError(t, err)

	provisionErr := provision(t, bootstrap.DefaultTenantSlug, bootstrap.DefaultAdminEmail, "completed-secret-1")

	require.Error(t, provisionErr)
	assert.Contains(t, provisionErr.Error(), "exists without a password")
	assert.Contains(t, provisionErr.Error(), "Somebody Else")
}

func TestProvisioningOverAnAdministratorWithTheSameNamesCompletesIt(t *testing.T) {
	env := configured(t)
	defaultAdminWithoutCredential(t, env, "admin")
	_, err := env.database.ExecContext(context.Background(), "UPDATE iam_tenants SET display_name = 'Display "+bootstrap.DefaultTenantSlug+"'")
	require.NoError(t, err)

	require.NoError(t, provision(t, bootstrap.DefaultTenantSlug, bootstrap.DefaultAdminEmail, "completed-secret-1"))

	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()
	answer := login(t, env, "", bootstrap.DefaultAdminEmail, "completed-secret-1")
	assert.Equal(t, http.StatusOK, answer.status, answer.body)
}

func TestServeCompletesTheDefaultAdministratorWhoHasOtherNamesInsteadOfRefusingToStart(t *testing.T) {
	env := configured(t)
	defaultAdminWithoutCredential(t, env, "admin")
	_, err := env.database.ExecContext(context.Background(), "UPDATE iam_users SET display_name = 'Somebody Else'")
	require.NoError(t, err)
	t.Setenv("GAVEL_ADMIN_PASSWORD", "completed-secret-1")
	started := startServer(t, env)
	defer func() { require.NoError(t, started.shutDown(t)) }()

	answer := login(t, env, "", bootstrap.DefaultAdminEmail, "completed-secret-1")

	assert.Equal(t, http.StatusOK, answer.status, answer.body)
}

func TestProvisioningOverAnOrganizationWithAnotherDisplayNameSaysTheStoredOneInsteadOfIgnoringIt(t *testing.T) {
	env := configured(t)
	defaultAdminWithoutCredential(t, env, "admin")
	_, err := env.database.ExecContext(context.Background(), "UPDATE iam_tenants SET display_name = 'Stored Name Ltd'")
	require.NoError(t, err)

	provisionErr := provision(t, bootstrap.DefaultTenantSlug, bootstrap.DefaultAdminEmail, "completed-secret-1")

	require.Error(t, provisionErr)
	assert.Contains(t, provisionErr.Error(), "Stored Name Ltd")
}

func TestAWrongSettingPrintsTheErrorNotTheUsage(t *testing.T) {
	configured(t)
	t.Setenv("GAVEL_SESSION_TTL_HOURS", "0")
	for _, name := range []string{"serve", "migrate"} {
		t.Run(name, func(t *testing.T) {
			output, err := execute(name)

			require.Error(t, err)
			assert.NotContains(t, output, "Usage:")
			assert.Contains(t, output, "GAVEL_SESSION_TTL_HOURS")
		})
	}
}

func TestAnArgumentTheCommandDoesNotTakeStillPrintsTheUsage(t *testing.T) {
	output, err := execute("serve", "extra")

	require.Error(t, err)
	assert.Contains(t, output, "Usage:")
}
