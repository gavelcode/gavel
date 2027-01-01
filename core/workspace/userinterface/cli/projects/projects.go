package projects

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/workspaceview"
)

type WorkspaceResolver func() (string, error)

type outputDTO struct {
	Server            string                      `json:"server,omitempty"`
	Projects          []projectDTO                `json:"projects"`
	Architecture      *workspaceview.Architecture `json:"architecture,omitempty"`
	Unjudgeable       []string                    `json:"unjudgeable_projects,omitempty"`
	ArchitectureStops string                      `json:"architecture_stops,omitempty"`
	ArchitectureError string                      `json:"architecture_error,omitempty"`
}

type projectDTO struct {
	workspaceview.Project
	Baseline baselineDTO `json:"baseline"`

	BaselineError string `json:"baseline_error,omitempty"`
}

type baselineDTO struct {
	Known           bool `json:"known"`
	FindingsKnown   bool `json:"findings_known"`
	ViolationsKnown bool `json:"violations_known"`
	FindingsCount   *int `json:"findings_count,omitempty"`
	ViolationsCount *int `json:"violations_count,omitempty"`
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
		if explained, found := loaddeclaration.Explain(workspace, opts.Config, err); found {
			return errors.New(explained)
		}
		return fmt.Errorf("load config: %w", err)
	}

	view := shown.View
	var projects []projectDTO
	for _, entry := range shown.Projects {
		counts := entry.Baseline.Counts
		baseline := baselineDTO{Known: counts.Known, FindingsKnown: counts.FindingsKnown, ViolationsKnown: counts.ViolationsKnown}
		if entry.Baseline.Unreadable == "" {
			if counts.FindingsKnown {
				baseline.FindingsCount = &counts.Findings
			}
			if counts.ViolationsKnown {
				baseline.ViolationsCount = &counts.Violations
			}
		}
		projects = append(projects, projectDTO{
			Project:       workspaceview.ProjectOf(entry.Project),
			Baseline:      baseline,
			BaselineError: entry.Baseline.Unreadable,
		})
	}

	out := outputDTO{Server: view.ServerURL, Projects: projects, ArchitectureError: view.ArchPolicyError, Unjudgeable: view.UnjudgeableProjects, ArchitectureStops: view.ArchPolicyStops, Architecture: workspaceview.ArchitectureOf(view)}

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
