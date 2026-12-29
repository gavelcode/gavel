package v1integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	"github.com/usegavel/gavel/apps/server/internal/servertest"
	authadmit "github.com/usegavel/gavel/core/authentication/application/admit"
	authchangepw "github.com/usegavel/gavel/core/authentication/application/changepassword"
	authcreateuser "github.com/usegavel/gavel/core/authentication/application/createuser"
	authissuetoken "github.com/usegavel/gavel/core/authentication/application/issuetoken"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	authlogin "github.com/usegavel/gavel/core/authentication/application/login"
	authrevoketoken "github.com/usegavel/gavel/core/authentication/application/revoketoken"
	"github.com/usegavel/gavel/core/authentication/application/temporarypassword"
	"github.com/usegavel/gavel/core/authentication/application/unfinishedmember"
	"github.com/usegavel/gavel/core/authentication/authenticationtest"
	memauth "github.com/usegavel/gavel/core/authentication/infrastructure/memory"
	authenticationv1 "github.com/usegavel/gavel/core/authentication/userinterface/api"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	evidencevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefinder"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefileprojectids "github.com/usegavel/gavel/core/casefile/infrastructure/projectids"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	opsv1 "github.com/usegavel/gavel/core/platform/userinterface/api/ops"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingmemory "github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	pleadingprojectids "github.com/usegavel/gavel/core/pleading/infrastructure/projectids"
	pleadingv1 "github.com/usegavel/gavel/core/pleading/userinterface/api"
	"github.com/usegavel/gavel/core/project/application/adoptinitialgate"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectgetid "github.com/usegavel/gavel/core/project/application/getid"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/updatedefaultbranch"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectv1 "github.com/usegavel/gavel/core/project/userinterface/api"
)

type repoBackedCaseFileFinder struct {
	repo *memcasefile.CaseFileRepository
}

func (finder *repoBackedCaseFileFinder) GetByID(ctx context.Context, tenantID tenantvo.TenantID, cfID valueobjects.CaseFileID) (*casefileget.CaseFileDetail, error) {
	caseFile, err := finder.repo.FindByID(ctx, tenantID, cfID)
	if err != nil {
		return nil, fmt.Errorf("find the case file %s: %w", cfID, err)
	}
	detail := &casefileget.CaseFileDetail{
		ID:        caseFile.ID().String(),
		ProjectID: caseFile.ProjectID().String(),
		CommitSHA: caseFile.CommitSHA().String(),
		Branch:    caseFile.Branch().String(),
		StartedAt: caseFile.StartedAt(),
		CreatedAt: caseFile.StartedAt(),
	}
	if v, ok := caseFile.Verdict(); ok {
		detail.VerdictOutcome = v.Outcome().String()
		for _, r := range v.Rulings() {
			detail.Rulings = append(detail.Rulings, casefileget.RulingView{
				Subtype: r.Subtype().String(),
				Passed:  r.Passed(),
				Detail:  r.Detail(),
				State:   r.State().String(),
			})
		}
	}
	for _, evItem := range caseFile.Evidences() {
		detail.Evidences = append(detail.Evidences, casefileget.EvidenceSummary{
			ID:          evItem.ID().String(),
			Subtype:     evItem.Subtype().String(),
			Source:      evItem.Source().String(),
			CollectedAt: evItem.CollectedAt(),
		})
		if fc, ok := evItem.Content().(finding.Content); ok {
			seen := len(fc.Findings())
			if detail.TotalFindings != nil {
				seen += *detail.TotalFindings
			}
			detail.TotalFindings = &seen
		}
		if cc, ok := evItem.Content().(coverage.Content); ok && cc.TotalLines() > 0 {
			pct := float64(cc.CoveredLines()) / float64(cc.TotalLines()) * 100
			detail.CoveragePercent = &pct
		}
	}
	return detail, nil
}

type emptyCaseFileSummaries struct{}

func (emptyCaseFileSummaries) List(context.Context, tenantvo.TenantID, casefilelist.Filters, int, int) ([]casefilelist.CaseFileSummary, int, error) {
	return nil, 0, nil
}

func (finder *repoBackedCaseFileFinder) List(_ context.Context, _ tenantvo.TenantID, _ findinglist.Filters, _, _ int) ([]findinglist.FindingView, int, error) {
	return nil, 0, nil
}

type repoBackedProjectFinder struct {
	repo *keyIndexedProjects
}

