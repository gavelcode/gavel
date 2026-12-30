package judgeworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

func (setup *fixture) leaveUnfinished(t *testing.T, opts ...judgeworkspace.CommandOption) error {
	t.Helper()
	if err := judgeworkspace.NewHandler(setup.deps).LeaveUnfinished(context.Background(), "/ws", opts...); err != nil {
		return fmt.Errorf("leave unfinished: %w", err)
	}
	return nil
}

func namesOf(runs []storedverdicts.Unfinished) []string {
	names := make([]string, 0, len(runs))
	for _, run := range runs {
		names = append(names, run.Project)
	}
	return names
}

func TestLeaveUnfinished_AFullRunMarksEveryProjectOfGavelYamlAndThenForgetsTheirVerdictsOnly(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.declared = []string{"core", "web"}

	require.NoError(t, setup.leaveUnfinished(t))

	require.Len(t, setup.verdicts.left, 1)
	assert.Equal(t, []string{"core", "web"}, namesOf(setup.verdicts.left[0]))
	assert.Equal(t, [][]string{{"core", "web"}}, setup.verdicts.forgotten)
	assert.Equal(t, []string{"leave", "forget"}, setup.verdicts.events, "the mark is there before anything is deleted")
}

func TestLeaveUnfinished_ARunOfOneProjectMarksAndForgetsThatProjectOnly(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.declared = []string{"core", "web"}

	require.NoError(t, setup.leaveUnfinished(t, judgeworkspace.WithProject("web"), judgeworkspace.WithConfig("ci.yaml")))

	assert.Equal(t, []string{"web"}, namesOf(setup.verdicts.left[0]))
	assert.Equal(t, [][]string{{"web"}}, setup.verdicts.forgotten)
	assert.Equal(t, []declaredworkspace.Request{{Workspace: "/ws", ConfigPath: "ci.yaml"}}, setup.registrar.declaredAsked)
}

func TestLeaveUnfinished_WhatTheRunWasAskedToJudgeNotBeingKnownMarksItWithoutDeletingAnything(t *testing.T) {
	cases := map[string]struct {
		declared    []string
		declaredErr error
		options     []judgeworkspace.CommandOption
		full        bool
	}{
		"gavel.yaml cannot be read, a full run":    {declaredErr: errors.New("parse"), full: true},
		"gavel.yaml cannot be read, one project":   {declaredErr: errors.New("parse"), options: []judgeworkspace.CommandOption{judgeworkspace.WithProject("core")}},
		"the project is not in gavel.yaml":         {declared: []string{"core"}, options: []judgeworkspace.CommandOption{judgeworkspace.WithProject("nowhere")}},
		"the scope is unknown, gavel.yaml is read": {declared: []string{"core"}, options: []judgeworkspace.CommandOption{judgeworkspace.OfUnknownScope()}, full: true},
	}
	for name, given := range cases {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			setup.registrar.declared = given.declared
			setup.registrar.declaredErr = given.declaredErr

			require.NoError(t, setup.leaveUnfinished(t, given.options...))

			require.Len(t, setup.verdicts.left, 1)
			require.Len(t, setup.verdicts.left[0], 1)
			assert.True(t, setup.verdicts.left[0][0].NotKnown())
			assert.Equal(t, given.full, setup.verdicts.left[0][0].Full, "whether the run was a full one is kept")
			assert.Empty(t, setup.verdicts.forgotten)
		})
	}
}

func TestLeaveUnfinished_ARunThatStoresNothingLeavesNoMark(t *testing.T) {
	for name, option := range map[string]judgeworkspace.CommandOption{
		"dry run":       judgeworkspace.DryRun(),
		"findings only": judgeworkspace.FindingsOnly(),
		"target file":   judgeworkspace.WithTargetFile("core/a.go"),
	} {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			setup.registrar.declared = []string{"core"}

			require.NoError(t, setup.leaveUnfinished(t, option))
			require.NoError(t, setup.leaveUnfinished(t, option, judgeworkspace.WithProject("core")))

			assert.Empty(t, setup.verdicts.left)
			assert.Empty(t, setup.verdicts.forgotten)
			assert.Empty(t, setup.registrar.declaredAsked)
		})
	}
}

func TestLeaveUnfinished_AnOptionThatWillBeRefusedDoesNotKeepTheRunFromMarking(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.declared = []string{"core"}

	require.NoError(t, setup.leaveUnfinished(t, judgeworkspace.WithCommit(""), judgeworkspace.WithProject("core")))

	assert.Equal(t, []string{"core"}, namesOf(setup.verdicts.left[0]))
}

