package validateworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	workspacevo "github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
	"github.com/usegavel/gavel/core/workspace/workspacetest"
)

type fakeVerifier struct {
	issues         []string
	byHand         []string
	err            error
	workspace      string
	selection      map[string][]string
	toolingKnown   bool
	toolingUnknown bool
}

func (f *fakeVerifier) VerifyStructure(workspace string, selection map[string][]string) ([]string, error) {
	f.workspace = workspace
	f.selection = selection
	f.toolingKnown = true
	return f.issues, f.err
}

func (f *fakeVerifier) VerifyByHand(string) ([]string, error) {
	return f.byHand, f.err
}

func (f *fakeVerifier) VerifyStructureWithoutTooling(workspace string) ([]string, error) {
	f.workspace = workspace
	f.toolingUnknown = true
	return f.issues, f.err
}

type fakeProjects struct {
	result showprojects.Result
	err    error
}

func (f *fakeProjects) Execute(context.Context, showprojects.Query) (showprojects.Result, error) {
	return f.result, f.err
}

type fakeFolders struct {
	ofNobody []string
	err      error
	declared []string
}

func (f *fakeFolders) OfNobody(_ string, declared []string) ([]string, error) {
	f.declared = declared
	return f.ofNobody, f.err
}

type fakeLoader struct {
	result loaddeclaration.Result
	err    error
	query  loaddeclaration.Query
}

func (f *fakeLoader) Execute(_ context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error) {
	f.query = query
	return f.result, f.err
}

const workspace = "/repo"

func run(t *testing.T, verifier *fakeVerifier, loader *fakeLoader, opts ...validateworkspace.QueryOption) validateworkspace.Result {
	t.Helper()
	query, err := validateworkspace.NewQuery(workspace, opts...)
	require.NoError(t, err)
	result, err := validateworkspace.NewHandler(verifier, loader, &fakeProjects{}, &fakeFolders{}, quiet()).Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func declared(path string) loaddeclaration.Result {
	return loaddeclaration.Result{ConfigPath: path}
}

func missingFile(path string) error {
	read := &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	return fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError(path, fmt.Errorf("read gavel config: %s: %w", path, read)))
}

func texts(result validateworkspace.Result) []string {
	texts := make([]string, 0, len(result.Issues))
	for _, issue := range result.Issues {
		texts = append(texts, issue.Text)
	}
	return texts
}

func TestExecute_AGoodWorkspaceHasNoIssues(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")})

	assert.Empty(t, result.Issues)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
	assert.Empty(t, result.Libraries)
}

func TestExecute_ALoaderThatPassesTheExplicitPathAndTheWorkspace(t *testing.T) {
	loader := &fakeLoader{result: declared("/elsewhere/mine.yaml")}
	verifier := &fakeVerifier{}

	result := run(t, verifier, loader, validateworkspace.WithConfigPath("/elsewhere/mine.yaml"))

	assert.Equal(t, workspace, loader.query.Workspace())
	assert.Equal(t, "/elsewhere/mine.yaml", loader.query.ConfigPath())
	assert.Equal(t, workspace, verifier.workspace)
	assert.Equal(t, "/elsewhere/mine.yaml", result.ConfigPath)
}

func TestExecute_AFileThatIsNotThereIsAMissingDeclarationNamedFromTheWorkspace(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{err: missingFile(filepath.Join(workspace, ".gavel", "gavel.yaml"))})

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.MissingDeclaration, result.Issues[0].Kind)
	assert.Equal(t, ".gavel/gavel.yaml not found", result.Issues[0].Text)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
}

func TestExecute_AMissingFileThatWasAskedForIsTheConfigPathOfTheResult(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{err: missingFile("/repo/ci/gavel.yaml")}, validateworkspace.WithConfigPath("ci/gavel.yaml"))

	assert.Equal(t, "ci/gavel.yaml", result.ConfigPath)
}

func TestExecute_AMissingFileOutsideTheWorkspaceKeepsItsWholePath(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{err: missingFile("/elsewhere/mine.yaml")})

	assert.Equal(t, []string{"/elsewhere/mine.yaml not found"}, texts(result))
}

