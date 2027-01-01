package loaddeclaration

import (
	"maps"
	"slices"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/workspace"
)

type Result struct {
	ConfigPath  string
	View        WorkspaceView
	Declaration declaration.Declaration
}

type WorkspaceView struct {
	TenantID            string
	DeclarationName     string
	ServerURL           string
	ServerToken         string
	BazelConfigs        []string
	ArchPolicy          *ArchPolicyView
	ArchPolicyError     string
	ArchPolicyMissing   bool
	UnjudgeableProjects []string
	ArchPolicyStops     string
	Projects            []ProjectView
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
	Rule        string
	Strategy    string
	Thresholds  map[string]float64
	Written     map[string]float64
	Forbidden   []string
	MinResolved *int
	MinDelta    *float64
}

func (view GateRuleView) PublishedThresholds() map[string]float64 {
	if view.Thresholds == nil {
		return nil
	}
	published := make(map[string]float64, len(view.Thresholds))
	for name, value := range view.Thresholds {
		published[gatepolicy.Vocabulary{}.PublishedName(name)] = value
	}
	return published
}

func (view GateRuleView) DeclaredRule() string {
	if view.Rule == "" {
		return view.Subtype
	}
	return view.Rule
}

func (view GateRuleView) WrittenLimits() map[string]float64 {
	if view.Rule == "" {
		return view.PublishedThresholds()
	}
	if len(view.Written) == 0 {
		return nil
	}
	return maps.Clone(view.Written)
}

func (view GateRuleView) UnwrittenLimits() []string {
	if view.Rule == "" {
		return nil
	}
	var unwritten []string
	for name := range view.PublishedThresholds() {
		if _, written := view.Written[name]; !written {
			unwritten = append(unwritten, name)
		}
	}
	slices.Sort(unwritten)
	return unwritten
}

type ArchPolicyView struct {
	DetectCycles bool
	Layers       []ArchLayerView
	Rules        []ArchDenyRuleView
}

type ArchLayerView struct {
	Name     string
	Patterns []string
	Library  bool
}

type ArchDenyRuleView struct {
	Name   string
	Source string
	Deny   []string
}

func buildView(tenantID tenant.TenantID, declared declaration.Declaration, server valueobjects.ServerConfig, drafts []ProjectDraft) WorkspaceView {
	view := WorkspaceView{
		TenantID:        tenantID.String(),
		DeclarationName: declared.Name().String(),
		BazelConfigs:    declared.Workspace().BazelConfigs(),
		ArchPolicy:      archPolicyView(declared.Workspace()),
	}
	if server.IsConfigured() {
		view.ServerURL = server.URL()
		view.ServerToken = server.Token()
	}
	for index, project := range declared.Projects().List() {
		view.Projects = append(view.Projects, projectView(project, drafts[index], view.BazelConfigs))
	}
	return view
}

func projectView(project declaredproject.Project, draft ProjectDraft, bazelConfigs []string) ProjectView {
	plan := project.Plan()
	excludes := make([]string, 0, len(plan.Scope().Excludes()))
	for _, exclude := range plan.Scope().Excludes() {
		excludes = append(excludes, exclude.String())
	}

	return ProjectView{
		Key:             draft.Key,
		Name:            project.Name(),
		TargetPattern:   project.Pattern().String(),
		ExcludePatterns: excludes,
		DefaultBranch:   draft.DefaultBranch,
		Languages:       draft.Languages,
		ToolSelection:   plan.Selection(),
		GateRules:       draft.GateRules,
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
	policyView := ArchPolicyView{DetectCycles: policy.DetectCycles()}
	libraries := policy.LibraryLayers()
	for _, l := range policy.Layers() {
		policyView.Layers = append(policyView.Layers, ArchLayerView{Name: l.Name(), Patterns: l.Patterns(), Library: slices.Contains(libraries, l.Name())})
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
