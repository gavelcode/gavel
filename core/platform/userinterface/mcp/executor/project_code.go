package executor

import "github.com/modelcontextprotocol/go-sdk/mcp"

func RunsProjectCode() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		DestructiveHint: new(false),
		OpenWorldHint:   new(true),
	}
}
