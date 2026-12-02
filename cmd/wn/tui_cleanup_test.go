package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// breakMeta makes writing root's meta fail (read-only .wn dir and meta file).
func breakMeta(t *testing.T, root string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission semantics differ on Windows / as root")
	}
	dir := filepath.Join(root, ".wn")
	meta := filepath.Join(dir, "meta.json")
	if _, err := os.Stat(meta); err == nil {
		if err := os.Chmod(meta, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o755)
		_ = os.Chmod(meta, 0o644)
	})
}

func TestTUIAddInProjectSurfacesMetaError(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	breakMeta(t, bDir)
	m, _ = m.addInProject("b", "hello")
	if m.err == nil {
		t.Error("addInProject: m.err = nil, want meta lock failure")
	}
}

func TestTUIProjectScopeAddSurfacesMetaError(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "a")
	tmp := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(tmp, []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	breakMeta(t, aDir)
	m, _ = m.handleEditor(tuiEditorMsg{action: tuiEditorAdd, tmpFile: tmp})
	if m.err == nil {
		t.Error("project-scope add: m.err = nil, want meta lock failure")
	}
}

func TestTUIDeleteSurfacesMetaError(t *testing.T) {
	m, _, bDir := setupGlobalTUI(t)
	m = loadGlobal(t, m)
	m = selectID(t, m, "b:def456")
	breakMeta(t, bDir)
	mm, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("D")})
	if mm.err == nil {
		t.Error("D: m.err = nil, want meta lock failure")
	}
}

func TestStaleErrIgnoredAfterToggle(t *testing.T) {
	aDir, _ := setupTwoProjects(t)
	m := projectTUIFor(t, aDir, "a")
	staleGen := m.scopeGen
	m, _ = m.toggleScope()
	if m.scopeGen == staleGen {
		t.Fatal("toggle did not bump scopeGen")
	}
	mm, _ := m.Update(tuiErrMsg{err: errors.New("stale"), gen: staleGen})
	if got := mm.(tuiModel); got.err != nil {
		t.Errorf("stale error applied: %v", got.err)
	}
	mm, _ = m.Update(tuiErrMsg{err: errors.New("fresh"), gen: m.scopeGen})
	if got := mm.(tuiModel); got.err == nil {
		t.Error("current-gen error was dropped")
	}
}
