package wn

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wnDependIn struct {
	ID string `json:"id,omitempty" jsonschema:"Work item id that will depend on another; omit for current task"`
	On string `json:"on" jsonschema:"ID of the item this one will depend on (same project)"`
	mcpScope
}

func handleWnDepend(ctx context.Context, req *mcp.CallToolRequest, in wnDependIn) (*mcp.CallToolResult, any, error) {
	return withTarget(ctx, in.mcpScope, in.ID, true, func(t mcpTarget) (*mcp.CallToolResult, error) {
		store := t.Store
		id, res, err := targetItemID(t, "no id provided and no current task")
		if err != nil || res != nil {
			return res, err
		}
		if in.On == "" {
			return errResult("on (dependency id) is required"), nil
		}
		on, res, err := siblingID(in.mcpScope, t, in.On)
		if err != nil || res != nil {
			return res, err
		}
		items, err := store.List()
		if err != nil {
			return nil, err
		}
		if WouldCreateCycle(items, id, on) {
			return errResult(fmt.Sprintf("circular dependency detected, could not mark %s dependent on %s", t.Display(id), t.Display(on))), nil
		}
		if err := store.UpdateItem(id, func(it *Item) (*Item, error) {
			for _, d := range it.DependsOn {
				if d == on {
					return it, nil
				}
			}
			it.DependsOn = append(it.DependsOn, on)
			it.Updated = time.Now().UTC()
			it.Log = append(it.Log, LogEntry{At: it.Updated, Kind: "depend_added", Msg: on})
			return it, nil
		}); err != nil {
			return errResult(err.Error()), nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("%s now depends on %s", t.Display(id), t.Display(on))}}}, nil
	})
}

type wnRmdependIn struct {
	ID string `json:"id,omitempty" jsonschema:"Work item id to remove dependency from; omit for current task"`
	On string `json:"on" jsonschema:"ID of the dependency to remove"`
	mcpScope
}

func handleWnRmdepend(ctx context.Context, req *mcp.CallToolRequest, in wnRmdependIn) (*mcp.CallToolResult, any, error) {
	return withTarget(ctx, in.mcpScope, in.ID, true, func(t mcpTarget) (*mcp.CallToolResult, error) {
		store := t.Store
		id, res, err := targetItemID(t, "no id provided and no current task")
		if err != nil || res != nil {
			return res, err
		}
		if in.On == "" {
			return errResult("on (dependency id to remove) is required"), nil
		}
		on, res, err := siblingID(in.mcpScope, t, in.On)
		if err != nil || res != nil {
			return res, err
		}
		if err := store.UpdateItem(id, func(it *Item) (*Item, error) {
			var newDeps []string
			for _, d := range it.DependsOn {
				if d != on {
					newDeps = append(newDeps, d)
				}
			}
			it.DependsOn = newDeps
			it.Updated = time.Now().UTC()
			it.Log = append(it.Log, LogEntry{At: it.Updated, Kind: "depend_removed", Msg: on})
			return it, nil
		}); err != nil {
			return errResult(err.Error()), nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("removed dependency %s from %s", t.Display(on), t.Display(id))}}}, nil
	})
}

type wnDuplicateIn struct {
	ID string `json:"id,omitempty" jsonschema:"Work item id to mark as duplicate; omit for current task"`
	On string `json:"on" jsonschema:"ID of the canonical/original work item (same project)"`
	mcpScope
}

func handleWnDuplicate(ctx context.Context, req *mcp.CallToolRequest, in wnDuplicateIn) (*mcp.CallToolResult, any, error) {
	return withTarget(ctx, in.mcpScope, in.ID, true, func(t mcpTarget) (*mcp.CallToolResult, error) {
		store := t.Store
		id, res, err := targetItemID(t, "no id provided and no current task")
		if err != nil || res != nil {
			return res, err
		}
		if in.On == "" {
			return errResult("on (original item id) is required"), nil
		}
		on, res, err := siblingID(in.mcpScope, t, in.On)
		if err != nil || res != nil {
			return res, err
		}
		if err := SetStatus(store, id, StatusClosed, StatusOpts{DuplicateOf: on}); err != nil {
			return errResult(err.Error()), nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("marked %s as duplicate of %s", t.Display(id), t.Display(on))}}}, nil
	})
}
