package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

// newCloseTestTUI returns a TUI model over a temp store holding one undone item,
// with the cursor on that item's row.
func newCloseTestTUI(t *testing.T) (tuiModel, wn.Store, *wn.Item) {
	t.Helper()
	root := t.TempDir()
	if err := wn.InitRoot(root); err != nil {
		t.Fatalf("InitRoot: %v", err)
	}
	store, err := wn.NewFileStore(root)
	if err != nil {
		t.Fatalf("NewFileStore: %v", err)
	}
	now := time.Now().UTC()
	item := &wn.Item{
		ID: "close001", Description: "maybe not",
		Created: now, Updated: now,
		Log: []wn.LogEntry{{At: now, Kind: "created"}},
	}
	if err := store.Put(item); err != nil {
		t.Fatalf("Put: %v", err)
	}
	m := tuiModel{
		store:    store,
		root:     root,
		width:    80,
		height:   24,
		allItems: []*wn.Item{item},
		items:    []*wn.Item{item},
	}
	m.buildRows()
	m.cursor = 1 // rows: [header(Undone), item]
	return m, store, item
}

func tuiKey(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// sendKeys feeds keys through Update so routing between modes is exercised.
func sendKeys(t *testing.T, m tuiModel, keys ...string) tuiModel {
	t.Helper()
	for _, k := range keys {
		next, _ := m.Update(tuiKey(k))
		m = next.(tuiModel)
	}
	return m
}

func typeText(t *testing.T, m tuiModel, text string) tuiModel {
	t.Helper()
	for _, r := range text {
		m = sendKeys(t, m, string(r))
	}
	return m
}

func getStoreItem(t *testing.T, store wn.Store, id string) *wn.Item {
	t.Helper()
	it, err := store.Get(id)
	if err != nil {
		t.Fatalf("Get(%s): %v", id, err)
	}
	return it
}

func TestHandleKey_X_EntersCloseModeWithoutClosing(t *testing.T) {
	m, store, item := newCloseTestTUI(t)
	m = sendKeys(t, m, "X")
	if !m.closeMode {
		t.Fatal("X should enter close mode")
	}
	if m.closeID != item.ID {
		t.Errorf("closeID = %q, want %q", m.closeID, item.ID)
	}
	if getStoreItem(t, store, item.ID).Done {
		t.Error("item should not be closed until Enter")
	}
}

func TestCloseMode_EnterClosesWithReason(t *testing.T) {
	m, store, item := newCloseTestTUI(t)
	m = sendKeys(t, m, "X")
	// "q" and "x" must be typed as text, not treated as quit/done.
	m = typeText(t, m, "wont do quickly")
	m = sendKeys(t, m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	if m.closeText != "wont do" {
		t.Fatalf("closeText = %q, want %q", m.closeText, "wont do")
	}
	m = sendKeys(t, m, "enter")
	if m.closeMode {
		t.Error("Enter should leave close mode")
	}
	if m.err != nil {
		t.Fatalf("unexpected error: %v", m.err)
	}
	got := getStoreItem(t, store, item.ID)
	if !got.Done || got.DoneStatus != wn.DoneStatusClosed {
		t.Fatalf("item Done=%v DoneStatus=%q, want closed", got.Done, got.DoneStatus)
	}
	last := got.Log[len(got.Log)-1]
	if last.Kind != "closed" || last.Msg != "wont do" {
		t.Errorf("last log = %+v, want kind closed msg %q", last, "wont do")
	}
	if !strings.Contains(m.msg, "closed") || !strings.Contains(m.msg, item.ID) {
		t.Errorf("msg = %q, want closed confirmation with id", m.msg)
	}
}

func TestCloseMode_EnterWithEmptyReasonCloses(t *testing.T) {
	m, store, item := newCloseTestTUI(t)
	sendKeys(t, m, "X", "enter")
	got := getStoreItem(t, store, item.ID)
	if !got.Done || got.DoneStatus != wn.DoneStatusClosed {
		t.Fatalf("item Done=%v DoneStatus=%q, want closed", got.Done, got.DoneStatus)
	}
	if last := got.Log[len(got.Log)-1]; last.Kind != "closed" || last.Msg != "" {
		t.Errorf("last log = %+v, want kind closed with empty msg", last)
	}
}

func TestCloseMode_EscCancels(t *testing.T) {
	m, store, item := newCloseTestTUI(t)
	m = sendKeys(t, m, "X")
	m = typeText(t, m, "nah")
	m = sendKeys(t, m, "esc")
	if m.closeMode || m.closeText != "" {
		t.Errorf("Esc should leave close mode and clear text; closeMode=%v text=%q", m.closeMode, m.closeText)
	}
	if getStoreItem(t, store, item.ID).Done {
		t.Error("Esc should not close the item")
	}
}

func TestHandleKey_X_OnHeaderRowDoesNothing(t *testing.T) {
	m, _, _ := newCloseTestTUI(t)
	m.cursor = 0 // header row
	m = sendKeys(t, m, "X")
	if m.closeMode {
		t.Error("X on a header row should not enter close mode")
	}
}

func TestTUIComputeFooterLayout_CloseMode(t *testing.T) {
	m, _, item := newCloseTestTUI(t)
	m = sendKeys(t, m, "X")
	m = typeText(t, m, "dup")
	fl := tuiComputeFooterLayout(m)
	if fl.kind != "close" {
		t.Fatalf("footer kind = %q, want close", fl.kind)
	}
	out := tuiRenderFooter(fl)
	for _, want := range []string{item.ID, "dup", "Esc"} {
		if !strings.Contains(out, want) {
			t.Errorf("close footer %q missing %q", out, want)
		}
	}
}

func TestTUIRenderItemRow_ClosedIndicator(t *testing.T) {
	m := tuiModel{}
	closed := &wn.Item{ID: "c1", Description: "closed one", Done: true, DoneStatus: wn.DoneStatusClosed}
	done := &wn.Item{ID: "d1", Description: "done one", Done: true, DoneStatus: wn.DoneStatusDone}
	now := time.Now().UTC()
	if row := tuiRenderItemRow(m, closed, false, now); !strings.Contains(row, "✗") {
		t.Errorf("closed row should show ✗: %q", row)
	}
	if row := tuiRenderItemRow(m, done, false, now); !strings.Contains(row, "✓") || strings.Contains(row, "✗") {
		t.Errorf("done row should show ✓ only: %q", row)
	}
}

func TestTUIHelpContent_ContainsClose(t *testing.T) {
	if !strings.Contains(tuiHelpContent(), "[X]") {
		t.Error("help content missing [X] close shortcut")
	}
}
