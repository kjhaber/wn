package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

func setupGlobalTUI(t *testing.T) (m tuiModel, aDir, bDir string) {
	t.Helper()
	aDir, bDir = setupTwoProjects(t)
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m = newGlobalTUI(multi, "", wn.Settings{}, tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeProject})
	return m, aDir, bDir
}

func loadGlobal(t *testing.T, m tuiModel) tuiModel {
	t.Helper()
	items, err := m.store.List()
	if err != nil {
		t.Fatal(err)
	}
	mm, _ := m.Update(tuiLoadedMsg(items))
	return mm.(tuiModel)
}

func TestGlobalTUIDefaultsToProjectGrouping(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	if m.groupMode != tuiGroupModeProject {
		t.Fatalf("groupMode = %q", m.groupMode)
	}
	m = loadGlobal(t, m)
	var headers, keys []string
	for _, r := range m.rows {
		if r.header != "" {
			headers = append(headers, r.header)
			keys = append(keys, r.groupKey)
		}
	}
	if strings.Join(headers, "|") != "▼ a (1)|▼ b (2)" {
		t.Errorf("headers = %v", headers)
	}
	if strings.Join(keys, "|") != "project:a|project:b" {
		t.Errorf("keys = %v", keys)
	}
}

func TestGlobalTUIGroupCycle(t *testing.T) {
	g := tuiGroupModeProject
	var seq []string
	for i := 0; i < 4; i++ {
		seq = append(seq, g)
		g = nextGroupMode(g, true)
	}
	if strings.Join(seq, ",") != "project,status,tags,none" || g != tuiGroupModeProject {
		t.Errorf("global cycle = %v then %s", seq, g)
	}
	g = tuiGroupModeStatus
	seq = nil
	for i := 0; i < 3; i++ {
		seq = append(seq, g)
		g = nextGroupMode(g, false)
	}
	if strings.Join(seq, ",") != "status,tags,none" || g != tuiGroupModeStatus {
		t.Errorf("project cycle = %v then %s", seq, g)
	}
}

func TestGlobalTUIEscResetsToProjectGrouping(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m.groupMode = tuiGroupModeTags
	mm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if got := mm.groupMode; got != tuiGroupModeProject {
		t.Errorf("groupMode after esc = %q", got)
	}
}

func TestGlobalTUIRowPrefixInStatusMode(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	var it *wn.Item
	for _, x := range m.items {
		if x.ID == "b:def456" {
			it = x
		}
	}
	if it == nil {
		t.Fatal("b:def456 missing")
	}
	now := time.Now().UTC()
	if row := tuiRenderItemRow(m, it, false, now); strings.Contains(row, "b only in b") {
		t.Errorf("project mode has prefix: %q", row)
	}
	m.groupMode = tuiGroupModeStatus
	if row := tuiRenderItemRow(m, it, false, now); !strings.Contains(row, "b only in b") {
		t.Errorf("status mode missing prefix: %q", row)
	}
}

func TestGlobalTUIStarPerProject(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	if err := wn.WriteMeta(bDir, wn.Meta{}); err != nil {
		t.Fatal(err)
	}
	if err := wn.WriteMeta(aDir, wn.Meta{CurrentID: "abc123"}); err != nil {
		t.Fatal(err)
	}
	reg, _ := wn.LoadRegistry()
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := newGlobalTUI(multi, "", wn.Settings{}, tuiState{})
	if !m.isCurrent(&wn.Item{ID: "a:abc123"}) {
		t.Error("a:abc123 should be current")
	}
	if m.isCurrent(&wn.Item{ID: "b:abc123"}) {
		t.Error("b:abc123 should not be current")
	}
}

func TestGlobalTUIBlockedSet(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	bStore, _ := wn.NewFileStore(bDir)
	it, _ := bStore.Get("def456")
	it.DependsOn = []string{"abc123"}
	if err := bStore.Put(it); err != nil {
		t.Fatal(err)
	}
	m = loadGlobal(t, m)
	if !m.blockedSet["b:def456"] {
		t.Errorf("blockedSet = %v", m.blockedSet)
	}
}

func TestGlobalTUIStatePath(t *testing.T) {
	m, aDir, _ := setupGlobalTUI(t)
	cfg := os.Getenv("WN_CONFIG_DIR")
	p, err := tuiStatePath("")
	if err != nil {
		t.Fatal(err)
	}
	if p != filepath.Join(cfg, "tui-state.json") {
		t.Errorf("path = %q", p)
	}
	saveTUIState("", m)
	if _, err := os.Stat(p); err != nil {
		t.Errorf("state not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(aDir, ".wn", "tui-state.json")); err == nil {
		t.Error("wrote state under project")
	}
	if got := loadTUIState("", true); got.GroupMode != tuiGroupModeProject {
		t.Errorf("loaded groupMode = %q", got.GroupMode)
	}
}

func TestLoadTUIStateProjectModeNormalizedInProjectScope(t *testing.T) {
	root, _ := setupWnRoot(t)
	body := `{"statusFilter":"active","groupMode":"project"}`
	if err := os.WriteFile(filepath.Join(root, ".wn", "tui-state.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadTUIState(root, false); got.GroupMode != tuiGroupModeStatus {
		t.Errorf("project scope groupMode = %q", got.GroupMode)
	}
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	cfgState, _ := tuiStatePath("")
	if err := os.WriteFile(cfgState, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadTUIState("", true); got.GroupMode != tuiGroupModeProject {
		t.Errorf("global groupMode = %q", got.GroupMode)
	}
}

func TestGlobalTUIHeaderBadge(t *testing.T) {
	m, aDir, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	if h := tuiRenderHeader(tuiComputeHeaderLayout(m), 40); !strings.Contains(h, "[all:2]") {
		t.Errorf("global header = %q", h)
	}
	m.groupMode = tuiGroupModeStatus
	if h := tuiRenderHeader(tuiComputeHeaderLayout(m), 40); !strings.Contains(h, "[group:status]") {
		t.Errorf("global status header = %q", h)
	}
	p := newTUI(nil, aDir, wn.Settings{}, "")
	p.projectName = "a"
	h := tuiRenderHeader(tuiComputeHeaderLayout(p), 40)
	if !strings.Contains(h, "[a]") || strings.Contains(h, "[all:") {
		t.Errorf("project header = %q", h)
	}
	p.projectName = ""
	h = tuiRenderHeader(tuiComputeHeaderLayout(p), 40)
	if strings.Contains(h, "[a]") || strings.Contains(h, "[all:") {
		t.Errorf("unregistered header = %q", h)
	}
}

func TestTUIWatchDirs(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	reg, _ := wn.LoadRegistry()
	reg.Projects["gone"] = wn.RegistryEntry{Path: filepath.Join(t.TempDir(), "nope")}
	dirs := tuiWatchDirs(aDir, reg)
	want := []string{filepath.Join(aDir, ".wn", "items"), filepath.Join(bDir, ".wn", "items")}
	if len(dirs) != 2 {
		t.Fatalf("dirs = %v, want %v", dirs, want)
	}
	for i := range want {
		if !wn.SameRoot(dirs[i], want[i]) {
			t.Errorf("dirs[%d] = %q, want %q", i, dirs[i], want[i])
		}
	}
	if d := tuiWatchDirs("", reg); len(d) != 2 {
		t.Errorf("no home: %v", d)
	}
}
