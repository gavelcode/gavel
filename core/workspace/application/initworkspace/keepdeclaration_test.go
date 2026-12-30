package initworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/application/initworkspace"
)

const (
	declaredAt   = "/repo/.gavel/gavel.yaml"
	givenAt      = "/src/gavel.yaml"
	givenContent = "name: given\n"
	otherContent = "name: declared\n"
)

func (w *world) Landing(path string) (string, bool) {
	if target, linked := w.links[path]; linked {
		path = target
	}
	_, exists := w.files[path]
	return path, exists
}

func (w *world) Present(path string) bool {
	_, exists := w.files[path]
	return exists || w.dangling[path]
}

func (w *world) Read(path string) ([]byte, fs.FileMode, error) {
	w.reads[path]++
	content, exists := w.files[path]
	if !exists {
		return nil, 0, fmt.Errorf("read %s: no such file", path)
	}
	return []byte(content), 0o640, nil
}

func (w *world) Stage(data []byte) (string, func(), error) {
	w.staged = data
	return "/staged/gavel.yaml", func() {}, nil
}

func (w *world) Put(path string, data []byte, perm fs.FileMode) error {
	w.log("put declaration")
	w.putTo, w.putData, w.putPerm = path, data, perm
	return nil
}

func (w *world) Reads(path string) bool { return w.declares[path] }

func declaredWorkspace(t *testing.T, declaration string) *world {
	t.Helper()
	env := newWorld()
	env.exists = true
	env.loadResult = reappliedView(t)
	env.folders = goFolders
	env.files = map[string]string{declaredAt: declaration, givenAt: givenContent}
	env.declares = map[string]bool{}
	env.links = map[string]string{}
	env.reads = map[string]int{}
	env.dangling = map[string]bool{}
	return env
}

func undeclaredWorkspace(t *testing.T) *world {
	t.Helper()
	env := declaredWorkspace(t, "")
	delete(env.files, declaredAt)
	env.exists = false
	return env
}

func keeping(t *testing.T, opts ...initworkspace.Option) initworkspace.Command {
	t.Helper()
	return reapply(t, append(opts, initworkspace.KeepingDeclaration())...)
}

func TestKeeping_ADeclarationThatDiffersIsRefusedAndNothingIsWritten(t *testing.T) {
	env := declaredWorkspace(t, otherContent)

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.ErrorIs(t, err, initworkspace.ErrDeclarationKept)
	assert.Contains(t, err.Error(), ".gavel/gavel.yaml")
	assert.Contains(t, err.Error(), "nothing was changed")
	assert.Contains(t, err.Error(), "a person changes it")
	assert.False(t, env.wrote(), env.events)
}

func TestKeeping_TheSameDeclarationIsInstalledForAndNoDeclarationIsWritten(t *testing.T) {
	env := declaredWorkspace(t, givenContent)

	result, err := env.handler().Execute(context.Background(), keeping(t))

	require.NoError(t, err)
	assert.Equal(t, []string{"install", "write architecture"}, env.events)
	assert.Empty(t, env.putTo)
	assert.Empty(t, env.copiedTo)
	assert.Equal(t, ".gavel/gavel.yaml", result.ConfigPath)
	assert.Equal(t, []string{"/staged/gavel.yaml", declaredAt}, env.loads, "validated from the bytes read, installed from the declaration")
}

func TestKeeping_FromIsReadOnceAndWhatIsValidatedIsWhatWasRead(t *testing.T) {
	env := undeclaredWorkspace(t)

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.NoError(t, err)
	assert.Equal(t, 1, env.reads[givenAt])
	assert.Equal(t, givenContent, string(env.staged))
	assert.Equal(t, givenContent, string(env.putData))
	assert.Equal(t, fs.FileMode(0o640), env.putPerm)
	assert.Equal(t, []string{"/staged/gavel.yaml"}, env.loads)
}

func TestKeeping_ADeclarationThatCannotBeReadIsNotReplaced(t *testing.T) {
	for name, setup := range map[string]func(*world){
		"a file that cannot be read": func(env *world) { delete(env.files, declaredAt); env.dangling[declaredAt] = true },
		"a link that goes nowhere":   func(env *world) { delete(env.files, declaredAt); env.dangling[declaredAt] = true },
	} {
		t.Run(name, func(t *testing.T) {
			env := declaredWorkspace(t, givenContent)
			setup(env)

			_, err := env.handler().Execute(context.Background(), keeping(t))

			require.ErrorIs(t, err, initworkspace.ErrDeclarationKept)
			assert.False(t, env.wrote(), env.events)
		})
	}
}

