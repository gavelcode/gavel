package gavelspaceworkspace

import (
	"context"
	"errors"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
)

var _ declaredworkspace.Registrar = (*Registrar)(nil)

type Registrar struct {
	open *openworkspace.Handler
}

func New(open *openworkspace.Handler) *Registrar {
	if open == nil {
		panic("gavelspaceworkspace: openworkspace handler must not be nil")
	}
	return &Registrar{open: open}
}

func (s *Registrar) Register(ctx context.Context, request declaredworkspace.Request) (declaredworkspace.Workspace, error) {
	options := []openworkspace.QueryOption{
		openworkspace.ToJudge(),
		openworkspace.WithConfigPath(request.ConfigPath),
		openworkspace.WithServer(request.ServerAddress, request.ServerToken),
	}
	if request.Project != "" {
		options = append(options, openworkspace.WithProject(request.Project))
	}
	query, err := openworkspace.NewQuery(request.Workspace, options...)
	if err != nil {
		return declaredworkspace.Workspace{}, gavelspaceError{cause: err}
	}
	opened, err := s.open.Execute(ctx, query)
	if err != nil {
		if errors.Is(err, loaddeclaration.ErrInvalidQuery) {
			if explained, found := loaddeclaration.Explain(request.Workspace, request.ConfigPath, err); found {
				return declaredworkspace.Workspace{}, gavelspaceError{cause: errors.New(explained)}
			}
		}
		return declaredworkspace.Workspace{}, gavelspaceError{cause: err}
	}
	return workspaceOf(opened.View), nil
}

func (s *Registrar) Declared(ctx context.Context, request declaredworkspace.Request) ([]string, error) {
	query, err := openworkspace.NewQuery(request.Workspace, openworkspace.WithConfigPath(request.ConfigPath))
	if err != nil {
		return nil, gavelspaceError{cause: err}
	}
	names, err := s.open.Declared(ctx, query)
	if err != nil {
		return nil, gavelspaceError{cause: err}
	}
	return names, nil
}

func workspaceOf(view loaddeclaration.WorkspaceView) declaredworkspace.Workspace {
	projects := make([]declaredworkspace.Project, 0, len(view.Projects))
	detectsCycles := view.ArchPolicy != nil && view.ArchPolicy.DetectCycles
	for _, project := range view.Projects {
		declared := projectOf(project)
		declared.DetectsCycles = detectsCycles
		projects = append(projects, declared)
	}
	return declaredworkspace.Workspace{
		TenantID:    view.TenantID,
		Gavelspace:  view.DeclarationName,
		ServerURL:   view.ServerURL,
		ServerToken: view.ServerToken,
		Projects:    projects,
	}
}

func projectOf(project loaddeclaration.ProjectView) declaredworkspace.Project {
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
