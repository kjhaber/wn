package wn

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpCrossProjectGate = "cross-project changes are disabled; set mcp.cross_project=true in your user settings to allow"

// mcpScope is embedded in MCP tool inputs to select a project.
type mcpScope struct {
	Root    string `json:"root,omitempty" jsonschema:"Optional project root path (directory containing .wn); if omitted, uses process cwd. Ignored when the server has a fixed root."`
	Project string `json:"project,omitempty" jsonschema:"Registered project name; or use <project>:<id> in id fields"`
}

// mcpTarget is a resolved project (and optionally item id) for an MCP call.
type mcpTarget struct {
	Store   Store
	Root    string
	ID      string
	Project string
	Foreign bool // target differs from the caller's own project
	Global  bool // target was found by searching all registered projects
}

// Display returns id qualified with the project name when the target is foreign or global.
func (t mcpTarget) Display(id string) string {
	if (t.Foreign || t.Global) && t.Project != "" {
		return QualifyID(t.Project, id)
	}
	return id
}

// mcpCrossProjectEnabled reports whether user settings allow MCP writes to other projects.
func mcpCrossProjectEnabled() bool {
	s, err := ReadSettings()
	if err != nil {
		return false
	}
	return s.MCP.CrossProject
}

// mcpOwnRoot returns the caller's own project root: the fixed root, else scope.Root, else cwd.
// It returns ("", nil) when cwd is not in a project and no fixed root or root was given.
func mcpOwnRoot(scope mcpScope) (string, error) {
	var root string
	var err error
	if mcpFixedRoot != "" {
		root, err = FindRootFromDir(mcpFixedRoot)
	} else if scope.Root != "" {
		root, err = FindRootFromDir(scope.Root)
	} else {
		root, err = FindRoot()
		if errors.Is(err, ErrNoRoot) {
			return "", nil
		}
	}
	if err != nil {
		msg := err.Error()
		if mcpFixedRoot != "" {
			msg = fmt.Sprintf("%s (mcp fixed root was %q)", msg, mcpFixedRoot)
		} else if scope.Root != "" {
			msg = fmt.Sprintf("%s (request root was %q)", msg, scope.Root)
		}
		return "", fmt.Errorf("%s", msg)
	}
	return root, nil
}

// resolveMCPTarget picks the project for an MCP call. User errors come back as an
// IsError result; unexpected failures as a bare error. The returned ID is the bare id
// part of idArg (possibly empty).
func resolveMCPTarget(scope mcpScope, idArg string, write bool) (mcpTarget, *mcp.CallToolResult, error) {
	own, err := mcpOwnRoot(scope)
	if err != nil {
		return mcpTarget{}, nil, err
	}
	reg, err := LoadRegistry()
	if err != nil {
		return mcpTarget{}, nil, err
	}

	var t mcpTarget
	proj, bare, qualified := SplitQualifiedID(idArg)
	switch {
	case qualified:
		if proj == "" {
			return mcpTarget{}, errResult(fmt.Sprintf("missing project name before %q", idArg)), nil
		}
		if bare == "" {
			return mcpTarget{}, errResult(fmt.Sprintf("missing item id after %q", proj+":")), nil
		}
		if scope.Project != "" && scope.Project != proj {
			return mcpTarget{}, errResult(fmt.Sprintf("item id names project %q but project is %q", proj, scope.Project)), nil
		}
		root, err := reg.AvailableRoot(proj)
		if err != nil {
			return mcpTarget{}, errResult(err.Error()), nil
		}
		t.Root, t.ID = root, bare
	case scope.Project != "":
		root, err := reg.AvailableRoot(scope.Project)
		if err != nil {
			return mcpTarget{}, errResult(err.Error()), nil
		}
		t.Root, t.ID = root, idArg
	case own != "":
		t.Root, t.ID = own, idArg
	default:
		tg, err := ResolveTarget(TargetOptions{Global: true}, idArg)
		if errors.Is(err, ErrNoProjectInScope) {
			return mcpTarget{}, errResult("no project in scope; pass <project>:<id> or the project parameter"), nil
		}
		if err != nil {
			return mcpTarget{}, errResult(err.Error()), nil
		}
		t.Root, t.ID, t.Global = tg.Root, tg.ID, true
	}

	t.Foreign = own == "" || !SameRoot(t.Root, own)
	t.Project = reg.NameForRoot(t.Root)
	if write && t.Foreign && !mcpCrossProjectEnabled() {
		return mcpTarget{}, errResult(mcpCrossProjectGate), nil
	}
	t.Store, err = NewFileStore(t.Root)
	if err != nil {
		return mcpTarget{}, nil, err
	}
	return t, nil, nil
}

// withTarget resolves the target project and calls fn.
func withTarget(ctx context.Context, scope mcpScope, idArg string, write bool, fn func(mcpTarget) (*mcp.CallToolResult, error)) (*mcp.CallToolResult, any, error) {
	t, res, err := resolveMCPTarget(scope, idArg, write)
	if err != nil {
		return nil, nil, err
	}
	if res != nil {
		return res, nil, nil
	}
	result, err := fn(t)
	return result, nil, err
}

// withTargetItem is like withTarget but also resolves an empty id to the target's
// current item and loads the item.
func withTargetItem(ctx context.Context, scope mcpScope, idArg string, write bool, fn func(mcpTarget, *Item) (*mcp.CallToolResult, error)) (*mcp.CallToolResult, any, error) {
	return withTarget(ctx, scope, idArg, write, func(t mcpTarget) (*mcp.CallToolResult, error) {
		meta, err := ReadMeta(t.Root)
		if err != nil {
			return nil, err
		}
		id, err := ResolveItemID(meta.CurrentID, t.ID)
		if err != nil {
			return errResult("no id provided and no current task"), nil
		}
		item, err := t.Store.Get(id)
		if err != nil {
			return errResult(err.Error()), nil
		}
		t.ID = id
		return fn(t, item)
	})
}

// targetItemID resolves the target's id, falling back to its project's current item.
// A non-nil result is a user-facing error (noIDMsg when there is neither).
func targetItemID(t mcpTarget, noIDMsg string) (string, *mcp.CallToolResult, error) {
	meta, err := ReadMeta(t.Root)
	if err != nil {
		return "", nil, err
	}
	id, err := ResolveItemID(meta.CurrentID, t.ID)
	if err != nil {
		return "", errResult(noIDMsg), nil
	}
	return id, nil, nil
}

// siblingID resolves a second item id (e.g. the "on" of wn_depend) that must live in the
// same project as t. An unqualified id is taken to be in t's project; a qualified id is
// resolved as a write target and must name the same project.
func siblingID(scope mcpScope, t mcpTarget, other string) (string, *mcp.CallToolResult, error) {
	if _, _, ok := SplitQualifiedID(other); !ok {
		return other, nil, nil
	}
	o, res, err := resolveMCPTarget(mcpScope{Root: scope.Root}, other, true)
	if err != nil || res != nil {
		return "", res, err
	}
	if !SameRoot(o.Root, t.Root) {
		return "", errResult(ErrDifferentProjects.Error()), nil
	}
	return o.ID, nil, nil
}