func TestExecute_AFileThatCannotBeUsedSaysWhyWithoutTheLoadingPrefixes(t *testing.T) {
	cause := fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError("/repo/.gavel/gavel.yaml",
		fmt.Errorf("%w: projects[1] %q: tooling: language %q: unknown tool %q (known: golangci-lint)", loaddeclaration.ErrInvalidDeclaration, "api", "go", "golangci-lnt")))

	result := run(t, &fakeVerifier{}, &fakeLoader{err: cause})

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.Declaration, result.Issues[0].Kind)
	assert.Equal(t, `.gavel/gavel.yaml cannot be used: projects[1] "api": tooling: language "go": unknown tool "golangci-lnt" (known: golangci-lint)`, result.Issues[0].Text)
}

func TestExecute_AFileThatCannotBeReadAtAllIsNotCalledMissing(t *testing.T) {
	denied := &fs.PathError{Op: "open", Path: "/repo/.gavel/gavel.yaml", Err: fs.ErrPermission}
	cause := fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError("/repo/.gavel/gavel.yaml", denied))

	result := run(t, &fakeVerifier{}, &fakeLoader{err: cause})

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.Declaration, result.Issues[0].Kind)
	assert.Contains(t, result.Issues[0].Text, "permission denied")
}

func TestExecute_AnErrorWithoutAPathNamesTheDefaultPlace(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{err: errors.New("boom")})

	assert.Equal(t, []string{".gavel/gavel.yaml cannot be used: boom"}, texts(result))
}

func TestExecute_ABrokenDeclarationDoesNotHideTheStructure(t *testing.T) {
	verifier := &fakeVerifier{issues: []string{"gavel.bazelrc not found", ".bazelrc missing: try-import"}}
	loader := &fakeLoader{err: missingFile("/repo/.gavel/gavel.yaml")}

	result := run(t, verifier, loader)

	assert.Equal(t, []string{".gavel/gavel.yaml not found", "gavel.bazelrc not found", ".bazelrc missing: try-import"}, texts(result))
	assert.Equal(t, validateworkspace.Structure, result.Issues[1].Kind)
	assert.Equal(t, validateworkspace.Structure, result.Issues[2].Kind)
}

func TestExecute_TheArchitectureFileThatCannotBeUsedIsAnIssueAfterTheStructure(t *testing.T) {
	loader := &fakeLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: loaddeclaration.WorkspaceView{ArchPolicyError: `unknown layer "domein"`}}}

	result := run(t, &fakeVerifier{issues: []string{"MODULE.bazel not found"}}, loader)

	assert.Equal(t, []string{"MODULE.bazel not found", `.gavel/architecture.yml cannot be used: unknown layer "domein"`}, texts(result))
	assert.Equal(t, validateworkspace.Architecture, result.Issues[1].Kind)
}

func TestExecute_LibraryLayersAreReportedInTheOrderOfTheFile(t *testing.T) {
	view := loaddeclaration.WorkspaceView{ArchPolicy: &loaddeclaration.ArchPolicyView{Layers: []loaddeclaration.ArchLayerView{
		{Name: "domain", Patterns: []string{"internal/domain/..."}},
		{Name: "spring", Patterns: []string{"org/springframework/..."}, Library: true},
		{Name: "sql", Patterns: []string{"database/sql/..."}, Library: true},
	}}}

	result := run(t, &fakeVerifier{}, &fakeLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: view}})

	assert.Equal(t, []string{"spring", "sql"}, result.Libraries)
	assert.Empty(t, result.Issues)
}

func TestExecute_AFailureOfTheStructureCheckItselfIsAnError(t *testing.T) {
	query, err := validateworkspace.NewQuery(workspace)
	require.NoError(t, err)
	handler := validateworkspace.NewHandler(&fakeVerifier{err: errors.New("disk")}, &fakeLoader{}, &fakeProjects{}, &fakeFolders{}, quiet())

	_, err = handler.Execute(context.Background(), query)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "verify the structure")
	assert.Contains(t, err.Error(), "disk")
}

