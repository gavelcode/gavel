package validate_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/validate"
)

type noProjects struct{}

func (noProjects) Execute(context.Context, showprojects.Query) (showprojects.Result, error) {
	return showprojects.Result{}, nil
}

type noFolders struct{}

func (noFolders) OfNobody(string, []string) ([]string, error) { return nil, nil }

type strayFolders struct{ names []string }

func (s strayFolders) OfNobody(string, []string) ([]string, error) { return s.names, nil }

func stubWorkspaceResolver() (string, error) { return "/repo", nil }

func failingWorkspaceResolver() (string, error) { return "", errors.New("no workspace") }

type stubVerifier struct {
	issues []string
	byHand []string
	err    error
}

func (s stubVerifier) VerifyStructure(string, map[string][]string) ([]string, error) {
	return s.issues, s.err
}

func (s stubVerifier) VerifyByHand(string) ([]string, error) { return s.byHand, s.err }

func (s stubVerifier) VerifyStructureWithoutTooling(string) ([]string, error) {
	return s.issues, s.err
}

type stubLoader struct {
	result loaddeclaration.Result
	err    error
	query  *loaddeclaration.Query
}

func (s *stubLoader) Execute(_ context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error) {
	if s.query != nil {
		*s.query = query
	}
	return s.result, s.err
}

func goodLoader() *stubLoader {
	return &stubLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml"}}
}

func missingLoader() *stubLoader {
	path := "/repo/.gavel/gavel.yaml"
	read := &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	return &stubLoader{err: fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError(path, read))}
}

func brokenLoader() *stubLoader {
	cause := fmt.Errorf("%w: projects[0] %q: boom", loaddeclaration.ErrInvalidDeclaration, "api")
	return &stubLoader{err: fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError("/repo/.gavel/gavel.yaml", cause))}
}

func architectureLoader() *stubLoader {
	return &stubLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: loaddeclaration.WorkspaceView{ArchPolicyError: `unknown layer "domein"`}}}
}

