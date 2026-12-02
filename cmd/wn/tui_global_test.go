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
	mm, _ := m.Update(tuiLoadedMsg{items: items})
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
	if strings.Join(headers, "|") != "▼ inbox (new) (0)|▼ a (1)|▼ b (2)" {
		t.Errorf("headers = %v", headers)
	}
	if strings.Join(keys, "|") != "project:inbox (new)|project:a|project:b" {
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

func globalCursorTo(t *testing.T, m tuiModel, id string) tuiModel {
	t.Helper()
	for i, r := range m.rows {
		if r.header == "" && m.items[r.itemIdx].ID == id {
			m.cursor = i
			return m
		}
	}
	t.Fatalf("row %s not found", id)
	return m
}

func TestGlobalTUIEnterSetsCurrentInOwningProject(t *testing.T) {
	m, aDir, bDir := setupGlobalTUI(t)
	if err := wn.WriteMeta(aDir, wn.Meta{CurrentID: "abc123"}); err != nil {
		t.Fatal(err)
	}
	m = loadGlobal(t, m)
	m = globalCursorTo(t, m, "b:def456")
	m, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if m.err != nil {
		t.Fatal(m.err)
	}
	bm, _ := wn.ReadMeta(bDir)
	if bm.CurrentID != "def456" {
		t.Errorf("b current = %q", bm.CurrentID)
	}
	am, _ := wn.ReadMeta(aDir)
	if am.CurrentID != "abc123" {
		t.Errorf("a current = %q", am.CurrentID)
	}
	if m.currentIDs["b"] != "def456" {
		t.Errorf("currentIDs = %v", m.currentIDs)
	}
	if m.msg != "current: b:def456" {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestGlobalTUIDoneRoutesToProject(t *testing.T) {
	m, aDir, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = globalCursorTo(t, m, "a:abc123")
	m, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if m.err != nil {
		t.Fatal(m.err)
	}
	aStore, _ := wn.NewFileStore(aDir)
	bStore, _ := wn.NewFileStore(bDir)
	ai, _ := aStore.Get("abc123")
	bi, _ := bStore.Get("abc123")
	if !ai.Done {
		t.Error("a:abc123 not done")
	}
	if bi.Done {
		t.Error("b:abc123 should not be done")
	}
}

func TestGlobalTUIDeleteClearsOwningProjectCurrent(t *testing.T) {
	m, aDir, bDir := setupGlobalTUI(t)
	if err := wn.WriteMeta(bDir, wn.Meta{CurrentID: "def456"}); err != nil {
		t.Fatal(err)
	}
	if err := wn.WriteMeta(aDir, wn.Meta{CurrentID: "abc123"}); err != nil {
		t.Fatal(err)
	}
	m.currentIDs = map[string]string{"a": "abc123", "b": "def456"}
	m = loadGlobal(t, m)
	m = globalCursorTo(t, m, "b:def456")
	m, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'D'}})
	if m.err != nil {
		t.Fatal(m.err)
	}
	bStore, _ := wn.NewFileStore(bDir)
	if _, err := bStore.Get("def456"); err == nil {
		t.Error("def456 still exists")
	}
	bm, _ := wn.ReadMeta(bDir)
	if bm.CurrentID != "" {
		t.Errorf("b current = %q", bm.CurrentID)
	}
	am, _ := wn.ReadMeta(aDir)
	if am.CurrentID != "abc123" {
		t.Errorf("a current = %q", am.CurrentID)
	}
	if m.currentIDs["b"] != "" {
		t.Errorf("currentIDs = %v", m.currentIDs)
	}
}

