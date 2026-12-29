package judge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceworkspace"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectgate"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/casefile/infrastructure/verdictfile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/workspacefiles"
	"github.com/usegavel/gavel/core/casefile/judgeworkspacetest"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/openworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/registerdeclared"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	declarationvo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/projectregistry"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

const (
	testDefaultBranch = "main"
	lintVerb          = "lint"
)

type stubSourceContext struct{}

func (s stubSourceContext) CommitSHA(_ context.Context, _ string) (string, error) {
	return "abc123", nil
}
func (s stubSourceContext) Branch(_ context.Context, _ string) (string, error) {
	return testDefaultBranch, nil
}

type stubFindingsParser struct {
	results []parsefind.Parsed
}

func (p stubFindingsParser) Parse(_ context.Context, _ []byte) ([]parsefind.Parsed, error) {
	return p.results, nil
}

type stubCoverageParser struct {
	result parsecov.Parsed
}

func (p stubCoverageParser) Parse(_ context.Context, _ []byte) (parsecov.Parsed, error) {
	return p.result, nil
}

func newTestDeps() deps {
	projectRepo := projectmemory.NewProjectRepository()
	caseFileRepo := casefilememory.NewCaseFileRepository()
	baselines := casefiletest.NewBaselines()

	createCFHandler := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo), casefilememory.LocalRegistry{})
	ingestEvHandler := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	finalizeHandler := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, recordbaseline.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines))
	submitHandler := submit.NewHandler(createCFHandler, ingestEvHandler, finalizeHandler)

	return deps{
		submitH:          submitHandler,
		collectEvH:       nil,
		baselines:        baselines,
		resolveWorkspace: stubWorkspaceResolver,
		source:           stubSourceContext{},
		validate:         nil,
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

type stubStructureVerifier struct{}

func (s stubStructureVerifier) VerifyStructure(_ string) ([]string, error) { return nil, nil }
func (s stubStructureVerifier) VerifyTooling(string, map[string][]string) ([]string, error) {
	return nil, nil
}

var _ judgeworkspace.SourceContext = stubSourceContext{}
var _ parsefind.Parser = stubFindingsParser{}
var _ parsecov.Parser = stubCoverageParser{}

type stubSourceCode struct{}

func (stubSourceCode) HoldsFile(string, string) bool { return false }

func (stubSourceCode) DeclaresItselfGenerated(string, string) (bool, error) { return false, nil }
func (stubSourceCode) ExecutableLinesOf(string, string) ([]int, error)      { return nil, nil }

func stubWorkspaceResolver() (string, error) { return "/tmp/workspace", nil }

var _ judgeworkspace.StructureVerifier = stubStructureVerifier{}

func TestNewCommand_ReturnsCobraCommand(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	assert.Equal(t, "judge", cmd.Use)
	assert.NotNil(t, cmd.RunE)
}

func TestNewCommand_HasNoGavelspaceFlag(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	assert.Nil(t, cmd.Flags().Lookup("gavelspace"))
}

func TestNewCommand_RejectsLintOnlyFlags(t *testing.T) {
	for _, flagName := range []string{"quick", "affected", "target-file", "base-ref"} {
		t.Run(flagName, func(t *testing.T) {
			dependencies := newTestDeps()
			cmd := NewCommand(runnerOf(dependencies))

			assert.Nil(t, cmd.Flags().Lookup(flagName))
			assert.Nil(t, cmd.Flags().ShorthandLookup("q"))
		})
	}
}

func TestNewCommand_UnknownQuickFlagIsRejected(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--quick"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown flag: --quick")
}

func TestNewCommand_HasProjectFlag(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	flag := cmd.Flags().Lookup("project")
	require.NotNil(t, flag)
	assert.Equal(t, "", flag.DefValue)
}

func TestNewCommand_HasAbsoluteFlag(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	flag := cmd.Flags().Lookup("absolute")
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
}

func TestNewCommand_HasRequireSubmitFlag(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	flag := cmd.Flags().Lookup("require-submit")
	require.NotNil(t, flag)
	assert.Equal(t, "false", flag.DefValue)
}

func TestNewCommand_HasOutputSARIFFlag(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	flag := cmd.Flags().Lookup("output-sarif")
	require.NotNil(t, flag)
	assert.Equal(t, "", flag.DefValue)
}

func TestEnvOrDefault_UsesEnvVar(t *testing.T) {
	t.Setenv("GAVEL_SERVER_URL", "http://test-server")

	got := envOrDefault("GAVEL_SERVER_URL", "fallback")

	assert.Equal(t, "http://test-server", got)
}

type stubRegistrar struct{}

func (stubRegistrar) Register(context.Context, declaredworkspace.Request) (declaredworkspace.Workspace, error) {
	return declaredworkspace.Workspace{}, nil
}

func TestNewRunner_PanicsOnNilWorkspaceResolver(t *testing.T) {
	handler := runnerOf(newTestDeps()).handler
	assert.PanicsWithValue(t, "judge: WorkspaceResolver must not be nil", func() {
		NewRunner(handler, nil, nil)
	})
}

func TestNewRunner_PanicsOnNilHandler(t *testing.T) {
	assert.PanicsWithValue(t, "judge: Handler must not be nil", func() {
		NewRunner(nil, stubWorkspaceResolver, nil)
	})
}

type fakeFinder struct {
	gavelspace  gavelspaceagg.Gavelspace
	projects    []projectagg.Project
	server      gavelspacevo.ServerConfig
	plans       map[projectvo.ProjectID]analysisplan.Plan
	declaration *loadgavelspace.Found
	err         error
}

func (f fakeFinder) Load(_, _ string) (loadgavelspace.Found, error) {
	if f.declaration != nil {
		return *f.declaration, f.err
	}
	declared, err := workspace.New(f.server, nil)
	if err != nil {
		return loadgavelspace.Found{}, fmt.Errorf("fake workspace: %w", err)
	}
	listed := make([]declaredproject.Project, 0, len(f.projects))
	for _, fixture := range f.projects {
		plan, planned := f.plans[fixture.ID()]
		if !planned {
			scope, err := projectvo.NewScope(fixture.Pattern(), nil)
			if err != nil {
				return loadgavelspace.Found{}, fmt.Errorf("fake scope: %w", err)
			}
			plan, err = analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
			if err != nil {
				return loadgavelspace.Found{}, fmt.Errorf("fake plan: %w", err)
			}
		}
		project, err := declaredproject.New(fixture.Name().String(), fixture.Pattern(), nil, nil, plan)
		if err != nil {
			return loadgavelspace.Found{}, fmt.Errorf("fake declared project: %w", err)
		}
		listed = append(listed, project)
	}
	projects := declaredproject.Projects{}
	for _, project := range listed {
		var err error
		projects, err = projects.Add(project)
		if err != nil {
			return loadgavelspace.Found{}, fmt.Errorf("fake declared projects: %w", err)
		}
	}
	built, err := declarationvo.New(f.gavelspace.ID(), projects, declared)
	if err != nil {
		return loadgavelspace.Found{}, fmt.Errorf("fake declaration: %w", err)
	}
	return loadgavelspace.Found{TenantID: f.gavelspace.TenantID(), Declaration: built}, f.err
}

type fixtureProjects struct {
	repository projectrepo.ProjectRepository
	fallback   *projectregistry.Registry
	byName     map[string]projectagg.Project
}

func newFixtureProjects(repository *projectmemory.ProjectRepository, fixtures []projectagg.Project) fixtureProjects {
	byName := make(map[string]projectagg.Project, len(fixtures))
	for _, fixture := range fixtures {
		byName[fixture.Name().String()] = fixture
	}
	return fixtureProjects{
		repository: repository,
		fallback:   projectregistry.New(projectcreate.NewHandler(repository)),
		byName:     byName,
	}
}

func (f fixtureProjects) Preview(tenantID tenant.TenantID, declared declaredproject.Project) (loadgavelspace.ProjectDraft, error) {
	fixture, known := f.byName[declared.Name()]
	if !known {
		draft, err := f.fallback.Preview(tenantID, declared)
		if err != nil {
			return loadgavelspace.ProjectDraft{}, fmt.Errorf("preview with the real rules: %w", err)
		}
		return draft, nil
	}
	languages := make([]string, 0, len(fixture.Languages()))
	for _, language := range fixture.Languages() {
		languages = append(languages, language.String())
	}
	var rules []loadgavelspace.GateRuleView
	for _, rule := range fixture.GatePolicy().Rules() {
		rules = append(rules, loadgavelspace.GateRuleView{
			Subtype: rule.Subtype(), Strategy: rule.Strategy(), Thresholds: rule.Thresholds(),
			Forbidden: rule.Forbidden(), MinResolved: rule.MinResolved(), MinDelta: rule.MinDelta(),
		})
	}
	return loadgavelspace.ProjectDraft{Key: fixture.Key().String(), DefaultBranch: fixture.DefaultBranch().String(), Languages: languages, GateRules: rules}, nil
}

func (f fixtureProjects) Register(ctx context.Context, tenantID tenant.TenantID, declared declaredproject.Project) (registerdeclared.Registered, error) {
	fixture, known := f.byName[declared.Name()]
	if !known {
		registered, err := f.fallback.Register(ctx, tenantID, declared)
		if err != nil {
			return registerdeclared.Registered{}, fmt.Errorf("register with the real registry: %w", err)
		}
		return registered, nil
	}
	if _, err := f.repository.FindByID(ctx, tenant.LocalTenantID, fixture.ID()); err != nil {
		if err := f.repository.Save(ctx, fixture); err != nil {
			return registerdeclared.Registered{}, fmt.Errorf("save fixture project: %w", err)
		}
	}
	return registerdeclared.Registered{ID: fixture.ID().String(), Key: fixture.Key().String()}, nil
}

type stubFindingsCollector struct{}

func (s stubFindingsCollector) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "empty", Data: []byte("{}")}}}, nil
}

type stubTargetResolver struct {
	ownerTarget string
	ownerErr    error
}

func (s *stubTargetResolver) FindOwnerTarget(_ context.Context, _, _ string) (string, error) {
	return s.ownerTarget, s.ownerErr
}

func (s *stubTargetResolver) ReadsFile(context.Context, string, string, string, map[string][]string, bool) (bool, error) {
	return true, nil
}

func newGavelspace(t *testing.T, name string) gavelspaceagg.Gavelspace {
	t.Helper()
	gs, err := gavelspaceagg.NewGavelspace(tenant.LocalTenantID, gavelspacetest.ID(t, name), gavelspacetest.Moment)
	require.NoError(t, err)
	return gs
}

func newProject(t *testing.T, key, pattern string) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, pattern), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func stubServerConnector(string, string, string) (judgeworkspace.RemoteServer, error) {
	return &fakeRemoteServer{}, nil
}

type stubSourceReaderImpl struct{}

func (stubSourceReaderImpl) ReadSource(_, _ string) ([]byte, error) { return nil, nil }

var stubSourceReader sendtoserver.SourceReader = stubSourceReaderImpl{}

type stubProjectGatesImpl struct{}

func (stubProjectGatesImpl) Enforce(context.Context, tenant.TenantID, projectvo.ProjectID, sendtoserver.Gate) error {
	return nil
}

var stubProjectGates preparegate.ProjectGates = stubProjectGatesImpl{}