func execute(t *testing.T, verifier stubVerifier, loader *stubLoader, args ...string) (string, error) {
	t.Helper()
	cmd := validate.NewCommand(stubWorkspaceResolver, validateworkspace.NewHandler(verifier, loader, noProjects{}, noFolders{}, quietChecks()))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

type failOnNthWriter struct {
	n       int
	written int
}

func (w *failOnNthWriter) Write(p []byte) (int, error) {
	w.written++
	if w.written >= w.n {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

func TestValidateShowsValidWhenNoIssues(t *testing.T) {
	out, err := execute(t, stubVerifier{}, goodLoader())

	require.NoError(t, err)
	assert.Contains(t, out, "VALID")
	assert.NotContains(t, out, "INVALID")
	assert.NotContains(t, out, "Run gavel init")
}

func TestValidatePassesTheConfigFlagToTheLoader(t *testing.T) {
	loader := goodLoader()
	loader.query = &loaddeclaration.Query{}

	_, err := execute(t, stubVerifier{}, loader, "--config", "ci/gavel.yaml")

	require.NoError(t, err)
	assert.Equal(t, "ci/gavel.yaml", loader.query.ConfigPath())
	assert.Equal(t, "/repo", loader.query.Workspace())
}

func TestValidateSaysThatALayerThatMatchesNoFolderIsALibraryWhenAllIsValid(t *testing.T) {
	loader := goodLoader()
	loader.result.View.ArchPolicy = &loaddeclaration.ArchPolicyView{Layers: []loaddeclaration.ArchLayerView{
		{Name: "domain", Patterns: []string{"internal/domain/..."}},
		{Name: "spring", Patterns: []string{"org/springframework/..."}, Library: true},
	}}

	out, err := execute(t, stubVerifier{}, loader)

	require.NoError(t, err)
	assert.Contains(t, out, `layer "spring" matches no folder: it can only be a library that rules deny`)
	assert.NotContains(t, out, `layer "domain"`)
}

func TestValidateDoesNotMentionLibrariesWhenThereAreIssues(t *testing.T) {
	loader := architectureLoader()
	loader.result.View.ArchPolicy = &loaddeclaration.ArchPolicyView{Layers: []loaddeclaration.ArchLayerView{{Name: "spring", Library: true}}}

	out, err := execute(t, stubVerifier{}, loader)

	require.Error(t, err)
	assert.NotContains(t, out, "matches no folder")
}

func TestValidateOfAMissingDeclarationThatWasAskedForAdvisesInitForThatFile(t *testing.T) {
	path := "/repo/ci/gavel.yaml"
	read := &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	loader := &stubLoader{err: fmt.Errorf("load workspace: %w", loaddeclaration.NewDeclarationError(path, read))}

	out, err := execute(t, stubVerifier{}, loader, "--config", "ci/gavel.yaml")

	require.Error(t, err)
	assert.Contains(t, out, "Run gavel init --config=ci/gavel.yaml to create it.")
}

func TestValidateOfAMissingDeclarationAdvisesInit(t *testing.T) {
	out, err := execute(t, stubVerifier{}, missingLoader())

	require.Error(t, err)
	assert.Contains(t, out, "INVALID")
	assert.Contains(t, out, ".gavel/gavel.yaml not found")
	assert.Contains(t, out, "Run gavel init to create it.")
	assert.NotContains(t, out, "--from")
	assert.NotContains(t, out, "Correct it by hand")
}

func TestValidateOfAStructureProblemWithAGoodDeclarationAdvisesReapplyingIt(t *testing.T) {
	out, err := execute(t, stubVerifier{issues: []string{"gavel.bazelrc not found", ".bazelrc missing include"}}, goodLoader())

	require.Error(t, err)
	assert.Contains(t, out, "gavel.bazelrc not found")
	assert.Contains(t, out, ".bazelrc missing include")
	assert.Equal(t, 1, bytes.Count([]byte(out), []byte("Run gavel init --from=.gavel/gavel.yaml to install the Bazel files again.")))
	assert.NotContains(t, out, "to create it")
}

func TestValidateOfAStructureProblemWithABrokenDeclarationAdvisesOnlyTheFile(t *testing.T) {
	out, err := execute(t, stubVerifier{issues: []string{"MODULE.bazel not found"}}, brokenLoader())

	require.Error(t, err)
	assert.Contains(t, out, "MODULE.bazel not found")
	assert.Contains(t, out, `.gavel/gavel.yaml cannot be used: projects[0] "api": boom`)
	assert.Contains(t, out, "Correct it by hand: gavel init does not rewrite it.")
	assert.NotContains(t, out, "--from")
}

func TestValidateListsAnArchitectureFileThatCannotBeUsedAndAdvisesCorrectingIt(t *testing.T) {
	out, err := execute(t, stubVerifier{issues: []string{"MODULE.bazel not found"}}, architectureLoader())

	require.Error(t, err)
	assert.Contains(t, out, `.gavel/architecture.yml cannot be used: unknown layer "domein"`)
	assert.Contains(t, out, "Correct it by hand: gavel init does not rewrite it.")
	assert.Contains(t, out, "Run gavel init --from=.gavel/gavel.yaml")
}

func TestValidateGivesEachAdviceOnce(t *testing.T) {
	loader := architectureLoader()

	out, err := execute(t, stubVerifier{issues: []string{"a", "b"}}, loader)

	require.Error(t, err)
	assert.Equal(t, 1, bytes.Count([]byte(out), []byte("Correct it by hand")))
	assert.Equal(t, 1, bytes.Count([]byte(out), []byte("Run gavel init --from")))
}

func TestValidateReturnsVerifierError(t *testing.T) {
	_, err := execute(t, stubVerifier{err: errors.New("disk read failed")}, goodLoader())

	require.Error(t, err)
	assert.Contains(t, err.Error(), "disk read failed")
}

func TestValidateReturnsWorkspaceResolverError(t *testing.T) {
	cmd := validate.NewCommand(failingWorkspaceResolver, validateworkspace.NewHandler(stubVerifier{}, goodLoader(), noProjects{}, noFolders{}, quietChecks()))
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetArgs([]string{})

	err := cmd.Execute()

	require.Error(t, err)
	assert.Contains(t, err.Error(), "no workspace")
}

func TestValidateReturnsWriteErrors(t *testing.T) {
	cases := map[string]struct {
		verifier stubVerifier
		loader   *stubLoader
		writer   interface{ Write([]byte) (int, error) }
	}{
		"on valid":      {stubVerifier{}, goodLoader(), failWriter{}},
		"on invalid":    {stubVerifier{issues: []string{"x"}}, goodLoader(), failWriter{}},
		"on an issue":   {stubVerifier{issues: []string{"x"}}, goodLoader(), &failOnNthWriter{n: 2}},
		"on the advice": {stubVerifier{issues: []string{"x"}}, goodLoader(), &failOnNthWriter{n: 3}},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			cmd := validate.NewCommand(stubWorkspaceResolver, validateworkspace.NewHandler(scenario.verifier, scenario.loader, noProjects{}, noFolders{}, quietChecks()))
			cmd.SetOut(scenario.writer)
			cmd.SetArgs([]string{})

			err := cmd.Execute()

			require.Error(t, err)
			assert.Contains(t, err.Error(), "write failed")
		})
	}
}

func TestNewCommandPanicsWithoutItsHandler(t *testing.T) {
	assert.Panics(t, func() { validate.NewCommand(stubWorkspaceResolver, nil) })
}

func TestValidateAdvisesWritingAnArchitectureFileThatDoesNotExist(t *testing.T) {
	loader := &stubLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: loaddeclaration.WorkspaceView{ArchPolicyError: `it does not exist, and project "api" selects archtest: write it, or take archtest out of its tooling`, ArchPolicyMissing: true}}}

	out, err := execute(t, stubVerifier{}, loader)

	require.Error(t, err)
	assert.Contains(t, out, "Write .gavel/architecture.yml, or run gavel init --from=.gavel/gavel.yaml to propose one from the folders it knows")
	assert.NotContains(t, out, "Correct it by hand")
}

