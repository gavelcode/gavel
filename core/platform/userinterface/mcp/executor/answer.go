package executor

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const unexplained = "the command failed and gave no reason"

func Answer(text string, err error) *mcp.CallToolResult {
	if err == nil {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
	}
	reason := err.Error()
	if reason == "" {
		reason = unexplained
	}
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: reason}}}
}