func newRunDeps(t *testing.T, finder fakeFinder) deps {
	t.Helper()
	projectRepo := projectmemory.NewProjectRepository()
	caseFileRepo := casefilememory.NewCaseFileRepository()
	baselines := casefiletest.NewBaselines()

	findingsParser := stubFindingsParser{}
	coverageParser := stubCoverageParser{}

	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": findingsParser})
	coverageHandler := parsecov.NewHandler(map[string]parsecov.Parser{"lcov": coverageParser}, stubSourceCode{})

	createCFHandler := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo), casefilememory.LocalRegistry{})
	ingestEvHandler := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	finalizeHandler := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, recordbaseline.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines))
	submitHandler := submit.NewHandler(createCFHandler, ingestEvHandler, finalizeHandler)

	collectEvH := collectevidence.NewHandler(
		stubFindingsCollector{}, nil, nil,
		findingsHandler, coverageHandler, nil,
	)

	fixtures := newFixtureProjects(projectRepo, finder.projects)
	loadWsH := loadgavelspace.NewHandler(finder, fixtures, gavelspacetest.Tools{})
	registerH := registerdeclared.NewHandler(fixtures)

	for _, p := range finder.projects {
		require.NoError(t, projectRepo.Save(context.Background(), p))
	}

	return deps{
		submitH:          submitHandler,
		collectEvH:       collectEvH,
		registrar:        gavelspaceworkspace.New(openworkspace.NewHandler(loadWsH, registerH)),
		baselines:        baselines,
		resolveWorkspace: stubWorkspaceResolver,
		source:           stubSourceContext{},
		validate:         stubStructureVerifier{},
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
		connect:          stubServerConnector,
		sources:          stubSourceReader,
		projectGates:     projectgate.New(updatequalitygate.NewHandler(projectRepo)),
		verdicts:         verdictfile.Store{},
		files:            workspacefiles.Disk{},
	}
}

type refusingRegistry struct{ err error }

func (r refusingRegistry) Register(context.Context, tenant.TenantID, declaredproject.Project) (registerdeclared.Registered, error) {
	return registerdeclared.Registered{}, r.err
}

func TestRun_ARefusedRegistrationStopsTheRunBeforeAnyAnalysis(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}
	dependencies := newRunDeps(t, finder)
	dependencies.registrar = gavelspaceworkspace.New(openworkspace.NewHandler(loadgavelspace.NewHandler(finder, newFixtureProjects(projectmemory.NewProjectRepository(), finder.projects), gavelspacetest.Tools{}), registerdeclared.NewHandler(refusingRegistry{err: errors.New("duplicate project key: core")})))
	dependencies.collectEvH = nil
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()

	require.Error(t, err)
	assert.Equal(t, "load config: register project core: duplicate project key: core", err.Error())
}

type failingRegistrar struct{ err error }

func (f failingRegistrar) Register(context.Context, declaredworkspace.Request) (declaredworkspace.Workspace, error) {
	return declaredworkspace.Workspace{}, f.err
}

func TestRun_ABrokenConfigIsReportedAfterLoadConfigInTheWordsOfTheFile(t *testing.T) {
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test")})
	dependencies.registrar = failingRegistrar{err: errors.New(`load workspace: parse gavel config: projects[0] "web": pattern: invalid`)}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()

	require.Error(t, err)
	assert.Equal(t, `load config: load workspace: parse gavel config: projects[0] "web": pattern: invalid`, err.Error())
}

var sourcesTheTargetFileTestsAnalyse = []string{
	"main.go", "core/foo.go", "core/gen/api.go", "apps/web/main.ts", "packages/@acme/ui/button.tsx", "docs/site.md",
}

func writeGavelConfig(t *testing.T, workspace string) {
	t.Helper()
	gavelDir := filepath.Join(workspace, ".gavel")
	require.NoError(t, os.MkdirAll(gavelDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(gavelDir, "gavel.yaml"), []byte("name: test\n"), 0o644))
	for _, source := range sourcesTheTargetFileTestsAnalyse {
		path := filepath.Join(workspace, filepath.FromSlash(source))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("x\n"), 0o644))
	}
}

func newJudgeCommand(t *testing.T, finder fakeFinder, args ...string) (*bytes.Buffer, error) {
	t.Helper()
	dependencies := newRunDeps(t, finder)

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)

	err := cmd.Execute()
	return &buf, err
}

func TestRun_JSONOutput_SingleProject(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}}

	buf, err := newJudgeCommand(t, finder, "--json")

	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	require.Len(t, projects, 1)
	first := projects[0].(map[string]any)
	assert.Equal(t, "core", first["name"])
	assert.Equal(t, "pass", first["verdict"])
}

func TestRun_TextOutput_SingleProject(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}}

	buf, err := newJudgeCommand(t, finder)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
}

func TestRun_MultipleProjects(t *testing.T) {
	p1 := newProject(t, "core", "//core/...")
	p2 := newProject(t, "server", "//server/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{p1, p2}}

	buf, err := newJudgeCommand(t, finder)

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "core")
	assert.Contains(t, buf.String(), "server")
}

func TestRun_MultipleProjects_JSON(t *testing.T) {
	p1 := newProject(t, "core", "//core/...")
	p2 := newProject(t, "server", "//server/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{p1, p2}}

	buf, err := newJudgeCommand(t, finder, "--json")

	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Len(t, projects, 2)
}

func TestRun_WorkspaceResolverError(t *testing.T) {
	dependencies := newRunDeps(t, fakeFinder{})
	dependencies.resolveWorkspace = func() (string, error) { return "", errors.New("no workspace") }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestRun_LoadConfigError(t *testing.T) {
	finder := fakeFinder{err: errors.New("bad config")}
	_, err := newJudgeCommand(t, finder)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "load config")
	assert.NotContains(t, err.Error(), "riter")
}

func TestRun_GitInfoError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	dependencies.source = &failingSource{commitErr: errors.New("no git")}

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no git")
	assert.NotContains(t, err.Error(), "riter")
}

func TestRun_OutputSARIF(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}}

	sarifDir := t.TempDir()
	sarifPath := filepath.Join(sarifDir, "report.sarif")

	_, err := newJudgeCommand(t, finder, "--output-sarif="+sarifPath)

	require.NoError(t, err)
	_, statErr := os.Stat(sarifPath)
	assert.NoError(t, statErr)
}

func TestRun_AbsoluteSkipsBaseline(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}}

	_, err := newJudgeCommand(t, finder, "--absolute")

	require.NoError(t, err)
}

func TestRun_ProjectFilter(t *testing.T) {
	p1 := newProject(t, "core", "//core/...")
	p2 := newProject(t, "server", "//server/...")
	gs := newGavelspace(t, "test")
	finder := fakeFinder{gavelspace: gs, projects: []projectagg.Project{p1, p2}}

	buf, err := newJudgeCommand(t, finder, "--json", "--project=core")

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	assert.Len(t, projects, 1)
}

func TestRun_TargetFileResolvesOwner(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	dependencies.targetResolver = &stubTargetResolver{ownerTarget: "//core/lib:lib"}

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--target-file=main.go"})

	err := cmd.Execute()

	require.NoError(t, err)
}

func TestRun_TargetFileResolverError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	dependencies.targetResolver = &stubTargetResolver{ownerErr: errors.New("no target")}

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--target-file=main.go"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "find owner target")
}

func TestRun_TargetFileSkipsNonOwningProject(t *testing.T) {
	core := newProject(t, "core", "//core/...")
	web := newProject(t, "web", "//apps/web/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{core, web}})
	dependencies.targetResolver = &stubTargetResolver{ownerTarget: "//core/foo:bar"}

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--target-file=core/foo.go", "--json"})

	err := cmd.Execute()
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	projects := got["projects"].([]any)
	require.Len(t, projects, 1)
	assert.Equal(t, "core", projects[0].(map[string]any)["name"])
}

func newTargetFileRun(t *testing.T, ownerTarget string, finder fakeFinder, args ...string) (*bytes.Buffer, error) {
	t.Helper()
	dependencies := newRunDeps(t, finder)
	dependencies.targetResolver = &stubTargetResolver{ownerTarget: ownerTarget}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return &buf, fmt.Errorf("run lint: %w", err)
	}
	return &buf, nil
}

func TestRun_TargetFileInTheRootPackageOfTheProjectIsAnalysed(t *testing.T) {
	web := newProject(t, "web", "//apps/web/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{web}}

	buf, err := newTargetFileRun(t, "//apps/web:web", finder, "--target-file=apps/web/main.ts", "--json")

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Len(t, got["projects"].([]any), 1)
}

func TestRun_TargetFileOfAPackageNamedAsAnNpmScopeIsAnalysed(t *testing.T) {
	ui := newProject(t, "ui", "//packages/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{ui}}

	buf, err := newTargetFileRun(t, "//packages/@acme/ui:all", finder, "--target-file=packages/@acme/ui/button.tsx", "--json")

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Len(t, got["projects"].([]any), 1)
}

func TestRun_TargetFileNoProjectCoversIsAnError(t *testing.T) {
	core := newProject(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{core}}

	_, err := newTargetFileRun(t, "//docs:site", finder, "--target-file=docs/site.md", "--json")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no project covers")
	assert.Contains(t, err.Error(), "docs/site.md")
}

func TestRun_TargetFileExcludedByTheProjectIsAnError(t *testing.T) {
	core := newProject(t, "core", "//core/...")
	exclude, err := projectvo.NewTargetPattern("//core/gen/...")
	require.NoError(t, err)
	scope, err := projectvo.NewScope(core.Pattern(), []projectvo.TargetPattern{exclude})
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{core}, plans: map[projectvo.ProjectID]analysisplan.Plan{core.ID(): plan}}

	_, runErr := newTargetFileRun(t, "//core/gen:api", finder, "--target-file=core/gen/api.go", "--json")

	require.Error(t, runErr)
	assert.Contains(t, runErr.Error(), "excluded")
}

func newProjectWithGate(t *testing.T, key, pattern string) projectagg.Project {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, 0),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 0),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 0))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)

	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, pattern), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &p, gate, time.Now())
	return p
}

func TestRun_VerdictFail_ReturnsError(t *testing.T) {
	proj := newProjectWithGate(t, "core", "//core/...")
	gs := newGavelspace(t, "test")

	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	findingsParser := stubFindingsParser{
		results: []parsefind.Parsed{
			{RuleID: "R1", Severity: finding.SeverityError, FilePath: "a.go", Line: 1, Message: "m",
				Driver: "tool", ToolFingerprint: "fp-err-001"},
		},
	}
	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": findingsParser})

	dependencies.collectEvH = collectevidence.NewHandler(
		&findingsCollectorWithData{findings: findingsParser.results},
		nil, nil, findingsHandler, testCoverageHandler(), nil,
	)

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--absolute"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrVerdictFail)
}

type findingsCollectorWithData struct {
	findings []parsefind.Parsed
}

func (f *findingsCollectorWithData) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "test", Data: []byte(`{"runs":[]}`)}}}, nil
}

type countFailWriter struct {
	n   int
	max int
}

func (w *countFailWriter) Write(p []byte) (int, error) {
	if w.n >= w.max {
		return 0, errors.New("write failed")
	}
	w.n++
	return len(p), nil
}

func TestEmitResults_ATargetFileThatNoAnalyzerLooksAtIsNotSaidAsClean(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", TargetFile: "docs/notes.md"}}

	require.NoError(t, emitResults(&out, results, nil, Options{}, time.Now()))

	assert.Contains(t, out.String(), "No analyzer of core looks at docs/notes.md")
}

func TestEmitResults_ATargetFileThatSomeAnalyzerLookedAtSaysNothingAboutIt(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", TargetFile: "main.go", ReportedTools: []string{"golangci-lint"}}}

	require.NoError(t, emitResults(&out, results, nil, Options{}, time.Now()))

	assert.NotContains(t, out.String(), "No analyzer")
}

func TestEmitResults_AWholeProjectRunThatNoAnalyzerReportedOnIsNotSaidAsClean(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass"}}

	require.NoError(t, emitResults(&out, results, nil, Options{}, time.Now()))

	assert.Contains(t, out.String(), "No analyzer looked for findings in core: 0 findings does not mean that the code is clean")
}

func TestEmitResults_AWholeProjectRunThatAnAnalyzerReportedOnSaysNothingAboutIt(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", ReportedTools: []string{"golangci-lint"}}}

	require.NoError(t, emitResults(&out, results, nil, Options{}, time.Now()))

	assert.NotContains(t, out.String(), "No analyzer")
}

