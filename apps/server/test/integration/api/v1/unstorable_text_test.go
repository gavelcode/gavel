package v1integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	"github.com/usegavel/gavel/apps/server/internal/servertest"
	authadmit "github.com/usegavel/gavel/core/authentication/application/admit"
	authchangepw "github.com/usegavel/gavel/core/authentication/application/changepassword"
	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	authissuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	authlisttokens "github.com/usegavel/gavel/core/authentication/application/listtokens"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	authlogout "github.com/usegavel/gavel/core/authentication/application/logout"
	authrevoketoken "github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/infrastructure/argon2"
	"github.com/usegavel/gavel/core/authentication/infrastructure/crypto"
	"github.com/usegavel/gavel/core/authentication/infrastructure/organizationmembers"
	pgauth "github.com/usegavel/gavel/core/authentication/infrastructure/postgres"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	casefileprojectids "github.com/usegavel/gavel/core/casefile/infrastructure/projectids"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectkeys"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	sourcev1 "github.com/usegavel/gavel/core/casefile/userinterface/api/source"
	gsgetprojectids "github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	gavelspacepostgres "github.com/usegavel/gavel/core/gavelspace/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/application/adduser"
	"github.com/usegavel/gavel/core/organization/application/admituser"
	"github.com/usegavel/gavel/core/organization/application/changemember"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/application/memberbyemail"
	"github.com/usegavel/gavel/core/organization/application/memberbyid"
	"github.com/usegavel/gavel/core/organization/application/memberbyslug"
	"github.com/usegavel/gavel/core/organization/application/population"
	"github.com/usegavel/gavel/core/organization/application/tenant/provision"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/infrastructure/bootstrap"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	organizationv1 "github.com/usegavel/gavel/core/organization/userinterface/api"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingjudgedruns "github.com/usegavel/gavel/core/pleading/infrastructure/casefilejudgedruns"
	pleadingverdicts "github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	pleadinggavelspaces "github.com/usegavel/gavel/core/pleading/infrastructure/gavelspaceprojects"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	pleadingprojectids "github.com/usegavel/gavel/core/pleading/infrastructure/projectids"
	pleadingprojectkeys "github.com/usegavel/gavel/core/pleading/infrastructure/projectkeys"
	pleadingv1 "github.com/usegavel/gavel/core/pleading/userinterface/api"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectgetfollowedbranches "github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	projectgetid "github.com/usegavel/gavel/core/project/application/getid"
	projectgetkeys "github.com/usegavel/gavel/core/project/application/getkeys"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	"github.com/usegavel/gavel/core/project/application/updatelanguages"
	projectcasefileanalyses "github.com/usegavel/gavel/core/project/infrastructure/casefileanalyses"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	projectv1 "github.com/usegavel/gavel/core/project/userinterface/api"
	"github.com/usegavel/gavel/core/search/application/find"
	"github.com/usegavel/gavel/core/search/infrastructure/sources"
	searchv1 "github.com/usegavel/gavel/core/search/userinterface/api"
)

type storedServer struct {
	mux        http.Handler
	cookie     *http.Cookie
	db         *database.DB
	logs       *strings.Builder
	createUser *authcreateuser.Handler
}