func TestValidateAdvisesReapplyingTheFileItReadsIntoTheSameFile(t *testing.T) {
	for _, declared := range []string{"ci/gavel.yaml", "gavel.yaml"} {
		loader := &stubLoader{result: loaddeclaration.Result{ConfigPath: "/repo/" + declared}}

		out, err := execute(t, stubVerifier{issues: []string{"gavel.bazelrc not found"}}, loader)

		require.Error(t, err)
		assert.Contains(t, out, "Run gavel init --from="+declared+" --config="+declared+" to install the Bazel files again.", declared)
	}
}

func TestValidateAdvisesProposingTheArchitectureWithoutMovingTheDeclaration(t *testing.T) {
	loader := &stubLoader{result: loaddeclaration.Result{ConfigPath: "/repo/gavel.yaml", View: loaddeclaration.WorkspaceView{ArchPolicyError: "it does not exist", ArchPolicyMissing: true}}}

	out, err := execute(t, stubVerifier{}, loader)

	require.Error(t, err)
	assert.Contains(t, out, "or run gavel init --from=gavel.yaml --config=gavel.yaml to propose one")
}

func TestValidateDoesNotAdviseInitForWhatInitDoesNotRepair(t *testing.T) {
	out, err := execute(t, stubVerifier{byHand: []string{"declared twice: take out line 4 of MODULE.bazel"}}, goodLoader())

	require.Error(t, err)
	assert.Contains(t, out, "take out line 4 of MODULE.bazel")
	assert.NotContains(t, out, "Run gavel init")
	assert.Contains(t, out, "by hand")
}

func TestRun_AnEmptyConfigIsRefusedInsteadOfLookingForTheDefaultFile(t *testing.T) {
	loader := goodLoader()

	_, err := execute(t, stubVerifier{}, loader, "--config", "")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "config path was given empty")
}

func TestRun_ABaselineFolderOfNoProjectIsToldAndTheWorkspaceIsStillValid(t *testing.T) {
	cmd := validate.NewCommand(stubWorkspaceResolver, validateworkspace.NewHandler(stubVerifier{}, goodLoader(), noProjects{}, strayFolders{names: []string{"old-name"}}, quietChecks()))
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetArgs(nil)

	err := cmd.Execute()

	require.NoError(t, err)
	assert.Contains(t, buf.String(), "VALID")
	assert.Contains(t, buf.String(), ".gavel/baseline/old-name")
}

type quietBazel struct{}

func (quietBazel) CheckFiles(context.Context, string, []string, string) ([]string, error) {
	return nil, nil
}

type quietUnreadable struct{}

func (quietUnreadable) VerifyUnreadable(string) ([]string, error) { return nil, nil }

type quietArchitecture struct{}

func (quietArchitecture) LoadPolicy(string) (archpolicy.Policy, error) {
	return archpolicy.Policy{}, nil
}

type quietInit struct{}

func (quietInit) Rehearse(context.Context, string, string) error { return nil }

func quietChecks() validateworkspace.Checks {
	return validateworkspace.Checks{Bazel: quietBazel{}, Unreadable: quietUnreadable{}, Architecture: quietArchitecture{}, Init: quietInit{}}
}