func TestEmitResults_EveryNoteOfEveryProjectIsPrintedWhateverTheOutputAsksFor(t *testing.T) {
	projects := judgeworkspacetest.ProjectsWithEveryNote(t)
	for name, opts := range map[string]Options{"full": {}, "summary": {Summary: true}} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer

			require.NoError(t, emitResults(&out, projects, nil, opts, time.Now()))

			for _, text := range judgeworkspacetest.EveryNoteText(projects) {
				assert.Contains(t, out.String(), text)
			}
		})
	}
}

func TestEmitResults_TheNotesComeBeforeTheVerdictTheyQualify(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{{Name: "core", Verdict: "pass", Newness: judgeworkspace.Newness{Findings: judgeworkspace.NoBaseline}, ReportedTools: []string{"revive"}}}

	require.NoError(t, emitResults(&out, results, nil, Options{}, time.Now()))

	assert.Less(t, strings.Index(out.String(), "No baseline to compare with"), strings.Index(out.String(), "VERDICT: PASS"))
}

func TestEmitResults_TextWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 0}, results, nil, opts, time.Now())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestEmitResults_RulingsWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{
			Name:    "core",
			Verdict: "pass",
			Rulings: []finalize.RulingView{
				{Subtype: "code_quality", Passed: true, Detail: "ok"},
			},
		},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestEmitResults_FirstRunHintWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", FirstRun: true},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_JudgedByServerWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", JudgedBy: judgeworkspace.JudgedByServer, ServerURL: "https://gavel.example"},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_BuildWarningWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass", BuildWarning: "partial failure"},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 4}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitSARIF_WriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Findings: []evidencedto.Finding{{Tool: "revive", RuleID: "r", FilePath: "a.go", Message: "m"}}},
	}
	opts := Options{OutputSARIF: "/dev/null/bad/report.sarif"}

	err := emitSARIF(io.Discard, results, opts)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write SARIF output")
}

func TestEmitSARIF_ConfirmationWriteError(t *testing.T) {
	sarifDir := t.TempDir()
	sarifPath := filepath.Join(sarifDir, "report.sarif")

	results := []judgeworkspace.ProjectResult{{}}
	opts := Options{OutputSARIF: sarifPath, JSONOutput: false}

	err := emitSARIF(failWriter{}, results, opts)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write failed")
}

func TestRun_ValidateStructureError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	dependencies.validate = &issueVerifier{err: errors.New("structure broken")}

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "structure broken")
}

type failingCollector struct {
	err error
}

func (f *failingCollector) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{}, f.err
}

func TestRun_CollectEvidenceError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	dependencies.collectEvH = collectevidence.NewHandler(
		&failingCollector{err: errors.New("collect failed")},
		nil, nil, testFindingsHandler(), testCoverageHandler(), nil,
	)

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
}

type buildWarningCollector struct{}

func (b *buildWarningCollector) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "empty", Data: []byte("{}")}}, BuildWarning: "partial build failure"}, nil
}

func TestRun_BuildWarning(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	dependencies.collectEvH = collectevidence.NewHandler(
		&buildWarningCollector{},
		nil, nil, testFindingsHandler(), testCoverageHandler(), nil,
	)

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, buf.String(), "bazel build had failures")
	assert.Contains(t, buf.String(), "the build failed, so what did not build was not analysed")
}

type unanalyzedToolCollector struct{ tools []string }

func (c unanalyzedToolCollector) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "empty", Data: []byte("{}")}}, Unreported: c.tools}, nil
}

func TestRun_AToolThatAnalysedNothingIsOneNoteAndNotTwo(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	dependencies.collectEvH = collectevidence.NewHandler(
		unanalyzedToolCollector{tools: []string{"golangci-lint"}},
		nil, nil, testFindingsHandler(), testCoverageHandler(), nil,
	)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(nil)

	require.NoError(t, cmd.Execute())

	assert.Equal(t, 1, strings.Count(buf.String(), "Analysis incomplete — golangci-lint"), buf.String())
	assert.NotContains(t, buf.String(), "no analyzable targets were found", "the tool failed, and the note of its failure says it")
}

func TestRun_ServerURLFromConfig(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")

	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, server: gavelspacetest.Server(t, "http://gavel.example.com", "tok123"), projects: []projectagg.Project{proj}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.NoError(t, err)
}

func TestRun_ServerConnectionErrorAbortsTheRun(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, server: gavelspacetest.Server(t, "http://gavel.example.com", "tok123"), projects: []projectagg.Project{proj}})
	errConnect := errors.New("cannot connect")
	dependencies.connect = func(string, string, string) (judgeworkspace.RemoteServer, error) { return nil, errConnect }
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.ErrorIs(t, err, errConnect)
}

type countingFindingsCollector struct {
	stubFindingsCollector
	calls *int
}

func (c countingFindingsCollector) CollectFindings(ctx context.Context, project string, targets []string, languages map[string][]string, excluded []string) (collectevidence.FindingsRun, error) {
	*c.calls++
	return c.stubFindingsCollector.CollectFindings(ctx, project, targets, languages, excluded)
}

func TestRun_AServerThatCannotBeUsedStopsTheRunBeforeAnythingIsAnalysed(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	analysed := 0
	findingsHandler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": stubFindingsParser{}})
	coverageHandler := parsecov.NewHandler(map[string]parsecov.Parser{"lcov": stubCoverageParser{}}, stubSourceCode{})
	dependencies.collectEvH = collectevidence.NewHandler(countingFindingsCollector{calls: &analysed}, nil, nil, findingsHandler, coverageHandler, nil)
	connected := false
	dependencies.connect = func(string, string, string) (judgeworkspace.RemoteServer, error) {
		connected = true
		return nil, errors.New("must not connect")
	}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--server", "localhost:8080"})

	err := cmd.Execute()

	require.EqualError(t, err, `load config: load workspace: --server: invalid server: the address "localhost:8080" must start with http:// or https://`)
	assert.False(t, connected)
	assert.Zero(t, analysed)
}

type serverSeen struct {
	url   string
	token string
	made  bool
}

func connectedWith(t *testing.T, declaredURL, declaredToken string, args ...string) (serverSeen, error) {
	t.Helper()
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}
	if declaredURL != "" {
		finder.server = gavelspacetest.Server(t, declaredURL, declaredToken)
	}
	dependencies := newRunDeps(t, finder)
	var seen serverSeen
	dependencies.connect = func(url, token, _ string) (judgeworkspace.RemoteServer, error) {
		seen = serverSeen{url: url, token: token, made: true}
		return nil, errors.New("stop here")
	}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return seen, fmt.Errorf("execute judge: %w", err)
	}
	return seen, nil
}

func TestRun_TheServerOfTheFileGetsTheTokenOfTheEnvironment(t *testing.T) {
	t.Setenv("GAVEL_TOKEN", "env-token")

	seen, err := connectedWith(t, "http://gavel.example.com", "")
	require.Error(t, err)

	assert.Equal(t, serverSeen{url: "http://gavel.example.com", token: "env-token", made: true}, seen)
}

func TestRun_TheTokenOfTheFlagWinsOverTheOneOfTheFile(t *testing.T) {
	seen, err := connectedWith(t, "http://gavel.example.com", "file-token", "--token", "flag-token")
	require.Error(t, err)

	assert.Equal(t, serverSeen{url: "http://gavel.example.com", token: "flag-token", made: true}, seen)
}

func TestRun_TheTokenOfTheFileGoesToTheServerOfTheFile(t *testing.T) {
	seen, err := connectedWith(t, "http://gavel.example.com", "file-token")
	require.Error(t, err)

	assert.Equal(t, serverSeen{url: "http://gavel.example.com", token: "file-token", made: true}, seen)
}

func TestRun_TheSameServerGivenWithAFlagStillGetsTheTokenOfTheFile(t *testing.T) {
	seen, err := connectedWith(t, "http://gavel.example.com", "file-token", "--server", "http://gavel.example.com/")
	require.Error(t, err)

	assert.Equal(t, serverSeen{url: "http://gavel.example.com/", token: "file-token", made: true}, seen)
}

func TestRun_TheTokenOfTheFileNeverGoesToAnotherServer(t *testing.T) {
	seen, err := connectedWith(t, "http://gavel.example.com", "file-token", "--server", "http://other.example.com")
	require.Error(t, err)

	assert.Equal(t, serverSeen{url: "http://other.example.com", token: "", made: true}, seen)
}

func TestRun_AnotherServerGetsTheTokenGiven(t *testing.T) {
	seen, err := connectedWith(t, "http://gavel.example.com", "file-token", "--server", "http://other.example.com", "--token", "flag-token")
	require.Error(t, err)

	assert.Equal(t, serverSeen{url: "http://other.example.com", token: "flag-token", made: true}, seen)
}

func TestRun_ATokenWithoutAnyServerConnectsToNothing(t *testing.T) {
	seen, err := connectedWith(t, "", "", "--token", "flag-token")

	assert.False(t, seen.made)
	if err != nil {
		assert.NotContains(t, err.Error(), "flag-token")
	}
}

func TestRun_ConnectsToTheServerNamingTheGavelspaceOfGavelYaml(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, server: gavelspacetest.Server(t, "http://gavel.example.com", "tok123"), projects: []projectagg.Project{proj}})
	var named string
	errStop := errors.New("stop here")
	dependencies.connect = func(_, _, gavelspace string) (judgeworkspace.RemoteServer, error) {
		named = gavelspace
		return nil, errStop
	}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	require.ErrorIs(t, cmd.Execute(), errStop)

	assert.Equal(t, "test", named)
}

func TestRun_SummaryTableWriteError(t *testing.T) {
	p1 := newProject(t, "core", "//core/...")
	p2 := newProject(t, "server", "//server/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{p1, p2}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(&countFailWriter{max: 15})
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
}

func TestRun_BaselineStatusWriteError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gavelspace := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gavelspace, projects: []projectagg.Project{proj}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(&countFailWriter{max: 0})
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
}

func TestEmitResults_CoverageSummaryWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 1}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_JudgeVerdictWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 2}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func TestEmitResults_SaysWhyWhatWasFixedIsNotKnown(t *testing.T) {
	for reason, project := range map[string]judgeworkspace.ProjectResult{
		"the run is over part of the project": {Name: "core", Verdict: "pass", Delta: judgeworkspace.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 1, WhyFixedUnknown: "the run is over part of the project"}},
		"the analysis is incomplete":          {Name: "core", Verdict: "pass", Delta: judgeworkspace.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 1, WhyFixedUnknown: "the analysis is incomplete"}},
	} {
		var out bytes.Buffer

		require.NoError(t, emitResults(&out, []judgeworkspace.ProjectResult{project}, nil, Options{}, time.Now()))

		assert.Contains(t, out.String(), "("+reason+", so what was fixed is not known)")
	}
}

func TestEmitResults_DeltaSummaryWriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "pass"},
	}
	opts := Options{JSONOutput: false}

	err := emitResults(&countFailWriter{max: 3}, results, nil, opts, time.Now())

	require.Error(t, err)
}

func newBaselinedProject(t *testing.T) projectagg.Project {
	t.Helper()
	proj := newProject(t, "core", "//core/...")
	return proj
}

func seedOldBaseline(t *testing.T, dependencies deps, proj projectagg.Project) {
	t.Helper()
	casefiletest.SeedBaseline(t, dependencies.baselines, tenant.LocalTenantID, proj.ID(), testDefaultBranch, casefiletest.Standing([]string{"fp-old"}, []string{"arch-old"}))
}

func runQuickAndLoadBaseline(t *testing.T, dependencies deps, proj projectagg.Project, args ...string) baseline.Baseline {
	t.Helper()
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)
	require.NoError(t, cmd.Execute())

	return casefiletest.LoadBaseline(t, dependencies.baselines, tenant.LocalTenantID, proj.ID(), testDefaultBranch)
}