func serverOverPostgres(t *testing.T) storedServer {
	t.Helper()
	ctx := context.Background()
	dbConn := servertest.SeededDB(t)
	logs := &strings.Builder{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	now := func() time.Time { return time.Now().UTC() }

	tenants, users, sessions, tokens := pgorg.NewTenantRepo(dbConn), pgorg.NewUserRepo(dbConn), pgauth.NewSessionRepo(dbConn), pgauth.NewAPITokenRepo(dbConn)
	hasher, secrets := argon2.New(rand.Reader), crypto.NewSecretGenerator(rand.Reader)
	credentials := pgauth.NewPasswordCredentialRepo(dbConn)
	signIn := func(plain string) authlogin.Result {
		command, err := authlogin.NewCommand(bootstrap.DefaultTenantSlug, bootstrap.DefaultAdminEmail, plain, now(), time.Hour)
		require.NoError(t, err)
		opened, err := authlogin.NewHandler(ctx, newMembersFor(dbConn, tenants, users), credentials, sessions, hasher, secrets, time.Now).Execute(ctx, command)
		require.NoError(t, err)
		return opened
	}
	first := signIn(servertest.SeedAdminPassword)
	change, err := authchangepw.NewCommand(first.UserID, servertest.SeedAdminPassword, "settled-password-1", now())
	require.NoError(t, err)
	_, err = authchangepw.NewHandler(credentials, sessions, hasher, time.Now, slog.New(slog.DiscardHandler)).Execute(ctx, change)
	require.NoError(t, err)
	session := signIn("settled-password-1")
	cookie := auth.SessionCookie{Name: "gavel_session"}
	middleware := auth.NewMiddleware(authenticationv1.NewPrincipalResolver(authadmit.NewHandler(newMembersFor(dbConn, tenants, users), pgauth.NewPasswordCredentialRepo(dbConn), sessions, tokens, slog.New(slog.DiscardHandler))), cookie, now, slog.New(slog.NewTextHandler(io.Discard, nil)), authenticationv1.PasswordChangeGate{})

	projects := projectpostgres.NewRepository(dbConn)
	caseFiles := casefilepostgres.NewRepository(dbConn)
	projectQuery := projectpostgres.NewProjectFinder(dbConn)
	caseFileQuery := casefilepostgres.NewCaseFileFinder(dbConn)
	findingQuery := casefilepostgres.NewFindingFinder(dbConn)
	analyses := projectcasefileanalyses.New(latestanalyses.NewHandler(casefilepostgres.NewLatestAnalysisFinder(dbConn)))
	baselines := casefilepostgres.NewBaselineRepository(dbConn)
	policies := projectpolicy.NewTranslator(getpolicy.NewHandler(projectpostgres.NewPolicyFinder(dbConn)))
	projectIDs := projectgetid.NewHandler(projectQuery)
	gavelspaceQuery := gavelspacepostgres.NewGavelspaceFinder(dbConn)
	spaceProjects := gavelspaceprojects.New(gsgetprojectids.NewHandler(gavelspaceQuery))
	recordBaseline := recordbaseline.NewHandler(caseFiles, policies, baselines)
	sourceStore := casefilepostgres.NewSourceStore(dbConn)
	members := newMembersFor(dbConn, tenants, users)
	createUser := authcreateuser.NewHandler(members, unfinishedmember.NewFinder(members), temporarypassword.NewGiver(members, credentials, sessions, hasher))
	myTokens := authlistmytokens.NewHandler(pgauth.NewAPITokenFinder(dbConn))
	latestVerdicts := latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(dbConn))
	pleadingFinder := pleadingpostgres.NewPleadingFinder(dbConn)
	pleadingKeys := pleadingprojectkeys.New(projectgetkeys.NewHandler(projectQuery))

	server := &apiv1.Server{
		AuthenticationHandler: authenticationv1.New(authenticationv1.Deps{
			Login:          authlogin.NewHandler(ctx, members, credentials, sessions, hasher, secrets, time.Now),
			ListMyTokens:   myTokens,
			ListUserTokens: authlisttokens.NewHandler(members, myTokens),
			CreateUser:     createUser,
			Cookie:         cookie,
			SessionTTL:     time.Hour,
			DefaultTenant:  bootstrap.DefaultTenantSlug,
			Now:            now,
		}),
		OrganizationHandler: organizationv1.New(organizationv1.Deps{
			ListMembers:  listmembers.NewHandler(pgorg.NewMemberFinder(dbConn)),
			ChangeMember: changemember.NewHandler(users),
			Now:          now,
		}),
		PleadingHandler: pleadingv1.New(pleadingv1.Deps{
			ListPleadings: pleadinglist.NewHandler(pleadingFinder, pleadinggavelspaces.New(gsgetprojectids.NewHandler(gavelspaceQuery)), pleadingverdicts.New(latestVerdicts), pleadingKeys, pleadingprojectids.New(projectIDs)),
			GetPleading:   pleadingget.NewHandler(pleadingFinder, pleadingverdicts.New(latestVerdicts), pleadingKeys),
			FilePleading:  pleadingfile.NewHandler(pleadingpostgres.NewRepository(dbConn), pleadingjudgedruns.New(latestVerdicts), pleadingprojectids.New(projectIDs)),
		}),
		CaseFileHandler: casefilev1.New(casefilev1.Deps{
			ListCaseFiles:    casefilelist.NewHandler(caseFileQuery, spaceProjects, casefileprojectids.New(projectIDs), projectkeys.New(projectgetkeys.NewHandler(projectQuery))),
			GetCaseFile:      casefileget.NewHandler(caseFileQuery, projectkeys.New(projectgetkeys.NewHandler(projectQuery))),
			ListFindings:     findinglist.NewHandler(findingQuery, spaceProjects, projectkeys.New(projectgetkeys.NewHandler(projectQuery)), followedbranches.New(projectgetfollowedbranches.NewHandler(projectQuery))),
			FindingsHistory:  findingshistory.NewHandler(casefilepostgres.NewFindingsHistoryFinder(dbConn), spaceProjects, followedbranches.New(projectgetfollowedbranches.NewHandler(projectQuery)), now),
			GetBaseline:      getbaseline.NewHandler(policies, baselinefinder.New(baselines), casefileprojectids.New(projectIDs), memcasefile.LocalRegistry{}),
			CreateCaseFile:   createcasefile.NewHandler(caseFiles, policies, memcasefile.LocalRegistry{}),
			IngestEvidence:   ingestevidence.NewHandler(caseFiles, casefilepostgres.NewFileCoverageStore(dbConn)),
			FinalizeCaseFile: finalize.NewHandler(caseFiles, policies, baselines, recordBaseline),
			Logger:           logger,
			Now:              now,
		}),
		ProjectHandler: projectv1.New(projectv1.Deps{
			ListProjects:           projectlist.NewHandler(projectQuery, analyses),
			CreateProject:          projectcreate.NewHandler(projects),
			GetProject:             projectgetbykey.NewHandler(projectQuery, analyses),
			UpdateProjectLanguages: updatelanguages.NewHandler(projects),
		}),
		SourceHandler: sourcev1.New(sourcev1.Deps{
			GetSource:  getsource.NewHandler(sourceStore),
			SaveSource: savesource.NewHandler(sourceStore),
		}),
		SearchHandler: searchv1.New(searchv1.Deps{Search: find.NewHandler(
			sources.NewProjectSource(searchprojects.NewHandler(projectpostgres.NewProjectSearchFinder(dbConn))),
			sources.NewCaseFileSource(searchcasefiles.NewHandler(casefilepostgres.NewCaseFileSearchFinder(dbConn), projectkeys.New(projectgetkeys.NewHandler(projectQuery)))),
			sources.NewFindingSource(searchfindings.NewHandler(casefilepostgres.NewFindingSearchFinder(dbConn), followedbranches.New(projectgetfollowedbranches.NewHandler(projectQuery)), projectkeys.New(projectgetkeys.NewHandler(projectQuery)))),
		)}),
	}
	return storedServer{mux: apiv1.NewMux(server, middleware, logger), cookie: &http.Cookie{Name: "gavel_session", Value: session.SessionToken}, db: dbConn, logs: logs, createUser: createUser}
}

