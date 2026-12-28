package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func RegisterArchitecture(server *mcp.Server, cli *executor.CLI) {
	server.AddResource(&mcp.Resource{
		URI:         "gavel://architecture",
		Name:        "Architecture policy",
		Description: "The architecture policy of architecture.yml: layers (and which are libraries), deny rules for forbidden imports, and whether circles between layers are checked",
		MIMEType:    "text/plain",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return readArchitecture(ctx, cli)
	})
}

type archOutput struct {
	Architecture      *archDetail   `json:"architecture,omitempty"`
	ArchitectureError string        `json:"architecture_error,omitempty"`
	Unjudgeable       []string      `json:"unjudgeable_projects,omitempty"`
	Projects          []archProject `json:"projects"`
}

type archProject struct {
	Name string `json:"name"`
}

type archDetail struct {
	Layers       []archLayer `json:"layers"`
	Rules        []archDeny  `json:"deny_rules"`
	DetectCycles bool        `json:"detect_cycles"`
}

type archLayer struct {
	Name     string   `json:"name"`
	Patterns []string `json:"patterns"`
	Library  bool     `json:"library,omitempty"`
}

type archDeny struct {
	Name   string   `json:"name"`
	Source string   `json:"source"`
	Deny   []string `json:"deny"`
}

func readArchitecture(ctx context.Context, cli *executor.CLI) (*mcp.ReadResourceResult, error) {
	outcome, err := cli.RunDocument(ctx, "projects")
	if err != nil {
		return nil, fmt.Errorf("run gavel projects: %w", err)
	}

	var data archOutput
	if err := json.Unmarshal([]byte(outcome.Stdout), &data); err != nil {
		return nil, fmt.Errorf("read the answer of gavel projects: %w", err)
	}

	if data.ArchitectureError != "" {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:  "gavel://architecture",
				Text: architectureProblem(data.ArchitectureError, data.Unjudgeable, len(data.Projects)),
			}},
		}, nil
	}

	if data.Architecture == nil {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:  "gavel://architecture",
				Text: "No architecture policy found. Create .gavel/architecture.yml to define layer rules.",
			}},
		}, nil
	}

	var builder strings.Builder
	fmt.Fprintln(&builder, "# Architecture Policy")
	fmt.Fprintln(&builder)

	if len(data.Architecture.Layers) > 0 {
		fmt.Fprintln(&builder, "## Layers")
		for _, l := range data.Architecture.Layers {
			fmt.Fprintf(&builder, "  %s: %s%s\n", l.Name, strings.Join(l.Patterns, ", "), libraryNote(l))
		}
		fmt.Fprintln(&builder)
	}

	if len(data.Architecture.Rules) > 0 {
		fmt.Fprintln(&builder, "## Deny Rules")
		for _, r := range data.Architecture.Rules {
			fmt.Fprintf(&builder, "  %s: %s cannot import %s\n", r.Name, r.Source, strings.Join(r.Deny, ", "))
		}
		fmt.Fprintln(&builder)
	}

	if data.Architecture.DetectCycles {
		fmt.Fprintln(&builder, "## Cycles")
		fmt.Fprintln(&builder, "  Layers may not depend on one another in a circle (detect_cycles).")
	} else {
		fmt.Fprintln(&builder, "Circles between layers are not checked (detect_cycles is off).")
	}

	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{{URI: "gavel://architecture", Text: builder.String()}},
	}, nil
}

func libraryNote(layer archLayer) string {
	if !layer.Library {
		return ""
	}
	return " (a library, outside the repository)"
}

func architectureProblem(reason string, unjudgeable []string, projects int) string {
	prefix := ".gavel/architecture.yml cannot be used"
	switch {
	case len(unjudgeable) == 0:
		return prefix + ", so gavel judge does not run until it is fixed: " + reason
	case len(unjudgeable) >= projects:
		return prefix + ": " + reason + ". gavel judge does not run for any project until it is fixed."
	default:
		return prefix + ": " + reason + ". gavel judge does not run for " + strings.Join(unjudgeable, ", ") + " until it is fixed, nor without --project; the other projects can be judged one at a time with --project."
	}
}