func TestRun_TargetFileRunLeavesBaselineUntouched(t *testing.T) {
	proj := newBaselinedProject(t)
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	dependencies.targetResolver = &stubTargetResolver{ownerTarget: "//core/lib:lib"}

	seedOldBaseline(t, dependencies, proj)

	stored := runQuickAndLoadBaseline(t, dependencies, proj, "--target-file=main.go")

	assert.Equal(t, []string{"fp-old"}, stored.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-old"}, stored.Standing().ViolationIDs())
}

func TestRun_UnscopedQuickRunUpdatesBaseline(t *testing.T) {
	proj := newBaselinedProject(t)
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})

	seedOldBaseline(t, dependencies, proj)

	stored := runQuickAndLoadBaseline(t, dependencies, proj)

	assert.NotEqual(t, []string{"fp-old"}, stored.Standing().Fingerprints())
}

func TestRun_EmitResultsError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(&countFailWriter{max: 4})
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
}

func TestRun_EmitSARIFError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"--output-sarif=/dev/null/bad/path/report.sarif"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write SARIF output")
}

func TestRun_WriteCacheError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	dependencies.resolveWorkspace = func() (string, error) { return "/dev/null/bad", nil }

	writeCmd := NewCommand(runnerOf(dependencies))

	var buf bytes.Buffer
	writeCmd.SetOut(&buf)
	writeCmd.SetErr(&buf)
	writeCmd.SetArgs(nil)

	err := writeCmd.Execute()

	require.ErrorContains(t, err, "write results cache")
}

func TestRun_JudgeHeaderWriteError(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})

	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd := newQuickCommand(dependencies)
	cmd.SetOut(&countFailWriter{max: 1})
	cmd.SetErr(io.Discard)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.Error(t, err)
}

func TestEmitResults_SummaryOmitsFindingList(t *testing.T) {
	result := judgeworkspace.ProjectResult{
		Name:    "api",
		Verdict: "fail",
		Findings: []evidencedto.Finding{
			{FilePath: "internal/foo.go", Line: 10, Severity: "error", Message: "boom", Tool: "golangci-lint", RuleID: "errcheck"},
		},
	}

	var full, summary bytes.Buffer
	require.NoError(t, emitResults(&full, []judgeworkspace.ProjectResult{result}, nil, Options{}, time.Now()))
	require.NoError(t, emitResults(&summary, []judgeworkspace.ProjectResult{result}, nil, Options{Summary: true}, time.Now()))

	assert.Contains(t, full.String(), "internal/foo.go", "default output lists each finding")
	assert.NotContains(t, summary.String(), "internal/foo.go", "summary omits the per-finding list")
	assert.Contains(t, summary.String(), "VERDICT", "summary still shows the verdict")
}

func TestEmitResults_ShowsTheCoverageWarningWithoutTheBuildWarning(t *testing.T) {
	results := []judgeworkspace.ProjectResult{
		{Name: "web", Verdict: "fail", NoCoverageData: true, CoverageNotes: []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageIncompleteTestsFailed}}},
	}
	var buf bytes.Buffer

	err := emitResults(&buf, results, nil, Options{}, time.Now())

	require.NoError(t, err)
	out := buf.String()
	assert.Contains(t, out, "coverage is incomplete — some tests failed")
	assert.Contains(t, out, "coverage not measured")
	assert.NotContains(t, out, "verdict is unreliable")
	assert.NotContains(t, out, "0.0%")
}

func projectWithCoverageRule(t *testing.T) projectagg.Project {
	t.Helper()
	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	p := newProject(t, "web", "//apps/web/...")
	projecttest.EnforceGate(t, &p, gate, time.Now())
	return p
}

func runJudgeWithArgs(t *testing.T, proj projectagg.Project, args ...string) (string, error) {
	t.Helper()
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}
	dependencies := newRunDeps(t, finder)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd, args := commandFor(dependencies, args)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestRun_UnmeasuredCoverageWithACoverageRuleFailsTheVerdictAndTheExitStatus(t *testing.T) {
	out, err := runJudgeWithArgs(t, projectWithCoverageRule(t), "--absolute", "--no-baseline-update")

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, out, "VERDICT: FAIL")
	assert.Contains(t, out, "coverage was not measured: no coverage data")
}

func TestRun_AnAbsoluteRunThatFailsSaysItsFindingsWereNotComparedInsteadOfNew(t *testing.T) {
	out, err := runJudgeWithArgs(t, projectWithCoverageRule(t), "--absolute", "--no-baseline-update")

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, out, "findings (not compared: absolute run)")
	assert.NotContains(t, out, "(0 new)")
}

func TestRun_UnmeasuredCoverageWithoutACoverageRuleStillPasses(t *testing.T) {
	out, err := runJudgeWithArgs(t, newProject(t, "web", "//apps/web/..."), "--absolute", "--no-baseline-update")

	require.NoError(t, err)
	assert.Contains(t, out, "VERDICT: PASS")
	assert.Contains(t, out, "coverage not measured")
}

func TestRun_QuickRunDoesNotEvaluateTheCoverageRule(t *testing.T) {
	_, err := runJudgeWithArgs(t, projectWithCoverageRule(t), lintVerb)

	require.NoError(t, err)
}

type testsFailedCoverage struct{}

func (testsFailedCoverage) CollectCoverage(_ context.Context, _ string, _ []string, _ []string, _ collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	return collectevidence.CoverageResult{Warning: collectevidence.CoverageWarningTestsFailed, Tests: collectevidence.TestsFailed}, nil
}

type testsResultCoverage struct {
	result collectevidence.CoverageResult
}

func (c testsResultCoverage) CollectCoverage(_ context.Context, _ string, _ []string, _ []string, _ collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	return c.result, nil
}

func runJudgeWithCoverage(t *testing.T, proj projectagg.Project, coverage collectevidence.CoverageCollector, args ...string) (string, error) {
	t.Helper()
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}
	dependencies := newRunDeps(t, finder)
	dependencies.collectEvH = collectevidence.NewHandler(
		stubFindingsCollector{}, coverage, nil,
		testFindingsHandler(), testCoverageHandler(), nil,
	)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd, args := commandFor(dependencies, args)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestRun_FailedTestsFailTheVerdictEvenWithoutACoverageRule(t *testing.T) {
	out, err := runJudgeWithCoverage(t, newProject(t, "web", "//apps/web/..."), testsFailedCoverage{}, "--absolute", "--no-baseline-update")

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, out, "VERDICT: FAIL")
	assert.Contains(t, out, "tests: FAIL")
	assert.Contains(t, out, "tests failed")
	assert.NotContains(t, out, "tests failed during the coverage run")
}

func TestRun_FailedTestsAndACoverageRuleShowBothRulings(t *testing.T) {
	out, err := runJudgeWithCoverage(t, projectWithCoverageRule(t), testsFailedCoverage{}, "--absolute", "--no-baseline-update")

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, out, "tests: FAIL")
	assert.Contains(t, out, "coverage: FAIL")
	assert.Contains(t, out, "coverage was not measured: tests failed during the coverage run")
}

func TestRun_NoTestsFoundKeepsItsWarningAndFailsOnlyTheCoverageRule(t *testing.T) {
	noTests := testsResultCoverage{collectevidence.CoverageResult{Warning: collectevidence.CoverageWarningNoTests}}

	out, err := runJudgeWithCoverage(t, projectWithCoverageRule(t), noTests, "--absolute", "--no-baseline-update")

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, out, "no tests found for coverage")
	assert.NotContains(t, out, "tests:")
	assert.Contains(t, out, "coverage was not measured: no tests found")
}

func TestRun_PassingTestsShowAPassingTestsRuling(t *testing.T) {
	passed := testsResultCoverage{collectevidence.CoverageResult{Tests: collectevidence.TestsPassed}}

	out, err := runJudgeWithCoverage(t, newProject(t, "web", "//apps/web/..."), passed, "--absolute", "--no-baseline-update")

	require.NoError(t, err)
	assert.Contains(t, out, "tests: PASS")
}

func TestRun_QuickRunPrintsNothingAboutTests(t *testing.T) {
	out, err := runJudgeWithCoverage(t, newProject(t, "web", "//apps/web/..."), testsFailedCoverage{}, lintVerb)

	require.NoError(t, err)
	assert.NotContains(t, out, "tests:")
}

func TestRun_AnIncompleteTestRunFailsTheVerdictWithPartialCoverageAndNoFindings(t *testing.T) {
	lcov := []byte("TN:\nSF:a.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\n")
	partial := testsResultCoverage{collectevidence.CoverageResult{Data: lcov, Warning: collectevidence.CoverageWarningPartial, Tests: collectevidence.TestsIncomplete}}

	out, err := runJudgeWithCoverage(t, newProject(t, "web", "//apps/web/..."), partial, "--absolute", "--no-baseline-update")

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, out, "VERDICT: FAIL")
	assert.Contains(t, out, "tests: FAIL")
	assert.Contains(t, out, "tests could not be fully run")
}

func runJudgeInWorkspace(t *testing.T, workspace string, args ...string) error {
	t.Helper()
	proj := newProject(t, "core", "//core/...")
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, projects: []projectagg.Project{proj}})
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }

	cmd, args := commandFor(dependencies, args)
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	return cmd.Execute()
}

func newJudgeWorkspace(t *testing.T) (string, string) {
	t.Helper()
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	return workspace, filepath.Join(workspace, ".gavel", "results", "core", "verdict.json")
}

func TestRun_FullRunStoresVerdict(t *testing.T) {
	workspace, verdict := newJudgeWorkspace(t)

	_ = runJudgeInWorkspace(t, workspace)

	assert.FileExists(t, verdict)
}

func TestRun_QuickRunDoesNotStoreVerdict(t *testing.T) {
	workspace, verdict := newJudgeWorkspace(t)

	_ = runJudgeInWorkspace(t, workspace, lintVerb)

	assert.NoFileExists(t, verdict)
}

func TestRun_QuickRunKeepsStoredVerdict(t *testing.T) {
	workspace, verdict := newJudgeWorkspace(t)
	_ = runJudgeInWorkspace(t, workspace)
	before, err := os.ReadFile(verdict)
	require.NoError(t, err)

	_ = runJudgeInWorkspace(t, workspace, lintVerb)

	after, err := os.ReadFile(verdict)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
}

func newQuickCommand(dependencies deps) *cobra.Command {
	opts := RunOptions{Quick: true}
	cmd := &cobra.Command{
		Use: "lint",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, opts, runnerOf(dependencies))
		},
	}
	RegisterFlags(cmd, &opts.Options)
	cmd.Flags().StringVar(&opts.TargetFile, "target-file", "", "")
	return cmd
}

func commandFor(dependencies deps, args []string) (*cobra.Command, []string) {
	if len(args) > 0 && args[0] == lintVerb {
		return newQuickCommand(dependencies), args[1:]
	}
	return NewCommand(runnerOf(dependencies)), args
}

func covered(path string) []evidencedto.FileCoverage {
	return []evidencedto.FileCoverage{{FilePath: path, Covered: []int{1}}}
}

func TestEmitLCOV_MergesProjectsInOrder(t *testing.T) {
	lcovPath := filepath.Join(t.TempDir(), "coverage.lcov")
	results := []judgeworkspace.ProjectResult{
		{CoverageByFile: covered("a.go")},
		{CoverageByFile: []evidencedto.FileCoverage{{FilePath: "b.go", Uncovered: []int{1}}}},
	}

	err := emitLCOV(io.Discard, results, Options{OutputLCOV: lcovPath})

	require.NoError(t, err)
	got, readErr := os.ReadFile(lcovPath)
	require.NoError(t, readErr)
	assert.Equal(t, "SF:a.go\nDA:1,1\nLF:1\nLH:1\nend_of_record\nSF:b.go\nDA:1,0\nLF:1\nLH:0\nend_of_record\n", string(got))
}