func TestKeeping_AWorkspaceWithoutADeclarationGetsTheFirstOneInEitherPlace(t *testing.T) {
	for config, wanted := range map[string]string{
		"":                        "/repo/.gavel/gavel.yaml",
		"/repo/gavel.yaml":        "/repo/gavel.yaml",
		"/repo/.gavel/gavel.yaml": "/repo/.gavel/gavel.yaml",
	} {
		t.Run(config, func(t *testing.T) {
			env := undeclaredWorkspace(t)
			var opts []initworkspace.Option
			if config != "" {
				opts = append(opts, initworkspace.WithGivenConfigPath(config))
			}

			_, err := env.handler().Execute(context.Background(), keeping(t, opts...))

			require.NoError(t, err)
			assert.Equal(t, wanted, env.putTo)
		})
	}
}

func TestKeeping_WithoutADeclarationAnyOtherPlaceIsRefused(t *testing.T) {
	for _, config := range []string{"/repo/other/gavel.yaml", "/repo/.bazelrc", "/repo/BUILD.bazel", "/repo/.gavel/architecture.yml", "/repo/inner/.gavel/gavel.yaml", "/elsewhere/gavel.yaml", "/repo/.GAVEL/gavel.yaml", "/repo/new/BUILD.bazel"} {
		t.Run(config, func(t *testing.T) {
			env := undeclaredWorkspace(t)

			_, err := env.handler().Execute(context.Background(), keeping(t, initworkspace.WithGivenConfigPath(config)))

			require.ErrorIs(t, err, initworkspace.ErrWrongPlace)
			assert.Contains(t, err.Error(), "is not where this workspace keeps its declaration")
			assert.False(t, env.wrote(), env.events)
		})
	}
}

func TestKeeping_APlaceThatIsALinkToAnotherPlaceIsThatPlace(t *testing.T) {
	env := undeclaredWorkspace(t)
	env.links["/repo/alias.yaml"] = "/repo/gavel.yaml"

	_, err := env.handler().Execute(context.Background(), keeping(t, initworkspace.WithGivenConfigPath("/repo/alias.yaml")))

	require.NoError(t, err)
	assert.Equal(t, "/repo/gavel.yaml", env.putTo)
}

func TestKeeping_TheDeclarationAtTheRootIsTheOneThatCountsAndGetsNoTwin(t *testing.T) {
	env := declaredWorkspace(t, "")
	delete(env.files, declaredAt)
	env.files["/repo/gavel.yaml"] = givenContent

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.NoError(t, err)
	assert.Empty(t, env.putTo)
	assert.Equal(t, "/repo/gavel.yaml", env.loads[len(env.loads)-1])
}

func TestKeeping_TheDeclarationAtTheRootThatDiffersIsKept(t *testing.T) {
	env := declaredWorkspace(t, "")
	delete(env.files, declaredAt)
	env.files["/repo/gavel.yaml"] = otherContent

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.ErrorIs(t, err, initworkspace.ErrDeclarationKept)
	assert.False(t, env.wrote(), env.events)
}

func TestKeeping_WithADeclarationConfigIsThatDeclarationAndNothingElse(t *testing.T) {
	for _, config := range []string{"/repo/other/gavel.yaml", "/repo/.bazelrc", "/repo/gavel.yaml", "/repo/.gavel/architecture.yml", "/elsewhere/x.yaml", "/repo/new/BUILD.bazel"} {
		t.Run(config, func(t *testing.T) {
			env := declaredWorkspace(t, givenContent)

			_, err := env.handler().Execute(context.Background(), keeping(t, initworkspace.WithGivenConfigPath(config)))

			require.ErrorIs(t, err, initworkspace.ErrDeclarationKept)
			assert.Contains(t, err.Error(), "config names")
			assert.False(t, env.wrote(), env.events)
		})
	}
}

func TestKeeping_ConfigNamingTheDeclarationIsAccepted(t *testing.T) {
	for _, config := range []string{declaredAt} {
		env := declaredWorkspace(t, givenContent)

		_, err := env.handler().Execute(context.Background(), keeping(t, initworkspace.WithGivenConfigPath(config)))

		require.NoError(t, err, config)
		assert.Empty(t, env.putTo)
	}
}

