package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

// setupGlobalTUIWithEmpty registers a third, empty project "c" alongside a and b.
func setupGlobalTUIWithEmpty(t *testing.T) tuiModel {
	t.Helper()
	setupTwoProjects(t)
	cDir := t.TempDir()
	if err := wn.InitRoot(cDir); err != nil {
		t.Fatal(err)
	}
	runCmd(t, []string{"project", "add", cDir, "--name", "c"})
	reg, err := wn.LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		t.Fatal(err)
	}
	return newGlobalTUI(multi, "", wn.Settings{}, tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeProject})
}

func headerLabels(m tuiModel) string {
	var hs []string
	for _, r := range m.rows {
		if r.header != "" {
			hs = append(hs, r.header)
		}
	}
	return strings.Join(hs, "|")
}

func cursorToGroup(t *testing.T, m tuiModel, key string) tuiModel {
	t.Helper()
	for i, r := range m.rows {
		if r.header != "" && r.groupKey == key {
			m.cursor = i
			return m
		}
	}
	t.Fatalf("no header %q in %s", key, headerLabels(m))
	return m
}

func TestGlobalTUIEmptyProjectGetsGroup(t *testing.T) {
	m := setupGlobalTUIWithEmpty(t)
	m.defaultProject = "a"
	m = loadGlobal(t, m)
	if got := headerLabels(m); got != "▼ a (default) (1)|▼ b (2)|▼ c (0)" {
		t.Errorf("headers = %q", got)
	}
}

func TestGlobalTUIEmptyDefaultProjectListedFirst(t *testing.T) {
	m := setupGlobalTUIWithEmpty(t)
	m.defaultProject = "c"
	m = loadGlobal(t, m)
	if got := headerLabels(m); got != "▼ c (default) (0)|▼ a (1)|▼ b (2)" {
		t.Errorf("headers = %q", got)
	}
}

func TestGlobalTUIBootstrapHeaderWhenNoDefault(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	if got := headerLabels(m); got != "▼ inbox (new) (0)|▼ a (1)|▼ b (2)" {
		t.Errorf("headers = %q", got)
	}
}

func TestGlobalTUIFilteredOutProjectKeepsGroup(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a"
	m.filterText = "only in b"
	m = loadGlobal(t, m)
	if got := headerLabels(m); got != "▼ a (default) (0)|▼ b (1)" {
		t.Errorf("headers = %q", got)
	}
}

func TestGlobalTUINoEmptyGroupsInOtherModes(t *testing.T) {
	m := setupGlobalTUIWithEmpty(t)
	m.defaultProject = "a"
	m.groupMode = tuiGroupModeStatus
	m = loadGlobal(t, m)
	if strings.Contains(headerLabels(m), "c (0)") || strings.Contains(headerLabels(m), "inbox") {
		t.Errorf("headers = %q", headerLabels(m))
	}
}

func TestGlobalTUIAddTargetFromSelection(t *testing.T) {
	m := setupGlobalTUIWithEmpty(t)
	m.defaultProject = "a"
	m = loadGlobal(t, m)

	m = selectID(t, m, "b:def456")
	if got := m.addTarget(); got != "b" {
		t.Errorf("item row target = %q, want b", got)
	}
	m = cursorToGroup(t, m, "project:c")
	if got := m.addTarget(); got != "c" {
		t.Errorf("empty header target = %q, want c", got)
	}

	m.groupMode = tuiGroupModeStatus
	m.buildRows()
	m = selectID(t, m, "b:def456")
	if got := m.addTarget(); got != "b" {
		t.Errorf("status-mode item target = %q, want b", got)
	}
	m.cursor = 0 // a status header
	if got := m.addTarget(); got != "" {
		t.Errorf("status header target = %q, want none", got)
	}
}