func TestEmitLCOV_FlagUnsetWritesNothing(t *testing.T) {
	dir := t.TempDir()
	results := []judgeworkspace.ProjectResult{{CoverageByFile: covered("a.go")}}

	err := emitLCOV(io.Discard, results, Options{})

	require.NoError(t, err)
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestEmitLCOV_NoCoverageDataCreatesNoFile(t *testing.T) {
	lcovPath := filepath.Join(t.TempDir(), "coverage.lcov")

	err := emitLCOV(io.Discard, []judgeworkspace.ProjectResult{{}, {}}, Options{OutputLCOV: lcovPath})

	require.NoError(t, err)
	_, statErr := os.Stat(lcovPath)
	assert.True(t, os.IsNotExist(statErr))
}

func TestEmitLCOV_PrintsConfirmation(t *testing.T) {
	lcovPath := filepath.Join(t.TempDir(), "coverage.lcov")
	var out strings.Builder

	err := emitLCOV(&out, []judgeworkspace.ProjectResult{{CoverageByFile: covered("a.go")}}, Options{OutputLCOV: lcovPath})

	require.NoError(t, err)
	assert.Contains(t, out.String(), "LCOV report written to "+lcovPath)
}

func TestEmitLCOV_WriteError(t *testing.T) {
	results := []judgeworkspace.ProjectResult{{CoverageByFile: covered("a.go")}}

	err := emitLCOV(io.Discard, results, Options{OutputLCOV: "/dev/null/bad/coverage.lcov"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "write LCOV output")
}

func TestNewCommand_HasOutputLCOVFlag(t *testing.T) {
	dependencies := newTestDeps()
	cmd := NewCommand(runnerOf(dependencies))

	flag := cmd.Flags().Lookup("output-lcov")
	require.NotNil(t, flag)
	assert.Equal(t, "", flag.DefValue)
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}

func testFindingsHandler() *parsefind.Handler {
	return parsefind.NewHandler(map[string]parsefind.Parser{"sarif": stubFindingsParser{}})
}

func testCoverageHandler() *parsecov.Handler {
	return parsecov.NewHandler(map[string]parsecov.Parser{"lcov": stubCoverageParser{}}, stubSourceCode{})
}

func TestEmitResults_SaysWhichServerJudgedTheRun(t *testing.T) {
	var out bytes.Buffer
	results := []judgeworkspace.ProjectResult{
		{Name: "core", Verdict: "fail", JudgedBy: judgeworkspace.JudgedByServer, ServerURL: "https://gavel.example"},
		{Name: "cli", Verdict: "pass", JudgedBy: judgeworkspace.JudgedByLocal},
	}

	require.NoError(t, emitResults(&out, results, nil, Options{Summary: true}, time.Now()))

	assert.Equal(t, 1, strings.Count(out.String(), "judged by the quality gate of https://gavel.example"))
}

type judgingServer struct {
	sendtoserver.Server
	judgement sendtoserver.Judgement
	hasGate   bool
	failAt    error
	baseline  error
	branch    string
	adopted   []sendtoserver.Gate
	opened    []string
	asked     []string
	declared  []declaration
	declareAs error

	publishedGate sendtoserver.Gate
	publishedErr  error
	gateReads     []string
}

func (s *judgingServer) PublishedGate(_ context.Context, key string) (sendtoserver.Gate, error) {
	s.gateReads = append(s.gateReads, key)
	return s.publishedGate, s.publishedErr
}

type declaration struct {
	gavelspace string
	keys       []string
}

func (s *judgingServer) DeclareGavelspace(_ context.Context, gavelspace string, projectKeys []string) error {
	s.declared = append(s.declared, declaration{gavelspace: gavelspace, keys: projectKeys})
	return s.declareAs
}

func (s *judgingServer) FindProject(_ context.Context, key string) (sendtoserver.ProjectInfo, error) {
	s.asked = append(s.asked, key)
	return sendtoserver.ProjectInfo{ID: "550e8400-e29b-41d4-a716-446655440000", DefaultBranch: "main", HasGate: s.hasGate}, nil
}

func (s *judgingServer) AdoptGate(_ context.Context, _ string, gate sendtoserver.Gate) error {
	s.adopted = append(s.adopted, gate)
	return nil
}

func (s *judgingServer) OpenCaseFile(_ context.Context, _, _, _ string, _ time.Time, fresh bool, _ *sendtoserver.RunScope) (string, error) {
	s.opened = append(s.opened, fmt.Sprint(fresh))
	return "660e8400-e29b-41d4-a716-446655440000", s.failAt
}

func (s *judgingServer) IngestEvidence(context.Context, string, evidencedto.Evidence) error {
	return nil
}

func (s *judgingServer) Finalize(context.Context, string, sendtoserver.Report) (sendtoserver.Judgement, error) {
	return s.judgement, nil
}

func (s *judgingServer) FilePleading(context.Context, sendtoserver.PleadingFiling) error {
	return nil
}

func (s *judgingServer) UploadSource(context.Context, string, []sendtoserver.SourceFile) (sendtoserver.SourceUpload, error) {
	return sendtoserver.SourceUpload{}, nil
}

func (s *judgingServer) FetchBaseline(context.Context, string) (*preparebaseline.RemoteBaseline, error) {
	if s.baseline != nil {
		return nil, s.baseline
	}
	return &preparebaseline.RemoteBaseline{}, nil
}

func (s *judgingServer) DefaultBranch(context.Context, string) (string, error) {
	if s.branch == "" {
		return "", preparebaseline.ErrRemoteProjectNotFound
	}
	return s.branch, nil
}

func newDelegatedCommand(t *testing.T, server *judgingServer, proj projectagg.Project, args ...string) (*bytes.Buffer, deps, error) {
	t.Helper()
	var buf bytes.Buffer
	dependencies, err := runDelegated(t, server, proj, &buf, &buf, args...)
	return &buf, dependencies, err
}

func runDelegated(t *testing.T, server *judgingServer, proj projectagg.Project, out, errOut *bytes.Buffer, args ...string) (deps, error) {
	t.Helper()
	return runDelegatedSeeded(t, server, proj, nil, out, errOut, args...)
}

func runDelegatedSeeded(t *testing.T, server *judgingServer, proj projectagg.Project, seed func(*deps), out, errOut *bytes.Buffer, args ...string) (deps, error) {
	t.Helper()
	return runDelegatedAt(t, t.TempDir(), server, proj, seed, out, errOut, args...)
}

func runDelegatedAt(t *testing.T, workspace string, server *judgingServer, proj projectagg.Project, seed func(*deps), out, errOut *bytes.Buffer, args ...string) (deps, error) {
	t.Helper()
	gs := newGavelspace(t, "test")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: gs, server: gavelspacetest.Server(t, "http://gavel.example.com", "tok123"), projects: []projectagg.Project{proj}})
	if seed != nil {
		seed(&dependencies)
	}
	dependencies.connect = func(string, string, string) (judgeworkspace.RemoteServer, error) { return server, nil }
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	opts := RunOptions{}
	cmd := &cobra.Command{
		Use: "judge",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, opts, runnerOf(dependencies))
		},
	}
	RegisterFlags(cmd, &opts.Options)
	cmd.SetOut(out)
	cmd.SetErr(errOut)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return dependencies, fmt.Errorf("run judge: %w", err)
	}
	return dependencies, nil
}

func TestRun_SaysItSetTheGateOfTheServerOnTheFirstRunOnly(t *testing.T) {
	server := &judgingServer{judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProjectWithGate(t, "core", "//core/...")

	first, _, err := newDelegatedCommand(t, server, proj)
	require.NoError(t, err)
	server.hasGate = true
	second, _, err := newDelegatedCommand(t, server, proj)
	require.NoError(t, err)

	assert.Contains(t, first.String(), "the server had no quality gate for core: it now uses the one in gavel.yaml")
	assert.NotContains(t, second.String(), "quality gate for core")
}

func TestRun_ADelegatedRunAsksTheServerForTheKeyOfAProjectWhoseNameIsNotItsKey(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	_, err = runDelegated(t, server, proj, &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, []string{"my-service"}, server.asked)
}

func TestRun_AJSONRunSaysItSetTheGateOnStderrAndKeepsStdoutParseable(t *testing.T) {
	server := &judgingServer{judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	var out, errOut bytes.Buffer

	_, err := runDelegated(t, server, newProjectWithGate(t, "core", "//core/..."), &out, &errOut, "--json")

	require.NoError(t, err)
	assert.Contains(t, errOut.String(), "the server had no quality gate for core: it now uses the one in gavel.yaml")
	var got map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
}

func TestRun_AServerJudgesTheRunAndFailsTheCommand(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{
		Verdict: sendtoserver.Verdict{Outcome: "fail", Rulings: []sendtoserver.Ruling{{Subtype: "coverage", Detail: "70% (min 80%)"}}},
	}}

	proj := newProjectWithGate(t, "core", "//core/...")
	buf, dependencies, err := newDelegatedCommand(t, server, proj)

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, buf.String(), "judged by the quality gate of http://gavel.example.com")
	assert.Contains(t, buf.String(), "70% (min 80%)")
	assert.Zero(t, dependencies.baselines.(*casefiletest.Baselines).SaveAttempts["main"])
}

func TestRun_AServerThatCannotJudgeLeavesTheProjectNotJudgedWithItsReasonAndFailsTheCommand(t *testing.T) {
	server := &judgingServer{hasGate: true, failAt: errors.New("connection refused")}

	buf, _, err := newDelegatedCommand(t, server, newProjectWithGate(t, "core", "//core/..."))

	require.ErrorIs(t, err, ErrVerdictFail)
	assert.Contains(t, buf.String(), "http://gavel.example.com")
	assert.Contains(t, buf.String(), "connection refused")
	assert.Contains(t, buf.String(), "was not judged")
	assert.NotContains(t, buf.String(), "PASS")
	assert.NotContains(t, buf.String(), "judged by the quality gate of")
}

func TestRun_AJSONRunSaysItWasJudgedByTheServer(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}

	buf, _, err := newDelegatedCommand(t, server, newProjectWithGate(t, "core", "//core/..."), "--json")

	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, "server", got["projects"].([]any)[0].(map[string]any)["judged_by"])
}

func TestRun_AServerWithoutGateReceivesTheGateOfTheConfiguration(t *testing.T) {
	server := &judgingServer{judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}

	_, _, err := newDelegatedCommand(t, server, newProjectWithGate(t, "core", "//core/..."))

	require.NoError(t, err)
	require.Len(t, server.adopted, 1)
	require.Len(t, server.adopted[0].Rules, 1)
	rule := server.adopted[0].Rules[0]
	assert.Equal(t, "code_quality", rule.Subtype)
	assert.Equal(t, "count_by_severity", rule.Strategy)
	assert.Equal(t, map[string]float64{"maxError": 0, "maxWarning": 0, "maxNote": 0}, rule.Thresholds)
}

func TestRun_AbsoluteIsAFreshEvaluationOnTheServer(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}

	_, _, err := newDelegatedCommand(t, server, newProject(t, "core", "//core/..."), "--absolute")

	require.NoError(t, err)
	assert.Equal(t, []string{"true"}, server.opened)
}

func TestRun_NoBaselineUpdateJudgesLocallyEvenWithAServer(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "fail"}}}

	buf, _, err := newDelegatedCommand(t, server, newProject(t, "core", "//core/..."), "--no-baseline-update")

	require.NoError(t, err)
	assert.Empty(t, server.opened)
	assert.NotContains(t, buf.String(), "judged by the quality gate of")
}

func TestRun_ADryRunWritesNoVerdictAndSendsNothingWhereNoBaselineUpdateKeepsTheVerdict(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProject(t, "core", "//core/...")
	dry, kept := t.TempDir(), t.TempDir()

	_, err := runDelegatedAt(t, dry, server, proj, nil, &bytes.Buffer{}, &bytes.Buffer{}, "--dry-run")
	require.NoError(t, err)
	_, err = runDelegatedAt(t, kept, server, proj, nil, &bytes.Buffer{}, &bytes.Buffer{}, "--no-baseline-update")
	require.NoError(t, err)

	assert.NoDirExists(t, filepath.Join(dry, ".gavel", "results"))
	assert.DirExists(t, filepath.Join(kept, ".gavel", "results", "core"))
	assert.Empty(t, server.opened)
}

