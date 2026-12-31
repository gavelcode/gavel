package judgeworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type answered struct {
	status int
	reason string
}

func (a answered) Error() string { return fmt.Sprintf("status %d: %s", a.status, a.reason) }

func (a answered) Status() int { return a.status }

func (a answered) Reason() string { return a.reason }

type serverAnswering struct {
	sendtoserver.Server
	baselines map[string]error
	gates     map[string]error
	asked     []string
}

func (s *serverAnswering) FetchBaseline(_ context.Context, key string) (*preparebaseline.RemoteBaseline, error) {
	s.asked = append(s.asked, key)
	return nil, s.baselines[key]
}

func (s *serverAnswering) DeclareGavelspace(context.Context, string, []string) error { return nil }

func (s *serverAnswering) DefaultBranch(context.Context, string) (string, error) {
	return "", preparebaseline.ErrRemoteProjectNotFound
}

func (s *serverAnswering) PublishedGate(_ context.Context, key string) (sendtoserver.Gate, error) {
	s.asked = append(s.asked, key)
	return sendtoserver.Gate{}, s.gates[key]
}

type permissiveGates struct{}

func (permissiveGates) Enforce(context.Context, tenant.TenantID, projectvo.ProjectID, sendtoserver.Gate) error {
	return nil
}

func threeProjects() []declaredworkspace.Project {
	return []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333331", Key: "first", Name: "first", DefaultBranch: "main"},
		{ID: "33333333-3333-3333-3333-333333333332", Key: "second", Name: "second", DefaultBranch: "main"},
		{ID: "33333333-3333-3333-3333-333333333333", Key: "third", Name: "third", DefaultBranch: "main"},
	}
}

func preparationWith(server *serverAnswering) judgeworkspace.Preparation {
	return judgeworkspace.Preparation{
		Baselines: casefiletest.NewBaselines(),
		Gates:     permissiveGates{},
		Server:    server,
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestPrepareBaselines_AProjectThatTheServerRefusesIsSetAsideAndTheOthersAreRead(t *testing.T) {
	for _, status := range []int{400, 403, 404, 409, 422, 429} {
		for _, refusedAt := range []string{"first", "second", "third"} {
			t.Run(fmt.Sprintf("%d on %s", status, refusedAt), func(t *testing.T) {
				server := &serverAnswering{baselines: map[string]error{refusedAt: fmt.Errorf("fetch baseline: %w", answered{status: status, reason: "it belongs to another gavelspace"})}}

				result, err := preparationWith(server).PrepareBaselines(context.Background(), localTenantID, threeProjects(), sendingServer, false)

				require.NoError(t, err)
				assert.Equal(t, []string{"first", "second", "third"}, server.asked, "the others are read after the refused one")
				require.Len(t, result.Baselines, 3)
				for _, baseline := range result.Baselines {
					if baseline.ProjectName == refusedAt {
						assert.Contains(t, baseline.Refused, "it belongs to another gavelspace")
						assert.Contains(t, baseline.Refused, fmt.Sprint(status))
						continue
					}
					assert.Empty(t, baseline.Refused, baseline.ProjectName)
				}
			})
		}
	}
}

func TestPrepareBaselines_WhatIsAboutEverybodyStopsTheCommandAtTheFirstProject(t *testing.T) {
	causes := map[string]error{
		"the server does not answer": errors.New("send the request: connection refused"),
		"the server fails":           fmt.Errorf("fetch baseline: %w", answered{status: 500, reason: "boom"}),
		"unavailable":                fmt.Errorf("fetch baseline: %w", answered{status: 503, reason: "later"}),
		"the token is not known":     errors.New("the token is not known to the server"),
		"not a server of gavel":      errors.New("http://x answered 404 without the problem document of the API"),
	}
	for name, cause := range causes {
		t.Run(name, func(t *testing.T) {
			server := &serverAnswering{baselines: map[string]error{"first": cause}}

			_, err := preparationWith(server).PrepareBaselines(context.Background(), localTenantID, threeProjects(), sendingServer, false)

			var unreadable judgeworkspace.BaselineOnServerUnreadableError
			require.ErrorAs(t, err, &unreadable)
			require.ErrorIs(t, err, cause)
			assert.Equal(t, []string{"first"}, server.asked, "nothing else is asked")
		})
	}
}

func TestPrepareBaselines_AFailureOfEverybodyAfterARefusalStillStopsTheCommand(t *testing.T) {
	server := &serverAnswering{baselines: map[string]error{"first": answered{status: 403, reason: "no"}, "second": errors.New("connection reset")}}

	_, err := preparationWith(server).PrepareBaselines(context.Background(), localTenantID, threeProjects(), sendingServer, false)

	var unreadable judgeworkspace.BaselineOnServerUnreadableError
	require.ErrorAs(t, err, &unreadable)
	assert.Contains(t, err.Error(), "connection reset")
}

func TestPrepareGates_AProjectThatTheServerRefusesIsSetAsideAndTheOthersAreRead(t *testing.T) {
	for _, status := range []int{403, 409, 422} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := &serverAnswering{gates: map[string]error{"second": answered{status: status, reason: "that project is not yours"}}}
			view := declaredworkspace.Workspace{TenantID: localTenantID, Projects: threeProjects()}

			gates, err := preparationWith(server).PrepareGates(context.Background(), view, false)

			require.NoError(t, err)
			assert.Equal(t, []string{"first", "second", "third"}, server.asked)
			assert.Contains(t, gates["second"].Refused, "that project is not yours")
			assert.Empty(t, gates["first"].Refused)
			assert.Empty(t, gates["third"].Refused)
			assert.Equal(t, preparegate.FromGavelYaml, gates["first"].From)
		})
	}
}

