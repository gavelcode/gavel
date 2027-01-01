package config

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/userinterface/cli/workspaceview"
)

type WorkspaceResolver func() (string, error)

type outputDTO struct {
	ConfigPath        string                      `json:"config_path"`
	Gavelspace        string                      `json:"gavelspace,omitempty"`
	Server            string                      `json:"server,omitempty"`
	Unjudgeable       []string                    `json:"unjudgeable_projects,omitempty"`
	ArchitectureStops string                      `json:"architecture_stops,omitempty"`
	ArchitectureError string                      `json:"architecture_error,omitempty"`
	Projects          []workspaceview.Project     `json:"projects"`
	Architecture      *workspaceview.Architecture `json:"architecture,omitempty"`
}

func NewCommand(resolveWorkspace WorkspaceResolver, handler *loaddeclaration.Handler) *cobra.Command {
	if handler == nil {
		panic("config: handler must not be nil")
	}
	var opts Options
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show workspace configuration",
		Long:  `Read gavel.yaml and output the parsed workspace configuration as JSON.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, opts, resolveWorkspace, handler)
		},
	}
	RegisterFlags(cmd, &opts)
	return cmd
}

func run(cmd *cobra.Command, opts Options, resolveWorkspace WorkspaceResolver, handler *loaddeclaration.Handler) error {
	workspace, err := resolveWorkspace()
	if err != nil {
		return err
	}

	queryOptions := []loaddeclaration.QueryOption{loaddeclaration.WithServer(opts.ServerURL, opts.ServerToken)}
	if cmd.Flags().Changed("config") {
		queryOptions = append(queryOptions, loaddeclaration.WithGivenConfigPath(opts.Config))
	}
	q, err := loaddeclaration.NewQuery(workspace, queryOptions...)
	if err != nil {
		return fmt.Errorf("build the query to load the config of %s: %w", workspace, err)
	}
	result, err := handler.Execute(cmd.Context(), q)
	if err != nil {
		if explained, found := loaddeclaration.Explain(workspace, opts.Config, err); found {
			return errors.New(explained)
		}
		return fmt.Errorf("load config: %w", err)
	}

	view := result.View
	out := outputDTO{ConfigPath: result.ConfigPath, ArchitectureError: view.ArchPolicyError, Unjudgeable: view.UnjudgeableProjects, ArchitectureStops: view.ArchPolicyStops}
	if view.DeclarationName != "" {
		out.Gavelspace = view.DeclarationName
	}
	if view.ServerURL != "" {
		out.Server = view.ServerURL
	}

	for _, proj := range view.Projects {
		out.Projects = append(out.Projects, workspaceview.ProjectOf(proj))
	}
	out.Architecture = workspaceview.ArchitectureOf(view)

	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("write the config as JSON: %w", err)
	}
	return nil
}