func (s storedServer) send(t *testing.T, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(s.cookie)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec
}

func TestTextThatCannotBeStoredIsARefusedRequestNotAnInternalError(t *testing.T) {
	server := serverOverPostgres(t)
	created := server.send(t, http.MethodPost, "/projects", `{"key":"p","name":"P","target_pattern":"//..."}`)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	requests := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{"a project name with NUL", http.MethodPost, "/projects", `{"key":"q","name":"a\u0000b","target_pattern":"//..."}`},
		{"a project target pattern with NUL", http.MethodPost, "/projects", `{"key":"q","name":"Q","target_pattern":"//a\u0000b"}`},
		{"a language with NUL", http.MethodPut, "/projects/p/languages", `{"languages":["go\u0000"]}`},
		{"a project key with NUL", http.MethodGet, "/projects/p%00", ""},
		{"a search with NUL", http.MethodGet, "/search?q=a%00b", ""},
		{"a finding tool filter with NUL", http.MethodGet, "/findings?tool=a%00b", ""},
		{"a finding file filter that is not UTF-8", http.MethodGet, "/findings?file_path=a%ffb", ""},
	}
	for _, request := range requests {
		t.Run(request.name, func(t *testing.T) {
			rec := server.send(t, request.method, request.target, request.body)

			assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.NotContains(t, rec.Body.String(), "internal error")
		})
	}
}