func TestNewQuery_RefusesAnEmptyWorkspace(t *testing.T) {
	_, err := validateworkspace.NewQuery("  ")

	require.ErrorIs(t, err, validateworkspace.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	assert.Panics(t, func() { validateworkspace.NewHandler(nil, &fakeLoader{}, &fakeProjects{}, &fakeFolders{}, quiet()) })
	assert.Panics(t, func() { validateworkspace.NewHandler(&fakeVerifier{}, nil, &fakeProjects{}, &fakeFolders{}, quiet()) })
	assert.Panics(t, func() { validateworkspace.NewHandler(&fakeVerifier{}, &fakeLoader{}, nil, &fakeFolders{}, quiet()) })
	assert.Panics(t, func() { validateworkspace.NewHandler(&fakeVerifier{}, &fakeLoader{}, &fakeProjects{}, nil, quiet()) })
}

func TestExecute_TheReasonStartsFromTheCauseOfTheDeclarationErrorAndKeepsItsOwnWords(t *testing.T) {
	cause := fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError("/repo/.gavel/gavel.yaml",
		fmt.Errorf("%w: %w: load workspace: the bridge is wrong", loaddeclaration.ErrInvalidDeclaration, loaddeclaration.ErrInvalidDeclaration)))

	result := run(t, &fakeVerifier{}, &fakeLoader{err: cause})

	assert.Equal(t, []string{".gavel/gavel.yaml cannot be used: load workspace: the bridge is wrong"}, texts(result))
}

func projectWithTooling(t *testing.T, selection map[string][]string) declaration.Declaration {
	t.Helper()
	pattern := projecttest.TargetPattern(t, "//backend/...")
	scope, err := projectvo.NewScope(pattern, nil)
	require.NoError(t, err)
	plan, err := analysisplan.NewPlan(scope, selection, nil, analysisplan.CoverageOptions{})
	require.NoError(t, err)
	project, err := declaredproject.New("backend", pattern, nil, nil, plan)
	require.NoError(t, err)
	return workspacetest.Declaration(t, "my-monorepo", workspacevo.Workspace{}, project)
}

func TestExecute_TheStructureIsCheckedForTheToolingTheDeclarationNames(t *testing.T) {
	verifier := &fakeVerifier{}
	loaded := loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", Declaration: projectWithTooling(t, map[string][]string{"go": {"golangci-lint"}, "python": {"ruff"}})}

	run(t, verifier, &fakeLoader{result: loaded})

	assert.True(t, verifier.toolingKnown)
	assert.False(t, verifier.toolingUnknown)
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}, "python": {"ruff"}}, verifier.selection)
}

func TestExecute_WhenTheDeclarationCannotBeReadOnlyWhatDoesNotDependOnTheToolingIsChecked(t *testing.T) {
	verifier := &fakeVerifier{}

	run(t, verifier, &fakeLoader{err: errors.New("boom")})

	assert.True(t, verifier.toolingUnknown)
	assert.False(t, verifier.toolingKnown)
}

func TestExecute_AMissingArchitectureFileIsNotOneThatCannotBeCorrected(t *testing.T) {
	loader := &fakeLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: loaddeclaration.WorkspaceView{ArchPolicyError: "it does not exist, and project \"api\" selects archtest", ArchPolicyMissing: true}}}

	result := run(t, &fakeVerifier{}, loader)

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.MissingArchitecture, result.Issues[0].Kind)
}

func TestExecute_TheRepairOfAMissingDeclarationCreatesTheDefaultFile(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{err: missingFile(filepath.Join(workspace, ".gavel", "gavel.yaml"))})

	assert.Equal(t, "gavel init", result.Repair)
}

func TestExecute_TheRepairOfAMissingDeclarationThatWasAskedForCreatesThatFile(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{err: missingFile("/repo/ci/gavel.yaml")}, validateworkspace.WithConfigPath("ci/gavel.yaml"))

	assert.Equal(t, "gavel init --config=ci/gavel.yaml", result.Repair)
}

func TestExecute_TheRepairOfADeclaredWorkspaceAppliesTheDeclarationAgain(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")})

	assert.Equal(t, "gavel init --from=.gavel/gavel.yaml", result.Repair)
}

func TestExecute_TheRepairOfADeclarationElsewhereNamesItTwice(t *testing.T) {
	result := run(t, &fakeVerifier{}, &fakeLoader{result: declared("/repo/gavel.yaml")})

	assert.Equal(t, "gavel init --from=gavel.yaml --config=gavel.yaml", result.Repair)
}

