package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

func keyType(m tuiModel, t tea.KeyType) tuiModel {
	mm, _ := m.handleChooseKey(tea.KeyMsg{Type: t})
	return mm
}

func TestGlobalTUIAddOpensChooser(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a" // a set default suppresses the inbox bootstrap choice
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	if !m.choosing {
		t.Fatal("expected choosing")
	}
	fl := tuiComputeFooterLayout(m)
	if fl.kind != "choose" {
		t.Fatalf("kind = %q", fl.kind)
	}
	if fl.msg != "add to: a  (←/→ choose, enter confirm, esc cancel)" {
		t.Errorf("text = %q", fl.msg)
	}
	if fl.chosen != "a" {
		t.Errorf("chosen = %q", fl.chosen)
	}
}

func TestGlobalTUIAddChooserDefaultsToHome(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m.homeRoot = bDir
	m.defaultProject = "zzz" // unavailable default: falls back to the home project
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	if !m.choosing || tuiComputeFooterLayout(m).chosen != "b" {
		t.Errorf("chosen = %q", tuiComputeFooterLayout(m).chosen)
	}
}

func TestGlobalTUIChooserCycles(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a"
	m = loadGlobal(t, m)
	m = mustKey(m, "A")
	m = mustKey2(m, "right")
	if got := tuiComputeFooterLayout(m).chosen; got != "b" {
		t.Fatalf("after right = %q", got)
	}
	m = mustKey2(m, "l")
	if got := tuiComputeFooterLayout(m).chosen; got != "a" {
		t.Fatalf("wrap = %q", got)
	}
	m = mustKey2(m, "left")
	if got := tuiComputeFooterLayout(m).chosen; got != "b" {
		t.Fatalf("left wrap = %q", got)
	}
	m = mustKey2(m, "h")
	if got := tuiComputeFooterLayout(m).chosen; got != "a" {
		t.Fatalf("h = %q", got)
	}
	m = keyType(m, tea.KeyEsc)
	if m.choosing || m.msg != "cancelled" {
		t.Errorf("choosing=%v msg=%q", m.choosing, m.msg)
	}
}

func mustKey2(m tuiModel, k string) tuiModel {
	var msg tea.KeyMsg
	switch k {
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	mm, _ := m.Update(msg)
	return mm.(tuiModel)
}

func addToB(t *testing.T, m tuiModel, bDir string) (tuiModel, string) {
	t.Helper()
	m = mustKey(m, "A")
	if !m.choosing {
		t.Fatal("A did not open the chooser")
	}
	for range len(m.chooseChoices) {
		if tuiComputeFooterLayout(m).chosen == "b" {
			break
		}
		m = mustKey2(m, "right")
	}
	if got := tuiComputeFooterLayout(m).chosen; got != "b" {
		t.Fatalf("chooser never reached b; at %q", got)
	}
	t.Setenv("EDITOR", "true")
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = mm.(tuiModel)
	if cmd == nil || m.choosing {
		t.Fatalf("enter: cmd=%v choosing=%v err=%v", cmd, m.choosing, m.err)
	}
	tmp := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(tmp, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ = m.handleEditor(tuiEditorMsg{action: tuiEditorAdd, project: "b", tmpFile: tmp})
	bStore, _ := wn.NewFileStore(bDir)
	items, _ := bStore.List()
	for _, it := range items {
		if it.Description == "hello" {
			return m, it.ID
		}
	}
	t.Fatalf("no new item in b; err=%v msg=%q", m.err, m.msg)
	return m, ""
}

func TestGlobalTUIAddCreatesInChosenProject(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m, id := addToB(t, m, bDir)
	if !regexp.MustCompile(`^[0-9a-f]{6}$`).MatchString(id) {
		t.Errorf("id = %q", id)
	}
	meta, _ := wn.ReadMeta(bDir)
	if meta.CurrentID != id {
		t.Errorf("meta current = %q", meta.CurrentID)
	}
	if m.currentIDs["b"] != id {
		t.Errorf("currentIDs = %v", m.currentIDs)
	}
	if m.lastAddProject != "b" {
		t.Errorf("lastAddProject = %q", m.lastAddProject)
	}
	if m.msg != "added: b:"+id {
		t.Errorf("msg = %q", m.msg)
	}
}

func TestGlobalTUIAddDefaultsToLastProject(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m, _ = addToB(t, m, bDir)
	m = mustKey(m, "A")
	if got := tuiComputeFooterLayout(m).chosen; got != "b" {
		t.Errorf("chosen = %q", got)
	}
}

func TestGlobalTUIAddNoProjects(t *testing.T) {
	m, _, _ := setupGlobalTUI(t)
	m.defaultProject = "a"
	m.multi, _ = wn.NewMultiStore(&wn.Registry{}, nil)
	m = mustKey(m, "A")
	if m.choosing || m.msg != "no registered projects; use 'wn project add'" {
		t.Errorf("choosing=%v msg=%q", m.choosing, m.msg)
	}
}

func TestProjectTUIAddUnchanged(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "a")
	t.Setenv("EDITOR", "true")
	m = mustKey(m, "a")
	if m.choosing {
		t.Error("choosing in project scope")
	}
}
