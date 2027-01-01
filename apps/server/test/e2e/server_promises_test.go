//go:build e2e

package e2e_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
)

const (
	srvFirstPassword = "srv-first-pass-1!"
	srvOtherPassword = "srv-other-pass-2!"
	srvLimit         = 60 * time.Second
)

var srvGeneratedPassword = regexp.MustCompile(`admin_password=(\S+)`)

type srvProc struct {
	cmd    *exec.Cmd
	log    *lockedBuffer
	exited chan struct{}
	addr   string
	url    string
}

func (p *srvProc) code() int {
	return p.cmd.ProcessState.ExitCode()
}

func srvEnv(dsn, addr string, extra ...string) []string {
	env := []string{
		"GAVEL_DATABASE_URL=" + dsn,
		"GAVEL_SECURE_COOKIES=false",
		"HOME=" + os.Getenv("HOME"),
		"PATH=" + os.Getenv("PATH"),
	}
	if addr != "" {
		env = append(env, "GAVEL_ADDR="+addr)
	}
	return append(env, extra...)
}

func srvLaunch(t *testing.T, dir string, env []string, args ...string) *srvProc {
	t.Helper()
	cmd := exec.Command(serverBinary(t), args...)
	cmd.Dir = dir
	cmd.Env = env
	logs := &lockedBuffer{}
	cmd.Stdout = logs
	cmd.Stderr = logs
	require.NoError(t, cmd.Start())
	proc := &srvProc{cmd: cmd, log: logs, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(proc.exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-proc.exited
	})
	return proc
}

func srvAwait(t *testing.T, p *srvProc, limit time.Duration) int {
	t.Helper()
	select {
	case <-p.exited:
		return p.code()
	case <-time.After(limit):
		t.Fatalf("the program did not end within %s; log:\n%s", limit, p.log.String())
		return -1
	}
}

func srvRun(t *testing.T, env []string, args ...string) (int, string) {
	t.Helper()
	proc := srvLaunch(t, "", env, args...)
	code := srvAwait(t, proc, srvLimit)
	return code, proc.log.String()
}

func srvServeAt(t *testing.T, dsn, addr string, extra ...string) *srvProc {
	t.Helper()
	proc := srvLaunch(t, "", srvEnv(dsn, addr, extra...), "serve")
	proc.addr = addr
	proc.url = "http://" + addr
	srvAwaitHealthy(t, proc)
	return proc
}

func srvAwaitHealthy(t *testing.T, proc *srvProc) {
	t.Helper()
	deadline := time.Now().Add(srvLimit)
	for time.Now().Before(deadline) {
		select {
		case <-proc.exited:
			t.Fatalf("the server ended with %d before it answered; log:\n%s", proc.code(), proc.log.String())
		default:
		}
		resp, err := http.Get(proc.url + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		select {
		case <-proc.exited:
		case <-time.After(50 * time.Millisecond):
		}
	}
	t.Fatalf("the server did not answer within %s; log:\n%s", srvLimit, proc.log.String())
}

func srvServe(t *testing.T, dsn string, extra ...string) *srvProc {
	t.Helper()
	return srvServeAt(t, dsn, fmt.Sprintf("127.0.0.1:%d", freePort(t)), extra...)
}

func srvStop(t *testing.T, p *srvProc) int {
	t.Helper()
	require.NoError(t, p.cmd.Process.Signal(syscall.SIGTERM))
	return srvAwait(t, p, srvLimit)
}

func srvReaches(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func srvSignIn(t *testing.T, base, email, password string) (int, *http.Cookie) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	require.NoError(t, err)
	resp, err := http.Post(base+"/api/v1/sessions", "application/json", strings.NewReader(string(body)))
	require.NoError(t, err)
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gavel_session" {
			return resp.StatusCode, cookie
		}
	}
	return resp.StatusCode, nil
}

