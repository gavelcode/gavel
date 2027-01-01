package validateworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/validateworkspace"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
)

type fakeBazel struct {
	problems []string
	err      error
	asked    int
	configs  []string
	namedIn  string
}

func (f *fakeBazel) CheckFiles(_ context.Context, _ string, configs []string, namedIn string) ([]string, error) {
	f.asked++
	f.configs = configs
	f.namedIn = namedIn
	return f.problems, f.err
}

type fakeUnreadable struct {
	issues []string
	err    error
}

func (f fakeUnreadable) VerifyUnreadable(string) ([]string, error) { return f.issues, f.err }

type fakeArchitecture struct {
	err error
}

func (f fakeArchitecture) LoadPolicy(string) (archpolicy.Policy, error) {
	return archpolicy.Policy{}, f.err
}

type fakeInit struct {
	refusal error
	asked   int
}

func (f *fakeInit) Rehearse(context.Context, string, string) error {
	f.asked++
	return f.refusal
}

type checkSetter func(*validateworkspace.Checks)

func quiet() validateworkspace.Checks {
	return validateworkspace.Checks{Bazel: &fakeBazel{}, Unreadable: fakeUnreadable{}, Architecture: fakeArchitecture{}, Init: &fakeInit{}}
}

func withBazel(bazel validateworkspace.BazelFiles) checkSetter {
	return func(c *validateworkspace.Checks) { c.Bazel = bazel }
}

func withUnreadable(unreadable validateworkspace.UnreadableFiles) checkSetter {
	return func(c *validateworkspace.Checks) { c.Unreadable = unreadable }
}

func withArchitecture(file validateworkspace.ArchitectureFile) checkSetter {
	return func(c *validateworkspace.Checks) { c.Architecture = file }
}

func withInit(rehearsal validateworkspace.InitRehearsal) checkSetter {
	return func(c *validateworkspace.Checks) { c.Init = rehearsal }
}

func handlerWith(verifier *fakeVerifier, loader *fakeLoader, options ...checkSetter) validateworkspace.Result {
	query, err := validateworkspace.NewQuery(workspace)
	if err != nil {
		panic(err)
	}
	checks := quiet()
	for _, option := range options {
		option(&checks)
	}
	result, err := validateworkspace.NewHandler(verifier, loader, &fakeProjects{}, &fakeFolders{}, checks).Execute(context.Background(), query)
	if err != nil {
		panic(err)
	}
	return result
}

func kinds(result validateworkspace.Result) []validateworkspace.IssueKind {
	found := make([]validateworkspace.IssueKind, 0, len(result.Issues))
	for _, issue := range result.Issues {
		found = append(found, issue.Kind)
	}
	return found
}

func TestExecute_BazelIsAskedWithTheConfigsOfTheDeclarationAndWhatItRefusesIsAProblemEach(t *testing.T) {
	bazel := &fakeBazel{problems: []string{"MODULE.bazel:15:1: syntax error", "Config value 'x' is not defined in any .rc file"}}
	loader := &fakeLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: loaddeclaration.WorkspaceView{BazelConfigs: []string{"x"}}}}

	result := handlerWith(&fakeVerifier{}, loader, withBazel(bazel))

	assert.Equal(t, []string{"Bazel refuses the workspace: MODULE.bazel:15:1: syntax error", "Bazel refuses the workspace: Config value 'x' is not defined in any .rc file"}, texts(result))
	assert.Equal(t, []validateworkspace.IssueKind{validateworkspace.BazelRefuses, validateworkspace.BazelRefuses}, kinds(result))
	assert.Equal(t, []string{"x"}, bazel.configs)
	assert.Equal(t, ".gavel/gavel.yaml", bazel.namedIn)
}

func TestExecute_BazelThatCannotBeRunIsNeverAGoodWorkspace(t *testing.T) {
	bazel := &fakeBazel{err: errors.New("bazel was not found in the PATH: install Bazel (or Bazelisk) and try again")}

	result := handlerWith(&fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withBazel(bazel))

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.BazelUnchecked, result.Issues[0].Kind)
	assert.Equal(t, "the Bazel files could not be checked: bazel was not found in the PATH: install Bazel (or Bazelisk) and try again", result.Issues[0].Text)
}

func TestExecute_BazelIsNotAskedWhenACheaperProblemOfTheBazelFilesExplainsIt(t *testing.T) {
	for name, verifier := range map[string]*fakeVerifier{
		"a missing file":                  {issues: []string{".gavel/gavel.bazelrc not found"}},
		"a problem only a person repairs": {byHand: []string{"bazel_dep(name = \"gavel_tools_go\") is declared 2 times"}},
	} {
		t.Run(name, func(t *testing.T) {
			bazel := &fakeBazel{problems: []string{"would repeat it"}}

			result := handlerWith(verifier, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withBazel(bazel))

			assert.Zero(t, bazel.asked)
			assert.Len(t, result.Issues, 1)
		})
	}
	bazel := &fakeBazel{}
	handlerWith(&fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withBazel(bazel))
	assert.Equal(t, 1, bazel.asked)
}

func TestExecute_BazelIsAskedAlsoWhenGavelYamlCannotBeUsedAndItsProblemIsTold(t *testing.T) {
	bazel := &fakeBazel{problems: []string{"MODULE.bazel:1:1: syntax error"}}

	result := handlerWith(&fakeVerifier{}, &fakeLoader{err: missingFile("/repo/.gavel/gavel.yaml")}, withBazel(bazel))

	assert.Equal(t, []string{".gavel/gavel.yaml not found", "Bazel refuses the workspace: MODULE.bazel:1:1: syntax error"}, texts(result))
	assert.Empty(t, bazel.configs)
	assert.Equal(t, ".gavel/gavel.yaml", bazel.namedIn)
}

