package wn

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
	var rows []projectOut
	if err := json.Unmarshal([]byte(mcpResultText(res)), &rows); err != nil {
		t.Fatal(err)
	}
	def := map[string]bool{}
	for _, r := range rows {
		def[r.Name] = r.Default
		if r.Path == "" || r.Status != "ok" {
			t.Errorf("row %+v: want path and status ok", r)
		}
	}
	if len(def) != 2 || def["a"] || !def["b"] {
		t.Errorf("rows = %v (%s)", def, mcpResultText(res))
	}
	var raw []map[string]any
	if err := json.Unmarshal([]byte(mcpResultText(res)), &raw); err != nil {
		t.Fatal(err)
	}
	for _, r := range raw {
		for _, k := range []string{"name", "path", "status"} {
			if _, ok := r[k]; !ok {
				t.Errorf("row missing key %q: %v", k, r)
			}
		}
		if r["name"] == "a" {
			if _, ok := r["default"]; ok {
				t.Errorf("non-default row should omit default: %v", r)
			}
		} else if r["default"] != true {
			t.Errorf("default row: %v", r)
		}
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

// treeSnapshot returns a map of relative file path -> contents under dir/.wn.
func treeSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	root := filepath.Join(dir, ".wn")
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		out[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMCPWriteGateNoSideEffects(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	before := treeSnapshot(t, bDir)
	calls := []struct {
		tool string
		args map[string]any
	}{
		{"wn_done", map[string]any{"id": "b:def456"}},
		{"wn_done", map[string]any{"project": "b", "id": "def456"}},
		{"wn_note_add", map[string]any{"id": "b:def456", "name": "k", "body": "v"}},
		{"wn_claim", map[string]any{"id": "b:def456"}},
		{"wn_depend", map[string]any{"id": "b:def456", "on": "abc123"}},
		{"wn_settings_set", map[string]any{"project": "b", "key": "sort", "value": "x", "scope": "project"}},
		{"wn_undone", map[string]any{"id": "b:def456"}},
		{"wn_pick", map[string]any{"id": "b:abc123"}},
		{"wn_release", map[string]any{"id": "b:def456"}},
	}
	for _, c := range calls {
		res := callMCP(t, ctx, s, c.tool, c.args)
		if !res.IsError || mcpResultText(res) != mcpGateText {
			t.Errorf("%s %v: res = %q (isError=%v)", c.tool, c.args, mcpResultText(res), res.IsError)
		}
	}
	after := treeSnapshot(t, bDir)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("b's .wn changed:\nbefore=%v\nafter=%v", before, after)
	}
}

func TestMCPDoneForeignWithSetting(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	enableCrossProject(t)
	res := callMCP(t, ctx, s, "wn_done", map[string]any{"id": "b:def456"})
	if res.IsError || mcpResultText(res) != "marked b:def456 done" {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	store, _ := NewFileStore(bDir)
	if it, err := store.Get("def456"); err != nil || !it.Done {
		t.Errorf("def456 not done: %v %v", it, err)
	}
}

func TestMCPDoneOwnUnchanged(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_done", map[string]any{"id": "abc123"})
	if res.IsError || mcpResultText(res) != "marked abc123 done" {
		t.Fatalf("res = %q", mcpResultText(res))
	}
}

func TestMCPDependSameProjectRequired(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	enableCrossProject(t)
	res := callMCP(t, ctx, s, "wn_depend", map[string]any{"id": "b:def456", "on": "a:abc123"})
	if !res.IsError || mcpResultText(res) != "items are in different projects" {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	// Bare "on" is resolved in the first id's project.
	res = callMCP(t, ctx, s, "wn_depend", map[string]any{"id": "b:def456", "on": "abc123"})
	if res.IsError || !strings.Contains(mcpResultText(res), "b:def456 now depends on b:abc123") {
		t.Fatalf("res = %q", mcpResultText(res))
	}
}

func TestMCPNextGlobalForeignGated(t *testing.T) {
	ctx, s, aDir, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	storeA, _ := NewFileStore(aDir)
	if err := storeA.UpdateItem("abc123", func(it *Item) (*Item, error) { it.Done = true; return it, nil }); err != nil {
		t.Fatal(err)
	}
	storeB, _ := NewFileStore(bDir)
	if err := storeB.UpdateItem("abc123", func(it *Item) (*Item, error) { it.Done = true; return it, nil }); err != nil {
		t.Fatal(err)
	}
	if err := WriteMeta(bDir, Meta{CurrentID: "abc123"}); err != nil {
		t.Fatal(err)
	}
	before := treeSnapshot(t, bDir)
	res := callMCP(t, ctx, s, "wn_next", map[string]any{"global": true})
	want := "next item is b:def456; " + mcpGateText
	if !res.IsError || mcpResultText(res) != want {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	if !reflect.DeepEqual(before, treeSnapshot(t, bDir)) {
		t.Errorf("b changed")
	}
}

func TestMCPNextGlobalWithSetting(t *testing.T) {
	ctx, s, aDir, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	enableCrossProject(t)
	storeA, _ := NewFileStore(aDir)
	if err := storeA.UpdateItem("abc123", func(it *Item) (*Item, error) { it.Done = true; return it, nil }); err != nil {
		t.Fatal(err)
	}
	storeB, _ := NewFileStore(bDir)
	if err := storeB.UpdateItem("abc123", func(it *Item) (*Item, error) { it.Done = true; return it, nil }); err != nil {
		t.Fatal(err)
	}
	if err := WriteMeta(bDir, Meta{CurrentID: "abc123"}); err != nil {
		t.Fatal(err)
	}
	res := callMCP(t, ctx, s, "wn_next", map[string]any{"global": true, "claim_for": "30m"})
	if res.IsError || !strings.Contains(mcpResultText(res), `"b:def456"`) {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	meta, _ := ReadMeta(bDir)
	if meta.CurrentID != "def456" {
		t.Errorf("b current = %q", meta.CurrentID)
	}
	it, _ := storeB.Get("def456")
	if it.InProgressUntil.IsZero() {
		t.Errorf("def456 not claimed")
	}
}

func TestMCPMoveIntoForeignAllowed(t *testing.T) {
	ctx, s, aDir, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_move", map[string]any{"id": "abc123", "to": "b"})
	if res.IsError {
		t.Fatalf("error: %q", mcpResultText(res))
	}
	text := mcpResultText(res)
	if !strings.HasPrefix(text, "moved a:abc123 → b:") || strings.HasPrefix(text, "moved a:abc123 → b:abc123") {
		t.Errorf("text = %q", text)
	}
	if !strings.Contains(text, "id changed: abc123 already exists in b") {
		t.Errorf("text = %q", text)
	}
	storeA, _ := NewFileStore(aDir)
	if _, err := storeA.Get("abc123"); err == nil {
		t.Errorf("abc123 still in a")
	}
	storeB, _ := NewFileStore(bDir)
	if items, _ := storeB.List(); len(items) != 3 {
		t.Errorf("b has %d items", len(items))
	}
}

func TestMCPMoveFromForeignGated(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	before := treeSnapshot(t, bDir)
	res := callMCP(t, ctx, s, "wn_move", map[string]any{"id": "b:def456", "to": "a"})
	if !res.IsError || mcpResultText(res) != mcpGateText {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	if !reflect.DeepEqual(before, treeSnapshot(t, bDir)) {
		t.Errorf("b changed")
	}
}

func TestMCPVerifyForeignGated(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	res := callMCP(t, ctx, s, "wn_verify", map[string]any{"project": "b"})
	if !res.IsError || mcpResultText(res) != mcpGateText {
		t.Fatalf("res = %q", mcpResultText(res))
	}
}

func TestMCPSettingsSetRefusesMCPKeys(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	userPath, err := userSettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(userPath)
	want := "mcp.* settings can only be changed by the user (wn settings set)"
	for _, a := range []map[string]any{
		{"key": "mcp.cross_project", "value": "true", "scope": "user"},
		{"key": "mcp.cross_project", "value": "true", "scope": "project"},
		{"key": "mcp", "value": `{"cross_project":true}`, "scope": "user"},
	} {
		res := callMCP(t, ctx, s, "wn_settings_set", a)
		if !res.IsError || mcpResultText(res) != want {
			t.Errorf("%v: res = %q", a, mcpResultText(res))
		}
	}
	after, _ := os.ReadFile(userPath)
	if string(before) != string(after) {
		t.Errorf("user settings changed: %q -> %q", before, after)
	}
	if mcpCrossProjectEnabled() {
		t.Errorf("cross_project got enabled")
	}
}

func TestMCPVerifyRootParamRunsInThatRoot(t *testing.T) {
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := SettingsSetValue(ProjectSettingsPath(bDir), "verify", "pwd > marker.txt"); err != nil {
		t.Fatal(err)
	}
	res := callMCP(t, ctx, s, "wn_verify", map[string]any{"root": bDir})
	if res.IsError {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	if _, err := os.Stat(filepath.Join(bDir, "marker.txt")); err != nil {
		t.Errorf("marker not written in bDir: %v", err)
	}
}

func TestMCPWriteToolsNoOwnRootNoGateError(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"wn_next", map[string]any{}},
		{"wn_merge", map[string]any{"branch": "x", "message": "m"}},
		{"wn_verify", map[string]any{}},
	} {
		res := callMCP(t, ctx, s, c.tool, c.args)
		if !res.IsError || !strings.Contains(mcpResultText(res), "no project in scope; pass <project>:<id> or the project parameter") {
			t.Errorf("%s: res = %q", c.tool, mcpResultText(res))
		}
	}
}

func TestMCPSettingsSetRefusesMCPKeysCaseInsensitive(t *testing.T) {
	ctx, s, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	userPath, err := userSettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(userPath)
	want := "mcp.* settings can only be changed by the user (wn settings set)"
	for _, a := range []map[string]any{
		{"key": "MCP.cross_project", "value": "true", "scope": "user"},
		{"key": "Mcp.Cross_Project", "value": "true", "scope": "user"},
		{"key": "MCP", "value": `{"cross_project":true}`, "scope": "user"},
		{"key": " mcp.cross_project", "value": "true", "scope": "user"},
	} {
		res := callMCP(t, ctx, s, "wn_settings_set", a)
		if !res.IsError || mcpResultText(res) != want {
			t.Errorf("%v: res = %q", a, mcpResultText(res))
		}
	}
	after, _ := os.ReadFile(userPath)
	if string(before) != string(after) {
		t.Errorf("user settings changed: %q -> %q", before, after)
	}
	if st, _ := ReadSettings(); st.MCP.CrossProject {
		t.Errorf("cross_project got enabled")
	}
}

func TestMCPSettingsSetRefusesVerifyKey(t *testing.T) {
	ctx, s, aDir, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	userPath, err := userSettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	projPath := ProjectSettingsPath(aDir)
	beforeUser, _ := os.ReadFile(userPath)
	beforeProj, _ := os.ReadFile(projPath)
	want := "verify can only be changed by the user (wn settings set)"
	for _, key := range []string{"verify", "VERIFY", " verify"} {
		for _, scope := range []string{"user", "project"} {
			res := callMCP(t, ctx, s, "wn_settings_set", map[string]any{"key": key, "value": "touch x", "scope": scope})
			if !res.IsError || mcpResultText(res) != want {
				t.Errorf("%q/%s: res = %q", key, scope, mcpResultText(res))
			}
		}
	}
	afterUser, _ := os.ReadFile(userPath)
	afterProj, _ := os.ReadFile(projPath)
	if string(beforeUser) != string(afterUser) || string(beforeProj) != string(afterProj) {
		t.Errorf("settings files changed")
	}
}

func TestMCPNoteAddBranchForeignUsesTargetRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	ctx, s, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	enableCrossProject(t)
	for _, args := range [][]string{
		{"init", "-q", "-b", "foreign-branch"},
		{"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = bDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	res := callMCP(t, ctx, s, "wn_note_add", map[string]any{"id": "b:def456", "name": "wn:branch"})
	if res.IsError {
		t.Fatalf("res = %q", mcpResultText(res))
	}
	store, err := NewFileStore(bDir)
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.Get("def456")
	if err != nil {
		t.Fatal(err)
	}
	idx := it.NoteIndexByName(NoteNameBranch)
	if idx < 0 || it.Notes[idx].Body != "foreign-branch" {
		t.Errorf("notes = %+v", it.Notes)
	}
}
