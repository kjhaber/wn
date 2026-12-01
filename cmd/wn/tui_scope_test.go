package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

func projectTUIFor(t *testing.T, root, name string) tuiModel {
	t.Helper()
	store, err := wn.NewFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	meta, _ := wn.ReadMeta(root)
	m := newTUI(store, root, wn.Settings{}, meta.CurrentID, tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeStatus})
	m.projectName = name
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	mm, _ := m.Update(tuiLoadedMsg{items: items})
	return mm.(tuiModel)
}

func pressP(m tuiModel) tuiModel {
	return mustKey(m, "p")
}

func mustKey(m tuiModel, k string) tuiModel {
	mm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	return mm
}

func selectID(t *testing.T, m tuiModel, id string) tuiModel {
	t.Helper()
	m.restoreCursor(id)
	if it := m.selected(); it == nil || it.ID != id {
		t.Fatalf("cannot select %s", id)
	}
	return m
}

func TestToggleScopeProjectToGlobal(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "a")
	m = selectID(t, m, "abc123")
	m = pressP(m)
	if !m.global {
		t.Fatalf("not global; err=%v msg=%q", m.err, m.msg)
	}
	if it := m.selected(); it == nil || it.ID != "a:abc123" {
		t.Errorf("selected = %v", it)
	}
	if m.groupMode != tuiGroupModeProject {
		t.Errorf("groupMode = %q", m.groupMode)
	}
}

func TestToggleScopeGlobalToProject(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	if err := wn.WriteMeta(bDir, wn.Meta{CurrentID: "def456"}); err != nil {
		t.Fatal(err)
	}
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	m = pressP(m)
	if m.global || m.err != nil {
		t.Fatalf("global=%v err=%v", m.global, m.err)
	}
	if !wn.SameRoot(m.root, bDir) {
		t.Errorf("root = %q", m.root)
	}
	if it := m.selected(); it == nil || it.ID != "def456" {
		t.Errorf("selected = %v", it)
	}
	if m.currentID != "def456" {
		t.Errorf("currentID = %q", m.currentID)
	}
	if m.groupMode != tuiGroupModeStatus {
		t.Errorf("groupMode = %q", m.groupMode)
	}
	if m.projectName != "b" {
		t.Errorf("projectName = %q", m.projectName)
	}
}

func TestToggleScopeGlobalToProjectKeepsTags(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m.groupMode = tuiGroupModeTags
	m = selectID(t, m, "b:def456")
	m = pressP(m)
	if m.global || m.groupMode != tuiGroupModeTags {
		t.Errorf("global=%v groupMode=%q err=%v", m.global, m.groupMode, m.err)
	}
}

func TestToggleScopeGlobalToProjectNoSelection(t *testing.T) {
	m, aDir, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m.homeRoot = aDir
	m.cursor = 0
	if m.selected() != nil {
		t.Fatal("expected header row")
	}
	got := pressP(m)
	if got.global || !wn.SameRoot(got.root, aDir) || got.projectName != "a" {
		t.Errorf("global=%v root=%q name=%q err=%v", got.global, got.root, got.projectName, got.err)
	}

	m.homeRoot = ""
	got = pressP(m)
	if !got.global {
		t.Error("scope should be unchanged")
	}
	if got.err == nil || got.err.Error() != "select an item to switch to its project" {
		t.Errorf("err = %v", got.err)
	}
}

func TestToggleScopeEmptyRegistry(t *testing.T) {
	t.Setenv("WN_CONFIG_DIR", t.TempDir())
	t.Setenv("WN_ROOT", "")
	root, _ := setupWnRoot(t)
	m := projectTUIFor(t, root, "")
	got := pressP(m)
	if got.global {
		t.Error("scope changed")
	}
	if got.msg != "no registered projects; use 'wn project add'" {
		t.Errorf("msg = %q err=%v", got.msg, got.err)
	}
}

func TestToggleScopeUnregisteredHomeHint(t *testing.T) {
	_, _ = setupTwoProjects(t)
	root, _ := setupWnRoot(t)
	m := projectTUIFor(t, root, "")
	got := pressP(m)
	if !got.global {
		t.Fatalf("not global; err=%v msg=%q", got.err, got.msg)
	}
	if got.msg != "this project is not registered; use 'wn project add' to include it" {
		t.Errorf("msg = %q", got.msg)
	}
}

func TestToggleScopeProjectToGlobalKeepsCursorWithoutProjectName(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "")
	m = selectID(t, m, "abc123")
	m = pressP(m)
	if !m.global {
		t.Fatalf("not global; err=%v", m.err)
	}
	if it := m.selected(); it == nil || it.ID != "a:abc123" {
		t.Errorf("selected = %v", it)
	}
	if m.msg != "" {
		t.Errorf("unexpected msg %q", m.msg)
	}
}

func TestLaunchSpecProjectScopeAfterToggle(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	m = pressP(m)
	if m.global || m.projectName != "b" {
		t.Fatalf("global=%v project=%q err=%v", m.global, m.projectName, m.err)
	}
	args, _ := m.launchSpec("def456")
	if len(args) != 2 || args[0] != "launch" || args[1] != "b:def456" {
		t.Errorf("args = %v", args)
	}
}

func TestLaunchSpecUnregisteredProjectUsesRootDir(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "")
	args, dir := m.launchSpec("abc123")
	if len(args) != 2 || args[1] != "abc123" {
		t.Errorf("args = %v", args)
	}
	if dir != aDir {
		t.Errorf("dir = %q, want %q", dir, aDir)
	}
}

func TestStaleLoadIgnoredAfterScopeToggle(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	stale := m.cmdLoad() // started in global scope
	m = pressP(m)
	if m.global {
		t.Fatal("still global")
	}
	before := len(m.allItems)
	mm, _ := m.Update(stale())
	m = mm.(tuiModel)
	if len(m.allItems) != before {
		t.Fatalf("items changed: %d -> %d", before, len(m.allItems))
	}
	for _, it := range m.allItems {
		if strings.Contains(it.ID, ":") {
			t.Errorf("qualified id %s leaked into project scope", it.ID)
		}
	}
}
