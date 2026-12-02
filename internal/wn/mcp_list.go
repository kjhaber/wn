package wn

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type wnListIn struct {
	Tag    string `json:"tag,omitempty" jsonschema:"Filter by tag (optional); use 'a,b' for AND (must have both) or 'a|b' for OR (has either)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Return at most N items (optional; no limit if 0 or omitted)"`
	Offset int    `json:"offset,omitempty" jsonschema:"Skip first N items (optional)"`
	Cursor string `json:"cursor,omitempty" jsonschema:"Start after this item id (optional; for key-set pagination)"`
	Global bool   `json:"global,omitempty" jsonschema:"List items across all registered projects (ids are <project>:<id>)"`
	mcpScope
}

// listItemOut is the JSON shape for each item returned by wn_list (id, description, tags, status).
type listItemOut struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Status      string   `json:"status"`
	Project     string   `json:"project,omitempty"`
}

func handleWnList(ctx context.Context, req *mcp.CallToolRequest, in wnListIn) (*mcp.CallToolResult, any, error) {
	if in.Global && in.Project != "" {
		return errResult("project and global cannot be used together"), nil, nil
	}
	var store Store
	var settings Settings
	var tgt mcpTarget
	global := in.Global
	if !global && in.Project == "" {
		own, err := mcpOwnRoot(in.mcpScope)
		if err != nil {
			return nil, nil, err
		}
		global = own == ""
	}
	if global {
		reg, err := LoadRegistry()
		if err != nil {
			return nil, nil, err
		}
		if len(reg.Projects) == 0 {
			return errResult(ErrNoRoot.Error()), nil, nil
		}
		ms, err := NewMultiStore(reg, nil)
		if err != nil {
			return nil, nil, err
		}
		store = ms
		settings, _ = ReadSettings()
	} else {
		t, res, err := resolveMCPTarget(in.mcpScope, "", false)
		if err != nil {
			return nil, nil, err
		}
		if res != nil {
			return res, nil, nil
		}
		tgt = t
		store = t.Store
		settings, _ = ReadSettingsInRoot(t.Root)
	}
	allItems, err := store.List()
	if err != nil {
		return nil, nil, err
	}
	blockedSet := BlockedSet(allItems)
	tags, tagsMatchAll := ParseTagExpr(in.Tag)
	f := false
	items, err := QueryItems(store, ItemQuery{Done: &f, Tags: tags, TagsMatchAll: tagsMatchAll})
	if err != nil {
		return nil, nil, err
	}
	var ordered []*Item
	if spec := SortSpecFromSettings(settings); len(spec) > 0 {
		ordered = ApplySort(items, spec)
	} else {
		ordered, _ = TopoOrder(items)
	}
	// Apply cursor (start after this id), offset, and limit (bounded window for pagination).
	start := 0
	if in.Cursor != "" {
		for i, it := range ordered {
			if it.ID == in.Cursor || tgt.Display(it.ID) == in.Cursor {
				start = i + 1
				break
			}
		}
	}
	start += in.Offset
	if start > 0 || in.Limit > 0 {
		if start > len(ordered) {
			ordered = nil
		} else {
			ordered = ordered[start:]
			if in.Limit > 0 && len(ordered) > in.Limit {
				ordered = ordered[:in.Limit]
			}
		}
	}
	now := time.Now().UTC()
	out := make([]listItemOut, len(ordered))
	for i, it := range ordered {
		tags := it.Tags
		if tags == nil {
			tags = []string{}
		}
		id, project := it.ID, ItemProject(it)
		if !global && tgt.Foreign {
			id, project = tgt.Display(it.ID), tgt.Project
		}
		out[i] = listItemOut{
			ID:          id,
			Project:     project,
			Description: FirstLine(it.Description),
			Tags:        tags,
			Status:      ItemListStatus(it, now, blockedSet[it.ID]),
		}
	}
	raw, err := json.MarshalIndent(&out, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
}

type wnNextIn struct {
	Tag      string `json:"tag,omitempty" jsonschema:"Optional tag filter (dependency order); use 'a,b' for AND (must have both) or 'a|b' for OR (has either)"`
	ClaimFor string `json:"claim_for,omitempty" jsonschema:"If set, atomically claim the returned item for this duration (e.g. 30m, 1h)"`
	ClaimBy  string `json:"claim_by,omitempty" jsonschema:"Optional worker id when claim_for is set"`
	Global   bool   `json:"global,omitempty" jsonschema:"Pick the next item across all registered projects (ids are <project>:<id>); an item in another project requires mcp.cross_project"`
	mcpScope
}

func handleWnNext(ctx context.Context, req *mcp.CallToolRequest, in wnNextIn) (*mcp.CallToolResult, any, error) {
	if in.Global && in.Project != "" {
		return errResult("project and global cannot be used together"), nil, nil
	}
	var claimDur time.Duration
	if in.ClaimFor != "" {
		d, err := time.ParseDuration(in.ClaimFor)
		if err != nil || d <= 0 {
			return errResult("invalid or non-positive claim_for duration"), nil, nil
		}
		claimDur = d
	}

	var store Store // where the item is read and claimed
	var root string // where current is set
	var display func(string) string
	var next *Item
	var nextBare string
	if in.Global {
		reg, err := LoadRegistry()
		if err != nil {
			return nil, nil, err
		}
		if len(reg.Projects) == 0 {
			return errResult(ErrNoRoot.Error()), nil, nil
		}
		ms, err := NewMultiStore(reg, nil)
		if err != nil {
			return nil, nil, err
		}
		next, err = NextUndoneItem(ms, in.Tag)
		if err != nil {
			return nil, nil, err
		}
		if next != nil {
			ownerRoot, _, bare, err := ms.RootFor(next.ID)
			if err != nil {
				return nil, nil, err
			}
			own, err := mcpOwnRoot(in.mcpScope)
			if err != nil {
				return nil, nil, err
			}
			if (own == "" || !SameRoot(ownerRoot, own)) && !mcpCrossProjectEnabled() {
				return errResult(fmt.Sprintf("next item is %s; %s", next.ID, mcpCrossProjectGate)), nil, nil
			}
			root, nextBare = ownerRoot, bare
		}
		store, display = ms, func(id string) string { return id }
	} else {
		t, res, err := resolveMCPTarget(in.mcpScope, "", true)
		if err != nil {
			return nil, nil, err
		}
		if res != nil {
			return res, nil, nil
		}
		next, err = NextUndoneItem(t.Store, in.Tag)
		if err != nil {
			return nil, nil, err
		}
		store, root, display = t.Store, t.Root, t.Display
		if next != nil {
			nextBare = next.ID
		}
	}
	if next == nil {
		// Empty: return JSON so agents can distinguish "no task" from "task with empty description".
		emptyOut := map[string]any{"id": nil, "description": nil}
		raw, _ := json.Marshal(emptyOut)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
	}
	if err := WithMetaLock(root, func(m Meta) (Meta, error) {
		m.CurrentID = nextBare
		return m, nil
	}); err != nil {
		return nil, nil, err
	}
	outID := display(next.ID)
	if in.ClaimFor != "" {
		now := time.Now().UTC()
		until := now.Add(claimDur)
		err := store.UpdateItem(next.ID, func(it *Item) (*Item, error) {
			it.InProgressUntil = until
			it.InProgressBy = in.ClaimBy
			it.Updated = now
			it.Log = append(it.Log, LogEntry{At: now, Kind: "in_progress", Msg: in.ClaimFor})
			return it, nil
		})
		if err != nil {
			return errResult(err.Error()), nil, nil
		}
		nextOut := map[string]any{"id": outID, "description": FirstLine(next.Description), "claimed": true, "claim_for": in.ClaimFor}
		raw, _ := json.Marshal(nextOut)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, map[string]string{"id": outID, "description": FirstLine(next.Description)}, nil
	}
	nextOut := map[string]any{"id": outID, "description": FirstLine(next.Description)}
	raw, _ := json.Marshal(nextOut)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, map[string]string{"id": outID, "description": FirstLine(next.Description)}, nil
}

type wnPickIn struct {
	ID string `json:"id" jsonschema:"Item id (or <project>:<id>) to set as current task; use \".\" to select the item whose wn:branch note matches the current git branch of the project root"`
	mcpScope
}

func handleWnPick(ctx context.Context, req *mcp.CallToolRequest, in wnPickIn) (*mcp.CallToolResult, any, error) {
	if in.ID == "" {
		return errResult("id is required: pass a concrete item id or \".\" to pick by current git branch"), nil, nil
	}
	return withTarget(ctx, in.mcpScope, in.ID, true, func(t mcpTarget) (*mcp.CallToolResult, error) {
		store, root := t.Store, t.Root
		var item *Item
		if t.ID == "." {
			branch, err := CurrentBranchInDir(root)
			if err != nil {
				return errResult(fmt.Sprintf("could not determine git branch: %s", err)), nil
			}
			item, err = FindItemByBranch(store, branch)
			if err != nil {
				return nil, err
			}
			if item == nil {
				return errResult(fmt.Sprintf("no work item found for branch %q", branch)), nil
			}
		} else {
			var err error
			item, err = store.Get(t.ID)
			if err != nil {
				return errResult(fmt.Sprintf("item %s not found", t.Display(t.ID))), nil
			}
		}
		if err := WithMetaLock(root, func(m Meta) (Meta, error) {
			m.CurrentID = item.ID
			return m, nil
		}); err != nil {
			return nil, err
		}
		out := map[string]any{"id": t.Display(item.ID), "description": FirstLine(item.Description)}
		raw, _ := json.Marshal(out)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil
	})
}