func srvMustChange(t *testing.T, base string, cookie *http.Cookie) bool {
	t.Helper()
	status, body := sendJSON(t, http.MethodGet, base+"/api/v1/me", "", cookie, "")
	require.Equal(t, http.StatusOK, status, string(body))
	var me struct {
		MustChange bool `json:"must_change_password"`
	}
	require.NoError(t, json.Unmarshal(body, &me))
	return me.MustChange
}

func srvGenerated(t *testing.T, logs string) string {
	t.Helper()
	found := srvGeneratedPassword.FindStringSubmatch(logs)
	require.NotNil(t, found, "the log has a line with admin_password=:\n%s", logs)
	return strings.Trim(found[1], `"`)
}

func srvLinesWith(logs, text string) int {
	count := 0
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, text) {
			count++
		}
	}
	return count
}

func srvCount(t *testing.T, db *database.DB, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, db.QueryRowContext(context.Background(), query, args...).Scan(&n))
	return n
}

func srvTables(t *testing.T, db *database.DB) int {
	t.Helper()
	return srvCount(t, db, "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'")
}

func srvRows(t *testing.T, db *database.DB, table string) string {
	t.Helper()
	var rows string
	require.NoError(t, db.QueryRowContext(context.Background(),
		"SELECT coalesce(string_agg(r::text, E'\\n' ORDER BY r::text), '') FROM "+table+" r").Scan(&rows))
	return rows
}

func srvDatabaseName(t *testing.T, dsn string) string {
	t.Helper()
	parsed, err := url.Parse(dsn)
	require.NoError(t, err)
	return strings.TrimPrefix(parsed.Path, "/")
}

func srvMaintenance(t *testing.T) *database.DB {
	t.Helper()
	admin, err := database.Open(context.Background(), testkit.TestDSN(t))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })
	return admin
}