func (finder *repoBackedProjectFinder) byKey(ctx context.Context, tenantID tenantvo.TenantID, rawKey string) (projectagg.Project, error) {
	key, err := projectvo.NewKey(rawKey)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, rawKey)
	}
	project, err := finder.repo.FindByKey(ctx, tenantID, key)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("find project by key: %w", err)
	}
	return project, nil
}

func (finder *repoBackedProjectFinder) IDOf(ctx context.Context, tenantID tenantvo.TenantID, key string) (string, error) {
	project, err := finder.byKey(ctx, tenantID, key)
	if err != nil {
		return "", err
	}
	return project.ID().String(), nil
}

func (finder *repoBackedProjectFinder) GetByKey(ctx context.Context, tenantID tenantvo.TenantID, key string) (*projectgetbykey.ProjectDetail, error) {
	project, err := finder.byKey(ctx, tenantID, key)
	if err != nil {
		return nil, err
	}
	rules := make([]projectgetbykey.QualityGateRuleView, 0, len(project.GatePolicy().Rules()))
	for _, rule := range project.GatePolicy().Rules() {
		rules = append(rules, projectgetbykey.QualityGateRuleView{Subtype: rule.Subtype(), StrategyType: rule.Strategy()})
	}
	return &projectgetbykey.ProjectDetail{
		ID:               project.ID().String(),
		Key:              project.Key().String(),
		Name:             project.Name().String(),
		DefaultBranch:    project.DefaultBranch().String(),
		TargetPattern:    project.Pattern().String(),
		QualityGateRules: rules,
		CreatedAt:        testNow,
	}, nil
}

func (finder *repoBackedProjectFinder) List(_ context.Context, _ tenantvo.TenantID, _, _ int) ([]projectlist.ProjectSummary, int, error) {
	return nil, 0, nil
}

