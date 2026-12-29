package projects

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/showprojects"
)

type WorkspaceResolver func() (string, error)

type outputDTO struct {
	Server            string           `json:"server,omitempty"`
	Projects          []projectDTO     `json:"projects"`
	Architecture      *architectureDTO `json:"architecture,omitempty"`
	Unjudgeable       []string         `json:"unjudgeable_projects,omitempty"`
	ArchitectureStops string           `json:"architecture_stops,omitempty"`
	ArchitectureError string           `json:"architecture_error,omitempty"`
}

type projectDTO struct {
	Name      string      `json:"name"`
	Pattern   string      `json:"pattern"`
	Exclude   []string    `json:"exclude,omitempty"`
	Languages []string    `json:"languages"`
	Gate      gateDTO     `json:"quality_gate"`
	Baseline  baselineDTO `json:"baseline"`

	BaselineError string `json:"baseline_error,omitempty"`
}

type gateDTO struct {
	Rules []ruleDTO `json:"rules"`
}

type ruleDTO struct {
	Subtype     string             `json:"subtype"`
	Strategy    string             `json:"strategy"`
	Thresholds  map[string]float64 `json:"thresholds,omitempty"`
	Forbidden   []string           `json:"forbidden,omitempty"`
	MinResolved *int               `json:"min_resolved,omitempty"`
	MinDelta    *float64           `json:"min_delta,omitempty"`
}

type baselineDTO struct {
	Known           bool `json:"known"`
	FindingsKnown   bool `json:"findings_known"`
	ViolationsKnown bool `json:"violations_known"`
	FindingsCount   int  `json:"findings_count"`
	ViolationsCount int  `json:"violations_count"`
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

func NewCommand(resolveWorkspace WorkspaceResolver, show *showprojects.Handler) *cobra.Command {
	if show == nil {
		panic("projects: showprojects handler must not be nil")
	}
	var opts Options
	cmd := &cobra.Command{
		Use:   "projects",
		Short: "List configured projects with quality gates and baselines",
		Long:  `Read gavel.yaml and baseline data, output project details as JSON.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, opts, resolveWorkspace, show)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, opts Options, resolveWorkspace WorkspaceResolver, show *showprojects.Handler) error {
	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}

	queryOptions := []showprojects.QueryOption{showprojects.WithServer(opts.ServerURL, opts.ServerToken)}
	if cmd.Flags().Changed("config") {
		queryOptions = append(queryOptions, showprojects.WithGivenConfigPath(opts.Config))
	}
	query, err := showprojects.NewQuery(workspace, queryOptions...)
	if err != nil {
		return fmt.Errorf("build the query to show the projects of %s: %w", workspace, err)
	}
	shown, err := show.Execute(cmd.Context(), query)
	if err != nil {
		if explained, found := loadgavelspace.Explain(workspace, opts.Config, err); found {
			return errors.New(explained)
		}
		return fmt.Errorf("load config: %w", err)
	}

	view := shown.View
	var projects []projectDTO
	for _, entry := range shown.Projects {
		proj := entry.Project
		var rules []ruleDTO
		for _, gate := range proj.GateRules {
			rules = append(rules, ruleDTO{
				Subtype:     gate.Subtype,
				Strategy:    gate.Strategy,
				Thresholds:  gate.PublishedThresholds(),
				Forbidden:   gate.Forbidden,
				MinResolved: gate.MinResolved,
				MinDelta:    gate.MinDelta,
			})
		}
		counts := entry.Baseline.Counts
		projects = append(projects, projectDTO{
			Name:      proj.Name,
			Pattern:   proj.TargetPattern,
			Exclude:   proj.ExcludePatterns,
			Languages: proj.Languages,
			Gate:      gateDTO{Rules: rules},
			Baseline: baselineDTO{
				Known:           counts.Known,
				FindingsKnown:   counts.FindingsKnown,
				ViolationsKnown: counts.ViolationsKnown,
				FindingsCount:   counts.Findings,
				ViolationsCount: counts.Violations,
			},
			BaselineError: entry.Baseline.Unreadable,
		})
	}

	out := outputDTO{Server: view.ServerURL, Projects: projects, ArchitectureError: view.ArchPolicyError, Unjudgeable: view.UnjudgeableProjects, ArchitectureStops: view.ArchPolicyStops}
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
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("write the projects: %w", err)
	}
	if unreadable := shown.UnreadableBaselines(); len(unreadable) > 0 {
		return fmt.Errorf("the baseline cannot be read of %s", strings.Join(unreadable, "; "))
	}
	return nil
}