func srvHeaderOf(t *testing.T, method, target string) (int, http.Header) {
	t.Helper()
	req, err := http.NewRequest(method, target, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header
}

func srvPerson(t *testing.T, base string, admin *http.Cookie, email string) {
	t.Helper()
	status, body := sendJSON(t, http.MethodPost, base+"/api/v1/admin/users",
		fmt.Sprintf(`{"email":%q,"display_name":"Srv","password":%q,"role":"maintainer"}`, email, srvOtherPassword), admin, "")
	require.Equal(t, http.StatusCreated, status, string(body))
}

func srvEmails(t *testing.T, base string, admin *http.Cookie) []string {
	t.Helper()
	var listed struct {
		Items []struct {
			Email string `json:"email"`
		} `json:"items"`
	}
	answerOf(t, base+"/api/v1/admin/users", admin, "", &listed)
	emails := make([]string, 0, len(listed.Items))
	for _, item := range listed.Items {
		emails = append(emails, item.Email)
	}
	return emails
}

func srvSettledAdmin(t *testing.T, base string) *http.Cookie {
	t.Helper()
	return settledSession(t, base, adminEmail, srvFirstPassword)
}

func srvBigEvidence(size int) string {
	return strings.Replace(findingsEvidence("big"), `"message":"m"`, `"message":"`+strings.Repeat("a", size)+`"`, 1)
}

func srvOversized(size int) string {
	return `{"email":"` + strings.Repeat("a", size) + `"}`
}

func TestServer_ServerPromises(t *testing.T) {
	const mebibyte = 1 << 20

	t.Run("server-01 and server-15", func(t *testing.T) {
		dsn, db := ownDatabase(t, "srv01")
		require.Zero(t, srvTables(t, db), "the database is empty before the first start")
		proc := srvServe(t, dsn)
		assert.Positive(t, srvTables(t, db), "serve alone created the schema")

		generated := srvGenerated(t, proc.log.String())
		status, _ := srvSignIn(t, proc.url, adminEmail, generated)
		require.Equal(t, http.StatusOK, status, "the generated password does sign in")
		for _, written := range []string{"changeme", "admin", "password", "gavel"} {
			status, cookie := srvSignIn(t, proc.url, adminEmail, written)
			assert.Equal(t, http.StatusUnauthorized, status, written)
			assert.Nil(t, cookie, written)
		}
		status, cookie := srvSignIn(t, proc.url, adminEmail, "")
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Nil(t, cookie)
	})

	t.Run("server-02", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv02")
		proc := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		status, cookie := srvSignIn(t, proc.url, adminEmail, srvFirstPassword)
		require.Equal(t, http.StatusOK, status)
		assert.True(t, srvMustChange(t, proc.url, cookie))
		status, body := sendJSON(t, http.MethodGet, proc.url+"/api/v1/projects", "", cookie, "")
		assert.Equal(t, http.StatusForbidden, status, string(body))

		settled := srvSettledAdmin(t, proc.url)
		status, body = sendJSON(t, http.MethodGet, proc.url+"/api/v1/projects", "", settled, "")
		assert.Equal(t, http.StatusOK, status, "after the change the same request is answered: %s", body)
	})

	t.Run("server-03", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv03")
		first := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		srvSettledAdmin(t, first.url)
		status, _ := srvSignIn(t, first.url, adminEmail, newPassword)
		require.Equal(t, http.StatusOK, status, "the changed password enters before the restart")
		require.Zero(t, srvStop(t, first))

		second := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvOtherPassword)
		status, _ = srvSignIn(t, second.url, adminEmail, srvOtherPassword)
		assert.Equal(t, http.StatusUnauthorized, status)
		status, _ = srvSignIn(t, second.url, adminEmail, srvFirstPassword)
		assert.Equal(t, http.StatusUnauthorized, status)
		status, _ = srvSignIn(t, second.url, adminEmail, newPassword)
		assert.Equal(t, http.StatusOK, status)
	})

	t.Run("server-04", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv04")
		first := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		admin := srvSettledAdmin(t, first.url)
		srvPerson(t, first.url, admin, "colleague@srv.test")
		require.Equal(t, []string{adminEmail, "colleague@srv.test"}, srvEmails(t, first.url, admin))
		require.Zero(t, srvStop(t, first))

		code, output := srvRun(t, srvEnv(dsn, ""), "user", "change-email", "--tenant", "default", "--email", adminEmail, "--new-email", "boss@srv.test")
		require.Zero(t, code, output)

		second := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		status, boss := srvSignIn(t, second.url, "boss@srv.test", newPassword)
		require.Equal(t, http.StatusOK, status)
		assert.Equal(t, []string{"boss@srv.test", "colleague@srv.test"}, srvEmails(t, second.url, boss))
		status, _ = srvSignIn(t, second.url, adminEmail, srvFirstPassword)
		assert.Equal(t, http.StatusUnauthorized, status)
	})

	t.Run("server-05 and server-19", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv05")
		addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		code, output := srvRun(t, srvEnv(dsn, addr, "GAVEL_SESSION_TTL_HOURS=abc"), "serve")
		assert.Equal(t, 1, code)
		assert.False(t, srvReaches(addr))
		assert.Contains(t, output, "GAVEL_SESSION_TTL_HOURS")
		assert.Contains(t, output, "abc")
	})

	t.Run("server-06", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv06")
		addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		code, output := srvRun(t, srvEnv(dsn, addr, "GAVEL_SECURE_COOKIES=yes"), "serve")
		assert.Equal(t, 1, code)
		assert.False(t, srvReaches(addr))
		assert.Contains(t, output, "GAVEL_SECURE_COOKIES")
		assert.Contains(t, output, "yes")

		proc := srvServe(t, dsn, "GAVEL_SECURE_COOKIES=true")
		assert.True(t, srvReaches(proc.addr), "true is accepted")
	})

	t.Run("server-07", func(t *testing.T) {
		admin := srvMaintenance(t)
		role := testkit.OwnDatabaseName("srvrole")
		_, err := admin.ExecContext(context.Background(), "CREATE ROLE "+role+" LOGIN PASSWORD 'limited'")
		require.NoError(t, err)
		t.Cleanup(func() {
			_, dropErr := admin.ExecContext(context.Background(), "DROP ROLE "+role)
			require.NoError(t, dropErr)
		})
		dsn, db := ownDatabase(t, "srv07")
		parsed, err := url.Parse(dsn)
		require.NoError(t, err)
		parsed.User = url.UserPassword(role, "limited")
		limited := parsed.String()
		addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))

		code, output := srvRun(t, srvEnv(limited, addr), "serve")
		assert.Equal(t, 1, code, output)
		assert.False(t, srvReaches(addr))
		assert.Contains(t, output, "permission denied")
		assert.Zero(t, srvTables(t, db), "nothing was created")

		proc := srvServe(t, dsn)
		assert.True(t, srvReaches(proc.addr), "the owner of the database starts the same server")
	})

	t.Run("server-08", func(t *testing.T) {
		dsn, db := ownDatabase(t, "srv08")
		first := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		admin := srvSettledAdmin(t, first.url)
		srvPerson(t, first.url, admin, "colleague@srv.test")
		project := createProject(t, first.url, admin, "srv-kept")
		ingest := sender{api: first.url + "/api/v1", token: createToken(t, first.url, admin, `["ingest"]`)}
		_, err := ingest.run(project.ID, "srv-commit", "", findingsEvidence("srv-a", "srv-b"))
		require.NoError(t, err)

		tables := []string{"iam_tenants", "iam_users", "authentication_password_credentials", "projects", "casefiles", "evidences", "findings", "project_baselines"}
		before := map[string]string{}
		for _, table := range tables {
			before[table] = srvRows(t, db, table)
			require.NotEmpty(t, before[table], table)
		}
		listings := []string{"/projects", "/admin/users", "/projects/srv-kept/casefiles"}
		answers := func(cookie *http.Cookie, base string) []string {
			var all []string
			for _, path := range listings {
				status, body := sendJSON(t, http.MethodGet, base+"/api/v1"+path, "", cookie, "")
				require.Equal(t, http.StatusOK, status, path)
				all = append(all, string(body))
			}
			return all
		}
		answersBefore := answers(admin, first.url)
		require.Zero(t, srvStop(t, first))

		for range 2 {
			code, output := srvRun(t, srvEnv(dsn, ""), "migrate")
			require.Zero(t, code, output)
		}
		second := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvOtherPassword)
		for _, table := range tables {
			assert.Equal(t, before[table], srvRows(t, db, table), table)
		}
		status, again := srvSignIn(t, second.url, adminEmail, newPassword)
		require.Equal(t, http.StatusOK, status)
		assert.Equal(t, answersBefore, answers(again, second.url))
	})

	t.Run("server-09", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv09")
		maintenance := srvMaintenance(t)
		name := srvDatabaseName(t, dsn)
		proc := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		admin := srvSettledAdmin(t, proc.url)
		status, body := sendJSON(t, http.MethodGet, proc.url+"/api/v1/projects", "", admin, "")
		require.Equal(t, http.StatusOK, status, string(body))

		ctx := context.Background()
		_, err := maintenance.ExecContext(ctx, "ALTER DATABASE "+name+" WITH ALLOW_CONNECTIONS false")
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = maintenance.ExecContext(ctx, "ALTER DATABASE "+name+" WITH ALLOW_CONNECTIONS true")
		})
		_, err = maintenance.ExecContext(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", name)
		require.NoError(t, err)

		status, body = sendJSON(t, http.MethodGet, proc.url+"/api/v1/projects", "", admin, "")
		require.Equal(t, http.StatusInternalServerError, status, string(body))
		reference := regexp.MustCompile(`reference ([0-9a-f-]{8,})`).FindStringSubmatch(string(body))
		require.NotNil(t, reference, "the answer has a reference: %s", body)
		lowered := strings.ToLower(string(body))
		for _, word := range []string{"database", "postgres", "sql", "connection", "pq:", "pgx", "dial", name} {
			assert.NotContains(t, lowered, word)
		}
		assert.Eventually(t, func() bool { return strings.Contains(proc.log.String(), reference[1]) },
			10*time.Second, 20*time.Millisecond, "the log has the same reference")
	})

	t.Run("server-10 and server-11", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv10")
		const chosen = "secret-word-1"
		first := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+chosen)
		status, cookie := srvSignIn(t, first.url, adminEmail, chosen)
		require.Equal(t, http.StatusOK, status, "the chosen password enters")
		assert.True(t, srvMustChange(t, first.url, cookie))
		status, _ = srvSignIn(t, first.url, adminEmail, "not-"+chosen)
		assert.Equal(t, http.StatusUnauthorized, status)
		require.Zero(t, srvStop(t, first))
		second := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+chosen)

		require.NotEmpty(t, first.log.String())
		assert.NotContains(t, first.log.String(), chosen)
		assert.NotContains(t, second.log.String(), chosen)
	})

	t.Run("server-12 and server-13", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv12")
		first := srvServe(t, dsn)
		assert.Equal(t, 1, srvLinesWith(first.log.String(), "admin_password="))
		generated := srvGenerated(t, first.log.String())
		status, _ := srvSignIn(t, first.url, adminEmail, generated)
		require.Equal(t, http.StatusOK, status)
		require.Zero(t, srvStop(t, first))

		second := srvServe(t, dsn)
		assert.Zero(t, srvLinesWith(second.log.String(), "admin_password="))
		status, _ = srvSignIn(t, second.url, adminEmail, generated)
		assert.Equal(t, http.StatusOK, status)
	})

	t.Run("server-14", func(t *testing.T) {
		dsn, db := ownDatabase(t, "srv14")
		code, output := srvRun(t, srvEnv(dsn, ""), "migrate")
		require.Zero(t, code, output)
		ctx := context.Background()
		_, err := db.ExecContext(ctx, "CREATE FUNCTION srv_refuse() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'srv refuses'; END $$ LANGUAGE plpgsql")
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, "CREATE TRIGGER srv_refuse BEFORE INSERT ON authentication_password_credentials FOR EACH ROW EXECUTE FUNCTION srv_refuse()")
		require.NoError(t, err)

		addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		code, output = srvRun(t, srvEnv(dsn, addr), "serve")
		require.Equal(t, 1, code, output)
		require.Equal(t, 1, srvCount(t, db, "SELECT count(*) FROM iam_users WHERE email = $1", adminEmail), "the administrator exists")
		require.Zero(t, srvCount(t, db, "SELECT count(*) FROM authentication_password_credentials"), "and has no password")

		_, err = db.ExecContext(ctx, "DROP TRIGGER srv_refuse ON authentication_password_credentials")
		require.NoError(t, err)
		proc := srvServe(t, dsn)
		generated := srvGenerated(t, proc.log.String())
		status, _ := srvSignIn(t, proc.url, adminEmail, generated)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, 1, srvCount(t, db, "SELECT count(*) FROM iam_users"))
		assert.Equal(t, 1, srvCount(t, db, "SELECT count(*) FROM authentication_password_credentials"))
	})

	t.Run("server-16 and server-17", func(t *testing.T) {
		dsn, db := ownDatabase(t, "srv16")
		addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		require.Zero(t, srvTables(t, db))
		code, output := srvRun(t, srvEnv(dsn, addr), "migrate")
		assert.Zero(t, code, output)
		assert.False(t, srvReaches(addr))
		assert.Positive(t, srvTables(t, db), "migrate created the schema")
		assert.Zero(t, srvCount(t, db, "SELECT count(*) FROM iam_users"))
		assert.Zero(t, srvCount(t, db, "SELECT count(*) FROM iam_tenants"))
	})

	t.Run("server-18", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv18")
		for _, refused := range []string{"0", "8761", "1.5", "-1"} {
			addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
			code, output := srvRun(t, srvEnv(dsn, addr, "GAVEL_SESSION_TTL_HOURS="+refused), "serve")
			assert.Equal(t, 1, code, "%s: %s", refused, output)
			assert.False(t, srvReaches(addr), refused)
		}
		for _, accepted := range []string{"1", "8760"} {
			proc := srvServe(t, dsn, "GAVEL_SESSION_TTL_HOURS="+accepted)
			assert.True(t, srvReaches(proc.addr), accepted)
			require.Zero(t, srvStop(t, proc))
		}
	})

	t.Run("server-20", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv20")
		taken, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { taken.Close() })
		addr := taken.Addr().String()
		code, output := srvRun(t, srvEnv(dsn, addr), "serve")
		assert.Equal(t, 1, code)
		assert.NotContains(t, strings.ToLower(output), "listening")
		assert.Contains(t, output, addr)

		free := srvServe(t, dsn)
		assert.Contains(t, strings.ToLower(free.log.String()), "listening", "a server that does listen says it")
	})

	t.Run("server-21", func(t *testing.T) {
		dsn, db := ownDatabase(t, "srv21")
		addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
		for _, args := range [][]string{{"serv"}, {"serve", "now"}, {"migrate", "now"}} {
			code, output := srvRun(t, srvEnv(dsn, addr), args...)
			assert.Equal(t, 1, code, "%v: %s", args, output)
			assert.False(t, srvReaches(addr), "%v", args)
		}
		assert.Zero(t, srvTables(t, db), "nothing was applied to the database")
	})

	t.Run("server-22", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv22")
		require.False(t, srvReaches("127.0.0.1:8080"), "port 8080 must be free for this test")
		port := freePort(t)
		chosen := srvServeAt(t, dsn, fmt.Sprintf(":%d", port))
		chosen.url = fmt.Sprintf("http://127.0.0.1:%d", port)
		assert.True(t, srvReaches(fmt.Sprintf("127.0.0.1:%d", port)))
		assert.False(t, srvReaches("127.0.0.1:8080"))
		require.Zero(t, srvStop(t, chosen))

		byDefault := srvLaunch(t, "", srvEnv(dsn, ""), "serve")
		byDefault.url = "http://127.0.0.1:8080"
		srvAwaitHealthy(t, byDefault)
		assert.True(t, srvReaches("127.0.0.1:8080"))
	})

	t.Run("server-25", func(t *testing.T) {
		dsn, db := ownDatabase(t, "srv25")
		proc := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		admin := srvSettledAdmin(t, proc.url)
		project := createProject(t, proc.url, admin, "srv-upload")
		token := createToken(t, proc.url, admin, `["ingest"]`)
		runID, err := sender{api: proc.url + "/api/v1", token: token}.open(project.ID, "srv-commit", "")
		require.NoError(t, err)
		require.Zero(t, srvCount(t, db, "SELECT count(*) FROM casefile_sources"))

		payload := `{"files":[{"path":"a.go","content":"package a"}]}`
		conn, err := net.Dial("tcp", proc.addr)
		require.NoError(t, err)
		defer conn.Close()
		_, err = fmt.Fprintf(conn, "POST /api/v1/casefiles/%s/source HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer %s\r\nContent-Type: application/json\r\nExpect: 100-continue\r\nContent-Length: %d\r\n\r\n",
			runID, proc.addr, token, len(payload))
		require.NoError(t, err)
		reader := bufio.NewReader(conn)
		require.NoError(t, conn.SetReadDeadline(time.Now().Add(srvLimit)))
		line, err := reader.ReadString('\n')
		require.NoError(t, err)
		require.Equal(t, "HTTP/1.1 100 Continue", strings.TrimSpace(line), "the server is reading the upload")
		_, err = reader.ReadString('\n')
		require.NoError(t, err)

		require.NoError(t, proc.cmd.Process.Signal(syscall.SIGTERM))
		require.Eventually(t, func() bool { return !srvReaches(proc.addr) }, srvLimit, 20*time.Millisecond, "a new request is not accepted")
		select {
		case <-proc.exited:
			t.Fatal("the server ended while the upload was unfinished")
		default:
		}

		_, err = io.WriteString(conn, payload)
		require.NoError(t, err)
		answer, err := reader.ReadString('\n')
		require.NoError(t, err)
		assert.Equal(t, "HTTP/1.1 204 No Content", strings.TrimSpace(answer))
		assert.Zero(t, srvAwait(t, proc, srvLimit))
		assert.Equal(t, 1, srvCount(t, db, "SELECT count(*) FROM casefile_sources"))
	})

	t.Run("server-30", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srv30")
		for _, dataDir := range []string{"", "data"} {
			dir := t.TempDir()
			require.NoError(t, os.Chmod(dir, 0o555))
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			require.Error(t, os.WriteFile(filepath.Join(dir, "probe"), nil, 0o644), "the folder cannot be written")
			addr := fmt.Sprintf("127.0.0.1:%d", freePort(t))
			extra := []string{}
			if dataDir != "" {
				extra = append(extra, "GAVEL_DATA_DIR="+filepath.Join(dir, dataDir))
			}
			proc := srvLaunch(t, dir, srvEnv(dsn, addr, extra...), "serve")
			proc.url = "http://" + addr
			srvAwaitHealthy(t, proc)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, entries, "dataDir=%q", dataDir)
			require.Zero(t, srvStop(t, proc))
		}
	})

	t.Run("shared server", func(t *testing.T) {
		dsn, _ := ownDatabase(t, "srvshared")
		proc := srvServe(t, dsn, "GAVEL_ADMIN_PASSWORD="+srvFirstPassword)
		admin := srvSettledAdmin(t, proc.url)
		project := createProject(t, proc.url, admin, "srv-shared")
		token := createToken(t, proc.url, admin, `["ingest"]`)
		ingest := sender{api: proc.url + "/api/v1", token: token}

		t.Run("server-23", func(t *testing.T) {
			status, body := sendJSON(t, http.MethodGet, proc.url+"/healthz", "", nil, "")
			assert.Equal(t, http.StatusOK, status)
			assert.Equal(t, "ok", strings.TrimSpace(string(body)))
			status, _ = sendJSON(t, http.MethodGet, proc.url+"/api/v1/projects", "", nil, "")
			assert.Equal(t, http.StatusUnauthorized, status, "other addresses do ask for a credential")
		})

		t.Run("server-24", func(t *testing.T) {
			status, body := sendJSON(t, http.MethodGet, proc.url+"/api/v1/health", "", nil, "")
			assert.Equal(t, http.StatusOK, status)
			assert.JSONEq(t, `{"status":"ok"}`, string(body))
		})

		t.Run("server-27", func(t *testing.T) {
			status, body := sendJSON(t, http.MethodPost, proc.url+"/api/v1/sessions", `{"email":"nobody@srv.test","password":"x"}`, nil, "")
			require.Equal(t, http.StatusUnauthorized, status, "a small body is read: %s", body)
			status, _ = sendJSON(t, http.MethodPost, proc.url+"/api/v1/sessions", srvOversized(2*mebibyte), nil, "")
			assert.Equal(t, http.StatusRequestEntityTooLarge, status)
			status, _ = sendJSON(t, http.MethodPost, proc.url+"/api/v1/projects", srvOversized(2*mebibyte), admin, "")
			assert.Equal(t, http.StatusRequestEntityTooLarge, status)

			for _, size := range []int{2 * mebibyte, 9 * mebibyte} {
				runID, err := ingest.open(project.ID, fmt.Sprintf("srv-big-%d", size), "")
				require.NoError(t, err)
				status, body, err := ingest.call(http.MethodPost, "/casefiles/"+runID+"/evidence", srvBigEvidence(size))
				require.NoError(t, err)
				assert.Equal(t, http.StatusCreated, status, "%d bytes: %.200s", size, body)
			}
			runID, err := ingest.open(project.ID, "srv-big-11", "")
			require.NoError(t, err)
			status, _, err = ingest.call(http.MethodPost, "/casefiles/"+runID+"/evidence", srvBigEvidence(11*mebibyte))
			require.NoError(t, err)
			assert.Equal(t, http.StatusRequestEntityTooLarge, status)
		})

		t.Run("server-26", func(t *testing.T) {
			asked := func(method, path string, credential func(*http.Request)) (int, http.Header, []byte) {
				t.Helper()
				request, err := http.NewRequest(method, proc.url+path, nil)
				require.NoError(t, err)
				credential(request)
				response, err := http.DefaultClient.Do(request)
				require.NoError(t, err)
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				require.NoError(t, err)
				return response.StatusCode, response.Header, body
			}
			credentials := map[string]func(*http.Request){
				"no session":    func(*http.Request) {},
				"a session":     func(request *http.Request) { request.AddCookie(admin) },
				"a token":       func(request *http.Request) { request.Header.Set("Authorization", "Bearer "+token) },
				"a bad token":   func(request *http.Request) { request.Header.Set("Authorization", "Bearer gvl_bad") },
				"a bad session": func(request *http.Request) { request.AddCookie(&http.Cookie{Name: admin.Name, Value: "bad"}) },
			}
			missing := []string{"/api", "/api/", "/api/nothing", "/api/v1", "/api/v1/", "/api/v1/nothing", "/api/v1/projects/x/nothing", "/api/v1/projects/x/baseline/nothing", "/api/v1/casefiles/x/nothing/more", "/api/v2/projects"}
			methods := []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions}
			for name, credential := range credentials {
				for _, method := range methods {
					for _, path := range missing {
						status, header, body := asked(method, path, credential)
						label := fmt.Sprintf("%s %s with %s", method, path, name)
						assert.Equal(t, http.StatusNotFound, status, label)
						assert.Contains(t, header.Get("Content-Type"), "application/problem+json", label)
						if method == http.MethodHead {
							assert.Empty(t, body, label)
							continue
						}
						var problem struct {
							Status int    `json:"status"`
							Title  string `json:"title"`
						}
						require.NoError(t, json.Unmarshal(body, &problem), "%s: %s", label, body)
						assert.Equal(t, http.StatusNotFound, problem.Status, label)
					}
				}
			}

			for name, credential := range credentials {
				status, header, body := asked(http.MethodDelete, "/api/v1/projects", credential)
				label := "DELETE /api/v1/projects with " + name
				assert.Equal(t, http.StatusMethodNotAllowed, status, label)
				assert.Equal(t, "GET, POST", header.Get("Allow"), label)
				assert.Contains(t, header.Get("Content-Type"), "application/problem+json", label)
				var problem struct {
					Status int `json:"status"`
				}
				require.NoError(t, json.Unmarshal(body, &problem), "%s: %s", label, body)
				assert.Equal(t, http.StatusMethodNotAllowed, problem.Status, label)
			}

			status, _, _ := asked(http.MethodGet, "/api/v1/health", credentials["no session"])
			assert.Equal(t, http.StatusOK, status, "what exists still answers")
			status, _, _ = asked(http.MethodGet, "/api/v1/projects", credentials["no session"])
			assert.Equal(t, http.StatusUnauthorized, status, "what exists still asks for a credential")
		})

		t.Run("server-28", func(t *testing.T) {
			requests := []struct {
				method string
				path   string
				status int
			}{
				{http.MethodGet, "/healthz", http.StatusOK},
				{http.MethodGet, "/api/v1/health", http.StatusOK},
				{http.MethodGet, "/api/v1/me", http.StatusUnauthorized},
				{http.MethodGet, "/api/v1/nothing", http.StatusNotFound},
				{http.MethodGet, "/api/nothing", http.StatusNotFound},
				{http.MethodDelete, "/api/v1/sessions/x/y", http.StatusNotFound},
				{http.MethodPatch, "/api/v1/health", http.StatusMethodNotAllowed},
			}
			for _, request := range requests {
				status, header := srvHeaderOf(t, request.method, proc.url+request.path)
				require.Equal(t, request.status, status, request.path)
				assert.Equal(t, "nosniff", header.Get("X-Content-Type-Options"), "%s %s", request.method, request.path)
			}
		})
	})
}
