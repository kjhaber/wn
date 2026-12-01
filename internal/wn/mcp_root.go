package wn

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wnRootIn struct {
	mcpScope
}

func handleWnRoot(_ context.Context, _ *mcp.CallToolRequest, in wnRootIn) (*mcp.CallToolResult, any, error) {
	if in.Project != "" {
		reg, err := LoadRegistry()
		if err != nil {
			return nil, nil, err
		}
		root, err := reg.AvailableRoot(in.Project)
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		data, err := json.Marshal(map[string]string{"root": root})
		if err != nil {
			return nil, nil, err
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
	}
	dir := in.Root
	if mcpFixedRoot != "" {
		dir = mcpFixedRoot
	}
	root, err := GitRepoRootFromDir(dir)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	data, err := json.Marshal(map[string]string{"root": root})
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}, nil, nil
}
