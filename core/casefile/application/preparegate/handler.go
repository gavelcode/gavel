package preparegate

import (
	"context"
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type GateSource interface {
	PublishedGate(ctx context.Context, projectKey string) (sendtoserver.Gate, error)
}

type ProjectGates interface {
	Enforce(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, gate sendtoserver.Gate) error
}

type Handler struct {
	source   GateSource
	projects ProjectGates
}

func NewHandler(source GateSource, projects ProjectGates) *Handler {
	if source == nil {
		panic("preparegate: gate source must not be nil")
	}
	if projects == nil {
		panic("preparegate: project gates must not be nil")
	}
	return &Handler{source: source, projects: projects}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	projects := cmd.Projects()
	gates := make([]ProjectGate, 0, len(projects))
	for _, project := range projects {
		from, rules, err := h.prepareProject(ctx, cmd.TenantID(), project)
		if err != nil {
			return Result{}, err
		}
		gates = append(gates, ProjectGate{ProjectName: project.Name, From: from, Rules: rules})
	}
	return Result{Gates: gates}, nil
}

func (h *Handler) prepareProject(ctx context.Context, tenantID tenant.TenantID, project Project) (string, int, error) {
	gate, err := h.source.PublishedGate(ctx, project.Key)
	if errors.Is(err, ErrProjectNotOnServer) {
		return FromGavelYaml, 0, nil
	}
	if err != nil {
		return "", 0, fmt.Errorf("project %s: %w", project.Name, err)
	}
	if len(gate.Rules) == 0 && !gate.Decided {
		return FromGavelYaml, 0, nil
	}
	if err := h.projects.Enforce(ctx, tenantID, project.ID, gate); err != nil {
		return "", 0, fmt.Errorf("judge project %s with the quality gate of the server: %w", project.Name, err)
	}
	return FromServer, len(gate.Rules), nil
}
