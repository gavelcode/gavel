package loadgavelspace

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Result struct {
	Gavelspace gavelspaceagg.Gavelspace
	Projects   []projectagg.Project
	View       WorkspaceView
}

type WorkspaceView struct {
	TenantID       string
	GavelspaceName string
	ServerURL      string
	ServerToken    string
	BazelConfigs   []string
	Projects       []ProjectView
}

type ProjectView struct {
	ID              string
	Name            string
	TargetPattern   string
	ExcludePatterns []string
	DefaultBranch   string
	Languages       []string
	ToolSelection   map[string][]string
	GateRules       []GateRuleView
	ArchPolicy      *ArchPolicyView
	BazelConfigs    []string
	Bridges         []BridgeView
}

type BridgeView struct {
	Name        string
	Aspect      string
	SARIFSuffix string
	BuildFlags  []string
}

type GateRuleView struct {
	Subtype     string
	Strategy    string
	Thresholds  map[string]float64
	Forbidden   []string
	MinResolved *int
	MinDelta    *float64
}

type ArchPolicyView struct {
	Layers []ArchLayerView
	Rules  []ArchDenyRuleView
}

type ArchLayerView struct {
	Name     string
	Patterns []string
}

type ArchDenyRuleView struct {
	Name   string
	Source string
	Deny   []string
}

func buildView(gavelspace gavelspaceagg.Gavelspace, projects []projectagg.Project) WorkspaceView {
	view := WorkspaceView{
		TenantID:       gavelspace.TenantID().String(),
		GavelspaceName: gavelspace.ID().String(),
		BazelConfigs:   gavelspace.BazelConfigs(),
	}
	if gavelspace.ServerConfig().IsConfigured() {
		view.ServerURL = gavelspace.ServerConfig().URL()
		view.ServerToken = gavelspace.ServerConfig().Token()
	}
	for _, project := range projects {
		langs := make([]string, 0, len(project.Languages()))
		for _, l := range project.Languages() {
			langs = append(langs, l.String())
		}

		var rules []GateRuleView
		for _, rule := range project.GatePolicy().Rules() {
			rules = append(rules, GateRuleView{
				Subtype:     rule.Subtype(),
				Strategy:    rule.Strategy(),
				Thresholds:  rule.Thresholds(),
				Forbidden:   rule.Forbidden(),
				MinResolved: rule.MinResolved(),
				MinDelta:    rule.MinDelta(),
			})
		}

		var archPolicyView *ArchPolicyView
		if pol := project.Policy(); pol != nil {
			policyView := ArchPolicyView{}
			for _, l := range pol.Layers() {
				policyView.Layers = append(policyView.Layers, ArchLayerView{Name: l.Name(), Patterns: l.Patterns()})
			}
			for _, r := range pol.DenyRules() {
				policyView.Rules = append(policyView.Rules, ArchDenyRuleView{Name: r.Name(), Source: r.Source(), Deny: r.Deny()})
			}
			archPolicyView = &policyView
		}

		view.Projects = append(view.Projects, ProjectView{
			ID:              project.ID().String(),
			Name:            project.Name(),
			TargetPattern:   project.TargetPattern(),
			ExcludePatterns: project.ExcludePatterns(),
			DefaultBranch:   project.DefaultBranch(),
			Languages:       langs,
			ToolSelection:   project.ToolSelection(),
			GateRules:       rules,
			ArchPolicy:      archPolicyView,
			BazelConfigs:    view.BazelConfigs,
			Bridges:         bridgeViews(project.Bridges()),
		})
	}
	return view
}

func bridgeViews(bridges []projectvo.Bridge) []BridgeView {
	views := make([]BridgeView, 0, len(bridges))
	for _, bridge := range bridges {
		views = append(views, BridgeView{
			Name:        bridge.Name(),
			Aspect:      bridge.Aspect(),
			SARIFSuffix: bridge.SARIFSuffix(),
			BuildFlags:  bridge.BuildFlags(),
		})
	}
	return views
}