func TestEvidenceWithTextThatCannotBeStoredIsARefusedRequest(t *testing.T) {
	server := serverOverPostgres(t)
	project := server.send(t, http.MethodPost, "/projects", `{"key":"p","name":"P","target_pattern":"//..."}`)
	require.Equal(t, http.StatusCreated, project.Code, project.Body.String())
	var projectBody struct {
		ProjectID string `json:"project_id"`
	}
	require.NoError(t, json.Unmarshal(project.Body.Bytes(), &projectBody))
	caseFile := server.send(t, http.MethodPost, "/casefiles", `{"project_id":"`+projectBody.ProjectID+`","commit_sha":"abc123","branch":"main"}`)
	require.Equal(t, http.StatusCreated, caseFile.Code, caseFile.Body.String())
	var caseFileBody struct {
		CaseFileID string `json:"case_file_id"`
	}
	require.NoError(t, json.Unmarshal(caseFile.Body.Bytes(), &caseFileBody))

	evidence := func(message string) string {
		return `{"subtype":"code_quality","source":"golangci-lint","collected_at":"2026-06-06T09:00:00Z","findings":[` +
			`{"tool":"golangci-lint","rule_id":"errcheck","severity":"error","file_path":"main.go","line":1,"message":"` + message + `","fingerprint":"f1"}]}`
	}

	refused := server.send(t, http.MethodPost, "/casefiles/"+caseFileBody.CaseFileID+"/evidence", evidence(`a\u0000b`))
	assert.Equal(t, http.StatusBadRequest, refused.Code, refused.Body.String())
	assert.NotContains(t, refused.Body.String(), "internal error")

	accepted := server.send(t, http.MethodPost, "/casefiles/"+caseFileBody.CaseFileID+"/evidence", evidence("fine"))
	assert.Equal(t, http.StatusCreated, accepted.Code, accepted.Body.String())
}

func newMembersFor(dbConn *database.DB, tenants *pgorg.TenantRepo, users *pgorg.UserRepo) *organizationmembers.Members {
	lookup := pgorg.NewMemberLookup(dbConn)
	return organizationmembers.New(
		adduser.NewHandler(tenants, users),
		memberbyemail.NewHandler(lookup),
		memberbyid.NewHandler(lookup),
		memberbyslug.NewHandler(lookup),
		provision.NewHandler(pgorg.NewTenantProvisioner(dbConn)),
		admituser.NewHandler(users), population.NewHandler(lookup),
	)
}

type authenticationOverPostgres struct {
	mux         http.Handler
	db          *database.DB
	tenantID    string
	createUser  *authcreateuser.Handler
	change      *changemember.Handler
	issueTokens *authissuetoken.Handler
	changePw    *authchangepw.Handler
}

