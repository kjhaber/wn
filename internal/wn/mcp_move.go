package wn

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wnMoveIn struct {
	ID       string `json:"id" jsonschema:"Work item id, or <project>:<id>, to move (required)"`
	To       string `json:"to" jsonschema:"Registered name of the destination project"`
	DropDeps bool   `json:"drop_deps,omitempty" jsonschema:"Unlink dependencies and dependents before moving (otherwise items with links are refused)"`
	mcpScope
}

// handleWnMove moves an item to another registered project. Only the source is gated:
// moving an item out of a foreign project requires mcp.cross_project; moving into one does not.
func handleWnMove(ctx context.Context, req *mcp.CallToolRequest, in wnMoveIn) (*mcp.CallToolResult, any, error) {
	if in.ID == "" {
		return errResult("id is required"), nil, nil
	}
	if in.To == "" {
		return errResult("to (destination project) is required"), nil, nil
	}
	return withTarget(ctx, in.mcpScope, in.ID, true, func(t mcpTarget) (*mcp.CallToolResult, error) {
		reg, err := LoadRegistry()
		if err != nil {
			return nil, err
		}
		dstRoot, err := reg.AvailableRoot(in.To)
		if err != nil {
			return errResult(err.Error()), nil
		}
		srcName := t.Project
		if srcName == "" {
			srcName = t.Root
		}
		res, err := MoveItem(
			MoveEndpoint{Root: t.Root, Name: srcName},
			MoveEndpoint{Root: dstRoot, Name: in.To},
			t.ID, MoveOptions{DropDeps: in.DropDeps})
		if err != nil {
			return errResult(err.Error()), nil
		}
		var b strings.Builder
		fmt.Fprintf(&b, "moved %s:%s → %s:%s", srcName, t.ID, in.To, res.NewID)
		if res.IDChanged {
			fmt.Fprintf(&b, "\nid changed: %s already exists in %s", t.ID, in.To)
		}
		if len(res.DroppedDeps) > 0 {
			fmt.Fprintf(&b, "\nunlinked: %s", strings.Join(res.DroppedDeps, ", "))
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: b.String()}}}, nil
	})
}
