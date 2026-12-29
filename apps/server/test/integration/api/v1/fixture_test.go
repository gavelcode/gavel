package v1integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	authchangepw "github.com/usegavel/gavel/core/authentication/application/changepassword"
	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	authissuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	authlisttokens "github.com/usegavel/gavel/core/authentication/application/listtokens"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	authlogout "github.com/usegavel/gavel/core/authentication/application/logout"
	authresetpassword "github.com/usegavel/gavel/core/authentication/application/resetpassword"
	authresolveprincipal "github.com/usegavel/gavel/core/authentication/application/resolveprincipal"
	authrevokealltokens "github.com/usegavel/gavel/core/authentication/application/revokealltokens"
	authrevoketoken "github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceowner"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefileprojectids "github.com/usegavel/gavel/core/casefile/infrastructure/projectids"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	sourcev1 "github.com/usegavel/gavel/core/casefile/userinterface/api/source"
	gscreate "github.com/usegavel/gavel/core/gavelspace/application/create"
	gsdeclare "github.com/usegavel/gavel/core/gavelspace/application/declare"
	gsdelete "github.com/usegavel/gavel/core/gavelspace/application/deletegavelspace"
	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gslist "github.com/usegavel/gavel/core/gavelspace/application/list"
	gsownerofproject "github.com/usegavel/gavel/core/gavelspace/application/ownerofproject"
	gsregisterproject "github.com/usegavel/gavel/core/gavelspace/application/registerproject"
	gsremoveproject "github.com/usegavel/gavel/core/gavelspace/application/removeproject"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectcatalog"
	gavelspacev1 "github.com/usegavel/gavel/core/gavelspace/userinterface/api"
	"github.com/usegavel/gavel/core/organization/application/changemember"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	organizationv1 "github.com/usegavel/gavel/core/organization/userinterface/api"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	opsv1 "github.com/usegavel/gavel/core/platform/userinterface/api/ops"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingmemory "github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	pleadingprojectids "github.com/usegavel/gavel/core/pleading/infrastructure/projectids"
	pleadingv1 "github.com/usegavel/gavel/core/pleading/userinterface/api"
	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectgetid "github.com/usegavel/gavel/core/project/application/getid"
	projectgetkeys "github.com/usegavel/gavel/core/project/application/getkeys"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
	updatelanguages "github.com/usegavel/gavel/core/project/application/updatelanguages"
	updatequalitygate "github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	projectv1 "github.com/usegavel/gavel/core/project/userinterface/api"
	"github.com/usegavel/gavel/core/search/application/find"
	searchv1 "github.com/usegavel/gavel/core/search/userinterface/api"
)

const (
	defaultTenantSlug = "default"
	adminEmail        = "admin@example.com"
	adminPassword     = "hunter22!"
	viewerEmail       = "viewer@example.com"
	viewerPassword    = "viewerpw!"
	sessionCookieName = "gavel_session"
)

var testNow = time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC)

type testFixture struct {
	mux         http.Handler
	router      http.Handler
	tenants     *memorg.TenantRepository
	users       *memorg.UserRepository
	sessions    *memauth.SessionRepository
	tokens      *memauth.APITokenRepository
	hasher      *memauth.FakeHasher
	credentials *memauth.PasswordCredentialRepository
	secrets     *memauth.FakeSecretGenerator
	gavelspaces *gavelspaceStore
	projects    *projectStore
	projRepo    *keyIndexedProjects
	baselines   *memcasefile.BaselineRepository
	cfRepo      *memcasefile.CaseFileRepository
	saves       *failingCaseFileSaves
	casefiles   *casefileStore
	pleadings   *pleadingStore
	limits      *limitRecorder
	clock       *movingClock
	admin       user.User
	viewer      user.User
	defTenantID string
}