func TestGlobalTUIEditAndRespondRoute(t *testing.T) {
	m, aDir, bDir := setupGlobalTUI(t)
	tmp := filepath.Join(t.TempDir(), "edit.txt")
	if err := os.WriteFile(tmp, []byte("new text"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ = m.handleEditor(tuiEditorMsg{action: tuiEditorEdit, tmpFile: tmp, id: "a:abc123"})
	if m.err != nil {
		t.Fatal(m.err)
	}
	aStore, _ := wn.NewFileStore(aDir)
	bStore, _ := wn.NewFileStore(bDir)
	ai, _ := aStore.Get("abc123")
	bi, _ := bStore.Get("abc123")
	if ai.Description != "new text" {
		t.Errorf("a desc = %q", ai.Description)
	}
	if bi.Description != "bravo description" {
		t.Errorf("b desc = %q", bi.Description)
	}
	tmp2 := filepath.Join(t.TempDir(), "resp.txt")
	if err := os.WriteFile(tmp2, []byte("my answer"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ = m.handleEditor(tuiEditorMsg{action: tuiEditorRespond, tmpFile: tmp2, id: "b:def456"})
	if m.err != nil {
		t.Fatal(m.err)
	}
	bd, _ := bStore.Get("def456")
	if !bd.Done {
		t.Error("b:def456 not done after respond")
	}
}

func TestTUILaunchArgsQualified(t *testing.T) {
	got := tuiLaunchArgs("b:def456")
	if len(got) != 2 || got[0] != "launch" || got[1] != "b:def456" {
		t.Errorf("args = %v", got)
	}
}

func TestGlobalTUISkippedProjectMessage(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	if err := os.RemoveAll(filepath.Join(bDir, ".wn")); err != nil {
		t.Fatal(err)
	}
	msg := m.cmdLoad()()
	mm, _ := m.Update(msg)
	m = mm.(tuiModel)
	if m.msg != "skipped project b: missing" {
		t.Errorf("msg = %q", m.msg)
	}
	for _, it := range m.allItems {
		if !strings.HasPrefix(it.ID, "a:") {
			t.Errorf("unexpected item %s", it.ID)
		}
	}
	if len(m.allItems) == 0 {
		t.Error("no items")
	}
}

func TestGlobalTUISkippedAtStartupSurfaced(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	_ = aDir
	if err := os.RemoveAll(filepath.Join(bDir, ".wn")); err != nil {
		t.Fatal(err)
	}
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := newGlobalTUI(multi, "", wn.Settings{}, tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeProject})
	mm, _ := m.Update(m.cmdLoad()())
	m = mm.(tuiModel)
	if m.msg != "skipped project b: missing" {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestGlobalTUISkippedDoesNotClobberActionMessage(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	if err := os.RemoveAll(filepath.Join(bDir, ".wn")); err != nil {
		t.Fatal(err)
	}
	mm, _ := m.Update(m.cmdLoad()())
	m = mm.(tuiModel)
	if m.msg != "skipped project b: missing" {
		t.Fatalf("msg = %q", m.msg)
	}
	m = selectID(t, m, "a:abc123")
	mm2, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	m = mm2
	if !strings.HasPrefix(m.msg, "done:") {
		t.Fatalf("msg = %q", m.msg)
	}
	mm, _ = m.Update(m.cmdLoad()())
	m = mm.(tuiModel)
	if !strings.HasPrefix(m.msg, "done:") {
		t.Errorf("done message clobbered: %q", m.msg)
	}
}

func TestGlobalTUISkippedMessageReappearsWhenSetChanges(t *testing.T) {
	m, aDir, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	if err := os.RemoveAll(filepath.Join(bDir, ".wn")); err != nil {
		t.Fatal(err)
	}
	mm, _ := m.Update(m.cmdLoad()())
	m = mm.(tuiModel)
	m.msg = "done: x"
	if err := os.RemoveAll(filepath.Join(aDir, ".wn")); err != nil {
		t.Fatal(err)
	}
	mm, _ = m.Update(m.cmdLoad()())
	m = mm.(tuiModel)
	if m.msg != "skipped project a, b: missing" {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestGlobalTUIMultiStoreWarnsNowhere(t *testing.T) {
	var buf strings.Builder
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	_, bDir := setupTwoProjects(t)
	reg, _ := wn.LoadRegistry()
	multi, _ := wn.NewMultiStore(reg, os.Stderr)
	multi.SetWarn(nil)
	if err := os.RemoveAll(filepath.Join(bDir, ".wn")); err != nil {
		t.Fatal(err)
	}
	_, _ = multi.List()
	os.Stderr = old
	_ = w.Close()
	b := make([]byte, 100)
	n, _ := r.Read(b)
	buf.Write(b[:n])
	if buf.Len() != 0 {
		t.Errorf("stderr output: %q", buf.String())
	}
}

func TestGlobalTUIDefaultGroupFirstAndLabeled(t *testing.T) {
	setupTwoProjects(t)
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := newGlobalTUI(multi, "", wn.Settings{}, tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeProject})
	m.defaultProject = "b"
	m = loadGlobal(t, m)
	var first string
	for _, r := range m.rows {
		if r.header != "" {
			first = r.header
			break
		}
	}
	if !strings.Contains(first, "▼ b (default) (2)") {
		t.Errorf("first header = %q", first)
	}
}

// --- default-aware add and move ---

func pressEnterUpdate(m tuiModel) tuiModel {
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return mm.(tuiModel)
}

func TestGlobalTUIAddPreselectsDefault(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "b"
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	if len(m.chooseChoices) == 0 || m.chooseChoices[0] != "b" {
		t.Fatalf("choices = %v", m.chooseChoices)
	}
	if got := tuiComputeFooterLayout(m).chosen; got != "b" {
		t.Errorf("chosen = %q", got)
	}
}

func TestGlobalTUIAddOffersInboxBootstrap(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	if len(m.chooseChoices) == 0 || m.chooseChoices[0] != tuiBootstrapChoice || tuiBootstrapChoice != "inbox (new)" {
		t.Fatalf("choices = %v", m.chooseChoices)
	}
	if got := tuiComputeFooterLayout(m).chosen; got != tuiBootstrapChoice {
		t.Fatalf("chosen = %q", got)
	}
	t.Setenv("EDITOR", "true")
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(tuiModel)
	if cmd == nil {
		t.Fatalf("no editor cmd; err=%v", m.err)
	}
	tmp := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(tmp, []byte("captured\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ = m.handleEditor(tuiEditorMsg{action: tuiEditorAdd, project: tuiBootstrapChoice, tmpFile: tmp})
	if m.err != nil {
		t.Fatal(m.err)
	}
	inbox, _ := wn.InboxRoot()
	st, err := wn.NewFileStore(inbox)
	if err != nil {
		t.Fatal(err)
	}
	items, _ := st.List()
	if len(items) != 1 || items[0].Description != "captured" {
		t.Fatalf("inbox items = %v", items)
	}
	if m.defaultProject != "inbox" {
		t.Errorf("defaultProject = %q", m.defaultProject)
	}
	if !strings.HasPrefix(m.msg, "added: inbox:") {
		t.Errorf("msg = %q", m.msg)
	}
	m = mustKey(m, "A")
	for _, c := range m.chooseChoices {
		if c == tuiBootstrapChoice {
			t.Errorf("bootstrap still offered: %v", m.chooseChoices)
		}
	}
	if m.chooseChoices[0] != "inbox" {
		t.Errorf("choices = %v", m.chooseChoices)
	}
}

func TestTUIMoveOpensChooserExcludingOwn(t *testing.T) {
	m, aDir, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = selectID(t, m, "a:abc123")
	m = mustKey(m, "m")
	if !m.choosing || strings.Join(m.chooseChoices, ",") != "b" {
		t.Fatalf("choosing=%v choices=%v msg=%q", m.choosing, m.chooseChoices, m.msg)
	}
	fl := tuiComputeFooterLayout(m)
	if fl.msg != "move to: b  (←/→ choose, enter confirm, esc cancel)" {
		t.Errorf("msg = %q", fl.msg)
	}
	pm := projectTUIFor(t, aDir, "a")
	pm = selectID(t, pm, "abc123")
	pm = mustKey(pm, "m")
	if !pm.choosing || strings.Join(pm.chooseChoices, ",") != "b" {
		t.Errorf("project scope: choosing=%v choices=%v", pm.choosing, pm.chooseChoices)
	}
}

func TestGlobalTUIMoveMovesAndCursorFollows(t *testing.T) {
	m, aDir, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	m = mustKey(m, "m")
	m = pressEnterUpdate(m)
	if m.err != nil {
		t.Fatal(m.err)
	}
	st, _ := wn.NewFileStore(aDir)
	if _, err := st.Get("def456"); err != nil {
		t.Errorf("not in a: %v", err)
	}
	if m.msg != "moved b:def456 → a:def456" {
		t.Errorf("msg = %q", m.msg)
	}
	if it := m.selected(); it == nil || it.ID != "a:def456" {
		t.Errorf("selected = %v", it)
	}
}

func TestGlobalTUIMoveCollisionCursorFollows(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:abc123")
	m = mustKey(m, "m")
	m = pressEnterUpdate(m)
	if m.err != nil {
		t.Fatal(m.err)
	}
	it := m.selected()
	if it == nil || !strings.HasPrefix(it.ID, "a:") || it.ID == "a:abc123" {
		t.Fatalf("selected = %v msg=%q", it, m.msg)
	}
	if !strings.HasSuffix(m.msg, "→ "+it.ID) {
		t.Errorf("msg = %q, id %s", m.msg, it.ID)
	}
}

func TestTUIMoveDepsRefused(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	bst, _ := wn.NewFileStore(bDir)
	it, _ := bst.Get("def456")
	it.DependsOn = []string{"abc123"}
	if err := bst.Put(it); err != nil {
		t.Fatal(err)
	}
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	m = mustKey(m, "m")
	m = pressEnterUpdate(m)
	if m.err == nil || !strings.Contains(m.err.Error(), "wn move --drop-deps") {
		t.Fatalf("err = %v", m.err)
	}
	if _, err := bst.Get("def456"); err != nil {
		t.Errorf("item moved: %v", err)
	}
}

func TestTUIMoveNoOtherProjects(t *testing.T) {
	aDir, bDir := setupTwoProjects(t)
	reg, _ := wn.LoadRegistry()
	if err := reg.Remove("b"); err != nil {
		t.Fatal(err)
	}
	if err := wn.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	_ = bDir
	m := projectTUIFor(t, aDir, "a")
	m = selectID(t, m, "abc123")
	m = mustKey(m, "m")
	if m.choosing || m.msg != "no other projects to move to" {
		t.Errorf("choosing=%v msg=%q", m.choosing, m.msg)
	}
}

func TestProjectTUIMoveLeavesList(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "a")
	m = selectID(t, m, "abc123")
	m = mustKey(m, "m")
	m = pressEnterUpdate(m)
	if m.err != nil {
		t.Fatal(m.err)
	}
	for _, it := range m.items {
		if it.ID == "abc123" {
			t.Error("item still listed")
		}
	}
	if !strings.HasPrefix(m.msg, "moved a:abc123 → b:") {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestTUIBootstrapChoiceFailureSkipsEditor(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	if m.chooseChoices[0] != tuiBootstrapChoice {
		t.Fatalf("choices = %v", m.chooseChoices)
	}
	// Register a conflicting "inbox" project elsewhere after the chooser opened.
	reg, _ := wn.LoadRegistry()
	other, _ := setupWnRoot(t)
	if _, _, err := reg.Add("inbox", other); err != nil {
		t.Fatal(err)
	}
	if err := wn.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "true")
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(tuiModel)
	if cmd != nil {
		t.Error("editor command was started")
	}
	if m.err == nil || !strings.Contains(m.err.Error(), "a project named inbox already exists") {
		t.Errorf("err = %v", m.err)
	}
}

func TestTUIBootstrapChoiceCreatesInboxBeforeEditor(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	t.Setenv("EDITOR", "true")
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(tuiModel)
	if cmd == nil || m.err != nil {
		t.Fatalf("cmd=%v err=%v", cmd, m.err)
	}
	inbox, _ := wn.InboxRoot()
	if _, err := os.Stat(filepath.Join(inbox, ".wn")); err != nil {
		t.Errorf("inbox not created before editor: %v", err)
	}
}

func TestTUIMoveDepsRefusedMessage(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	bst, _ := wn.NewFileStore(bDir)
	it, _ := bst.Get("def456")
	it.DependsOn = []string{"abc123"}
	if err := bst.Put(it); err != nil {
		t.Fatal(err)
	}
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	m = mustKey(m, "m")
	m = pressEnterUpdate(m)
	want := "item def456 has dependencies (abc123); run 'wn move --drop-deps b:def456 a' to unlink and move"
	if m.err == nil || m.err.Error() != want {
		t.Fatalf("err = %v, want %q", m.err, want)
	}
}

func TestProjectTUIMoveFromUnregisteredProject(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	reg, _ := wn.LoadRegistry()
	if err := reg.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if err := wn.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	m := projectTUIFor(t, aDir, "")
	m = selectID(t, m, "abc123")
	m = mustKey(m, "m")
	m = pressEnterUpdate(m)
	if m.err != nil {
		t.Fatal(m.err)
	}
	if !strings.HasPrefix(m.msg, "moved "+aDir+":abc123 → b:") {
		t.Errorf("msg = %q", m.msg)
	}
	bst, _ := wn.NewFileStore(mustRegRoot(t, "b"))
	var moved *wn.Item
	items, _ := bst.List()
	for _, x := range items {
		if len(x.Log) > 0 && x.Log[len(x.Log)-1].Kind == "moved" {
			moved = x
		}
	}
	if moved == nil || moved.Log[len(moved.Log)-1].Msg != "from "+aDir+" to b" {
		t.Errorf("moved = %+v", moved)
	}
}

func mustRegRoot(t *testing.T, name string) string {
	t.Helper()
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r, err := reg.AvailableRoot(name)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func setCurrentOnDisk(t *testing.T, root, id string) {
	t.Helper()
	meta, _ := wn.ReadMeta(root)
	meta.CurrentID = id
	if err := wn.WriteMeta(root, meta); err != nil {
		t.Fatal(err)
	}
}

func deliverLoad(t *testing.T, m tuiModel) tuiModel {
	t.Helper()
	mm, _ := m.Update(m.cmdLoad()())
	return mm.(tuiModel)
}

func TestGlobalTUIStarsRefreshOnLoad(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	setCurrentOnDisk(t, bDir, "def456")
	m = deliverLoad(t, m)
	var found bool
	for _, it := range m.allItems {
		if it.ID == "b:def456" {
			found = true
			if !m.isCurrent(it) {
				t.Errorf("b:def456 not current after load: %v", m.currentIDs)
			}
		}
	}
	if !found {
		t.Fatal("b:def456 not loaded")
	}
}

func TestProjectTUICurrentRefreshOnLoad(t *testing.T) {
	_, bDir := setupTwoProjects(t)
	m := projectTUIFor(t, bDir, "b")
	setCurrentOnDisk(t, bDir, "def456")
	m = deliverLoad(t, m)
	if m.currentID != "def456" {
		t.Errorf("currentID = %q", m.currentID)
	}
}

func TestStaleLoadDoesNotTouchCurrent(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	setCurrentOnDisk(t, bDir, "def456")
	stale := m.cmdLoad()()
	m.scopeGen++
	mm, _ := m.Update(stale)
	m = mm.(tuiModel)
	if m.currentIDs["b"] != "abc123" {
		t.Errorf("global currentIDs touched: %v", m.currentIDs)
	}
	p := projectTUIFor(t, bDir, "b")
	p.currentID = "abc123"
	setCurrentOnDisk(t, bDir, "def456")
	stale = p.cmdLoad()()
	p.scopeGen++
	mm, _ = p.Update(stale)
	if got := mm.(tuiModel).currentID; got != "abc123" {
		t.Errorf("project currentID touched: %q", got)
	}
}

func TestProjectWidthCountsRunes(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_ROOT", "")
	dir, _ := setupWnRoot(t)
	const name = "プロジェクト" // 6 runes, 18 bytes
	// Registered names are ASCII, but a hand-edited registry may hold others.
	reg := &wn.Registry{Projects: map[string]wn.RegistryEntry{name: {Path: dir}}}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := newGlobalTUI(multi, "", wn.Settings{}, tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeProject})
	m.loadGlobalMeta()
	if m.projectWidth != 6 {
		t.Errorf("projectWidth = %d, want 6", m.projectWidth)
	}
}
