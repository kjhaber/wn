package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

// shortExitWindow shrinks the double-Esc window so tests that run the
// returned tick command don't block for a full second.
func shortExitWindow(t *testing.T) {
	t.Helper()
	old := tuiExitArmWindow
	tuiExitArmWindow = time.Millisecond
	t.Cleanup(func() { tuiExitArmWindow = old })
}

func isQuitCmd(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func pressEsc(m tuiModel) (tuiModel, tea.Cmd) {
	mm, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	return mm.(tuiModel), cmd
}

func TestTUIEscAtDefaultsArmsExit(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m, cmd := pressEsc(m)
	if isQuitCmd(cmd) {
		t.Fatal("first Esc at defaults must not quit")
	}
	if !m.pendingExit {
		t.Error("first Esc at defaults should arm pending exit")
	}
	if !strings.Contains(tuiComputeFooterLayout(m).msg, "Press Esc again to exit") {
		t.Errorf("footer should prompt to press Esc again, got %+v", tuiComputeFooterLayout(m))
	}
}

func TestTUIDoubleEscQuits(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m, _ = pressEsc(m)
	_, cmd := pressEsc(m)
	if !isQuitCmd(cmd) {
		t.Error("second Esc while armed should quit")
	}
}

func TestTUIEscArmTimesOut(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m, cmd := pressEsc(m)
	if cmd == nil {
		t.Fatal("arming Esc should return a timeout command")
	}
	mm, _ := m.Update(cmd())
	m = mm.(tuiModel)
	if m.pendingExit {
		t.Error("pending exit should clear after the timeout")
	}
	if strings.Contains(tuiComputeFooterLayout(m).msg, "Press Esc again") {
		t.Error("exit prompt should disappear after the timeout")
	}
	_, cmd = pressEsc(m)
	if isQuitCmd(cmd) {
		t.Error("Esc after timeout should re-arm, not quit")
	}
}

func TestTUIStaleExitTimeoutIgnored(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m, first := pressEsc(m)
	staleMsg := first()
	// Disarm with another key, then re-arm; the first timer must not clear the new arm.
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = mm.(tuiModel)
	m, _ = pressEsc(m)
	mm, _ = m.Update(staleMsg)
	m = mm.(tuiModel)
	if !m.pendingExit {
		t.Error("stale timeout from an earlier arm should not clear a newer arm")
	}
}

func TestTUIOtherKeyDisarmsExit(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m, _ = pressEsc(m)
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = mm.(tuiModel)
	if m.pendingExit {
		t.Error("another key should disarm pending exit")
	}
	_, cmd := pressEsc(m)
	if isQuitCmd(cmd) {
		t.Error("Esc after another key should re-arm, not quit")
	}
}

func TestTUIEscFirstResetsNonDefaultView(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m.statusFilter = tuiFilterDone
	m.groupMode = tuiGroupModeTags
	m, cmd := pressEsc(m)
	if isQuitCmd(cmd) {
		t.Fatal("Esc on a non-default view must not quit")
	}
	if m.pendingExit {
		t.Error("Esc that resets the view should not arm exit")
	}
	if m.statusFilter != tuiFilterActive || m.groupMode != tuiGroupModeStatus {
		t.Errorf("Esc should reset view, got filter=%q group=%q", m.statusFilter, m.groupMode)
	}
	// Now at defaults: Esc arms, then Esc quits.
	m, _ = pressEsc(m)
	if !m.pendingExit {
		t.Error("Esc at defaults should arm exit")
	}
	_, cmd = pressEsc(m)
	if !isQuitCmd(cmd) {
		t.Error("double Esc at defaults should quit")
	}
}

func TestTUIEscWithHelpOpenClosesHelpFirst(t *testing.T) {
	shortExitWindow(t)
	m := newTUI(nil, "", wn.Settings{}, "")
	m.showHelp = true
	m, _ = pressEsc(m)
	if m.showHelp {
		t.Error("Esc should close help")
	}
	if m.pendingExit {
		t.Error("Esc closing help should not arm exit")
	}
}