func newServerModeServer(t *testing.T) (*httptest.Server, *memauth.SessionRepository) {
	t.Helper()
	ctx := context.Background()

	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	sessions := memauth.NewSessionRepository()
	tokens := memauth.NewAPITokenRepository()
	credentials := memauth.NewPasswordCredentialRepository()
	hasher := memauth.NewFakeHasher()
	secrets := memauth.NewFakeSecretGenerator()

	slug, err := tenantvo.NewSlug("default")
	require.NoError(t, err)
	defaultTenant, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Default"), testNow)
	require.NoError(t, err)
	defaultTenant.ClearEvents()
	require.NoError(t, tenants.Save(ctx, defaultTenant))

	email, err := uservo.NewEmail(adminEmail)
	require.NoError(t, err)
	admin, err := user.NewUser(defaultTenant.ID(), email, organizationtest.UserDisplayName(t, "Admin"), uservo.RoleAdmin, testNow)
	require.NoError(t, err)
	admin.ClearEvents()
	require.NoError(t, users.Save(ctx, admin))
	authenticationtest.Credential(t, credentials, hasher, admin.ID(), adminPassword, false, testNow)

	loginH := authlogin.NewHandler(context.Background(), servertest.Members(tenants, users), credentials, sessions, hasher, secrets, time.Now)
	changePwH := authchangepw.NewHandler(credentials, hasher, time.Now)
	issueTokenH := authissuetoken.NewHandler(servertest.Members(tenants, users), credentials, tokens, secrets)
	revokeTokenH := authrevoketoken.NewHandler(tokens)
	listTokensH := authlistmytokens.NewHandler(memauth.NewAPITokenFinder(tokens))
	createUserH := authcreateuser.NewHandler(servertest.Members(tenants, users), unfinishedmember.NewFinder(servertest.Members(tenants, users)), temporarypassword.NewGiver(servertest.Members(tenants, users), credentials, hasher))
	resolveH := authenticationv1.NewPrincipalResolver(authadmit.NewHandler(servertest.Members(tenants, users), credentials, sessions, tokens, slog.New(slog.DiscardHandler)))

	clock := func() time.Time { return testNow }

	projRepo := newKeyIndexedProjects()
	projFinder := &repoBackedProjectFinder{repo: projRepo}
	projListH := projectlist.NewHandler(projFinder, noAnalyses{})
	projGetH := projectgetbykey.NewHandler(projFinder, noAnalyses{})
	projIDH := projectgetid.NewHandler(projFinder)
	projCreateH := projectcreate.NewHandler(projRepo)
	projAdoptGateH := adoptinitialgate.NewHandler(projRepo)
	projUpdGateH := updatequalitygate.NewHandler(projRepo)
	projUpdDefaultBranchH := updatedefaultbranch.NewHandler(projRepo)

	cfRepo := memcasefile.NewCaseFileRepository()
	cfFinder := &repoBackedCaseFileFinder{repo: cfRepo}
	cfCreateH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), memcasefile.LocalRegistry{})
	cfIngestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	cfGetH := casefileget.NewHandler(cfFinder, everyProjectKnown{})
	cfListH := casefilelist.NewHandler(emptyCaseFileSummaries{}, noGavelspaceProjects{}, casefileprojectids.New(projIDH), everyProjectKnown{})
	findListH := findinglist.NewHandler(cfFinder, noGavelspaceProjects{}, everyProjectKnown{}, everyProjectOnMain{})
	baselineRepo := memcasefile.NewBaselineRepository()
	cfFinalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselineRepo, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselineRepo))

	plFileH := pleadingfile.NewHandler(pleadingmemory.NewPleadingRepository(), everyRunJudged{}, pleadingprojectids.New(projIDH))

	cookie := auth.SessionCookie{Name: sessionCookieName, Secure: false}
	authMw := auth.NewMiddleware(resolveH, cookie, clock, slog.New(slog.NewTextHandler(io.Discard, nil)), authenticationv1.PasswordChangeGate{})

	server := &apiv1.Server{
		CaseFileHandler: casefilev1.New(casefilev1.Deps{
			ListCaseFiles:    cfListH,
			GetCaseFile:      cfGetH,
			ListFindings:     findListH,
			GetBaseline:      getbaseline.NewHandler(judgingPolicies(projRepo), baselinefinder.New(baselineRepo), casefileprojectids.New(projIDH), memcasefile.LocalRegistry{}),
			CreateCaseFile:   cfCreateH,
			IngestEvidence:   cfIngestH,
			FinalizeCaseFile: cfFinalizeH,
			Now:              clock,
		}),
		AuthenticationHandler: authenticationv1.New(authenticationv1.Deps{
			Login:          loginH,
			ChangePassword: changePwH,
			IssueToken:     issueTokenH,
			RevokeToken:    revokeTokenH,
			ListMyTokens:   listTokensH,
			CreateUser:     createUserH,
			Cookie:         cookie,
			SessionTTL:     24 * time.Hour,
			DefaultTenant:  "default",
			Now:            clock,
		}),
		OpsHandler: opsv1.New(),
		PleadingHandler: pleadingv1.New(pleadingv1.Deps{
			FilePleading: plFileH,
		}),
		ProjectHandler: projectv1.New(projectv1.Deps{
			ListProjects:               projListH,
			CreateProject:              projCreateH,
			GetProject:                 projGetH,
			AdoptProjectQualityGate:    projAdoptGateH,
			UpdateProjectQualityGate:   projUpdGateH,
			UpdateProjectDefaultBranch: projUpdDefaultBranchH,
		}),
	}
	mux := apiv1.NewMux(server, authMw, slog.New(slog.NewTextHandler(io.Discard, nil)))

	root := chi.NewRouter()
	root.Mount("/api/v1", mux)
	ts := httptest.NewServer(root)
	t.Cleanup(ts.Close)
	return ts, sessions
}

func serverModeLogin(t *testing.T, testServer *httptest.Server, scopes ...string) string {
	t.Helper()
	loginReq := `{"email":"` + adminEmail + `","password":"` + adminPassword + `"}`
	loginHTTP, err := http.NewRequestWithContext(t.Context(), http.MethodPost, testServer.URL+"/api/v1/sessions", bytes.NewBufferString(loginReq))
	require.NoError(t, err)
	loginHTTP.Header.Set("Content-Type", "application/json")
	resp, err := testServer.Client().Do(loginHTTP)
	require.NoError(t, err)
	defer func() { require.NoError(t, resp.Body.Close()) }()
	require.Equal(t, 200, resp.StatusCode)

	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	require.NotNil(t, sessionCookie)

	tokenBody, err := json.Marshal(map[string]any{"name": "ci", "scopes": scopes})
	require.NoError(t, err)
	tokenReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, testServer.URL+"/api/v1/me/tokens", bytes.NewBuffer(tokenBody))
	require.NoError(t, err)
	tokenReq.Header.Set("Content-Type", "application/json")
	tokenReq.AddCookie(sessionCookie)
	tokenResp, err := testServer.Client().Do(tokenReq)
	require.NoError(t, err)
	defer func() { require.NoError(t, tokenResp.Body.Close()) }()
	require.Equal(t, 201, tokenResp.StatusCode)

	var tokenResult struct{ Token string }
	require.NoError(t, json.NewDecoder(tokenResp.Body).Decode(&tokenResult))
	return tokenResult.Token
}

