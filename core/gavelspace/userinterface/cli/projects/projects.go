package projects

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/registerdeclared"
)

type WorkspaceResolver func() (string, error)

type BaselineSummary interface {
	CountsOf(ctx context.Context, tenantID, projectID string) (findings, violations int, err error)
}

type outputDTO struct {
	Server            string           `json:"server,omitempty"`
	Projects          []projectDTO     `json:"projects"`
	Architecture      *architectureDTO `json:"architecture,omitempty"`
	ArchitectureError string           `json:"architecture_error,omitempty"`
}

type projectDTO struct {
	Name      string      `json:"name"`
	Pattern   string      `json:"pattern"`
	Exclude   []string    `json:"exclude,omitempty"`
	Languages []string    `json:"languages"`
	Gate      gateDTO     `json:"quality_gate"`
	Baseline  baselineDTO `json:"baseline"`
}

type gateDTO struct {
	Rules []ruleDTO `json:"rules"`
}

type ruleDTO struct {
	Subtype     string             `json:"subtype"`
	Thresholds  map[string]float64 `json:"thresholds,omitempty"`
	Forbidden   []string           `json:"forbidden,omitempty"`
	MinResolved *int               `json:"min_resolved,omitempty"`
	MinDelta    *float64           `json:"min_delta,omitempty"`
}

type baselineDTO struct {
	FindingsCount   int `json:"findings_count"`
	ViolationsCount int `json:"violations_count"`
}

type architectureDTO struct {
	Layers       []layerDTO `json:"layers"`
	Rules        []denyDTO  `json:"deny_rules"`
	DetectCycles bool       `json:"detect_cycles"`
}

type layerDTO struct {
	Name     string   `json:"name"`
	Patterns []string `json:"patterns"`
	Library  bool     `json:"library,omitempty"`
}

type denyDTO struct {
	Name   string   `json:"name"`
	Source string   `json:"source"`
	Deny   []string `json:"deny"`
}

func NewCommand(resolveWorkspace WorkspaceResolver, handler *loadgavelspace.Handler, register *registerdeclared.Handler, summary BaselineSummary) *cobra.Command {
	var opts Options
	cmd := &cobra.Command{
		Use:   "projects",
		Short: "List configured projects with quality gates and baselines",
		Long:  `Read gavel.yaml and baseline data, output project details as JSON.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, opts.Config, resolveWorkspace, handler, register, summary)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, explicitPath string, resolveWorkspace WorkspaceResolver, handler *loadgavelspace.Handler, register *registerdeclared.Handler, summary BaselineSummary) error {
	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}

	q, err := loadgavelspace.NewQuery(workspace, loadgavelspace.WithConfigPath(explicitPath))
	if err != nil {
		return err
	}
	loaded, err := handler.Execute(cmd.Context(), q)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	registration, err := registerdeclared.NewCommand(loaded)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	registered, err := register.Execute(cmd.Context(), registration)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	view := registered.View
	var projects []projectDTO
	for _, proj := range view.Projects {
		var rules []ruleDTO
		for _, gate := range proj.GateRules {
			rules = append(rules, ruleDTO{
				Subtype:     gate.Subtype,
				Thresholds:  gate.Thresholds,
				Forbidden:   gate.Forbidden,
				MinResolved: gate.MinResolved,
				MinDelta:    gate.MinDelta,
			})
		}
		findings, violations, err := summary.CountsOf(cmd.Context(), view.TenantID, proj.ID)
		if err != nil {
			return fmt.Errorf("baseline of %s: %w", proj.Name, err)
		}
		projects = append(projects, projectDTO{
			Name:      proj.Name,
			Pattern:   proj.TargetPattern,
			Exclude:   proj.ExcludePatterns,
			Languages: proj.Languages,
			Gate:      gateDTO{Rules: rules},
			Baseline: baselineDTO{
				FindingsCount:   findings,
				ViolationsCount: violations,
			},
		})
	}

	out := outputDTO{Server: view.ServerURL, Projects: projects, ArchitectureError: view.ArchPolicyError}
	if len(view.Projects) > 0 && view.ArchPolicy != nil {
		activeProj := view.ArchPolicy
		var layers []layerDTO
		for _, l := range activeProj.Layers {
			layers = append(layers, layerDTO{Name: l.Name, Patterns: l.Patterns, Library: l.Library})
		}
		var denyRules []denyDTO
		for _, r := range activeProj.Rules {
			denyRules = append(denyRules, denyDTO{Name: r.Name, Source: r.Source, Deny: r.Deny})
		}
		out.Architecture = &architectureDTO{Layers: layers, Rules: denyRules, DetectCycles: activeProj.DetectCycles}
	}

	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
