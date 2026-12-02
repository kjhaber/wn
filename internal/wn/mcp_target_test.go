package wn

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpGateText = "cross-project changes are disabled; set mcp.cross_project=true in your user settings to allow"

func mcpResultText(r *mcp.CallToolResult) string {
	if r == nil || len(r.Content) == 0 {
		return ""
	}
	if tc, ok := r.Content[0].(*mcp.TextContent); ok {
		return tc.Text
	}
	return ""
}

// setupMCPMulti creates two registered projects (a with abc123; b with abc123 and def456),
// isolates WN_CONFIG_DIR, chdirs into a, and connects an in-memory MCP session.
func setupMCPMulti(t *testing.T) (context.Context, *mcp.ClientSession, string, string, func()) {
	t.Helper()
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_SETTINGS_USER", "")
	t.Setenv("WN_SETTINGS_USER_LOCAL", "")
	aDir, bDir := t.TempDir(), t.TempDir()
	now := time.Now().UTC()
	mk := func(dir string, ids ...string) {
		if err := InitRoot(dir); err != nil {
			t.Fatalf("InitRoot: %v", err)
		}
		store, err := NewFileStore(dir)
		if err != nil {
			t.Fatalf("NewFileStore: %v", err)
		}
		for _, id := range ids {
			if err := store.Put(&Item{ID: id, Description: "item " + id, Created: now, Updated: now, Log: []LogEntry{{At: now, Kind: "created"}}}); err != nil {
				t.Fatalf("Put: %v", err)
			}
		}
	}
	mk(aDir, "abc123")
	mk(bDir, "abc123", "def456")
	if err := WriteMeta(aDir, Meta{CurrentID: "abc123"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteMeta(bDir, Meta{CurrentID: "def456"}); err != nil {
		t.Fatal(err)
	}
	reg, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Add("a", aDir); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reg.Add("b", bDir); err != nil {
		t.Fatal(err)
	}
	if err := SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	if err := os.Chdir(aDir); err != nil {
		t.Fatal(err)
	}
	oldFixed := mcpFixedRoot
	mcpFixedRoot = ""
	ctx := context.Background()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := NewMCPServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		_ = os.Chdir(cwd)
		t.Fatalf("server.Connect: %v", err)
	}
	clientSession, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		_ = os.Chdir(cwd)
		t.Fatalf("client.Connect: %v", err)
	}
	cleanup := func() {
		_ = clientSession.Close()
		_ = serverSession.Wait()
		_ = os.Chdir(cwd)
		mcpFixedRoot = oldFixed
	}
	return ctx, clientSession, aDir, bDir, cleanup
}

func enableCrossProject(t *testing.T) {
	t.Helper()
	p, err := userSettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := SettingsSetValue(p, "mcp.cross_project", "true"); err != nil {
		t.Fatal(err)
	}
}

func TestResolveMCPTargetOwnDefault(t *testing.T) {
	_, _, aDir, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	tg, res, err := resolveMCPTarget(mcpScope{}, "abc123", true)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%v", err, mcpResultText(res))
	}
	if !SameRoot(tg.Root, aDir) || tg.Foreign || tg.ID != "abc123" || tg.Display("abc123") != "abc123" {
		t.Errorf("target = %+v", tg)
	}
}

func TestResolveMCPTargetQualified(t *testing.T) {
	_, _, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	tg, res, err := resolveMCPTarget(mcpScope{}, "b:def456", false)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%v", err, mcpResultText(res))
	}
	if !SameRoot(tg.Root, bDir) || !tg.Foreign || tg.ID != "def456" || tg.Display("def456") != "b:def456" {
		t.Errorf("target = %+v", tg)
	}
}

func TestResolveMCPTargetProjectParam(t *testing.T) {
	_, _, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	tg, res, err := resolveMCPTarget(mcpScope{Project: "b"}, "abc123", false)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%v", err, mcpResultText(res))
	}
	if !SameRoot(tg.Root, bDir) || !tg.Foreign || tg.ID != "abc123" {
		t.Errorf("target = %+v", tg)
	}
}

func TestResolveMCPTargetProjectCurrent(t *testing.T) {
	ctx, _, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	var got string
	_, _, err := withTargetItem(ctx, mcpScope{Project: "b"}, "", false, func(tg mcpTarget, it *Item) (*mcp.CallToolResult, error) {
		got = it.ID
		return nil, nil
	})
	if err != nil || got != "def456" {
		t.Errorf("err=%v got=%q", err, got)
	}
	res, _, err := withTargetItem(ctx, mcpScope{Project: "a"}, "nope99", false, func(mcpTarget, *Item) (*mcp.CallToolResult, error) { return nil, nil })
	if err != nil || res == nil || !res.IsError {
		t.Errorf("expected not-found error result, got %v %v", res, err)
	}
}

func TestResolveMCPTargetConflict(t *testing.T) {
	_, _, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	_, res, err := resolveMCPTarget(mcpScope{Project: "b"}, "a:abc123", false)
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected error result: %v %v", res, err)
	}
	if want := `item id names project "a" but project is "b"`; mcpResultText(res) != want {
		t.Errorf("text = %q, want %q", mcpResultText(res), want)
	}
}

