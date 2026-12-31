package judgeworkspace

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

type preparation struct {
	Baselines preparebaseline.BaselineRepository
	Gates     preparegate.ProjectGates
	Server    RemoteServer
	Log       *slog.Logger
}

type gateSources map[string]preparegate.ProjectGate

func (p preparation) PrepareBaselines(ctx context.Context, tenantID string, projects []declaredworkspace.Project, serverURL string, onlyTheComparedBranch bool) (preparebaseline.Result, error) {
	inputs := make([]preparebaseline.ProjectInput, 0, len(projects))
	for _, project := range projects {
		inputs = append(inputs, preparebaseline.ProjectInput{ID: project.ID, Key: project.Key, Name: project.Name, DefaultBranch: project.DefaultBranch})
	}
	if _, err := preparebaseline.NewCommand(tenantID, inputs); err != nil {
		p.Log.WarnContext(ctx, "baseline preparation refused", "error", err)
		return preparebaseline.Result{}, nil
	}

	var opts []preparebaseline.HandlerOption
	opts = append(opts, preparebaseline.WithBaselineLogger(p.Log))
	if p.Server != nil {
		opts = append(opts, preparebaseline.WithFetcher(p.Server), preparebaseline.WithOnlyTheServerBaseline())
	}
	if onlyTheComparedBranch {
		opts = append(opts, preparebaseline.WithOnlyTheComparedBranch())
	}

	handler := preparebaseline.NewHandler(p.Baselines, opts...)
	result := preparebaseline.Result{Baselines: make([]preparebaseline.ProjectBaseline, 0, len(inputs))}
	for _, input := range inputs {
		one, err := preparebaseline.NewCommand(tenantID, []preparebaseline.ProjectInput{input})
		if err != nil {
			return preparebaseline.Result{}, fmt.Errorf("prepare the baselines: %w", err)
		}
		prepared, err := handler.Execute(ctx, one)
		if refusal, refused := refusedToGive("baseline", err); refused {
			result.Baselines = append(result.Baselines, preparebaseline.ProjectBaseline{ProjectName: input.Name, Refused: refusal})
			continue
		}
		if err != nil && p.Server != nil {
			return preparebaseline.Result{}, BaselineOnServerUnreadableError{Server: serverURL, Cause: err}
		}
		if err != nil {
			return preparebaseline.Result{}, fmt.Errorf("prepare the baselines: %w", err)
		}
		result.Baselines = append(result.Baselines, prepared.Baselines...)
	}
	return result, nil
}

func (p preparation) PrepareGates(ctx context.Context, view declaredworkspace.Workspace, sent bool) (gateSources, error) {
	if p.Server == nil || sent {
		return nil, nil
	}
	inputs := make([]preparegate.ProjectInput, 0, len(view.Projects))
	for _, project := range view.Projects {
		inputs = append(inputs, preparegate.ProjectInput{ID: project.ID, Key: project.Key, Name: project.Name})
	}
	if _, err := preparegate.NewCommand(view.TenantID, inputs); err != nil {
		return nil, fmt.Errorf("prepare the quality gates: %w", err)
	}
	handler := preparegate.NewHandler(p.Server, p.Gates)
	from := make(gateSources, len(inputs))
	for _, input := range inputs {
		one, err := preparegate.NewCommand(view.TenantID, []preparegate.ProjectInput{input})
		if err != nil {
			return nil, fmt.Errorf("prepare the quality gates: %w", err)
		}
		result, err := handler.Execute(ctx, one)
		if refusal, refused := refusedToGive("quality gate", err); refused {
			from[input.Name] = preparegate.ProjectGate{ProjectName: input.Name, Refused: refusal}
			continue
		}
		if err != nil {
			return nil, GateOnServerUnreadableError{Cause: err}
		}
		for _, gate := range result.Gates {
			from[gate.ProjectName] = gate
		}
	}
	return from, nil
}

func (p preparation) DeclareGavelspace(ctx context.Context, view declaredworkspace.Workspace, results []ProjectResult) {
	if p.Server == nil {
		return
	}
	judged := make(map[string]bool, len(results))
	for _, result := range results {
		if result.JudgedBy == JudgedByServer {
			judged[result.Name] = true
		}
	}
	keys := make([]string, 0, len(judged))
	for _, project := range view.Projects {
		if judged[project.Name] {
			keys = append(keys, project.Key)
		}
	}
	if len(keys) == 0 {
		return
	}
	err := p.Server.DeclareGavelspace(ctx, view.Gavelspace, keys)
	switch {
	case err == nil:
	case errors.Is(err, sendtoserver.ErrForbidden):
		p.Log.DebugContext(ctx, "the token may not declare the gavelspace on the server: it needs the project_sync scope", "gavelspace", view.Gavelspace)
	default:
		p.Log.WarnContext(ctx, "could not declare the gavelspace on the server", "gavelspace", view.Gavelspace, "error", err)
	}
}

func markWhereTheGateCameFrom(results []ProjectResult, drafts gateSources, declared map[string]int, serverURL string) {
	for index := range results {
		result := &results[index]
		if !result.Judged() {
			continue
		}
		switch {
		case result.JudgedBy == JudgedByServer && result.GateAdopted:
			result.GateFrom = preparegate.FromGavelYaml
		case result.JudgedBy == JudgedByServer:
			result.GateFrom = preparegate.FromServer
		case drafts[result.Name].From != "":
			result.GateFrom = drafts[result.Name].From
			result.ServerURL = serverURL
		default:
			result.GateFrom = preparegate.FromGavelYaml
		}
		if gateRulesOf(*result, drafts, declared) == 0 {
			result.GateFrom = preparegate.FromNone
		}
	}
}

type BaselineOnServerUnreadableError struct {
	Server string
	Cause  error
}

func (e BaselineOnServerUnreadableError) Error() string {
	return fmt.Sprintf("the baseline on the server %s could not be read: %v", e.Server, e.Cause)
}

func (e BaselineOnServerUnreadableError) Unwrap() error { return e.Cause }

type GateOnServerUnreadableError struct {
	Cause error
}

func (e GateOnServerUnreadableError) Error() string {
	return fmt.Sprintf("the quality gate on the server could not be read: %v", e.Cause)
}

func (e GateOnServerUnreadableError) Unwrap() error { return e.Cause }

func gateRulesOf(result ProjectResult, drafts gateSources, declared map[string]int) int {
	switch {
	case result.JudgedBy == JudgedByServer && !result.GateAdopted:
		return gateRulesRuledBy(result)
	case drafts[result.Name].From == preparegate.FromServer:
		return drafts[result.Name].Rules
	}
	return declared[result.Name]
}

func gateRulesRuledBy(result ProjectResult) int {
	if result.WithoutQualityGate() {
		return 0
	}
	return 1
}

func declaredGateRules(projects []declaredworkspace.Project) map[string]int {
	rules := make(map[string]int, len(projects))
	for _, project := range projects {
		rules[project.Name] = len(project.GateRules)
	}
	return rules
}
