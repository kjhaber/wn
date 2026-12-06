package main

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// tuiExitArmWindow is how long the "Press Esc again to exit" prompt stays armed
// after Esc at the default view. A var so tests can shorten it.
var tuiExitArmWindow = time.Second

const tuiExitPrompt = "Press Esc again to exit"

// tuiExitArmTimeoutMsg fires tuiExitArmWindow after Esc arms the pending exit.
// seq guards against a stale timer from an earlier arm clearing a newer one.
type tuiExitArmTimeoutMsg struct {
	seq int
}

// isDefaultView reports whether Esc has nothing left to reset, so the next Esc
// should arm the double-Esc exit instead.
func (m tuiModel) isDefaultView() bool {
	return !m.filterMode &&
		m.filterText == "" &&
		m.statusFilter == tuiFilterActive &&
		m.groupMode == m.defaultGroupMode() &&
		len(m.collapsedGroups) == 0 &&
		!m.showHelp
}

// armExit shows the exit prompt and starts the timer that disarms it.
func (m tuiModel) armExit() (tuiModel, tea.Cmd) {
	m.pendingExit = true
	m.exitArmSeq++
	m.msg = tuiExitPrompt
	seq := m.exitArmSeq
	return m, tea.Tick(tuiExitArmWindow, func(time.Time) tea.Msg {
		return tuiExitArmTimeoutMsg{seq: seq}
	})
}

// handleExitArmTimeout disarms the pending exit if msg belongs to the latest arm.
func (m tuiModel) handleExitArmTimeout(msg tuiExitArmTimeoutMsg) tuiModel {
	if msg.seq != m.exitArmSeq || !m.pendingExit {
		return m
	}
	m.pendingExit = false
	if m.msg == tuiExitPrompt {
		m.msg = ""
	}
	return m
}
