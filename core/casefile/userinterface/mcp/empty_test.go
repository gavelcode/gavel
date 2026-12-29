package mcp_test

import (
	"context"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const aJudgedProject = `{"projects":[{"name":"core","verdict":"pass","coverage_percent":50.0}]}`

func TestAnInputGivenEmptyIsRefusedAndNeverReadAsEverything(t *testing.T) {
	session := answering(t, aJudgedProject)
	cases := map[string]struct {
		tool      string
		arguments map[string]any
		named     string
	}{
		"judge project":     {"gavel_judge", map[string]any{"project": ""}, "project"},
		"judge gavelspace":  {"gavel_judge", map[string]any{"gavelspace": ""}, "gavelspace"},
		"findings project":  {"gavel_findings", map[string]any{"project": ""}, "project"},
		"findings rule":     {"gavel_findings", map[string]any{"rule": ""}, "rule"},
		"findings severity": {"gavel_findings", map[string]any{"severity": ""}, "severity"},
		"arch project":      {"gavel_arch", map[string]any{"project": ""}, "project"},
		"coverage project":  {"gavel_coverage", map[string]any{"project": ""}, "project"},
		"lint project":      {"gavel_lint_file", map[string]any{"file": "a.go", "project": ""}, "project"},
		"trends branch":     {"gavel_trends", map[string]any{"project": "core", "branch": ""}, "branch"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: each.tool, Arguments: each.arguments})

			require.NoError(t, err)
			require.True(t, result.IsError)
			text := result.Content[0].(*sdk.TextContent).Text
			assert.Contains(t, text, "'"+each.named+"' is empty")
			assert.Contains(t, text, "omit it")
		})
	}
}
