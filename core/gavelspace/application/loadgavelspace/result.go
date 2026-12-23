package loadgavelspace

import (
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

type Result struct {
	View WorkspaceView
}

type WorkspaceView struct {
	TenantID       string
	GavelspaceName string
	ServerURL      string
	ServerToken    string
	BazelConfigs   []string
	ArchPolicy     *ArchPolicyView
	Projects       []ProjectView
}

type ProjectView struct {
	ID              string
	Key             string
	Name            string
	TargetPattern   string
	ExcludePatterns []string
	DefaultBranch   string
	Languages       []string
	ToolSelection   map[string][]string
	GateRules       []GateRuleView
	BazelConfigs    []string
	Bridges         []BridgeView
	CoverageOptions CoverageOptionsView
}

type CoverageOptionsView struct {
	TestSizeFilters       string
	TestTagFilters        string
	InstrumentationFilter string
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

func buildView(gavelspace gavelspaceagg.Gavelspace, declared workspace.Workspace, projects []projectagg.Project) WorkspaceView {
	view := WorkspaceView{
		TenantID:       gavelspace.TenantID().String(),
		GavelspaceName: gavelspace.ID().String(),
		BazelConfigs:   declared.BazelConfigs(),
		ArchPolicy:     archPolicyView(declared),
	}
	if server := declared.Server(); server.IsConfigured() {
		view.ServerURL = server.URL()
		view.ServerToken = server.Token()
	}
	for _, project := range projects {
		view.Projects = append(view.Projects, projectView(project, declared, view.BazelConfigs))
	}
	return view
}

func projectView(project projectagg.Project, declared workspace.Workspace, bazelConfigs []string) ProjectView {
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

	plan, _ := declared.PlanOf(project.ID())
	excludes := make([]string, 0, len(plan.Scope().Excludes()))
	for _, exclude := range plan.Scope().Excludes() {
		excludes = append(excludes, exclude.String())
	}

	return ProjectView{
		ID:              project.ID().String(),
		Key:             project.Key(),
		Name:            project.Name(),
		TargetPattern:   project.Pattern().String(),
		ExcludePatterns: excludes,
		DefaultBranch:   project.DefaultBranch(),
		Languages:       langs,
		ToolSelection:   plan.Selection(),
		GateRules:       rules,
		BazelConfigs:    bazelConfigs,
		Bridges:         bridgeViews(plan.Bridges()),
		CoverageOptions: coverageOptionsView(plan.CoverageOptions()),
	}
}

func archPolicyView(declared workspace.Workspace) *ArchPolicyView {
	policy, governed := declared.Architecture()
	if !governed {
		return nil
	}
	policyView := ArchPolicyView{}
	for _, l := range policy.Layers() {
		policyView.Layers = append(policyView.Layers, ArchLayerView{Name: l.Name(), Patterns: l.Patterns()})
	}
	for _, r := range policy.DenyRules() {
		policyView.Rules = append(policyView.Rules, ArchDenyRuleView{Name: r.Name(), Source: r.Source(), Deny: r.Deny()})
	}
	return &policyView
}

func bridgeViews(bridges []analysisplan.Bridge) []BridgeView {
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

func coverageOptionsView(options analysisplan.CoverageOptions) CoverageOptionsView {
	return CoverageOptionsView{
		TestSizeFilters:       options.TestSizeFilters(),
		TestTagFilters:        options.TestTagFilters(),
		InstrumentationFilter: options.InstrumentationFilter(),
	}
}