func TestExecute_ArchitectureYmlIsReadAlsoWhenGavelYamlCannotBeUsed(t *testing.T) {
	broken := fakeArchitecture{err: errors.New(`parse architecture config: line 1: the key "layerz" is not one this file knows`)}

	result := handlerWith(&fakeVerifier{}, &fakeLoader{err: missingFile("/repo/.gavel/gavel.yaml")}, withArchitecture(broken))

	assert.Equal(t, []string{".gavel/gavel.yaml not found", `.gavel/architecture.yml cannot be used: parse architecture config: line 1: the key "layerz" is not one this file knows`}, texts(result))
	assert.Equal(t, validateworkspace.Architecture, result.Issues[1].Kind)
}

func TestExecute_WithoutGavelYamlAnArchitectureYmlThatIsNotThereOrIsGoodIsNotAProblem(t *testing.T) {
	for name, loading := range map[string]error{"missing": loaddeclaration.ErrNoArchPolicy, "good": nil} {
		t.Run(name, func(t *testing.T) {
			result := handlerWith(&fakeVerifier{}, &fakeLoader{err: missingFile("/repo/.gavel/gavel.yaml")}, withArchitecture(fakeArchitecture{err: loading}))

			assert.Equal(t, []string{".gavel/gavel.yaml not found"}, texts(result))
		})
	}
}

func TestExecute_AFileThatInitAndBazelCannotReadIsToldAsAProblemOfAPersonThatStopsInit(t *testing.T) {
	unreadable := fakeUnreadable{issues: []string{"read MODULE.bazel: open /repo/MODULE.bazel: permission denied"}}
	bazel := &fakeBazel{problems: []string{"repeats it"}}

	result := handlerWith(&fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withUnreadable(unreadable), withBazel(bazel))

	require.Len(t, result.Issues, 1)
	assert.Equal(t, validateworkspace.ByHand, result.Issues[0].Kind)
	assert.Equal(t, "read MODULE.bazel: open MODULE.bazel: permission denied", result.Issues[0].Text)
	assert.False(t, result.InitRepairs)
	assert.Zero(t, bazel.asked)
}

func TestExecute_InitIsAdvisedOnlyWhenARehearsalOfItPasses(t *testing.T) {
	structure := &fakeVerifier{issues: []string{".gavel/gavel.bazelrc not found"}}
	passing := &fakeInit{}
	refusing := &fakeInit{refusal: errors.New("install Bazel files: install module: write MODULE.bazel: open /repo/MODULE.bazel: permission denied")}

	repaired := handlerWith(structure, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withInit(passing))
	stopped := handlerWith(structure, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withInit(refusing))

	assert.True(t, repaired.InitRepairs)
	assert.Equal(t, []string{".gavel/gavel.bazelrc not found"}, texts(repaired))
	assert.False(t, stopped.InitRepairs)
	assert.Equal(t, []string{
		".gavel/gavel.bazelrc not found",
		"gavel init would stop: install Bazel files: install module: write MODULE.bazel: open MODULE.bazel: permission denied",
	}, texts(stopped))
	assert.Equal(t, validateworkspace.ByHand, stopped.Issues[1].Kind)
}

func TestExecute_InitIsNotRehearsedWhenThereIsNothingForItToRepair(t *testing.T) {
	rehearsal := &fakeInit{refusal: errors.New("would stop")}

	result := handlerWith(&fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")}, withInit(rehearsal))

	assert.Zero(t, rehearsal.asked)
	assert.Empty(t, result.Issues)
}

func TestExecute_WhenInitWouldStopOnTheArchitectureTheProblemIsNotToldTwice(t *testing.T) {
	view := loaddeclaration.WorkspaceView{ArchPolicyMissing: true, ArchPolicyError: "it does not exist, and project api selects archtest: write it"}
	loader := &fakeLoader{result: loaddeclaration.Result{ConfigPath: "/repo/.gavel/gavel.yaml", View: view}}
	rehearsal := &fakeInit{refusal: fmt.Errorf("%w: project api selects archtest", initworkspace.ErrMissingArchitecture)}

	result := handlerWith(&fakeVerifier{}, loader, withInit(rehearsal))

	assert.Equal(t, []validateworkspace.IssueKind{validateworkspace.MissingArchitecture}, kinds(result))
	assert.False(t, result.InitRepairs)
}

func TestExecute_WhenBazelIsNotAskedBecauseOfOtherProblemsTheReportSaysSoAndOtherwiseItDoesNot(t *testing.T) {
	structure := &fakeVerifier{issues: []string{".gavel/gavel.bazelrc not found"}}

	notAsked := handlerWith(structure, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")})
	asked := handlerWith(&fakeVerifier{}, &fakeLoader{result: declared("/repo/.gavel/gavel.yaml")})

	assert.Contains(t, notAsked.Notes, "Bazel was not asked because of the problems above: correct them and run gavel validate again, because Bazel may refuse more.")
	assert.Empty(t, asked.Notes)
}

func TestNewHandler_EveryCollaboratorIsRequired(t *testing.T) {
	for name, without := range map[string]func(*validateworkspace.Checks){
		"bazel":        func(c *validateworkspace.Checks) { c.Bazel = nil },
		"unreadable":   func(c *validateworkspace.Checks) { c.Unreadable = nil },
		"architecture": func(c *validateworkspace.Checks) { c.Architecture = nil },
		"init":         func(c *validateworkspace.Checks) { c.Init = nil },
	} {
		t.Run(name, func(t *testing.T) {
			checks := quiet()
			without(&checks)

			assert.Panics(t, func() {
				validateworkspace.NewHandler(&fakeVerifier{}, &fakeLoader{}, &fakeProjects{}, &fakeFolders{}, checks)
			})
		})
	}
}
