package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func RegisterProjects(server *mcp.Server, cli *executor.CLI) {
	server.AddResource(&mcp.Resource{
		URI:         "gavel://projects",
		Name:        "Gavel projects",
		Description: "All projects configured in gavel.yaml with their patterns, languages, and quality gate summaries",
		MIMEType:    "text/plain",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return readProjects(ctx, cli)
	})

	server.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "gavel://projects/{name}/quality-gate",
		Name:        "Project quality gate",
		Description: "Quality gate rules for a specific project — subtypes and thresholds",
		MIMEType:    "text/plain",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		name := extractProjectName(req.Params.URI, "/quality-gate")
		return readQualityGate(ctx, cli, name, req.Params.URI)
	})

	server.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "gavel://projects/{name}/baseline",
		Name:        "Project baseline",
		Description: "Current baseline state — fingerprint and architecture violation counts",
		MIMEType:    "text/plain",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		name := extractProjectName(req.Params.URI, "/baseline")
		return readBaseline(ctx, cli, name, req.Params.URI)
	})
}

type projectsOutput struct {
	Server            string         `json:"server,omitempty"`
	ArchitectureError string         `json:"architecture_error,omitempty"`
	ArchitectureStops string         `json:"architecture_stops,omitempty"`
	Projects          []projectEntry `json:"projects"`
}

type projectEntry struct {
	Name      string      `json:"name"`
	Pattern   string      `json:"pattern"`
	Languages []string    `json:"languages"`
	Gate      projectGate `json:"quality_gate"`
	Baseline  projectBase `json:"baseline"`

	BaselineError string `json:"baseline_error,omitempty"`
}

type projectGate struct {
	Rules []gateRule `json:"rules"`
}

type projectBase struct {
	Known           bool `json:"known"`
	FindingsKnown   bool `json:"findings_known"`
	ViolationsKnown bool `json:"violations_known"`
	FindingsCount   int  `json:"findings_count"`
	ViolationsCount int  `json:"violations_count"`
}

func fetchProjects(ctx context.Context, cli *executor.CLI) (projectsOutput, error) {
	outcome, err := cli.RunDocument(ctx, "projects")
	if err != nil {
		return projectsOutput{}, fmt.Errorf("run gavel projects: %w", err)
	}
	var out projectsOutput
	if err := json.Unmarshal([]byte(outcome.Stdout), &out); err != nil {
		return projectsOutput{}, fmt.Errorf("read the answer of gavel projects: %w", err)
	}
	return out, nil
}

func readProjects(ctx context.Context, cli *executor.CLI) (*mcp.ReadResourceResult, error) {
	data, err := fetchProjects(ctx, cli)
	if err != nil {
		return nil, err
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "# Projects (%d)\n\n", len(data.Projects))
	if data.Server != "" {
		fmt.Fprintf(&builder, "%s\n\n", serverGateNote(data.Server, "rules"))
	}
	if data.ArchitectureError != "" {
		fmt.Fprintf(&builder, "%s\n\n", architectureProblem(data.ArchitectureError, data.ArchitectureStops))
	}
	for _, proj := range data.Projects {
		fmt.Fprintf(&builder, "## %s\n", proj.Name)
		fmt.Fprintf(&builder, "  Pattern: %s\n", proj.Pattern)
		if len(proj.Languages) > 0 {
			fmt.Fprintf(&builder, "  Languages: %s\n", strings.Join(proj.Languages, ", "))
		}
		fmt.Fprintf(&builder, "  Quality gate: %d rules\n", len(proj.Gate.Rules))
		fmt.Fprintln(&builder)
	}

	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{{URI: "gavel://projects", Text: builder.String()}},
	}, nil
}