func TestGlobalTUIAddOpensEditorForSelectedProject(t *testing.T) {
	m := setupGlobalTUIWithEmpty(t)
	m.defaultProject = "a"
	m = loadGlobal(t, m)
	m = cursorToGroup(t, m, "project:c")
	t.Setenv("EDITOR", "true")
	mm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if mm.choosing {
		t.Fatal("a on a project header opened the chooser")
	}
	if cmd == nil {
		t.Fatalf("no editor cmd; err=%v", mm.err)
	}
}

func TestGlobalTUIAddFallsBackToChooser(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a"
	m.groupMode = tuiGroupModeStatus
	m = loadGlobal(t, m)
	m.cursor = 0 // status header: no project implied
	m = mustKey(m, "a")
	if !m.choosing {
		t.Error("expected chooser on a status header")
	}
}

func TestGlobalTUIAddOnBootstrapHeaderCreatesInbox(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = cursorToGroup(t, m, "project:"+tuiBootstrapChoice)
	t.Setenv("EDITOR", "true")
	mm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if cmd == nil || mm.choosing {
		t.Fatalf("cmd=%v choosing=%v err=%v", cmd, mm.choosing, mm.err)
	}
	if mm.defaultProject != "inbox" {
		t.Errorf("defaultProject = %q, want inbox (bootstrapped before the editor)", mm.defaultProject)
	}
	if _, err := mm.multi.StoreFor("inbox"); err != nil {
		t.Errorf("inbox not registered: %v", err)
	}
}

func TestGlobalTUIShiftAOpensChooser(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a"
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	m = mustKey(m, "A")
	if !m.choosing {
		t.Fatal("A did not open the chooser")
	}
}

func TestProjectTUIShiftAAddsLikeA(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "a")
	t.Setenv("EDITOR", "true")
	mm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("A")})
	if mm.choosing || cmd == nil {
		t.Errorf("choosing=%v cmd=%v err=%v", mm.choosing, cmd, mm.err)
	}
}

func TestHelpMentionsShiftA(t *testing.T) {
	h := tuiHelpContent()
	if !strings.Contains(h, "[a]  add to selected project") || !strings.Contains(h, "[A]  add, choosing project") {
		t.Errorf("help missing add keys:\n%s", h)
	}
}

func TestGlobalTUIProjectHeaderDetailHint(t *testing.T) {
	m := setupGlobalTUIWithEmpty(t)
	m = loadGlobal(t, m)
	m.width, m.height = 120, 30
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m = mm.(tuiModel)

	m = cursorToGroup(t, m, "project:c")
	m.refreshViewport()
	if got := m.vp.View(); !strings.Contains(got, "press a to add an item to c") {
		t.Errorf("detail = %q", got)
	}
	m = cursorToGroup(t, m, "project:"+tuiBootstrapChoice)
	m.refreshViewport()
	if got := m.vp.View(); !strings.Contains(got, "press a to create the inbox project and add an item") {
		t.Errorf("detail = %q", got)
	}
}

func TestGlobalTUIAddOnBootstrapHeaderFailureSkipsEditor(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = cursorToGroup(t, m, "project:"+tuiBootstrapChoice)
	// Register a conflicting "inbox" project elsewhere after the list was built.
	reg, _ := wn.LoadRegistry()
	other, _ := setupWnRoot(t)
	if _, _, err := reg.Add("inbox", other); err != nil {
		t.Fatal(err)
	}
	if err := wn.SaveRegistry(reg); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "true")
	mm, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if cmd != nil {
		t.Error("editor command was started")
	}
	if mm.err == nil || !strings.Contains(mm.err.Error(), "a project named inbox already exists") {
		t.Errorf("err = %v", mm.err)
	}
}

func TestGlobalTUIAddTargetIgnoresProjectLikeTag(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a"
	m.groupMode = tuiGroupModeTags
	m.rows = []tuiListRow{{header: "▼ #project:b (1)", groupKey: "project:b", itemIdx: -1}}
	m.cursor = 0
	if got := m.addTarget(); got != "" {
		t.Errorf("tag header target = %q, want none", got)
	}
}