type judgedRun struct {
	sendtoserver.Judgement
	CaseFileID string
}

type runSpec struct {
	branch    string
	commit    string
	evidences []evidencedto.Evidence
	report    sendtoserver.Report
	fresh     bool
	startedAt time.Time
}

func submitRun(t *testing.T, cli *gavelserver.Client, project sendtoserver.ProjectInfo, spec runSpec) judgedRun {
	t.Helper()
	ctx := context.Background()
	if spec.report.Tests == "" {
		spec.report.Tests = "passed"
	}
	if spec.branch == "" {
		spec.branch = "main"
	}
	if spec.commit == "" {
		spec.commit = "abc123"
	}
	if spec.startedAt.IsZero() {
		spec.startedAt = testNow
	}
	caseFileID, err := cli.OpenCaseFile(ctx, project.ID, spec.commit, spec.branch, spec.startedAt, spec.fresh, nil)
	require.NoError(t, err)
	for _, evidence := range spec.evidences {
		require.NoError(t, cli.IngestEvidence(ctx, caseFileID, evidence))
	}
	judgement, err := cli.Finalize(ctx, caseFileID, spec.report)
	require.NoError(t, err)
	return judgedRun{Judgement: judgement, CaseFileID: caseFileID}
}

func newProject(t *testing.T, cli *gavelserver.Client, key, defaultBranch string, rules ...sendtoserver.GateRule) sendtoserver.ProjectInfo {
	t.Helper()
	ctx := context.Background()
	project, err := cli.CreateProject(ctx, key, key, "//"+key+"/...", defaultBranch)
	require.NoError(t, err)
	if len(rules) > 0 {
		require.NoError(t, cli.AdoptGate(ctx, key, sendtoserver.Gate{Rules: rules}))
	}
	return project
}

func zeroTolerance(subtype string, extra ...func(*sendtoserver.GateRule)) sendtoserver.GateRule {
	rule := sendtoserver.GateRule{Subtype: subtype, Strategy: "zero_tolerance"}
	for _, apply := range extra {
		apply(&rule)
	}
	return rule
}

func withMinResolved(n int) func(*sendtoserver.GateRule) {
	return func(rule *sendtoserver.GateRule) { rule.MinResolved = &n }
}

func maxErrors(max float64) sendtoserver.GateRule {
	return sendtoserver.GateRule{
		Subtype: "code_quality", Strategy: "count_by_severity",
		Thresholds: map[string]float64{"maxError": max, "maxWarning": 1000, "maxNote": 1000},
	}
}

func findings(severity string, fingerprints ...string) evidencedto.Evidence {
	items := make([]evidencedto.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		items = append(items, evidencedto.Finding{
			Tool: "golangci-lint", RuleID: "errcheck", Severity: severity,
			FilePath: "main.go", Line: 1, Message: "unchecked error", FingerprintID: fingerprint,
		})
	}
	return evidencedto.Evidence{Subtype: "code_quality", Source: "golangci-lint", CollectedAt: testNow, Findings: items}
}

func architecture(violations ...evidencedto.Violation) evidencedto.Evidence {
	return evidencedto.Evidence{Subtype: "architecture", Source: "archtest", CollectedAt: testNow, Architecture: &evidencedto.Architecture{Violations: violations}}
}

func violation(source string) evidencedto.Violation {
	return evidencedto.Violation{Rule: "layer", SourcePkg: source, TargetPkg: "domain", Message: "forbidden import"}
}

func toolFailure(tool, reason string) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype: "tool_execution", Source: tool, CollectedAt: testNow,
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{Tool: tool, Reason: reason}}},
	}
}

func rulingOf(t *testing.T, run judgedRun, subtype string) sendtoserver.Ruling {
	t.Helper()
	for _, ruling := range run.Verdict.Rulings {
		if ruling.Subtype == subtype {
			return ruling
		}
	}
	require.Failf(t, "ruling missing", "no %s ruling in %+v", subtype, run.Verdict.Rulings)
	return sendtoserver.Ruling{}
}

func serverUp(t *testing.T) (*httptest.Server, string, *gavelserver.Client) {
	t.Helper()
	testServer, _ := newServerModeServer(t)
	token := serverModeLogin(t, testServer, "ingest", "project_sync")
	return testServer, token, newServerClient(t, testServer.URL, token)
}