func TestLeaveUnfinished_AMarkThatCannotBeLeftStopsTheRunAndDeletesNothing(t *testing.T) {
	setup := newFixture(t)
	setup.registrar.declared = []string{"core"}
	setup.verdicts.leaveErr = errors.New("permission denied")

	err := setup.leaveUnfinished(t)

	require.ErrorContains(t, err, "mark the run as not finished: permission denied")
	assert.Empty(t, setup.verdicts.forgotten)
}

func TestExecute_EveryWayToStopBeforeTheEndLeavesTheMarkAndTakesNoneAway(t *testing.T) {
	cases := map[string]func(setup *fixture) []judgeworkspace.CommandOption{
		"the structure of the workspace": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.deps.Verifier = fakeVerifier{issues: []string{"missing .bazelrc"}}
			return nil
		},
		"a verifier that fails": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.deps.Verifier = fakeVerifier{err: errBoom}
			return nil
		},
		"gavel.yaml that cannot be loaded": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.registrar.err = errors.New("parse gavel config: invalid")
			return nil
		},
		"a server that cannot be reached": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.registrar.view.ServerURL = sendingServer
			return nil
		},
		"a git that is not there": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.source.commitErr = errBoom
			return nil
		},
		"a project that does not exist": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.registrar.err = errors.New("project \"nowhere\" is not declared")
			return []judgeworkspace.CommandOption{judgeworkspace.WithProject("nowhere")}
		},
		"a verdict that cannot be stored": func(setup *fixture) []judgeworkspace.CommandOption {
			setup.declare(t, theProject("core"))
			setup.verdicts.err = errBoom
			return nil
		},
	}
	for name, stops := range cases {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			setup.registrar.declared = []string{"core"}
			options := stops(setup)

			_, err := setup.execute(t, "/ws", options...)

			require.Error(t, err)
			require.Len(t, setup.verdicts.left, 1, "the mark is left before anything can fail")
			assert.Empty(t, setup.verdicts.finished)
		})
	}
}

func TestExecute_AMarkedRunThatCannotMarkStopsBeforeAnythingIsRead(t *testing.T) {
	setup := newFixture(t)
	setup.verdicts.leaveErr = errors.New("permission denied")

	_, err := setup.execute(t, "/ws")

	require.ErrorContains(t, err, "permission denied")
	assert.Empty(t, setup.registrar.got.Workspace, "gavel.yaml is not read")
	assert.Empty(t, setup.source.asked, "git is not asked")
}

func TestExecute_ARunThatEndsTakesAwayItsMarksAndThoseOfRunsThatDidNotKnowTheirProjects(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("core"))
	setup.registrar.declared = []string{"core"}

	_, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	require.Len(t, setup.verdicts.finished, 1)
	assert.ElementsMatch(t, []storedverdicts.Unfinished{
		{Project: "core", StartedAt: setup.verdicts.left[0][0].StartedAt}, {}, {Full: true},
	}, setup.verdicts.finished[0])
	assert.Equal(t, []string{"leave", "forget", "finish"}, setup.verdicts.events)
}

func TestExecute_ARunOfOneProjectLeavesTheMarkOfAFullRunThatDidNotKnowItsProjects(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("core"))
	setup.registrar.declared = []string{"core"}

	_, err := setup.execute(t, "/ws", judgeworkspace.WithProject("core"))

	require.NoError(t, err)
	require.Len(t, setup.verdicts.finished, 1)
	for _, finished := range setup.verdicts.finished[0] {
		assert.False(t, finished.NotKnown() && finished.Full, "only a full run takes away the mark of a full run")
	}
	assert.Contains(t, namesOf(setup.verdicts.finished[0]), "core")
}

func TestExecute_ARunThatStoresNothingTakesNoMarkAway(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("core"))

	_, err := setup.execute(t, "/ws", judgeworkspace.DryRun())

	require.NoError(t, err)
	assert.Empty(t, setup.verdicts.left)
	assert.Empty(t, setup.verdicts.finished)
}

func TestExecute_AFullRunThatEndsAlsoTakesAwayTheMarkOfAProjectThatGavelYamlHasNoMore(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("core"))
	setup.registrar.declared = []string{"core"}
	setup.verdicts.marked = []storedverdicts.Unfinished{{Project: "gone"}, {Project: "core"}}

	_, err := setup.execute(t, "/ws")

	require.NoError(t, err)
	assert.Contains(t, namesOf(setup.verdicts.finished[0]), "gone")
}

func TestExecute_ARunOfOneProjectLeavesTheMarkOfAnotherOne(t *testing.T) {
	setup := newFixture(t)
	setup.declare(t, theProject("core"))
	setup.registrar.declared = []string{"core"}
	setup.verdicts.marked = []storedverdicts.Unfinished{{Project: "gone"}}

	_, err := setup.execute(t, "/ws", judgeworkspace.WithProject("core"))

	require.NoError(t, err)
	assert.NotContains(t, namesOf(setup.verdicts.finished[0]), "gone")
}