func TestResolveMCPTargetGateOff(t *testing.T) {
	_, _, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	_, res, err := resolveMCPTarget(mcpScope{}, "b:def456", true)
	if err != nil || res == nil || !res.IsError || mcpResultText(res) != mcpGateText {
		t.Fatalf("res=%q err=%v", mcpResultText(res), err)
	}
}

func TestResolveMCPTargetGateOn(t *testing.T) {
	_, _, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	enableCrossProject(t)
	tg, res, err := resolveMCPTarget(mcpScope{}, "b:def456", true)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%q", err, mcpResultText(res))
	}
	if !SameRoot(tg.Root, bDir) {
		t.Errorf("root = %s", tg.Root)
	}
}

func TestResolveMCPTargetReadForeignAllowed(t *testing.T) {
	_, _, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	_, res, err := resolveMCPTarget(mcpScope{}, "b:def456", false)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%q", err, mcpResultText(res))
	}
}

func TestResolveMCPTargetNoOwnRootGlobal(t *testing.T) {
	_, _, _, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	tg, res, err := resolveMCPTarget(mcpScope{}, "def456", false)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%q", err, mcpResultText(res))
	}
	if !SameRoot(tg.Root, bDir) || tg.Project != "b" || !tg.Foreign || !tg.Global || tg.Display("def456") != "b:def456" {
		t.Errorf("target = %+v", tg)
	}
	_, res, err = resolveMCPTarget(mcpScope{}, "abc123", false)
	if err != nil || res == nil || !res.IsError {
		t.Fatalf("expected error result: %v %v", res, err)
	}
	if want := "ambiguous id abc123; use one of: a:abc123, b:abc123"; mcpResultText(res) != want {
		t.Errorf("text = %q", mcpResultText(res))
	}
	_, res, _ = resolveMCPTarget(mcpScope{}, "", false)
	if res == nil || !strings.Contains(mcpResultText(res), "no project in scope; pass <project>:<id> or the project parameter") {
		t.Errorf("empty id: %q", mcpResultText(res))
	}
}

func TestResolveMCPTargetAmbiguous(t *testing.T) {
	_, _, aDir, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	outside := t.TempDir()
	if err := os.Chdir(outside); err != nil {
		t.Fatal(err)
	}
	enableCrossProject(t)
	_, res, err := resolveMCPTarget(mcpScope{}, "abc123", true)
	if err != nil || res == nil || !res.IsError || !strings.Contains(mcpResultText(res), "ambiguous id abc123") {
		t.Fatalf("res=%q err=%v", mcpResultText(res), err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("files created in cwd: %v", entries)
	}
	for _, d := range []string{aDir, bDir} {
		if _, err := os.Stat(filepath.Join(d, ".wn")); err != nil {
			t.Errorf("stat: %v", err)
		}
	}
}

func TestResolveMCPTargetFixedRootIgnoresRoot(t *testing.T) {
	_, _, aDir, bDir, cleanup := setupMCPMulti(t)
	defer cleanup()
	SetMCPFixedRoot(aDir)
	t.Cleanup(func() { SetMCPFixedRoot("") })
	tg, res, err := resolveMCPTarget(mcpScope{Root: bDir}, "abc123", true)
	if err != nil || res != nil {
		t.Fatalf("err=%v res=%q", err, mcpResultText(res))
	}
	if !SameRoot(tg.Root, aDir) || tg.Foreign {
		t.Errorf("target = %+v", tg)
	}
	tg, res, err = resolveMCPTarget(mcpScope{Root: bDir}, "b:def456", false)
	if err != nil || res != nil || !SameRoot(tg.Root, bDir) {
		t.Errorf("foreign read: %+v %q %v", tg, mcpResultText(res), err)
	}
}

func TestMCPOwnRootNone(t *testing.T) {
	_, _, _, _, cleanup := setupMCPMulti(t)
	defer cleanup()
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	root, err := mcpOwnRoot(mcpScope{})
	if err != nil || root != "" {
		t.Errorf("root=%q err=%v", root, err)
	}
	_, err = mcpOwnRoot(mcpScope{Root: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "request root was") {
		t.Errorf("err = %v", err)
	}
}

func TestMCPSettingsMerge(t *testing.T) {
	if MergeSettings(Settings{}, Settings{}).MCP.CrossProject {
		t.Error("default should be false")
	}
	if !MergeSettings(Settings{MCP: MCPSettings{CrossProject: true}}, Settings{}).MCP.CrossProject {
		t.Error("user true lost")
	}
	if !MergeSettings(Settings{}, Settings{MCP: MCPSettings{CrossProject: true}}).MCP.CrossProject {
		t.Error("local true lost")
	}
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	local := filepath.Join(t.TempDir(), "local.json")
	t.Setenv("WN_SETTINGS_USER_LOCAL", local)
	if mcpCrossProjectEnabled() {
		t.Fatal("expected disabled")
	}
	if err := SettingsSetValue(local, "mcp.cross_project", "true"); err != nil {
		t.Fatal(err)
	}
	if !mcpCrossProjectEnabled() {
		t.Error("user-local true not honored")
	}
}