func TestServerMode_SubmitAndJudge(t *testing.T) {
	testServer, _, cli := serverUp(t)
	project := newProject(t, cli, "myapp", "", maxErrors(0))

	run := submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("warning", "fp-001")}})

	assert.Equal(t, "pass", run.Verdict.Outcome)
	stored := fetchCaseFile(t, testServer, run.CaseFileID)
	assert.Equal(t, "pass", stored.VerdictOutcome)
	assert.Equal(t, 1, stored.TotalFindings)
}

func TestServerMode_FirstContactCreatesTheProjectAndItsGateOnce(t *testing.T) {
	_, _, cli := serverUp(t)
	ctx := context.Background()

	_, err := cli.FindProject(ctx, "nonexistent")
	require.ErrorIs(t, err, sendtoserver.ErrProjectNotFound)

	created := newProject(t, cli, "synced", "master", maxErrors(0))
	found, err := cli.FindProject(ctx, "synced")

	require.NoError(t, err)
	assert.Equal(t, sendtoserver.ProjectInfo{ID: created.ID, DefaultBranch: "master", HasGate: true}, found)
	err = cli.AdoptGate(ctx, "synced", sendtoserver.Gate{Rules: []sendtoserver.GateRule{zeroTolerance("secrets")}})
	require.ErrorIs(t, err, sendtoserver.ErrGateAlreadySet)
}

func TestServerMode_FilePleading(t *testing.T) {
	_, _, cli := serverUp(t)
	newProject(t, cli, "prtest", "")

	err := cli.FilePleading(context.Background(), sendtoserver.PleadingFiling{
		Project: "prtest", Number: 42, Title: "Fix the bug", Petitioner: "dev",
		SourceBranch: "feature/fix", TargetBranch: "main", CommitSHA: "abc123", RunBranch: "feature/fix",
	})

	require.NoError(t, err)
}

func TestServerMode_FilingTheSamePullRequestAgainIsNotAnError(t *testing.T) {
	_, _, cli := serverUp(t)
	newProject(t, cli, "prtwice", "")
	filing := sendtoserver.PleadingFiling{
		Project: "prtwice", Number: 7, Title: "Fix", Petitioner: "dev",
		SourceBranch: "feature", TargetBranch: "main", CommitSHA: "abc123", RunBranch: "feature",
	}

	require.NoError(t, cli.FilePleading(context.Background(), filing))
	filing.CommitSHA = "def456"
	require.NoError(t, cli.FilePleading(context.Background(), filing))
}

func TestServerMode_AControlCharacterInTheRunBranchIsRefusedWithTheReason(t *testing.T) {
	_, _, cli := serverUp(t)
	newProject(t, cli, "prbad", "")

	err := cli.FilePleading(context.Background(), sendtoserver.PleadingFiling{
		Project: "prbad", Number: 1, Title: "Fix", Petitioner: "dev",
		SourceBranch: "feature", TargetBranch: "main", CommitSHA: "abc123", RunBranch: "fea\nture",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "status 400")
	assert.Contains(t, err.Error(), "run branch")
}

func TestServerMode_TheGateOfTheServerDecidesNotWhatTheClientWouldHaveJudged(t *testing.T) {
	_, _, cli := serverUp(t)
	strict := newProject(t, cli, "strict", "", maxErrors(0))
	lenient := newProject(t, cli, "lenient", "", maxErrors(5))
	threeErrors := []evidencedto.Evidence{findings("error", "fp-1", "fp-2", "fp-3")}

	failing := submitRun(t, cli, strict, runSpec{evidences: threeErrors})
	passing := submitRun(t, cli, lenient, runSpec{evidences: threeErrors})

	assert.Equal(t, "fail", failing.Verdict.Outcome)
	assert.Equal(t, "pass", passing.Verdict.Outcome)
	assert.Equal(t, 3, failing.Counters.FindingsCount)
}

func TestServerMode_FindingsOfTheDefaultBranchBaselineDoNotCount(t *testing.T) {
	_, _, cli := serverUp(t)
	project := newProject(t, cli, "ratchet", "", maxErrors(0))
	submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("error", "fp-old")}})

	known := submitRun(t, cli, project, runSpec{commit: "c2", evidences: []evidencedto.Evidence{findings("error", "fp-old")}})
	added := submitRun(t, cli, project, runSpec{commit: "c3", evidences: []evidencedto.Evidence{findings("error", "fp-old", "fp-new")}})

	assert.Equal(t, "pass", known.Verdict.Outcome)
	assert.Equal(t, 1, known.Counters.ExistingCount)
	assert.Equal(t, "fail", added.Verdict.Outcome)
	assert.Equal(t, 1, added.Counters.NewCount)
}