func TestKeeping_ASourceThatCannotBeUsedIsToldBeforeTheDeclarationIsKept(t *testing.T) {
	env := declaredWorkspace(t, otherContent)
	env.loadErr = fmt.Errorf("unknown tool %q", "golint")

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.ErrorIs(t, err, initworkspace.ErrUnreadableSource)
	assert.Contains(t, err.Error(), `unknown tool "golint"`)
	assert.False(t, env.wrote(), env.events)
}

func TestKeeping_ASourceThatCannotBeReadChangesNothing(t *testing.T) {
	env := declaredWorkspace(t, givenContent)
	delete(env.files, givenAt)

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.ErrorIs(t, err, initworkspace.ErrUnreadableSource)
	assert.False(t, env.wrote(), env.events)
}

func TestKeeping_EveryFileThatInitMayWriteMustLandInsideTheWorkspace(t *testing.T) {
	for _, written := range []string{".gavel", ".gavel/gavel.bazelrc", ".bazelrc", "MODULE.bazel", "BUILD.bazel", ".gavel/architecture.yml"} {
		for _, declared := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s declared=%v", written, declared), func(t *testing.T) {
				env := declaredWorkspace(t, givenContent)
				if !declared {
					delete(env.files, declaredAt)
				}
				env.writes = []string{".gavel", ".gavel/gavel.bazelrc", ".bazelrc", "MODULE.bazel", "BUILD.bazel"}
				env.links[filepath.Join(workspace, written)] = filepath.Join("/outside", written)

				_, err := env.handler().Execute(context.Background(), keeping(t))

				require.ErrorIs(t, err, initworkspace.ErrOutsideWorkspace)
				assert.Contains(t, err.Error(), "outside the workspace")
				assert.False(t, env.wrote(), env.events)
			})
		}
	}
}

func TestKeeping_TheDeclarationThatIsALinkToOutsideIsNotWrittenSoItIsFine(t *testing.T) {
	env := declaredWorkspace(t, givenContent)
	env.links[declaredAt] = "/shared/gavel.yaml"
	env.files["/shared/gavel.yaml"] = givenContent

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.NoError(t, err)
	assert.Empty(t, env.putTo)
}

func TestKeeping_AFirstDeclarationThatWouldLandOutsideIsRefused(t *testing.T) {
	env := undeclaredWorkspace(t)
	env.links["/repo/.gavel/gavel.yaml"] = "/outside/gavel.yaml"

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.ErrorIs(t, err, initworkspace.ErrOutsideWorkspace)
	assert.False(t, env.wrote(), env.events)
}

func TestKeeping_AWorkspaceThatIsReachedThroughALinkIsStillTheWorkspace(t *testing.T) {
	env := undeclaredWorkspace(t)
	env.links["/repo"] = "/real/repo"
	env.links["/repo/.gavel/gavel.yaml"] = "/real/repo/.gavel/gavel.yaml"
	env.links["/repo/.bazelrc"] = "/real/repo/.bazelrc"
	env.links["/repo/.gavel/architecture.yml"] = "/real/repo/.gavel/architecture.yml"
	env.writes = []string{".bazelrc"}

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.NoError(t, err)
}

func TestKeeping_ASourceOfAPipeIsReadOnce(t *testing.T) {
	env := declaredWorkspace(t, givenContent)

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.NoError(t, err)
	assert.Equal(t, 1, env.reads[givenAt])
}

func TestKeeping_FailuresOfTheInstallLeaveNoDeclaration(t *testing.T) {
	env := undeclaredWorkspace(t)
	env.installErr = errors.New("disk full")

	_, err := env.handler().Execute(context.Background(), keeping(t))

	require.ErrorIs(t, err, initworkspace.ErrInstallBazelFiles)
	assert.Empty(t, env.putTo)
}

func TestReplacing_AFileThatIsNotADeclarationIsNeverReplaced(t *testing.T) {
	for _, victim := range []string{"/repo/README.md", "/repo/MODULE.bazel", "/repo/.gavel/architecture.yml", "/repo/.gavel/baseline/api/baseline.json"} {
		t.Run(filepath.Base(victim), func(t *testing.T) {
			env := declaredWorkspace(t, givenContent)
			env.files[victim] = "something else\n"

			_, err := env.handler().Execute(context.Background(), reapply(t, initworkspace.WithGivenConfigPath(victim)))

			require.ErrorIs(t, err, initworkspace.ErrNotADeclaration)
			assert.Contains(t, err.Error(), "is not a declaration of Gavel")
			assert.Contains(t, err.Error(), victim[len("/repo/"):])
			assert.False(t, env.wrote(), env.events)
		})
	}
}