func TestRun_ATargetFileRunWithAServerIsJudgedLocallyAndSendsNothing(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "fail"}}}
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), server: gavelspacetest.Server(t, "http://gavel.example.com", "tok123"), projects: []projectagg.Project{proj}})
	dependencies.connect = func(string, string, string) (judgeworkspace.RemoteServer, error) { return server, nil }
	dependencies.targetResolver = &stubTargetResolver{ownerTarget: "//core/lib:lib"}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	var out bytes.Buffer
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--target-file=main.go"})

	require.NoError(t, cmd.Execute())

	assert.Empty(t, server.opened)
	assert.NotContains(t, out.String(), "judged by the quality gate of")
	assert.Zero(t, dependencies.baselines.(*casefiletest.Baselines).SaveAttempts[testDefaultBranch])
}

func TestRun_RequireSubmitIsAcceptedAndChangesNothing(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}

	_, _, err := newDelegatedCommand(t, server, newProject(t, "core", "//core/..."), "--require-submit", "--no-baseline-update")

	require.NoError(t, err)
}

type detachedSourceContext struct{}

func (detachedSourceContext) CommitSHA(context.Context, string) (string, error) { return "abc123", nil }
func (detachedSourceContext) Branch(context.Context, string) (string, error)    { return "HEAD", nil }

const detachedBranchWarning = "warning: the checkout has no branch, so the run counts for neither the state nor the baseline of a branch; pass --branch"
const detachedBranchWarningOfAFiledPullRequest = "warning: the checkout has no branch, so the run counts for the pull request but not for the state nor the baseline of a branch; pass --branch"

func TestRun_AServerRunFromACheckoutWithoutABranchSaysItCountsForNoBranch(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	detached := func(dependencies *deps) { dependencies.source = detachedSourceContext{} }
	var out, errOut bytes.Buffer

	_, err := runDelegatedSeeded(t, server, newProject(t, "core", "//core/..."), detached, &out, &errOut, "--json")

	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(errOut.String(), detachedBranchWarning))
	var got map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
}

func TestRun_AServerRunFromACheckoutWithoutABranchSpeaksOfThePullRequestOnlyWhenItIsFiled(t *testing.T) {
	cases := map[string]struct {
		args   []string
		filed  bool
		notice string
	}{
		"filed with its branch":      {args: []string{"--pr-number", "7", "--pr-title", "fix", "--pr-branch", "feature/x"}, filed: true},
		"not filed, no source given": {args: []string{"--pr-number", "7", "--pr-title", "fix"}, notice: "pass --pr-branch"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
			detached := func(dependencies *deps) { dependencies.source = detachedSourceContext{} }
			var out, errOut bytes.Buffer

			_, err := runDelegatedSeeded(t, server, newProject(t, "core", "//core/..."), detached, &out, &errOut, append([]string{"--json"}, each.args...)...)

			require.NoError(t, err)
			if each.filed {
				assert.Contains(t, errOut.String(), detachedBranchWarningOfAFiledPullRequest)
				return
			}
			assert.Contains(t, errOut.String(), detachedBranchWarning)
			assert.NotContains(t, errOut.String(), "counts for the pull request")
			assert.Contains(t, out.String(), "The pull request was not filed: the checkout has no branch")
			assert.Contains(t, out.String(), each.notice)
		})
	}
}

func TestRun_AServerRunWithABranchFlagDoesNotWarnAboutTheBranch(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	detached := func(dependencies *deps) { dependencies.source = detachedSourceContext{} }
	var out bytes.Buffer

	_, err := runDelegatedSeeded(t, server, newProject(t, "core", "//core/..."), detached, &out, &out, "--branch", "feature/x")

	require.NoError(t, err)
	assert.NotContains(t, out.String(), "has no branch")
}

func TestRun_AServerRunOnABranchDoesNotWarnAboutTheBranch(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}

	buf, _, err := newDelegatedCommand(t, server, newProject(t, "core", "//core/..."))

	require.NoError(t, err)
	assert.NotContains(t, buf.String(), "has no branch")
}

func TestRun_ADelegatedRunNeverComparesAgainstTheLocalBaseline(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProject(t, "core", "//core/...")
	seed := func(dependencies *deps) {
		casefiletest.SeedBaseline(t, dependencies.baselines, tenant.LocalTenantID, proj.ID(), "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-local"}))
	}
	var out bytes.Buffer

	_, err := runDelegatedSeeded(t, server, proj, seed, &out, &out)

	require.NoError(t, err)
	assert.Contains(t, out.String(), "no previous baseline")
	assert.NotContains(t, out.String(), "baseline (local)")
}

func TestRun_ALocalRunNeverComparesAgainstTheLocalBaselineWhenAServerIsConfigured(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProject(t, "core", "//core/...")
	seed := func(dependencies *deps) {
		casefiletest.SeedBaseline(t, dependencies.baselines, tenant.LocalTenantID, proj.ID(), "main", casefiletest.Standing([]string{"fp-local"}, nil))
	}
	var out bytes.Buffer

	_, err := runDelegatedSeeded(t, server, proj, seed, &out, &out, "--no-baseline-update")

	require.NoError(t, err)
	assert.Contains(t, out.String(), "no previous baseline")
	assert.NotContains(t, out.String(), "baseline (local)")
}

func TestRun_ALintOfTheWholeProjectWithAServerNeverWritesTheBaselineFiles(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), server: gavelspacetest.Server(t, "http://gavel.example.com", "tok123"), projects: []projectagg.Project{proj}}
	dependencies := newRunDeps(t, finder)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	projects := projectmemory.NewProjectRepository()
	require.NoError(t, projects.Save(context.Background(), proj))
	policies := judgingPolicies(projects)
	baselines := baselinefile.NewRepository(workspace, getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
	caseFiles := casefilememory.NewCaseFileRepository()
	dependencies.baselines = baselines
	dependencies.submitH = submit.NewHandler(
		createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{}),
		ingestevidence.NewHandler(caseFiles, ingestevidence.DiscardedFileCoverage{}),
		finalize.NewHandler(caseFiles, policies, baselines, recordbaseline.NewHandler(caseFiles, policies, baselines)),
	)
	directory := filepath.Join(workspace, ".gavel", "baseline", "core")
	require.NoError(t, os.MkdirAll(directory, 0o755))
	own := map[string]string{"findings": "fp-local\n", "coverage": "70.0\n", "coverage.json": "{\"measured\":true}\n"}
	for name, content := range own {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(content), 0o644))
	}
	server := &judgingServer{hasGate: true}
	dependencies.connect = func(string, string, string) (judgeworkspace.RemoteServer, error) { return server, nil }
	var out bytes.Buffer
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(nil)

	require.NoError(t, cmd.Execute())

	for name, content := range own {
		written, err := os.ReadFile(filepath.Join(directory, name))
		require.NoError(t, err, name)
		assert.Equal(t, content, string(written), name)
	}
}

func TestRun_ALocalRunFailsWhenTheBaselineOfTheServerCannotBeRead(t *testing.T) {
	server := &judgingServer{hasGate: true, baseline: errors.New("fetch baseline: status 503")}
	proj := newProject(t, "core", "//core/...")
	var out bytes.Buffer

	_, err := runDelegatedSeeded(t, server, proj, nil, &out, &out, "--no-baseline-update")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "http://gavel.example.com")
	assert.Contains(t, err.Error(), "core")
	assert.Contains(t, err.Error(), ".gavel/baseline")
}

func TestRun_ARunThatWillBeSentFailsBeforeSendingWhenTheBaselineOfTheServerCannotBeRead(t *testing.T) {
	server := &judgingServer{hasGate: true, baseline: errors.New("fetch baseline: status 503"), judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProject(t, "core", "//core/...")
	var out bytes.Buffer

	_, err := runDelegatedSeeded(t, server, proj, nil, &out, &out)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "could not be read")
	assert.NotContains(t, out.String(), "no previous baseline")
}

type capturingCoverage struct {
	options collectevidence.CoverageOptions
}

func (c *capturingCoverage) CollectCoverage(_ context.Context, _ string, _ []string, _ []string, options collectevidence.CoverageOptions) (collectevidence.CoverageResult, error) {
	c.options = options
	return collectevidence.CoverageResult{}, nil
}

func TestRun_HandsTheCoverageOptionsOfTheProjectToTheCoverageCollector(t *testing.T) {
	proj := newProject(t, "web", "//apps/web/...")
	scope, err := projectvo.NewScope(proj.Pattern(), nil)
	require.NoError(t, err)
	options, err := analysisplan.NewCoverageOptions("small,medium,large", "-slow", "//apps/web/...")
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, nil, nil, options)
	require.NoError(t, err)
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}, plans: map[projectvo.ProjectID]analysisplan.Plan{proj.ID(): plan}}
	dependencies := newRunDeps(t, finder)
	coverage := &capturingCoverage{}
	dependencies.collectEvH = collectevidence.NewHandler(
		stubFindingsCollector{}, coverage, nil,
		testFindingsHandler(), testCoverageHandler(), nil,
	)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd, args := commandFor(dependencies, []string{"--absolute", "--no-baseline-update"})
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)

	require.NoError(t, cmd.Execute())

	assert.Equal(t, collectevidence.CoverageOptions{TestSizeFilters: "small,medium,large", TestTagFilters: "-slow", InstrumentationFilter: "//apps/web/..."}, coverage.options)
}

func loggingAt(level slog.Level, sink *bytes.Buffer) func(*deps) {
	return func(dependencies *deps) {
		dependencies.log = slog.New(slog.NewTextHandler(sink, &slog.HandlerOptions{Level: level}))
	}
}

func TestRun_ADelegatedRunDeclaresTheGavelspaceOfGavelYamlWithTheKeysOfItsProjects(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)

	_, err = runDelegated(t, server, proj, &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, []declaration{{gavelspace: "test", keys: []string{"my-service"}}}, server.declared)
}

func TestRun_ARunJudgedLocallyDeclaresNothing(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProjectWithGate(t, "core", "//core/...")

	_, err := runDelegated(t, server, proj, &bytes.Buffer{}, &bytes.Buffer{}, "--no-baseline-update")

	require.NoError(t, err)
	assert.Empty(t, server.declared)
}

func TestRun_ATokenThatMayNotDeclareIsNotAnErrorAndIsSaidOnlyWhenVerbose(t *testing.T) {
	server := &judgingServer{hasGate: true, declareAs: fmt.Errorf("status 403: %w", sendtoserver.ErrForbidden), judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProjectWithGate(t, "core", "//core/...")
	var quiet, verbose bytes.Buffer

	_, err := runDelegatedSeeded(t, server, proj, loggingAt(slog.LevelInfo, &quiet), &bytes.Buffer{}, &bytes.Buffer{})
	require.NoError(t, err)
	_, err = runDelegatedSeeded(t, server, proj, loggingAt(slog.LevelDebug, &verbose), &bytes.Buffer{}, &bytes.Buffer{})
	require.NoError(t, err)

	assert.Empty(t, quiet.String())
	assert.Contains(t, verbose.String(), "the token may not declare the gavelspace")
	assert.NotContains(t, verbose.String(), "level=WARN")
}

func TestRun_ADeclarationThatFailsIsAWarningAndKeepsTheVerdictAndTheExitCode(t *testing.T) {
	passing := &judgingServer{hasGate: true, declareAs: errors.New("status 500"), judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	failing := &judgingServer{hasGate: true, declareAs: errors.New("status 500"), judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "fail"}}}
	proj := newProjectWithGate(t, "core", "//core/...")
	var logged bytes.Buffer

	_, passErr := runDelegatedSeeded(t, passing, proj, loggingAt(slog.LevelWarn, &logged), &bytes.Buffer{}, &bytes.Buffer{})
	_, failErr := runDelegatedSeeded(t, failing, proj, nil, &bytes.Buffer{}, &bytes.Buffer{})

	require.NoError(t, passErr)
	require.ErrorIs(t, failErr, ErrVerdictFail)
	assert.Contains(t, logged.String(), "level=WARN")
	assert.Contains(t, logged.String(), "could not declare the gavelspace")
	assert.Contains(t, logged.String(), "status 500")
}