func TestServerMode_ASlowRunOfAnOlderCommitDoesNotMoveTheBaselineBack(t *testing.T) {
	_, _, cli := serverUp(t)
	project := newProject(t, cli, "slow", "", maxErrors(1000))
	newer := runSpec{commit: "newer", startedAt: testNow.Add(-1 * time.Hour), evidences: []evidencedto.Evidence{findings("error", "fp-newer")}}
	older := runSpec{commit: "older", startedAt: testNow.Add(-2 * time.Hour), evidences: []evidencedto.Evidence{findings("error", "fp-older")}}

	submitRun(t, cli, project, newer)
	submitRun(t, cli, project, older)

	baseline, err := cli.FetchBaseline(context.Background(), "slow")
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-newer"}, baseline.Fingerprints[evidencevo.SubtypeCodeQuality])
}

func TestServerMode_OnlyArchitectureViolationsNotInTheBaselineCount(t *testing.T) {
	_, _, cli := serverUp(t)
	rule := sendtoserver.GateRule{Subtype: "architecture", Strategy: "max_violations", Thresholds: map[string]float64{"max": 0}}
	project := newProject(t, cli, "arch", "", rule)
	submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{architecture(violation("api"))}})

	known := submitRun(t, cli, project, runSpec{commit: "c2", evidences: []evidencedto.Evidence{architecture(violation("api"))}})
	added := submitRun(t, cli, project, runSpec{commit: "c3", evidences: []evidencedto.Evidence{architecture(violation("api"), violation("web"))}})

	assert.Equal(t, "pass", known.Verdict.Outcome)
	assert.Equal(t, "fail", added.Verdict.Outcome)
	assert.Contains(t, rulingOf(t, added, "architecture").Detail, "1 violations (max 0)")
}

func TestServerMode_AnIncompleteAnalysisFailsAndLeavesTheBaselineAlone(t *testing.T) {
	_, _, cli := serverUp(t)
	project := newProject(t, cli, "incomplete", "", maxErrors(5))
	submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("error", "fp-a")}})

	broken := submitRun(t, cli, project, runSpec{commit: "c2", evidences: []evidencedto.Evidence{
		findings("error", "fp-b"), toolFailure("bazel", "some targets failed to build, so they were not analyzed"),
	}})
	after := submitRun(t, cli, project, runSpec{commit: "c3", evidences: []evidencedto.Evidence{findings("error", "fp-a")}})

	assert.Equal(t, "fail", broken.Verdict.Outcome)
	assert.Contains(t, rulingOf(t, broken, "tool_execution").Detail, "failed to build")
	assert.Equal(t, "pass", after.Verdict.Outcome)
	assert.Equal(t, 1, after.Counters.ExistingCount, "the failed run did not replace the baseline")
	assert.Zero(t, after.Counters.NewCount)
}

func TestServerMode_TheSameBranchPushedTwiceIsJudgedAgainstTheDefaultBranchBothTimes(t *testing.T) {
	_, _, cli := serverUp(t)
	project := newProject(t, cli, "minresolved", "", zeroTolerance("code_quality", withMinResolved(1)))
	submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("error", "fp-a", "fp-b")}})
	fixed := []evidencedto.Evidence{findings("error", "fp-a")}

	first := submitRun(t, cli, project, runSpec{branch: "feature", commit: "f1", evidences: fixed})
	second := submitRun(t, cli, project, runSpec{branch: "feature", commit: "f2", evidences: fixed})

	assert.Equal(t, "pass", first.Verdict.Outcome)
	assert.Equal(t, "pass", second.Verdict.Outcome)
	assert.Equal(t, first.Verdict.Rulings, second.Verdict.Rulings)
	assert.Equal(t, first.Counters.ResolvedCount, second.Counters.ResolvedCount)
}