func newTestFixture(t *testing.T) *testFixture {
	t.Helper()
	ctx := context.Background()

	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	sessions := memauth.NewSessionRepository()
	tokens := memauth.NewAPITokenRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := memauth.NewFakeHasher()
	secrets := memauth.NewFakeSecretGenerator()

	slug, err := tenantvo.NewSlug(defaultTenantSlug)
	require.NoError(t, err)
	defaultTenant, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Default"), testNow)
	require.NoError(t, err)
	defaultTenant.ClearEvents()
	require.NoError(t, tenants.Save(ctx, defaultTenant))

	admin := seedUser(ctx, t, users, credentials, hasher, defaultTenant, adminEmail, "Admin", uservo.RoleAdmin, adminPassword)
	viewer := seedUser(ctx, t, users, credentials, hasher, defaultTenant, viewerEmail, "Viewer", uservo.RoleViewer, viewerPassword)

	loginH := authlogin.NewHandler(context.Background(), authenticationtest.Members(tenants, users), credentials, sessions, hasher, secrets, time.Now)
	logoutH := authlogout.NewHandler(sessions)
	changePwH := authchangepw.NewHandler(credentials, sessions, hasher, time.Now, slog.New(slog.DiscardHandler))
	issueTokenH := authissuetoken.NewHandler(authenticationtest.Members(tenants, users), credentials, tokens, secrets)
	revokeTokenH := authrevoketoken.NewHandler(tokens)
	limits := &limitRecorder{}
	listTokensH := authlistmytokens.NewHandler(newLimitedTokenFinder(memauth.NewAPITokenFinder(tokens), limits))
	createUserH := authcreateuser.NewHandler(authenticationtest.Members(tenants, users), unfinishedmember.NewFinder(authenticationtest.Members(tenants, users)), temporarypassword.NewGiver(authenticationtest.Members(tenants, users), credentials, sessions, hasher))
	tokenLister := authlistmytokens.NewHandler(newLimitedTokenFinder(memauth.NewAPITokenFinder(tokens), limits))
	listUserTokensH := authlisttokens.NewHandler(authenticationtest.Members(tenants, users), tokenLister)
	revokeUserTokensH := authrevokealltokens.NewHandler(authenticationtest.Members(tenants, users), tokenLister, revokeTokenH)
	resetPasswordH := authresetpassword.NewHandler(authenticationtest.Members(tenants, users), credentials, sessions, hasher)
	resolveH := authenticationv1.NewPrincipalResolver(authresolveprincipal.NewHandler(authenticationtest.Members(tenants, users), credentials, sessions, tokens, slog.New(slog.DiscardHandler)))

	ticking := &movingClock{now: testNow}
	clock := ticking.Now
	gsStore := newGavelspaceStore(clock)
	gsStore.limits = limits
	gsCreateH := gscreate.NewHandler(gsStore)
	gsRemoveH := gsremoveproject.NewHandler(gsStore)
	gsDeleteH := gsdelete.NewHandler(gsStore)
	gsListH := gslist.NewHandler(gsStore)
	gsGetH := gsget.NewHandler(gsStore, gsStore)

	projStore := newProjectStore(clock)
	projStore.limits = limits
	projRepo := newKeyIndexedProjects()
	projListH := projectlist.NewHandler(projStore, noAnalyses{})
	projGetH := projectgetbykey.NewHandler(projStore, noAnalyses{})
	projIDH := projectgetid.NewHandler(projStore)
	gsProjects := projectcatalog.New(projectgetkeys.NewHandler(projStore), projIDH)
	gsRegisterH := gsregisterproject.NewHandler(gsStore, gsProjects)
	gsDeclareH := gsdeclare.NewHandler(gsStore, gsProjects)
	projCreateH := projectcreate.NewHandler(projRepo)
	projAdoptGateH := adoptinitialgate.NewHandler(projRepo)
	projUpdDefaultBranchH := updatedefaultbranch.NewHandler(projRepo)
	projUpdQGH := updatequalitygate.NewHandler(projRepo)
	projUpdLangsH := updatelanguages.NewHandler(projRepo)

	cfStore := newCaseFileStore()
	cfStore.limits = limits
	cfRepo := memcasefile.NewCaseFileRepository()
	cfSaves := &failingCaseFileSaves{CaseFileRepository: cfRepo}
	cfListH := casefilelist.NewHandler(casefileSummaries{store: cfStore}, noGavelspaceProjects{}, casefileprojectids.New(projIDH), everyProjectKnown{})
	cfGetH := casefileget.NewHandler(cfStore, everyProjectKnown{})
	findListH := findinglist.NewHandler(cfStore, noGavelspaceProjects{}, everyProjectKnown{}, everyProjectOnMain{})
	findHistoryH := findingshistory.NewHandler(noFindingsHistory{}, oneGavelspaceProject{}, everyProjectOnMain{}, clock)
	gavelspaceCheck := checkgavelspace.NewHandler(gavelspaceowner.New(gsownerofproject.NewHandler(gsStore)), keyOfEveryProject{})
	cfCreateH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), gavelspaceCheck)
	cfIngestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	baselineRepo := memcasefile.NewBaselineRepository()
	cfFinalizeH := finalize.NewHandler(cfSaves, judgingPolicies(projRepo), baselineRepo, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselineRepo))

	plStore := newPleadingStore()
	plStore.limits = limits
	pleadingProjects := pleadingprojectids.New(projIDH)
	plListH := pleadinglist.NewHandler(plStore, noPleadingGavelspaceProjects{}, plStore, keyOfEveryProject{}, pleadingProjects)
	plGetH := pleadingget.NewHandler(plStore, plStore, keyOfEveryProject{})
	plFileH := pleadingfile.NewHandler(pleadingmemory.NewPleadingRepository(), everyRunJudged{}, pleadingProjects)

	srStore := &searchStore{limits: limits}
	srH := find.NewHandler(srStore)

	sources := newSourceStore(cfRepo)

	cookie := auth.SessionCookie{Name: sessionCookieName, Secure: false}
	authMw := auth.NewMiddleware(resolveH, cookie, clock, slog.New(slog.NewTextHandler(io.Discard, nil)), authenticationv1.PasswordChangeGate{})

	server := &apiv1.Server{
		CaseFileHandler: casefilev1.New(casefilev1.Deps{
			ListCaseFiles:    cfListH,
			GetCaseFile:      cfGetH,
			ListFindings:     findListH,
			FindingsHistory:  findHistoryH,
			GetBaseline:      getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(baselineRepo), casefileprojectids.New(projIDH), gavelspaceCheck),
			CreateCaseFile:   cfCreateH,
			IngestEvidence:   cfIngestH,
			FinalizeCaseFile: cfFinalizeH,
			Now:              clock,
		}),
		GavelspaceHandler: gavelspacev1.New(gavelspacev1.Deps{
			ListGavelspaces:           gsListH,
			CreateGavelspace:          gsCreateH,
			GetGavelspace:             gsGetH,
			DeleteGavelspace:          gsDeleteH,
			DeclareGavelspace:         gsDeclareH,
			RegisterGavelspaceProject: gsRegisterH,
			RemoveGavelspaceProject:   gsRemoveH,
		}),
		AuthenticationHandler: authenticationv1.New(authenticationv1.Deps{
			Login:            loginH,
			Logout:           logoutH,
			ChangePassword:   changePwH,
			IssueToken:       issueTokenH,
			RevokeToken:      revokeTokenH,
			ListMyTokens:     listTokensH,
			CreateUser:       createUserH,
			ResetPassword:    resetPasswordH,
			ListUserTokens:   listUserTokensH,
			RevokeUserTokens: revokeUserTokensH,
			Cookie:           cookie,
			SessionTTL:       24 * time.Hour,
			DefaultTenant:    defaultTenantSlug,
			Now:              clock,
		}),
		OrganizationHandler: organizationv1.New(organizationv1.Deps{
			ListMembers:  listmembers.NewHandler(newLimitedMemberFinder(memorg.NewMemberFinder(users), limits)),
			ChangeMember: changemember.NewHandler(users),
			Now:          clock,
		}),
		OpsHandler: opsv1.New(),
		PleadingHandler: pleadingv1.New(pleadingv1.Deps{
			ListPleadings: plListH,
			GetPleading:   plGetH,
			FilePleading:  plFileH,
		}),
		ProjectHandler: projectv1.New(projectv1.Deps{
			ListProjects:               projListH,
			CreateProject:              projCreateH,
			GetProject:                 projGetH,
			UpdateProjectLanguages:     projUpdLangsH,
			UpdateProjectQualityGate:   projUpdQGH,
			AdoptProjectQualityGate:    projAdoptGateH,
			UpdateProjectDefaultBranch: projUpdDefaultBranchH,
		}),
		SearchHandler: searchv1.New(searchv1.Deps{Search: srH}),
		SourceHandler: sourcev1.New(sourcev1.Deps{
			GetSource:  getsource.NewHandler(sources),
			SaveSource: savesource.NewHandler(sources),
		}),
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := apiv1.NewMux(server, authMw, quiet)
	router := apiv1.NewRouter(server, authMw, quiet, nil)

	return &testFixture{
		mux:         mux,
		router:      router,
		tenants:     tenants,
		users:       users,
		sessions:    sessions,
		tokens:      tokens,
		hasher:      hasher,
		credentials: credentials,
		secrets:     secrets,
		gavelspaces: gsStore,
		projects:    projStore,
		projRepo:    projRepo,
		baselines:   baselineRepo,
		cfRepo:      cfRepo,
		saves:       cfSaves,
		casefiles:   cfStore,
		pleadings:   plStore,
		limits:      limits,
		clock:       ticking,
		admin:       admin,
		viewer:      viewer,
		defTenantID: defaultTenant.ID().String(),
	}
}