func runLocalLogging(t *testing.T, proj projectagg.Project, sink *bytes.Buffer, args ...string) error {
	t.Helper()
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}
	dependencies := newRunDeps(t, finder)
	loggingAt(slog.LevelWarn, sink)(&dependencies)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd, args := commandFor(dependencies, args)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		return fmt.Errorf("run judge locally: %w", err)
	}
	return nil
}

func TestRun_APullRequestNumberWithoutAServerIsANoteThatItWasNotFiledAndNoWarning(t *testing.T) {
	proj := newProject(t, "web", "//apps/web/...")
	var logged bytes.Buffer

	run := runOneErrorFinding(t, nil, proj, false, "--json", "--pr-number", "7", "--pr-title", "fix")
	plain := runOneErrorFinding(t, nil, proj, false, "--json")
	require.NoError(t, runLocalLogging(t, proj, &logged, "--absolute", "--no-baseline-update", "--pr-number", "7", "--pr-title", "fix"))

	require.NoError(t, run.err)
	assert.Contains(t, run.projectJSON(t)["notes"], map[string]any{"code": "pull_request_not_filed", "text": "The pull request was not filed: there is no server to file it on."})
	assert.NotContains(t, plain.projectJSON(t)["notes"], map[string]any{"code": "pull_request_not_filed", "text": "The pull request was not filed: there is no server to file it on."})
	assert.Empty(t, logged.String())
}

func TestRun_AServerOrATokenGivenEmptyIsRefusedNotReadAsLocal(t *testing.T) {
	for _, flag := range []string{"--server", "--token"} {
		t.Run(flag, func(t *testing.T) {
			proj := newProject(t, "web", "//apps/web/...")
			var logged bytes.Buffer

			err := runLocalLogging(t, proj, &logged, flag, "")

			require.Error(t, err)
			assert.Contains(t, err.Error(), flag+" was given empty")
		})
	}
}

func TestRun_ATimeoutThatIsNotPositiveIsRefused(t *testing.T) {
	for _, given := range []string{"0", "-1s", "0s"} {
		t.Run(given, func(t *testing.T) {
			proj := newProject(t, "web", "//apps/web/...")
			var logged bytes.Buffer

			err := runLocalLogging(t, proj, &logged, "--timeout="+given)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "--timeout must be longer than zero")
		})
	}
}

func TestRun_AConfigGivenEmptyIsRefusedNotReadAsTheDefault(t *testing.T) {
	proj := newProject(t, "web", "//apps/web/...")
	var logged bytes.Buffer

	err := runLocalLogging(t, proj, &logged, "--config", "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "--config was given empty")
}

func TestRun_AnIncompletePullRequestIsRefusedBeforeJudgingAndNamesTheFlag(t *testing.T) {
	cases := map[string]struct {
		args []string
		flag string
	}{
		"a number without a title":   {args: []string{"--pr-number", "7"}, flag: "--pr-title"},
		"a number that is zero":      {args: []string{"--pr-number", "0", "--pr-title", "fix"}, flag: "--pr-number"},
		"a number that is too large": {args: []string{"--pr-number", "4294967303", "--pr-title", "fix"}, flag: "--pr-number"},
		"a number that is negative":  {args: []string{"--pr-number", "-2", "--pr-title", "fix"}, flag: "--pr-number"},
		"a title without a number":   {args: []string{"--pr-title", "fix"}, flag: "--pr-title"},
		"an author without number":   {args: []string{"--pr-author", "me"}, flag: "--pr-author"},
		"a branch without a number":  {args: []string{"--pr-branch", "feat"}, flag: "--pr-branch"},
		"a target without a number":  {args: []string{"--pr-target", "main"}, flag: "--pr-target"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			proj := newProject(t, "web", "//apps/web/...")

			err := runLocalLogging(t, proj, &bytes.Buffer{}, append([]string{"--absolute", "--no-baseline-update"}, each.args...)...)

			require.Error(t, err)
			assert.Contains(t, err.Error(), each.flag)
		})
	}
}

func TestRun_APullRequestNumberWithAServerDoesNotWarnAboutIt(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}}}
	proj := newProjectWithGate(t, "core", "//core/...")
	var logged bytes.Buffer

	_, err := runDelegatedSeeded(t, server, proj, loggingAt(slog.LevelWarn, &logged), &bytes.Buffer{}, &bytes.Buffer{}, "--pr-number", "7", "--pr-title", "fix")

	require.NoError(t, err)
	assert.NotContains(t, logged.String(), "--pr-number")
}

const gateServerURL = "http://gavel.example.com"

func projectAllowingErrors(t *testing.T, key string, maxErrors int) projectagg.Project {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, float64(maxErrors)),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, 100),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, 100))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//core/..."), projecttest.Moment)
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	return project
}

func errorsAllowed(count int) sendtoserver.Gate {
	return sendtoserver.Gate{Rules: []sendtoserver.GateRule{{
		Subtype: "code_quality", Strategy: gatepolicy.StrategyCountBySeverity,
		Thresholds: map[string]float64{"maxError": float64(count), "maxWarning": 100, "maxNote": 100},
	}}}
}

type gateRun struct {
	out    string
	errOut string
	err    error
}

func (r gateRun) projectJSON(t *testing.T) map[string]any {
	t.Helper()
	var parsed struct {
		Projects []map[string]any `json:"projects"`
	}
	require.NoError(t, json.Unmarshal([]byte(r.out), &parsed), r.out)
	require.Len(t, parsed.Projects, 1)
	return parsed.Projects[0]
}

func runOneErrorFinding(t *testing.T, server *judgingServer, yamlProject projectagg.Project, quick bool, args ...string) gateRun {
	t.Helper()
	finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{yamlProject}}
	if server != nil {
		finder.server = gavelspacetest.Server(t, gateServerURL, "tok")
	}
	dependencies := newRunDeps(t, finder)
	if server != nil {
		dependencies.connect = func(string, string, string) (judgeworkspace.RemoteServer, error) { return server, nil }
	}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	parsed := stubFindingsParser{results: []parsefind.Parsed{
		{RuleID: "R1", Severity: finding.SeverityError, FilePath: "a.go", Line: 1, Message: "m", Driver: "tool", ToolFingerprint: "fp-err-001"},
	}}
	handler := parsefind.NewHandler(map[string]parsefind.Parser{"sarif": parsed})
	dependencies.collectEvH = collectevidence.NewHandler(
		&findingsCollectorWithData{findings: parsed.results},
		nil, nil, handler, testCoverageHandler(), nil,
	)
	var cmd = NewCommand(runnerOf(dependencies))
	if quick {
		cmd = newQuickCommand(dependencies)
	}
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(append([]string{"--absolute"}, args...))
	err := cmd.Execute()
	return gateRun{out: out.String(), errOut: errOut.String(), err: err}
}

func TestRun_ADraftWithAServerPassesWithTheLenientGateOfTheServerWhereGavelYamlWouldFail(t *testing.T) {
	server := &judgingServer{hasGate: true, publishedGate: errorsAllowed(5)}

	run := runOneErrorFinding(t, server, newProjectWithGate(t, "core", "//core/..."), false, "--no-baseline-update", "--json")

	require.NoError(t, run.err)
	project := run.projectJSON(t)
	assert.Equal(t, "pass", project["verdict"])
	assert.Equal(t, "server", project["gate_from"])
	assert.Equal(t, "local", project["judged_by"])
	assert.Equal(t, gateServerURL, project["server_url"])
	assert.Empty(t, server.opened, "a draft sends nothing")
}

func TestRun_ADraftWithAServerFailsWithTheStrictGateOfTheServerWhereGavelYamlWouldPass(t *testing.T) {
	server := &judgingServer{hasGate: true, publishedGate: errorsAllowed(0)}

	run := runOneErrorFinding(t, server, projectAllowingErrors(t, "core", 5), false, "--no-baseline-update", "--json")

	require.ErrorIs(t, run.err, ErrVerdictFail)
	assert.Equal(t, "fail", run.projectJSON(t)["verdict"])
	assert.Equal(t, "server", run.projectJSON(t)["gate_from"])
}

func TestRun_AQuickRunWithAServerIsAlsoJudgedWithTheGateOfTheServer(t *testing.T) {
	server := &judgingServer{hasGate: true, publishedGate: errorsAllowed(5)}

	run := runOneErrorFinding(t, server, newProjectWithGate(t, "core", "//core/..."), true, "--json")

	require.NoError(t, run.err)
	assert.Equal(t, "server", run.projectJSON(t)["gate_from"])
}

func TestRun_ADraftKeepsTheGateOfGavelYamlWhenTheServerHasNoneForTheProject(t *testing.T) {
	for name, server := range map[string]*judgingServer{
		"no gate":    {publishedGate: sendtoserver.Gate{}},
		"no project": {publishedErr: preparegate.ErrProjectNotOnServer},
	} {
		t.Run(name, func(t *testing.T) {
			run := runOneErrorFinding(t, server, newProjectWithGate(t, "core", "//core/..."), false, "--no-baseline-update", "--json")

			require.ErrorIs(t, run.err, ErrVerdictFail)
			project := run.projectJSON(t)
			assert.Equal(t, "gavel.yaml", project["gate_from"])
			assert.Equal(t, gateServerURL, project["server_url"])
		})
	}
}

func TestRun_ADraftFailsWhenTheServerCannotSayWhatItsGateIs(t *testing.T) {
	server := &judgingServer{hasGate: true, publishedErr: errors.New("status 502")}

	run := runOneErrorFinding(t, server, projectAllowingErrors(t, "core", 5), false, "--no-baseline-update", "--json")

	require.Error(t, run.err)
	require.NotErrorIs(t, run.err, ErrVerdictFail)
	assert.Contains(t, run.err.Error(), "the quality gate on the server could not be read")
	assert.Contains(t, run.err.Error(), "status 502")
	assert.Equal(t, 1, strings.Count(run.err.Error(), "quality gate"), "the failure is said once: %s", run.err)
	assert.Empty(t, run.out, "no verdict is given with a gate that is not the one of the server")
}

