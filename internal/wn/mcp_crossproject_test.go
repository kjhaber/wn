package wn

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func callMCP(t *testing.T, ctx context.Context, s *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool %s: %v", name, err)
	}
	return res
}

func TestMCPShowForeign(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_show", map[string]any{"id": "b:def456"})
	if res.IsError || !strings.Contains(mcpResultText(res), "item def456") {
		t.Fatalf("res = %q", mcpResultText(res))
	}
}

func TestMCPItemProjectParam(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_item", map[string]any{"project": "b", "id": "def456"})
	if res.IsError || !strings.Contains(mcpResultText(res), "item def456") {
		t.Fatalf("res = %q", mcpResultText(res))
	}
}

func listRows(t *testing.T, res *mcp.CallToolResult) []map[string]any {
	t.Helper()
	if res.IsError {
		t.Fatalf("error: %q", mcpResultText(res))
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(mcpResultText(res)), &rows); err != nil {
		t.Fatalf("unmarshal: %v: %q", err, mcpResultText(res))
	}
	return rows
}

func TestMCPListGlobal(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	rows := listRows(t, callMCP(t, ctx, s, "wn_list", map[string]any{"global": true}))
	got := map[string]string{}
	for _, r := range rows {
		p, _ := r["project"].(string)
		got[r["id"].(string)] = p
	}
	for id, p := range map[string]string{"a:abc123": "a", "b:abc123": "b", "b:def456": "b"} {
		if got[id] != p {
			t.Errorf("id %s project = %q, want %q (all: %v)", id, got[id], p, got)
		}
	}
}

func TestMCPListProjectParam(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	rows := listRows(t, callMCP(t, ctx, s, "wn_list", map[string]any{"project": "b"}))
	ids := map[string]bool{}
	for _, r := range rows {
		ids[r["id"].(string)] = true
	}
	if len(ids) != 2 || !ids["b:abc123"] || !ids["b:def456"] {
		t.Errorf("ids = %v", ids)
	}
}

func TestMCPListOwnUnchanged(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	rows := listRows(t, callMCP(t, ctx, s, "wn_list", map[string]any{}))
	if len(rows) != 1 || rows[0]["id"] != "abc123" {
		t.Fatalf("rows = %v", rows)
	}
	if _, ok := rows[0]["project"]; ok {
		t.Errorf("unexpected project key: %v", rows[0])
	}
}

func TestMCPListNoOwnRootIsGlobal(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	rows := listRows(t, callMCP(t, ctx, s, "wn_list", map[string]any{}))
	if len(rows) != 3 || rows[0]["project"] == nil {
		t.Errorf("rows = %v", rows)
	}
}

func TestMCPAddToProject(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_add", map[string]any{"project": "b", "description": "x"})
	if res.IsError {
		t.Fatalf("error: %q", mcpResultText(res))
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(mcpResultText(res)), &out); err != nil {
		t.Fatal(err)
	}
	proj, bare, ok := SplitQualifiedID(out["id"])
	if !ok || proj != "b" {
		t.Fatalf("id = %q", out["id"])
	}
	store, _ := NewFileStore(bDir)
	if it, err := store.Get(bare); err != nil || it.Description != "x" {
		t.Errorf("item not in b: %v %v", it, err)
	}
}

func TestMCPAddDefaultBootstrap(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	res := callMCP(t, ctx, s, "wn_add", map[string]any{"description": "x"})
	if res.IsError || !strings.Contains(mcpResultText(res), " (created inbox project at ") {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	if !strings.Contains(mcpResultText(res), `"inbox:`) {
		t.Errorf("id not qualified: %q", mcpResultText(res))
	}
}

func TestMCPAddCrossProjectDepRejected(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_add", map[string]any{"project": "b", "description": "x", "depends_on": []string{"a:abc123"}})
	if !res.IsError || !strings.Contains(mcpResultText(res), "items are in different projects") {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	store, _ := NewFileStore(bDir)
	if items, _ := store.List(); len(items) != 2 {
		t.Errorf("b has %d items", len(items))
	}
}

func TestMCPProjects(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := SetUserDefaultProject("b"); err != nil {
		t.Fatal(err)
	}
	res := callMCP(t, ctx, s, "wn_projects", map[string]any{})
	if res.IsError {
		t.Fatalf("error: %q", mcpResultText(res))
	}
	var rows []struct {
		Name, Path, Status string
		Default            bool
	}
	if err := json.Unmarshal([]byte(strings.ToLower(mcpResultText(res))), &rows); err != nil {
		t.Fatal(err)
	}
	def := map[string]bool{}
	for _, r := range rows {
		def[r.Name] = r.Default
	}
	if len(def) != 2 || def["a"] || !def["b"] {
		t.Errorf("rows = %v (%s)", def, mcpResultText(res))
	}
}

func TestMCPNoteSearchForeign(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	store, _ := NewFileStore(bDir)
	if err := store.UpdateItem("def456", func(it *Item) (*Item, error) {
		it.Notes = append(it.Notes, Note{Name: "k", Body: "v"})
		return it, nil
	}); err != nil {
		t.Fatal(err)
	}
	res := callMCP(t, ctx, s, "wn_note_search", map[string]any{"project": "b", "name": "k"})
	if res.IsError || !strings.Contains(mcpResultText(res), "b:def456") {
		t.Fatalf("res = %q", mcpResultText(res))
	}
}

func TestMCPRootProjectParam(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_root", map[string]any{"project": "b"})
	if res.IsError {
		t.Fatalf("error: %q", mcpResultText(res))
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(mcpResultText(res)), &out); err != nil {
		t.Fatal(err)
	}
	if !SameRoot(out["root"], bDir) {
		t.Errorf("root = %q, want %q", out["root"], bDir)
	}
}

func TestMCPSettingsGetProjectParam(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := SettingsSetValue(ProjectSettingsPath(bDir), "verify", "make b-only"); err != nil {
		t.Fatal(err)
	}
	res := callMCP(t, ctx, s, "wn_settings_get", map[string]any{"project": "b", "key": "verify"})
	if res.IsError || mcpResultText(res) != "make b-only" {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	res = callMCP(t, ctx, s, "wn_settings_get", map[string]any{"key": "verify"})
	if mcpResultText(res) == "make b-only" {
		t.Errorf("own project leaked b's setting")
	}
}
