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
	Baseline        BaselineView
	ArchPolicy      *ArchPolicyView
	BazelConfigs    []string
	Bridges         []BridgeView
}

// BridgeView is a project-declared linter aspect (a "bridge").
type BridgeView struct {
	Name        string
	Aspect      string
	SARIFSuffix string
	BuildFlags  []string
}

type GateRuleView struct {
	Subtype string
}

type BaselineView struct {
	FingerprintCount int
	ArchIDCount      int
	ArchIDs          []string
	HasPrevious      bool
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
		for _, r := range project.GatePolicy().Rules() {
			rules = append(rules, GateRuleView{
				Subtype: r.Subtype(),
			})
		}

		bl := project.Baseline(project.DefaultBranch())
		baselineView := BaselineView{
			FingerprintCount: len(bl.Fingerprints()),
			ArchIDCount:      len(bl.ArchIDs()),
			ArchIDs:          bl.ArchIDs(),
			HasPrevious:      bl.HasPrevious(),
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
			Baseline:        baselineView,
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