func TestServerMode_AProjectWhoseDefaultBranchIsMasterIsJudgedAgainstMaster(t *testing.T) {
	_, _, cli := serverUp(t)
	project := newProject(t, cli, "legacy", "master", maxErrors(0))
	seeded := submitRun(t, cli, project, runSpec{branch: "master", evidences: []evidencedto.Evidence{findings("error", "fp-old")}})

	feature := submitRun(t, cli, project, runSpec{branch: "feature", commit: "f1", evidences: []evidencedto.Evidence{findings("error", "fp-old")}})
	onMain := submitRun(t, cli, project, runSpec{branch: "main", commit: "m1", evidences: []evidencedto.Evidence{findings("error", "fp-old")}})

	assert.Equal(t, "fail", seeded.Verdict.Outcome, "the first run has no baseline, so everything is new")
	assert.Equal(t, "pass", feature.Verdict.Outcome)
	assert.Equal(t, 1, feature.Counters.ExistingCount)
	assert.Equal(t, "pass", onMain.Verdict.Outcome, "main is not the default branch here, so it is judged against master like any branch")
}

func TestServerMode_AFreshEvaluationJudgesEverythingAndLeavesTheBaselineAlone(t *testing.T) {
	_, _, cli := serverUp(t)
	project := newProject(t, cli, "absolute", "", maxErrors(0))
	submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("error", "fp-old")}})
	old := []evidencedto.Evidence{findings("error", "fp-old")}

	absolute := submitRun(t, cli, project, runSpec{commit: "c2", fresh: true, evidences: old})
	relative := submitRun(t, cli, project, runSpec{commit: "c3", evidences: old})

	assert.Equal(t, "fail", absolute.Verdict.Outcome)
	assert.False(t, absolute.Counters.HasTracking)
	assert.Equal(t, "pass", relative.Verdict.Outcome)
}

func TestServerMode_ARuleWhoseEvidenceWasNotSentFailsAndAnEmptyEvidenceCounts(t *testing.T) {
	_, _, cli := serverUp(t)
	rule := sendtoserver.GateRule{Subtype: "architecture", Strategy: "max_violations", Thresholds: map[string]float64{"max": 0}}
	project := newProject(t, cli, "unevidenced", "", rule, maxErrors(0))

	missing := submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("note")}})
	clean := submitRun(t, cli, project, runSpec{commit: "c2", evidences: []evidencedto.Evidence{findings("note"), architecture()}})

	assert.Equal(t, "fail", missing.Verdict.Outcome)
	assert.Equal(t, "no architecture evidence was submitted", rulingOf(t, missing, "architecture").Detail)
	assert.Equal(t, "pass", clean.Verdict.Outcome)
}

func TestServerMode_ViolationsOfEveryArchitectureEvidenceCount(t *testing.T) {
	_, _, cli := serverUp(t)
	rule := sendtoserver.GateRule{Subtype: "architecture", Strategy: "max_violations", Thresholds: map[string]float64{"max": 0}}
	project := newProject(t, cli, "twoarch", "", rule)

	run := submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{architecture(), architecture(violation("api"))}})

	assert.Equal(t, "fail", run.Verdict.Outcome)
}

func TestServerMode_ALicenseRuleWithoutLicenseEvidenceFails(t *testing.T) {
	_, _, cli := serverUp(t)
	rule := sendtoserver.GateRule{Subtype: "license", Strategy: "forbidden_list", Forbidden: []string{"GPL-3.0"}}
	project := newProject(t, cli, "licensed", "", rule)

	run := submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("note", "fp-1")}})

	assert.Equal(t, "fail", run.Verdict.Outcome)
	assert.Equal(t, "no license evidence was submitted", rulingOf(t, run, "license").Detail)
}

func TestServerMode_WhatTheClientCouldNotMeasureFailsTheRulesThatNeedIt(t *testing.T) {
	_, _, cli := serverUp(t)
	rule := sendtoserver.GateRule{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 80}}
	project := newProject(t, cli, "unmeasured", "", rule)

	run := submitRun(t, cli, project, runSpec{evidences: []evidencedto.Evidence{findings("error")}, report: sendtoserver.Report{Tests: "failed", CoverageGap: "tests_failed"}})

	assert.Equal(t, "fail", run.Verdict.Outcome)
	assert.Contains(t, rulingOf(t, run, "coverage").Detail, "coverage was not measured")
	assert.Equal(t, "tests failed", rulingOf(t, run, "tests").Detail)
}