func TestPrepareGates_WhatIsAboutEverybodyStopsTheCommand(t *testing.T) {
	for name, cause := range map[string]error{
		"the server fails": answered{status: 500, reason: "boom"},
		"no answer":        errors.New("connection refused"),
	} {
		t.Run(name, func(t *testing.T) {
			server := &serverAnswering{gates: map[string]error{"first": cause}}
			view := declaredworkspace.Workspace{TenantID: localTenantID, Projects: threeProjects()}

			_, err := preparationWith(server).PrepareGates(context.Background(), view, false)

			var unreadable judgeworkspace.GateOnServerUnreadableError
			require.ErrorAs(t, err, &unreadable)
			assert.Equal(t, []string{"first"}, server.asked)
		})
	}
}

type recordedTargets struct {
	mu      sync.Mutex
	targets []string
}

func (l *recordedTargets) CollectFindings(_ context.Context, _ string, targets []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.targets = append(l.targets, targets...)
	return collectevidence.FindingsRun{Reports: []collectevidence.FindingsReport{{Source: "sarif", Data: []byte("{}")}}}, nil
}

func TestExecute_AProjectThatTheServerRefusesIsNotJudgedNorAnalysedAndTheOthersAre(t *testing.T) {
	for name, options := range map[string][]judgeworkspace.CommandOption{
		"not sent: findings only": {judgeworkspace.FindingsOnly()},
		"not sent: no update":     {judgeworkspace.WithoutBaselineUpdate()},
	} {
		t.Run(name, func(t *testing.T) {
			setup := newFixture(t)
			tools := &recordedTargets{}
			setup.deps.Collect = collectevidence.NewHandler(tools, nil, nil, parsefind.NewHandler(map[string]parsefind.Parser{"sarif": noFindings{}}), nil, nil)
			server := &serverAnswering{
				baselines: map[string]error{"b": fmt.Errorf("fetch baseline: %w", answered{status: 409, reason: "the project belongs to another gavelspace"})},
				gates:     map[string]error{"b": answered{status: 409, reason: "the project belongs to another gavelspace"}},
			}
			setup.deps.Connector = func(string, string, string) (judgeworkspace.RemoteServer, error) { return server, nil }
			setup.registrar.view.ServerURL = sendingServer
			first, second := theProject("a"), theProject("b")
			first.TargetPattern, second.TargetPattern = "//a/...", "//b/..."
			setup.declare(t, first)
			setup.registrar.view.Projects = append(setup.registrar.view.Projects, second)

			result, err := setup.execute(t, t.TempDir(), options...)

			require.NoError(t, err)
			require.Len(t, result.Projects, 2)
			refused := result.Projects[1]
			assert.Equal(t, "b", refused.Name)
			assert.Equal(t, "fail", refused.Verdict)
			assert.Contains(t, refused.NotJudged, "the project belongs to another gavelspace")
			assert.Contains(t, refused.NotJudged, "409")
			assert.Empty(t, refused.JudgedBy)
			assert.NotContains(t, tools.targets, "//b/...", "a project that will not be judged is not analysed")
			assert.True(t, slices.Contains(tools.targets, "//a/..."))
			assert.Empty(t, result.Projects[0].NotJudged)
			assert.True(t, result.Unapproved())
		})
	}
}