func TestReplacing_AStartThatOverwritesDoesNotReplaceThemEither(t *testing.T) {
	env := newWorld()
	env.exists = true
	env.folders = goFolders
	env.files = map[string]string{"/repo/README.md": "# readme\n"}

	_, err := env.handler().Execute(context.Background(), start(t, answers("go"), initworkspace.Overwriting(), initworkspace.WithGivenConfigPath("/repo/README.md")))

	require.ErrorIs(t, err, initworkspace.ErrNotADeclaration)
	assert.False(t, env.wrote(), env.events)
}

func TestReplacing_WhatIsOrCouldBeADeclarationIsReplacedWhateverIsInIt(t *testing.T) {
	for name, setup := range map[string]func(*world){
		"a file that reads as a declaration":       func(env *world) { env.files["/repo/ci/other.yaml"] = "x"; env.declares["/repo/ci/other.yaml"] = true },
		"a file named gavel.yaml that is broken":   func(env *world) { env.files["/repo/ci/gavel.yaml"] = "<<<<<<<\n" },
		"a file named gavel.yaml without projects": func(env *world) { env.files["/repo/ci/gavel.yaml"] = "name: x\n" },
		"an empty file": func(env *world) { env.files["/repo/ci/empty.tmp"] = ""; env.declares["/repo/ci/empty.tmp"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			env := declaredWorkspace(t, givenContent)
			setup(env)
			config := "/repo/ci/gavel.yaml"
			if _, ok := env.files["/repo/ci/other.yaml"]; ok {
				config = "/repo/ci/other.yaml"
			}
			if _, ok := env.files["/repo/ci/empty.tmp"]; ok {
				config = "/repo/ci/empty.tmp"
			}

			_, err := env.handler().Execute(context.Background(), reapply(t, initworkspace.WithGivenConfigPath(config)))

			require.NoError(t, err)
			assert.Equal(t, config, env.copiedTo)
		})
	}
}

func TestReplacing_TheDefaultPlacesAreReplacedWhateverTheyAreAndWhateverTheyLinkTo(t *testing.T) {
	for _, place := range []string{"/repo/.gavel/gavel.yaml", "/repo/gavel.yaml"} {
		t.Run(place, func(t *testing.T) {
			env := declaredWorkspace(t, "this is not yaml: [\n")
			env.files["/repo/shared.txt"] = "plain text\n"
			env.links[place] = "/repo/shared.txt"
			env.files[place] = "this is not yaml: [\n"

			_, err := env.handler().Execute(context.Background(), reapply(t, initworkspace.WithGivenConfigPath(place)))

			require.NoError(t, err)
			assert.Equal(t, place, env.copiedTo)
		})
	}
}

func TestReplacing_AFileThatLinksToSomethingElseIsNotReplaced(t *testing.T) {
	env := declaredWorkspace(t, givenContent)
	env.files["/repo/README.md"] = "# readme\n"
	env.links["/repo/alias.yaml"] = "/repo/README.md"

	_, err := env.handler().Execute(context.Background(), reapply(t, initworkspace.WithGivenConfigPath("/repo/alias.yaml")))

	require.ErrorIs(t, err, initworkspace.ErrNotADeclaration)
	assert.False(t, env.wrote(), env.events)
}

func TestReplacing_APersonWithoutTheFlagStillChangesTheDeclaration(t *testing.T) {
	env := declaredWorkspace(t, otherContent)

	_, err := env.handler().Execute(context.Background(), reapply(t))

	require.NoError(t, err)
	assert.Equal(t, givenAt, env.copiedFrom)
	assert.Equal(t, declaredAt, env.copiedTo)
}

func TestReplacing_APersonWithoutTheFlagMayWriteOutsideTheWorkspace(t *testing.T) {
	env := declaredWorkspace(t, otherContent)

	_, err := env.handler().Execute(context.Background(), reapply(t, initworkspace.WithGivenConfigPath("/elsewhere/gavel.yaml")))

	require.NoError(t, err)
	assert.Equal(t, "/elsewhere/gavel.yaml", env.copiedTo)
}