func TestRun_AWholeRunDoesNotAskForTheGateBecauseTheServerJudges(t *testing.T) {
	server := &judgingServer{hasGate: true, publishedGate: errorsAllowed(0), judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass", Rulings: []sendtoserver.Ruling{{Subtype: "code_quality", Passed: true, State: "passed"}}}}}

	run := runOneErrorFinding(t, server, projectAllowingErrors(t, "core", 5), false, "--json")

	require.NoError(t, run.err)
	assert.Empty(t, server.gateReads)
	project := run.projectJSON(t)
	assert.Equal(t, "server", project["judged_by"])
	assert.Equal(t, "server", project["gate_from"])
}

func TestRun_ARunThatSetTheGateOfTheServerSaysTheGateCameFromGavelYaml(t *testing.T) {
	server := &judgingServer{judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass", Rulings: []sendtoserver.Ruling{{Subtype: "code_quality", Passed: true, State: "passed"}}}}}

	run := runOneErrorFinding(t, server, projectAllowingErrors(t, "core", 5), false, "--json")

	require.NoError(t, run.err)
	assert.Equal(t, "gavel.yaml", run.projectJSON(t)["gate_from"])
}

func TestRun_AServerThatJudgedWithoutAnyRuleOfAGateIsSaidToHaveNoGate(t *testing.T) {
	server := &judgingServer{hasGate: true, judgement: sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass", Rulings: []sendtoserver.Ruling{{Subtype: "tool_execution", Passed: true, State: "passed"}}}}}

	run := runOneErrorFinding(t, server, projectAllowingErrors(t, "core", 5), false, "--json")

	require.NoError(t, run.err)
	project := run.projectJSON(t)
	assert.Equal(t, "none", project["gate_from"])
	assert.Contains(t, project["notes"], map[string]any{"code": "no_quality_gate", "text": "No quality gate is set for core: nothing was demanded, so PASS says nothing of its quality."})
}

func TestRun_WithoutAServerTheGateComesFromGavelYamlAndThereIsNoServerUrl(t *testing.T) {
	run := runOneErrorFinding(t, nil, projectAllowingErrors(t, "core", 5), false, "--json")

	require.NoError(t, run.err)
	project := run.projectJSON(t)
	assert.Equal(t, "gavel.yaml", project["gate_from"])
	assert.Equal(t, "local", project["judged_by"])
	assert.NotContains(t, project, "server_url")
}

func TestRun_ADraftSaysInTextThatItWasJudgedWithTheGateOfTheServerAndNothingWasSent(t *testing.T) {
	server := &judgingServer{hasGate: true, publishedGate: errorsAllowed(5)}

	run := runOneErrorFinding(t, server, newProjectWithGate(t, "core", "//core/..."), false, "--no-baseline-update")

	require.NoError(t, run.err)
	assert.Contains(t, run.out, "judged with the quality gate of "+gateServerURL+"; nothing was sent")
}

func TestRun_ADraftWhoseGateIsTheOneOfGavelYamlSaysSoInText(t *testing.T) {
	server := &judgingServer{publishedErr: preparegate.ErrProjectNotOnServer}

	run := runOneErrorFinding(t, server, projectAllowingErrors(t, "core", 5), false, "--no-baseline-update")

	require.NoError(t, run.err)
	assert.Contains(t, run.out, "judged with the quality gate of gavel.yaml, not the server's, which has none for core; nothing was sent")
}

func TestRun_ARunWithoutAServerSaysInTextThatItWasJudgedWithGavelYaml(t *testing.T) {
	run := runOneErrorFinding(t, nil, projectAllowingErrors(t, "core", 5), false)

	require.NoError(t, run.err)
	assert.Contains(t, run.out, "judged with the quality gate of gavel.yaml")
	assert.NotContains(t, run.out, "nothing was sent")
}

type recordingResolver struct {
	asked []string
}

func (r *recordingResolver) FindOwnerTarget(_ context.Context, _, file string) (string, error) {
	r.asked = append(r.asked, file)
	return "//core/lib:lib", nil
}

func (r *recordingResolver) ReadsFile(context.Context, string, string, string, map[string][]string, bool) (bool, error) {
	return true, nil
}

func runTargetFile(t *testing.T, written string, resolver *recordingResolver, relative func(workspace string) string) (string, error) {
	t.Helper()
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "core"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "core", "a.go"), []byte("package core\n"), 0o644))
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	dependencies.targetResolver = resolver
	if relative != nil {
		written = relative(workspace)
	}
	cmd := newQuickCommand(dependencies)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--json", "--target-file=" + written})
	err := cmd.Execute()
	return out.String(), err
}

func TestRun_ATargetFileIsAskedAndReportedAsThePathInsideTheWorkspace(t *testing.T) {
	for name, written := range map[string]func(string) string{
		"relative":  func(string) string { return "core/a.go" },
		"dot slash": func(string) string { return "./core/a.go" },
		"absolute":  func(workspace string) string { return filepath.Join(workspace, "core", "a.go") },
	} {
		t.Run(name, func(t *testing.T) {
			resolver := &recordingResolver{}

			out, err := runTargetFile(t, "", resolver, written)

			require.NoError(t, err)
			assert.Equal(t, []string{"core/a.go"}, resolver.asked)
			var parsed struct {
				Projects []struct {
					TargetFile string `json:"target_file"`
				} `json:"projects"`
			}
			require.NoError(t, json.Unmarshal([]byte(out), &parsed), out)
			require.Len(t, parsed.Projects, 1)
			assert.Equal(t, "core/a.go", parsed.Projects[0].TargetFile)
		})
	}
}

func TestRun_ATargetFileOutsideTheWorkspaceOrMissingFailsBeforeAnyAnalysis(t *testing.T) {
	for name, testCase := range map[string]struct {
		written string
		message string
	}{
		"outside": {written: "../elsewhere.go", message: "outside the workspace"},
		"missing": {written: "core/missing.go", message: "does not exist"},
	} {
		t.Run(name, func(t *testing.T) {
			resolver := &recordingResolver{}

			_, err := runTargetFile(t, testCase.written, resolver, nil)

			require.Error(t, err)
			assert.Contains(t, err.Error(), testCase.message)
			assert.Empty(t, resolver.asked)
		})
	}
}

type noTargetBuildsItError struct{}

func (noTargetBuildsItError) Error() string {
	return "bazel query owner: exit status 7: not declared in package"
}
func (noTargetBuildsItError) BuildsNothing() bool { return true }

func TestRun_AFileNoBazelTargetBuildsSaysSoAndWhatToDo(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	dependencies.targetResolver = &stubTargetResolver{ownerErr: noTargetBuildsItError{}}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--target-file=main.go"})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Equal(t, "no Bazel target builds main.go: Gavel does not analyse it, and neither does CI. If it is code, add it to a target of its BUILD file and try again", err.Error())
}

func TestRun_AFileNoBazelTargetBuildsIsAnsweredAsAFieldOfTheJSONWithTheSameFailure(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	dependencies.targetResolver = &stubTargetResolver{ownerErr: noTargetBuildsItError{}}
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"--target-file=main.go", "--json"})

	err := cmd.Execute()

	require.Error(t, err, "the exit code is the one of a failure, as without --json")
	var document struct {
		Projects       []any `json:"projects"`
		NoTargetBuilds *struct {
			File    string `json:"file"`
			Message string `json:"message"`
		} `json:"no_target_builds"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &document))
	require.NotNil(t, document.NoTargetBuilds)
	assert.Equal(t, "main.go", document.NoTargetBuilds.File)
	assert.Equal(t, err.Error(), document.NoTargetBuilds.Message)
	assert.Empty(t, document.Projects)
}

func TestRun_AFileNobodyAnalysesIsAnsweredAsAFieldOfTheJSONAndAsTheNoteSaysIt(t *testing.T) {
	proj := newProject(t, "core", "//core/...")
	dependencies := newRunDeps(t, fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}})
	dependencies.targetResolver = &stubTargetResolver{ownerTarget: "//core:f"}
	dependencies.collectEvH = collectevidence.NewHandler(nil, nil, nil, nil, nil, nil)
	workspace := t.TempDir()
	writeGavelConfig(t, workspace)
	dependencies.resolveWorkspace = func() (string, error) { return workspace, nil }
	cmd := newQuickCommand(dependencies)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetArgs([]string{"--target-file=main.go", "--json"})

	err := cmd.Execute()

	require.Error(t, err, "the exit code is the one of a failure, as for a file no target builds")
	var document struct {
		Projects       []any `json:"projects"`
		NobodyAnalyses *struct {
			File    string `json:"file"`
			Message string `json:"message"`
		} `json:"nobody_analyses"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &document))
	require.NotNil(t, document.NobodyAnalyses)
	assert.Equal(t, "main.go", document.NobodyAnalyses.File)
	assert.Equal(t, "No analyzer of core looks at main.go: no finding is not a clean file.", document.NobodyAnalyses.Message)
	assert.Equal(t, err.Error(), document.NobodyAnalyses.Message)
	assert.Empty(t, document.Projects)
}

type deps struct {
	submitH          *submit.Handler
	collectEvH       *collectevidence.Handler
	registrar        declaredworkspace.Registrar
	baselines        preparebaseline.BaselineRepository
	resolveWorkspace WorkspaceResolver
	source           judgeworkspace.SourceContext
	validate         judgeworkspace.StructureVerifier
	log              *slog.Logger
	connect          judgeworkspace.ServerConnector
	sources          sendtoserver.SourceReader
	projectGates     preparegate.ProjectGates
	verdicts         storedverdicts.Verdicts
	targetResolver   judgeworkspace.TargetResolver
	files            judgeworkspace.WorkspaceFiles
}

func runnerOf(fixture deps) Runner {
	if fixture.registrar == nil {
		fixture.registrar = stubRegistrar{}
	}
	if fixture.validate == nil {
		fixture.validate = stubStructureVerifier{}
	}
	if fixture.collectEvH == nil {
		fixture.collectEvH = collectevidence.NewHandler(nil, nil, nil, nil, nil, nil)
	}
	if fixture.targetResolver == nil {
		fixture.targetResolver = &stubTargetResolver{}
	}
	if fixture.connect == nil {
		fixture.connect = stubServerConnector
	}
	if fixture.sources == nil {
		fixture.sources = stubSourceReader
	}
	if fixture.projectGates == nil {
		fixture.projectGates = stubProjectGates
	}
	if fixture.verdicts == nil {
		fixture.verdicts = verdictfile.Store{}
	}
	if fixture.files == nil {
		fixture.files = workspacefiles.Disk{}
	}
	if fixture.log == nil {
		fixture.log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	handler := judgeworkspace.NewHandler(judgeworkspace.Dependencies{
		Submit:         fixture.submitH,
		Collect:        fixture.collectEvH,
		Registrar:      fixture.registrar,
		Baselines:      fixture.baselines,
		SourceContext:  fixture.source,
		Verifier:       fixture.validate,
		Files:          fixture.files,
		TargetResolver: fixture.targetResolver,
		Connector:      fixture.connect,
		Sources:        fixture.sources,
		ProjectGates:   fixture.projectGates,
		Verdicts:       fixture.verdicts,
		Log:            fixture.log,
	})
	return NewRunner(handler, fixture.resolveWorkspace, fixture.log)
}

type fakeRemoteServer struct {
	sendtoserver.Server
	fetched []string
}

func (f *fakeRemoteServer) PublishedGate(context.Context, string) (sendtoserver.Gate, error) {
	return sendtoserver.Gate{}, nil
}

func (f *fakeRemoteServer) DeclareGavelspace(context.Context, string, []string) error { return nil }

func (f *fakeRemoteServer) DefaultBranch(context.Context, string) (string, error) {
	return "", preparebaseline.ErrRemoteProjectNotFound
}

func (f *fakeRemoteServer) FetchBaseline(_ context.Context, projectKey string) (*preparebaseline.RemoteBaseline, error) {
	f.fetched = append(f.fetched, projectKey)
	return &preparebaseline.RemoteBaseline{HasPrevious: true, Fingerprints: map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp1", "fp2"}}}, nil
}

func TestRun_AFlagGivenEmptyStopsTheRunBeforeAnyAnalysis(t *testing.T) {
	for _, flag := range []string{"--target-file=", "--project=", "--branch=", "--commit="} {
		t.Run(flag, func(t *testing.T) {
			proj := newProject(t, "core", "//core/...")
			finder := fakeFinder{gavelspace: newGavelspace(t, "test"), projects: []projectagg.Project{proj}}

			buf, err := newJudgeCommand(t, finder, flag)

			require.Error(t, err)
			assert.Contains(t, err.Error(), strings.TrimSuffix(flag, "="))
			assert.Contains(t, err.Error(), "empty")
			assert.NotContains(t, buf.String(), "PASS")
		})
	}
}

func TestEmitResults_AProjectThatWasNotJudgedSaysSoInsteadOfCountingNothing(t *testing.T) {
	results := []judgeworkspace.ProjectResult{{Name: "ghost", Verdict: "fail", NotJudged: "no target matches //ghost/...: check the pattern of the project in gavel.yaml"}}
	var out bytes.Buffer

	require.NoError(t, emitResults(&out, results, nil, Options{}, time.Now()))

	text := out.String()
	assert.Contains(t, text, "Project ghost was not judged: no target matches //ghost/...")
	assert.Contains(t, text, "VERDICT: FAIL")
	assert.Contains(t, text, "not judged")
	assert.NotContains(t, text, "0 findings")
	assert.NotContains(t, text, "judged without a quality gate")
}

func TestEmitResults_WhenEveryProjectWasSkippedItSaysNothingWasLookedAt(t *testing.T) {
	var out bytes.Buffer

	require.NoError(t, emitResults(&out, nil, []judgeworkspace.SkippedProject{{Name: "free", Reason: "no analyzer"}}, Options{}, time.Now()))

	assert.Contains(t, out.String(), "Nothing was looked at")
}
