package wn

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wnProjectsIn struct{}

type projectOut struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Status  string `json:"status"`
	Default bool   `json:"default,omitempty"`
}

// handleWnProjects lists registered projects with their status and which is the default.
func handleWnProjects(_ context.Context, _ *mcp.CallToolRequest, _ wnProjectsIn) (*mcp.CallToolResult, any, error) {
	reg, err := LoadRegistry()
	if err != nil {
		return nil, nil, err
	}
	settings, err := ReadSettings()
	if err != nil {
		return nil, nil, err
	}
	list := reg.List()
	out := make([]projectOut, len(list))
	for i, p := range list {
		out[i] = projectOut{Name: p.Name, Path: p.Path, Status: p.Status, Default: p.Name == settings.DefaultProject}
	}
	raw, err := json.MarshalIndent(&out, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
}
