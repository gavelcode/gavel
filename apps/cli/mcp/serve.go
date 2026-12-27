package mcp

import (
	"os"

	"github.com/spf13/cobra"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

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
		Long: `Start a Model Context Protocol (MCP) server on stdio. Exposes Gavel
resources (configuration, projects, quality gates, baselines, architecture
policy) and tools (judge, findings, lint-file, coverage, validate) to MCP-compatible
LLM agents such as Claude Code, Cursor, and VS Code Copilot.

Configure in Claude Code settings.json:
  { "mcpServers": { "gavel": { "command": "gavel", "args": ["mcp"] } } }`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return run(cmd, version)
		},
	}
	return cmd
}

func run(cmd *cobra.Command, version string) error {
	workspace := os.Getenv("GAVEL_WORKSPACE")
	cli := executor.New(workspace)
	server := NewServer(cli, version)
	return server.Run(cmd.Context(), &mcpsdk.StdioTransport{})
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
