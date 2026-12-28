package gavelspaceworkspace

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/registerdeclared"
)

var _ declaredworkspace.Registrar = (*Registrar)(nil)

type Registrar struct {
	load     *loadgavelspace.Handler
	register *registerdeclared.Handler
}

func New(load *loadgavelspace.Handler, register *registerdeclared.Handler) *Registrar {
	if load == nil {
		panic("gavelspaceworkspace: loadgavelspace handler must not be nil")
	}
	if register == nil {
		panic("gavelspaceworkspace: registerdeclared handler must not be nil")
	}
	return &Registrar{load: load, register: register}
}

func (s *Registrar) Register(ctx context.Context, request declaredworkspace.Request) (declaredworkspace.Workspace, error) {
	options := []loadgavelspace.QueryOption{
		loadgavelspace.WithConfigPath(request.ConfigPath),
		loadgavelspace.WithServer(request.ServerAddress, request.ServerToken),
	}
	if request.Project != "" {
		options = append(options, loadgavelspace.WithProjectFilter(request.Project))
	}
	query, err := loadgavelspace.NewQuery(request.Workspace, options...)
	if err != nil {
		return declaredworkspace.Workspace{}, gavelspaceError{cause: err}
	}
	loaded, err := s.load.Execute(ctx, query)
	if err != nil {
		return declaredworkspace.Workspace{}, gavelspaceError{cause: err}
	}
	if loaded.View.ArchPolicyError != "" {
		return declaredworkspace.Workspace{}, gavelspaceError{cause: fmt.Errorf(".gavel/architecture.yml cannot be used: %s", loaded.View.ArchPolicyError)}
	}
	command, err := registerdeclared.NewCommand(loaded)
	if err != nil {
		return declaredworkspace.Workspace{}, gavelspaceError{cause: err}
	}
	registered, err := s.register.Execute(ctx, command)
	if err != nil {
		return declaredworkspace.Workspace{}, gavelspaceError{cause: err}
	}
	return workspaceOf(registered.View), nil
}

func workspaceOf(view loadgavelspace.WorkspaceView) declaredworkspace.Workspace {
	projects := make([]declaredworkspace.Project, 0, len(view.Projects))
	detectsCycles := view.ArchPolicy != nil && view.ArchPolicy.DetectCycles
	for _, project := range view.Projects {
		declared := projectOf(project)
		declared.DetectsCycles = detectsCycles
		projects = append(projects, declared)
	}
	return declaredworkspace.Workspace{
		TenantID:    view.TenantID,
		Gavelspace:  view.GavelspaceName,
		ServerURL:   view.ServerURL,
		ServerToken: view.ServerToken,
		Projects:    projects,
	}
}

func projectOf(project loadgavelspace.ProjectView) declaredworkspace.Project {
	rules := make([]declaredworkspace.GateRule, 0, len(project.GateRules))
	for _, rule := range project.GateRules {
		rules = append(rules, declaredworkspace.GateRule{
			Subtype:     rule.Subtype,
			Strategy:    rule.Strategy,
			Thresholds:  rule.Thresholds,
			Forbidden:   rule.Forbidden,
			MinResolved: rule.MinResolved,
			MinDelta:    rule.MinDelta,
		})
	}
	bridges := make([]declaredworkspace.Bridge, 0, len(project.Bridges))
	for _, bridge := range project.Bridges {
		bridges = append(bridges, declaredworkspace.Bridge{
			Name:        bridge.Name,
			Aspect:      bridge.Aspect,
			SARIFSuffix: bridge.SARIFSuffix,
			BuildFlags:  bridge.BuildFlags,
		})
	}
	return declaredworkspace.Project{
		ID:              project.ID,
		Key:             project.Key,
		Name:            project.Name,
		TargetPattern:   project.TargetPattern,
		ExcludePatterns: project.ExcludePatterns,
		DefaultBranch:   project.DefaultBranch,
		Languages:       project.Languages,
		ToolSelection:   project.ToolSelection,
		GateRules:       rules,
		BazelConfigs:    project.BazelConfigs,
		Bridges:         bridges,
		CoverageOptions: declaredworkspace.CoverageOptions{
			TestSizeFilters:       project.CoverageOptions.TestSizeFilters,
			TestTagFilters:        project.CoverageOptions.TestTagFilters,
			InstrumentationFilter: project.CoverageOptions.InstrumentationFilter,
		},
	}
}