func readQualityGate(ctx context.Context, cli *executor.CLI, projectName, uri string) (*mcp.ReadResourceResult, error) {
	data, err := fetchProjects(ctx, cli)
	if err != nil {
		return nil, err
	}

	for _, proj := range data.Projects {
		if proj.Name != projectName {
			continue
		}
		var builder strings.Builder
		fmt.Fprintf(&builder, "# Quality Gate — %s\n\n", proj.Name)
		if data.Server != "" {
			fmt.Fprintf(&builder, "%s\n\n", serverGateNote(data.Server, "rules"))
		}
		if len(proj.Gate.Rules) == 0 {
			fmt.Fprintln(&builder, "No quality gate rules configured.")
		}
		for _, r := range proj.Gate.Rules {
			fmt.Fprintf(&builder, "- %s\n", describeRule(r))
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: uri, Text: builder.String()}},
		}, nil
	}

	return nil, fmt.Errorf("project %q not found", projectName)
}

func readBaseline(ctx context.Context, cli *executor.CLI, projectName, uri string) (*mcp.ReadResourceResult, error) {
	data, err := fetchProjects(ctx, cli)
	if err != nil {
		return nil, err
	}

	for _, proj := range data.Projects {
		if proj.Name != projectName {
			continue
		}
		var builder strings.Builder
		fmt.Fprintf(&builder, "# Baseline — %s\n\n", proj.Name)
		if data.Server != "" {
			fmt.Fprintf(&builder, "A server is configured (%s): a run judges against the baseline of that server, the one CI uses. The counts below are those of the local copy in .gavel/baseline, which does not judge.\n\n", data.Server)
		}
		if proj.BaselineError != "" {
			fmt.Fprintf(&builder, "The baseline cannot be read: %s\n", proj.BaselineError)
		} else {
			builder.WriteString(baselineText(proj.Baseline, data.Server))
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: uri, Text: builder.String()}},
		}, nil
	}

	return nil, fmt.Errorf("project %q not found", projectName)
}

func baselineText(baseline projectBase, server string) string {
	switch {
	case baseline.Known:
		return knownBaselineText(baseline)
	case server != "":
		return fmt.Sprintf("No baseline data found in .gavel/baseline, and a run with a server does not write it: the baseline is kept by the server %s.\n", server)
	default:
		return "No baseline data found. Run `gavel judge` to establish a baseline.\n"
	}
}

func knownBaselineText(baseline projectBase) string {
	var builder strings.Builder
	if baseline.FindingsKnown {
		fmt.Fprintf(&builder, "Findings fingerprints: %d\n", baseline.FindingsCount)
	}
	if baseline.ViolationsKnown {
		fmt.Fprintf(&builder, "Architecture violations: %d\n", baseline.ViolationsCount)
	}
	fmt.Fprintf(&builder, "%s.\n", strings.Join(acceptedOf(baseline), ", "))
	return builder.String()
}

func acceptedOf(baseline projectBase) []string {
	findings := "the baseline does not know the findings"
	if baseline.FindingsKnown {
		findings = fmt.Sprintf("%d findings accepted", baseline.FindingsCount)
	}
	architecture := "the baseline does not know the architecture"
	if baseline.ViolationsKnown {
		architecture = fmt.Sprintf("%d architecture violations accepted", baseline.ViolationsCount)
	}
	return []string{findings, architecture}
}

func architectureProblem(reason, stops string) string {
	problem := ".gavel/architecture.yml cannot be used: " + reason + "."
	if stops == "" {
		return problem
	}
	return problem + " " + stops + "."
}

func extractProjectName(uri, suffix string) string {
	uri = strings.TrimPrefix(uri, "gavel://projects/")
	uri = strings.TrimSuffix(uri, suffix)
	if decoded, err := url.PathUnescape(uri); err == nil {
		return decoded
	}
	return uri
}

func serverGateNote(server, what string) string {
	return fmt.Sprintf("A server is configured (%s): a run judges with the quality gate that the server has decided for the project, the one CI uses; if the server has none decided, with the %s below, which come from gavel.yaml. These commands never ask the server, so those below may or may not be the ones that judge; gavel_judge says which gate judged.", server, what)
}