func TestServerMode_ARunWithoutEvidenceIsNotApproved(t *testing.T) {
	testServer, token, cli := serverUp(t)
	project := newProject(t, cli, "nothing", "")
	caseFileID, err := cli.OpenCaseFile(context.Background(), project.ID, "abc123", "main", testNow, false, nil)
	require.NoError(t, err)
	finalize := func() *http.Response {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, testServer.URL+"/api/v1/casefiles/"+caseFileID+"/finalize", bytes.NewBufferString(`{"tests":"passed"}`))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := testServer.Client().Do(req)
		require.NoError(t, err)
		return resp
	}

	first := finalize()
	defer closeBody(t, first.Body)
	again := finalize()
	defer closeBody(t, again.Body)

	assert.Equal(t, http.StatusConflict, first.StatusCode)
	assert.Equal(t, http.StatusConflict, again.StatusCode)
}

func TestServerMode_ABodyFromAnOutdatedCLIIsRefusedWithAnExplanation(t *testing.T) {
	testServer, token, cli := serverUp(t)
	project := newProject(t, cli, "outdated", "")
	caseFileID, err := cli.OpenCaseFile(context.Background(), project.ID, "abc123", "main", testNow, false, nil)
	require.NoError(t, err)
	body := `{"verdict":{"outcome":"pass","evaluated_at":"2026-01-01T00:00:00Z"},"counters":{"findings_count":0,"coverage_percent":0,"new_count":0,"existing_count":0,"resolved_count":0,"has_tracking":false}}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, testServer.URL+"/api/v1/casefiles/"+caseFileID+"/finalize", bytes.NewBufferString(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := testServer.Client().Do(req)
	require.NoError(t, err)
	defer closeBody(t, resp.Body)

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	var problem struct {
		Title string `json:"title"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&problem))
	assert.Contains(t, problem.Title, "judges the run itself")
	assert.Contains(t, problem.Title, "update the gavel CLI")
}

func TestServerMode_RoundTrip_DashboardSeesTheVerdictOfTheServer(t *testing.T) {
	testServer, _, cli := serverUp(t)
	rule := sendtoserver.GateRule{Subtype: "coverage", Strategy: "min_percentage", Thresholds: map[string]float64{"min": 80}}
	project := newProject(t, cli, "roundtrip", "", maxErrors(0), rule)

	run := submitRun(t, cli, project, runSpec{commit: "commit-rt", evidences: []evidencedto.Evidence{
		findings("error", "fp-rt-1", "fp-rt-2"),
		{Subtype: "coverage", Source: "go-coverage", CollectedAt: testNow, Coverage: &evidencedto.Coverage{TotalLines: 200, CoveredLines: 170}},
	}})

	assert.Equal(t, "fail", run.Verdict.Outcome)
	stored := fetchCaseFile(t, testServer, run.CaseFileID)
	assert.Equal(t, "fail", stored.VerdictOutcome)
	assert.Equal(t, 2, stored.TotalFindings)
	judged := make([]sendtoserver.Ruling, 0, len(run.Verdict.Rulings))
	for _, ruling := range run.Verdict.Rulings {
		require.NotNil(t, ruling.FailedForWhatIsNew, "the answer of the judgement says it: %s", ruling.Subtype)
		ruling.FailedForWhatIsNew = nil
		judged = append(judged, ruling)
	}
	assert.Equal(t, judged, toRulings(stored))
}

func toRulings(stored storedCaseFile) []sendtoserver.Ruling {
	rulings := make([]sendtoserver.Ruling, 0, len(stored.Rulings))
	for _, ruling := range stored.Rulings {
		rulings = append(rulings, sendtoserver.Ruling{Subtype: ruling.Subtype, Passed: ruling.Passed, Detail: ruling.Detail, State: ruling.State})
	}
	return rulings
}

type storedCaseFile struct {
	VerdictOutcome string `json:"verdict_outcome"`
	TotalFindings  int    `json:"total_findings"`
	Rulings        []struct {
		Subtype string `json:"subtype"`
		Passed  bool   `json:"passed"`
		Detail  string `json:"detail"`
		State   string `json:"state"`
	} `json:"rulings"`
}

func fetchCaseFile(t *testing.T, server *httptest.Server, caseFileID string) storedCaseFile {
	t.Helper()
	reader := serverModeLogin(t, server, "read")
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/api/v1/casefiles/"+caseFileID, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+reader)
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer closeBody(t, resp.Body)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var stored storedCaseFile
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&stored))
	return stored
}

func closeBody(t *testing.T, body io.Closer) {
	t.Helper()
	assert.NoError(t, body.Close())
}

func newServerClient(t *testing.T, serverURL, token string) *gavelserver.Client {
	t.Helper()
	client, err := gavelserver.New(serverURL, token)
	require.NoError(t, err)
	return client
}
