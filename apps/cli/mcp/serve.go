package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	casefilemcp "github.com/usegavel/gavel/core/casefile/userinterface/mcp"
	gavelspacemcp "github.com/usegavel/gavel/core/gavelspace/userinterface/mcp"
	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

const instructions = "Gavel judges this Bazel workspace with the quality gate that CI uses. " +
	"After changing a file, call gavel_lint_file on it. " +
	"Before saying that the work is finished, call gavel_judge and fix everything it lists as new. " +
	"Leave findings that are already accepted alone unless you are asked to fix them. " +
	"An incomplete analysis is not a pass. " +
	"Do not edit .gavel/ and do not silence a rule to make the gate pass."

func NewCommand(version string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Start MCP server for LLM agent integration",
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, version)
		},
	}
	showHelp := cmd.HelpFunc()
	cmd.SetHelpFunc(func(command *cobra.Command, args []string) {
		command.Long = describe(command.Context(), version)
		showHelp(command, args)
	})
	return cmd
}

func describe(ctx context.Context, version string) string {
	tools := "could not be listed"
	if names, err := toolNames(ctx, version); err == nil {
		tools = strings.Join(names, ", ")
	}
	return `Start a Model Context Protocol (MCP) server on stdio, for MCP-compatible LLM
agents such as Claude Code, Cursor and VS Code Copilot.

Tools: ` + tools + `.

Add it to .mcp.json at the root of the project:
  { "mcpServers": { "gavel": { "command": "gavel", "args": ["mcp"] } } }`
}

func toolNames(ctx context.Context, version string) (names []string, err error) {
	server := NewServer(executor.NewWithBinary("gavel", ""), version)
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect the server to list its tools: %w", err)
	}
	defer func() { err = errors.Join(err, serverSession.Close()) }()
	session, err := mcpsdk.NewClient(implementation(version), nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect a client to list the tools: %w", err)
	}
	defer func() { err = errors.Join(err, session.Close()) }()
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("list the tools of the server: %w", err)
	}
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names, nil
}

func run(cmd *cobra.Command, version string) error {
	workspace := os.Getenv("GAVEL_WORKSPACE")
	cli := executor.New(workspace)
	server := NewServer(cli, version)
	if err := server.Run(cmd.Context(), &mcpsdk.StdioTransport{}); err != nil {
		return fmt.Errorf("serve the MCP server on stdio: %w", err)
	}
	return nil
}

func implementation(version string) *mcpsdk.Implementation {
	return &mcpsdk.Implementation{
		Name:    "gavel",
		Version: version,
	}
}

func NewServer(cli *executor.CLI, version string) *mcpsdk.Server {
	server := mcpsdk.NewServer(implementation(version), &mcpsdk.ServerOptions{Instructions: instructions})

	gavelspacemcp.RegisterConfig(server, cli)
	gavelspacemcp.RegisterProjects(server, cli)
	casefilemcp.RegisterArchitecture(server, cli)

	gavelspacemcp.RegisterInit(server, cli)
	casefilemcp.RegisterJudge(server, cli)
	casefilemcp.RegisterFindings(server, cli)
	casefilemcp.RegisterLintFile(server, cli)
	casefilemcp.RegisterCoverage(server, cli)
	gavelspacemcp.RegisterValidate(server, cli)
	casefilemcp.RegisterTrends(server, cli)
	casefilemcp.RegisterArch(server, cli)

	return server
}