func newAuthenticationOverPostgres(t *testing.T) authenticationOverPostgres {
	t.Helper()
	servertest.SeededDB(t)
	store, err := database.Open(context.Background(), testkit.TestDSN(t))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	now := func() time.Time { return time.Now().UTC() }
	tenants, users := pgorg.NewTenantRepo(store), pgorg.NewUserRepo(store)
	sessions, tokens, credentials := pgauth.NewSessionRepo(store), pgauth.NewAPITokenRepo(store), pgauth.NewPasswordCredentialRepo(store)
	hasher, secrets := argon2.New(rand.Reader), crypto.NewSecretGenerator(rand.Reader)
	members := newMembersFor(store, tenants, users)
	cookie := auth.SessionCookie{Name: "gavel_session"}
	resolver := authenticationv1.NewPrincipalResolver(authadmit.NewHandler(members, credentials, sessions, tokens, slog.New(slog.DiscardHandler)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	middleware := auth.NewMiddleware(resolver, cookie, now, logger, authenticationv1.PasswordChangeGate{})
	home, err := tenants.BySlug(context.Background(), tenantSlugOf(t, bootstrap.DefaultTenantSlug))
	require.NoError(t, err)
	createUser := authcreateuser.NewHandler(members, unfinishedmember.NewFinder(members), temporarypassword.NewGiver(members, credentials, sessions, hasher))
	changePw := authchangepw.NewHandler(credentials, sessions, hasher, now, slog.New(slog.DiscardHandler))
	server := &apiv1.Server{AuthenticationHandler: authenticationv1.New(authenticationv1.Deps{
		Login:          authlogin.NewHandler(context.Background(), members, credentials, sessions, hasher, secrets, now),
		Logout:         authlogout.NewHandler(sessions),
		ChangePassword: changePw,
		IssueToken:     authissuetoken.NewHandler(members, credentials, tokens, secrets),
		RevokeToken:    authrevoketoken.NewHandler(tokens),
		ListMyTokens:   authlistmytokens.NewHandler(pgauth.NewAPITokenFinder(store)),
		CreateUser:     createUser,
		Cookie:         cookie,
		SessionTTL:     time.Hour,
		DefaultTenant:  bootstrap.DefaultTenantSlug,
		Now:            now,
	})}
	return authenticationOverPostgres{
		mux: apiv1.NewMux(server, middleware, logger), db: store, tenantID: home.ID().String(), createUser: createUser,
		change:      changemember.NewHandler(users),
		issueTokens: authissuetoken.NewHandler(members, credentials, tokens, secrets),
		changePw:    changePw,
	}
}

func (a authenticationOverPostgres) send(t *testing.T, method, target, body string, cookie *http.Cookie, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, target, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	a.mux.ServeHTTP(rec, req)
	return rec
}

func (a authenticationOverPostgres) loginAs(t *testing.T, password string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": bootstrap.DefaultAdminEmail, "password": password})
	require.NoError(t, err)
	return a.send(t, http.MethodPost, "/sessions", string(body), nil, "")
}

func sessionCookieOf(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "gavel_session" && cookie.Value != "" {
			return cookie
		}
	}
	require.Fail(t, "the answer has no session cookie", rec.Body.String())
	return nil
}

func TestElevenAttemptsThroughTheAPIRefuseTheRightPasswordToo(t *testing.T) {
	server := newAuthenticationOverPostgres(t)
	for attempt := 1; attempt <= 10; attempt++ {
		rec := server.loginAs(t, "not-the-password")
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d: %s", attempt, rec.Body.String())
	}

	refused := server.loginAs(t, servertest.SeedAdminPassword)

	assert.Equal(t, http.StatusUnauthorized, refused.Code, refused.Body.String())
	assert.Contains(t, refused.Body.String(), "too many attempts")
}

func TestAStoreThatIsDownIsAnInternalErrorForLoginSessionTokenAndLogout(t *testing.T) {
	server := newAuthenticationOverPostgres(t)
	first := sessionCookieOf(t, server.loginAs(t, servertest.SeedAdminPassword))
	changed := server.send(t, http.MethodPost, "/me/password", `{"current_password":"`+servertest.SeedAdminPassword+`","new_password":"settled-password-1"}`, first, "")
	require.Equal(t, http.StatusNoContent, changed.Code, changed.Body.String())
	cookie := sessionCookieOf(t, server.loginAs(t, "settled-password-1"))
	issued := server.send(t, http.MethodPost, "/me/tokens", `{"name":"ci","scopes":["read"]}`, cookie, "")
	require.Equal(t, http.StatusCreated, issued.Code, issued.Body.String())
	var created struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(issued.Body.Bytes(), &created))
	require.NoError(t, server.db.Close())

	requests := map[string]*httptest.ResponseRecorder{
		"login":       server.loginAs(t, "settled-password-1"),
		"a session":   server.send(t, http.MethodGet, "/me", "", cookie, ""),
		"a token":     server.send(t, http.MethodGet, "/me/tokens", "", nil, created.Token),
		"logging out": server.send(t, http.MethodDelete, "/sessions/current", "", cookie, ""),
	}

	for name, rec := range requests {
		assert.Equal(t, http.StatusInternalServerError, rec.Code, "%s: %s", name, rec.Body.String())
		assert.Truef(t, strings.Contains(rec.Body.String(), "internal error, reference "), "%s: %s", name, rec.Body.String())
	}
}

func tenantSlugOf(t *testing.T, raw string) tenantvo.Slug {
	t.Helper()
	slug, err := tenantvo.NewSlug(raw)
	require.NoError(t, err)
	return slug
}

func (a authenticationOverPostgres) addPerson(t *testing.T, email, role, plain string) string {
	t.Helper()
	command, err := authcreateuser.NewCommand(a.tenantID, email, "Person", role, plain, time.Now().UTC())
	require.NoError(t, err)
	created, err := a.createUser.Execute(context.Background(), command)
	require.NoError(t, err)
	return created.UserID
}

