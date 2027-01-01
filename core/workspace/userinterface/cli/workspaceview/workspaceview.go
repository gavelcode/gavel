package workspaceview

import (
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
)

type Project struct {
	Name      string   `json:"name"`
	Pattern   string   `json:"pattern"`
	Exclude   []string `json:"exclude,omitempty"`
	Languages []string `json:"languages"`
	Gate      Gate     `json:"quality_gate"`
}

type Gate struct {
	Rules []Rule `json:"rules"`
}

type Rule struct {
	Subtype     string             `json:"subtype"`
	Strategy    string             `json:"strategy"`
	Thresholds  map[string]float64 `json:"thresholds,omitempty"`
	Unwritten   []string           `json:"unwritten_limits,omitempty"`
	Forbidden   []string           `json:"forbidden,omitempty"`
	MinResolved *int               `json:"min_resolved,omitempty"`
	MinDelta    *float64           `json:"min_delta,omitempty"`
}

type Architecture struct {
	Layers       []Layer `json:"layers"`
	Rules        []Deny  `json:"deny_rules"`
	DetectCycles bool    `json:"detect_cycles"`
}

type Layer struct {
	Name     string   `json:"name"`
	Patterns []string `json:"patterns"`
	Library  bool     `json:"library,omitempty"`
}

type Deny struct {
	Name   string   `json:"name"`
	Source string   `json:"source"`
	Deny   []string `json:"deny"`
}

func ProjectOf(proj loaddeclaration.ProjectView) Project {
	var rules []Rule
	if len(proj.GateRules) > 0 {
		rules = make([]Rule, 0, len(proj.GateRules))
	}
	for _, gate := range proj.GateRules {
		rules = append(rules, Rule{
			Subtype:     gate.DeclaredRule(),
			Strategy:    gate.Strategy,
			Thresholds:  gate.WrittenLimits(),
			Unwritten:   gate.UnwrittenLimits(),
			Forbidden:   gate.Forbidden,
			MinResolved: gate.MinResolved,
			MinDelta:    gate.MinDelta,
		})
	}
	return Project{
		Name:      proj.Name,
		Pattern:   proj.TargetPattern,
		Exclude:   proj.ExcludePatterns,
		Languages: proj.Languages,
		Gate:      Gate{Rules: rules},
	}
}

func ArchitectureOf(view loaddeclaration.WorkspaceView) *Architecture {
	if len(view.Projects) == 0 || view.ArchPolicy == nil {
		return nil
	}
	var layers []Layer
	for _, l := range view.ArchPolicy.Layers {
		layers = append(layers, Layer{Name: l.Name, Patterns: l.Patterns, Library: l.Library})
	}
	var denyRules []Deny
	for _, r := range view.ArchPolicy.Rules {
		denyRules = append(denyRules, Deny{Name: r.Name, Source: r.Source, Deny: r.Deny})
	}
	return &Architecture{Layers: layers, Rules: denyRules, DetectCycles: view.ArchPolicy.DetectCycles}
}