func seedUser(ctx context.Context, t *testing.T, users *memorg.UserRepository, credentials *memauth.PasswordCredentialRepository, hasher *memauth.FakeHasher, ownerTenant tenant.Tenant, emailStr, displayName string, role uservo.Role, password string) user.User {
	t.Helper()
	email, err := uservo.NewEmail(emailStr)
	require.NoError(t, err)
	u, err := user.NewUser(ownerTenant.ID(), email, organizationtest.UserDisplayName(t, displayName), role, testNow)
	require.NoError(t, err)
	u.ClearEvents()
	require.NoError(t, users.Save(ctx, u))
	authenticationtest.Credential(t, credentials, hasher, u.ID(), password, false, testNow)
	return u
}

func (f *testFixture) loginCookie(t *testing.T, emailStr, password string) *http.Cookie {
	t.Helper()
	body := map[string]string{"email": emailStr, "password": password}
	res := f.do(t, http.MethodPost, "/sessions", body, nil)
	require.Equal(t, http.StatusOK, res.Code, "login should succeed: %s", res.Body.String())
	for _, c := range res.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("login did not set session cookie")
	return nil
}

func (f *testFixture) do(t *testing.T, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func (f *testFixture) doBearer(t *testing.T, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequestWithContext(context.Background(), method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func (f *testFixture) issueToken(t *testing.T, cookie *http.Cookie, scopes ...string) string {
	t.Helper()
	res := f.do(t, http.MethodPost, "/me/tokens", map[string]any{"name": "ci", "scopes": scopes}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	var body struct {
		Token string `json:"token"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.NotEmpty(t, body.Token)
	return body.Token
}

func mustDecode(t *testing.T, body []byte, dst any) {
	t.Helper()
	require.NoError(t, json.Unmarshal(body, dst))
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}

type movingClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *movingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *movingClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(by)
}

type failingCaseFileSaves struct {
	*memcasefile.CaseFileRepository
	err error
}

func (saves *failingCaseFileSaves) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	if saves.err != nil {
		return saves.err
	}
	if err := saves.CaseFileRepository.Save(ctx, caseFile); err != nil {
		return fmt.Errorf("save the case file of the fixture: %w", err)
	}
	return nil
}