func (a authenticationOverPostgres) settle(t *testing.T, userID, temporary, chosen string) {
	t.Helper()
	command, err := authchangepw.NewCommand(userID, temporary, chosen, time.Now().UTC())
	require.NoError(t, err)
	_, err = a.changePw.Execute(context.Background(), command)
	require.NoError(t, err)
}

func (a authenticationOverPostgres) signIn(t *testing.T, email, plain string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"email": email, "password": plain})
	require.NoError(t, err)
	return a.send(t, http.MethodPost, "/sessions", string(body), nil, "")
}

func TestActivatingAPersonAgainGivesBackTheirTokensButNotTheSessionsTheyHad(t *testing.T) {
	server := newAuthenticationOverPostgres(t)
	userID := server.addPerson(t, "person@example.com", "viewer", "temporary-password-1")
	server.settle(t, userID, "temporary-password-1", "person-password-1")
	cookie := sessionCookieOf(t, server.signIn(t, "person@example.com", "person-password-1"))
	issue, err := authissuetoken.NewCommand(userID, "ci", []string{"read"}, time.Now().UTC(), authissuetoken.NoDuration(), everyPermission())
	require.NoError(t, err)
	issued, err := server.issueTokens.Execute(context.Background(), issue)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, server.send(t, http.MethodGet, "/me", "", cookie, "").Code)
	require.Equal(t, http.StatusOK, server.send(t, http.MethodGet, "/me", "", nil, issued.PlainSecret).Code)

	inactive, active := false, true
	off, err := changemember.NewCommand(server.tenantID, userID, nil, &inactive, time.Now().UTC())
	require.NoError(t, err)
	_, err = server.change.Execute(context.Background(), off)
	require.NoError(t, err)

	assert.Equal(t, http.StatusUnauthorized, server.send(t, http.MethodGet, "/me", "", cookie, "").Code, "the session stops working at once")
	assert.Equal(t, http.StatusUnauthorized, server.send(t, http.MethodGet, "/me", "", nil, issued.PlainSecret).Code, "the token stops working at once")
	assert.Equal(t, http.StatusUnauthorized, server.signIn(t, "person@example.com", "person-password-1").Code)

	time.Sleep(20 * time.Millisecond)
	on, err := changemember.NewCommand(server.tenantID, userID, nil, &active, time.Now().UTC())
	require.NoError(t, err)
	_, err = server.change.Execute(context.Background(), on)
	require.NoError(t, err)

	assert.Equal(t, http.StatusUnauthorized, server.send(t, http.MethodGet, "/me", "", cookie, "").Code, "the session they had does not come back")
	assert.Equal(t, http.StatusOK, server.send(t, http.MethodGet, "/me", "", nil, issued.PlainSecret).Code, "the token works again")
	again := server.signIn(t, "person@example.com", "person-password-1")
	require.Equal(t, http.StatusOK, again.Code, again.Body.String())
	assert.Equal(t, http.StatusOK, server.send(t, http.MethodGet, "/me", "", sessionCookieOf(t, again), "").Code, "a new login works")
}

func (s storedServer) sendWithoutASession(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(""))
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, req)
	return rec
}

func (s storedServer) openRun(t *testing.T, commit string) string {
	t.Helper()
	project := s.send(t, http.MethodPost, "/projects", `{"key":"p","name":"P","target_pattern":"//..."}`)
	require.Equal(t, http.StatusCreated, project.Code, project.Body.String())
	var projectBody struct {
		ProjectID string `json:"project_id"`
	}
	require.NoError(t, json.Unmarshal(project.Body.Bytes(), &projectBody))
	caseFile := s.send(t, http.MethodPost, "/casefiles", `{"project_id":"`+projectBody.ProjectID+`","commit_sha":"`+commit+`","branch":"main"}`)
	require.Equal(t, http.StatusCreated, caseFile.Code, caseFile.Body.String())
	var caseFileBody struct {
		CaseFileID string `json:"case_file_id"`
	}
	require.NoError(t, json.Unmarshal(caseFile.Body.Bytes(), &caseFileBody))
	return caseFileBody.CaseFileID
}

func everyPermission() authissuetoken.Asker {
	asker, err := authissuetoken.NewAsker(uservo.RoleAdmin.Permissions().Strings(), time.Time{})
	if err != nil {
		panic(err)
	}
	return asker
}