func TestExecute_WhatInitCannotRepairIsAnIssueOfItsOwnKind(t *testing.T) {
	verifier := &fakeVerifier{byHand: []string{"bazel_dep rules_go: take out line 4 of MODULE.bazel"}}

	result := run(t, verifier, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")})

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.ByHand, result.Issues[0].Kind)
	assert.Equal(t, "bazel_dep rules_go: take out line 4 of MODULE.bazel", result.Issues[0].Text)
}

func TestNewQuery_RefusesAConfigPathGivenEmpty(t *testing.T) {
	for _, path := range []string{"", "  "} {
		_, err := validateworkspace.NewQuery("/repo", validateworkspace.WithGivenConfigPath(path))

		require.ErrorIs(t, err, validateworkspace.ErrInvalidQuery)
		assert.Contains(t, err.Error(), "config")
	}
}

func TestNewQuery_AConfigPathGivenIsCarried(t *testing.T) {
	query, err := validateworkspace.NewQuery("/repo", validateworkspace.WithGivenConfigPath("ci/gavel.yaml"))

	require.NoError(t, err)
	assert.Equal(t, "ci/gavel.yaml", query.ConfigPath())
}

func projectsWith(unreadable map[string]string, names ...string) *fakeProjects {
	projects := make([]showprojects.Project, 0, len(names))
	for _, name := range names {
		projects = append(projects, showprojects.Project{Project: loaddeclaration.ProjectView{Name: name}, Baseline: showprojects.Baseline{Unreadable: unreadable[name]}})
	}
	return &fakeProjects{result: showprojects.Result{Projects: projects}}
}

func runWith(t *testing.T, projects *fakeProjects, folders *fakeFolders) validateworkspace.Result {
	t.Helper()
	query, err := validateworkspace.NewQuery(workspace)
	require.NoError(t, err)
	loader := &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}
	result, err := validateworkspace.NewHandler(&fakeVerifier{}, loader, projects, folders, quiet()).Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func TestExecute_ABaselineThatCannotBeReadIsAnIssueWithWhatTheRunWouldSay(t *testing.T) {
	reason := ".gavel/baseline/core/findings: line 1 is a merge conflict marker; fix it or restore it from git"

	result := runWith(t, projectsWith(map[string]string{"core": reason}, "core", "web"), &fakeFolders{})

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.Baseline, result.Issues[0].Kind)
	assert.Contains(t, result.Issues[0].Text, "core")
	assert.Contains(t, result.Issues[0].Text, reason)
}

func TestExecute_ABaselineFolderOfNoDeclaredProjectIsToldAndTheWorkspaceStaysValid(t *testing.T) {
	result := runWith(t, projectsWith(nil, "core", "web"), &fakeFolders{ofNobody: []string{"old-name"}})

	assert.Empty(t, result.Issues)
	require.Len(t, result.Notes, 1)
	assert.Contains(t, result.Notes[0], ".gavel/baseline/old-name")
	assert.Contains(t, result.Notes[0], "core, web")
}

func TestExecute_TheFoldersAreAskedWithTheNamesOfTheDeclaredProjects(t *testing.T) {
	folders := &fakeFolders{}

	runWith(t, projectsWith(nil, "core", "team/app"), folders)

	assert.Equal(t, []string{"core", "team/app"}, folders.declared)
}

func TestExecute_BaselinesAreNotAskedWhenTheDeclarationCannotBeLoaded(t *testing.T) {
	query, err := validateworkspace.NewQuery(workspace)
	require.NoError(t, err)
	projects := &fakeProjects{err: errors.New("must not be asked")}

	result, err := validateworkspace.NewHandler(&fakeVerifier{}, &fakeLoader{err: missingFile("/repo/.gavel/gavel.yaml")}, projects, &fakeFolders{ofNobody: []string{"x"}}, quiet()).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Notes)
}

func TestExecute_AFolderListThatCannotBeReadStopsTheValidation(t *testing.T) {
	query, err := validateworkspace.NewQuery(workspace)
	require.NoError(t, err)
	loader := &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}

	_, err = validateworkspace.NewHandler(&fakeVerifier{}, loader, projectsWith(nil, "core"), &fakeFolders{err: errors.New("disk")}, quiet()).Execute(context.Background(), query)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "baselines")
}
