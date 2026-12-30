package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

type tuiEditorAction int

const (
	tuiEditorAdd tuiEditorAction = iota + 1
	tuiEditorEdit
	tuiEditorRespond
)

type tuiLoadedMsg struct {
	items   []*wn.Item
	skipped []string // unavailable projects at load time (global scope)
	gen     int      // scope generation the load was started in

	// Current-item ids re-read from disk during the load (nil/false when not read).
	currentIDs  map[string]string // global scope
	currentID   string            // project scope
	currentRead bool              // project scope: currentID is valid
}
type tuiEditorMsg struct {
	action  tuiEditorAction
	tmpFile string
	id      string
	project string // global add: target project name
	err     error
}
type tuiErrMsg struct {
	err error
	gen int // scopeGen at the time the command was issued; stale errors are dropped
}

type tuiLaunchMsg struct {
	id  string
	err error
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		dw := msg.Width - tuiLeftWidth - 1
		if dw < 10 {
			dw = 10
		}
		bh := m.bodyHeight()
		if !m.vpReady {
			m.vp = viewport.New(dw, bh)
			m.vpReady = true
		} else {
			m.vp.Width = dw
			m.vp.Height = bh
		}
		m.refreshViewport()
		return m, nil

	case tuiWatchMsg:
		return m, tea.Batch(m.cmdLoad(), tuiWatchCmd(m.watchCh))

	case tuiLoadedMsg:
		if msg.gen != m.scopeGen {
			return m, nil // stale load from before a scope toggle
		}
		selectedID := ""
		if it := m.selected(); it != nil {
			selectedID = it.ID
		}
		m.allItems = msg.items
		if msg.currentIDs != nil {
			m.currentIDs = msg.currentIDs
		}
		if msg.currentRead {
			m.currentID = msg.currentID
		}
		if len(msg.skipped) > 0 {
			text := "skipped project " + strings.Join(msg.skipped, ", ") + ": missing"
			if text != m.lastSkippedMsg || m.msg == "" {
				m.msg = text
			}
			m.lastSkippedMsg = text
		} else {
			m.lastSkippedMsg = ""
		}
		m.blockedSet = wn.BlockedSet(m.allItems)
		m.applyFilter()
		m.restoreCursor(selectedID)
		m.refreshViewport()
		return m, nil

	case tuiErrMsg:
		if msg.gen != m.scopeGen {
			return m, nil // stale error from before a scope toggle
		}
		m.err = msg.err
		return m, nil

	case tuiExitArmTimeoutMsg:
		return m.handleExitArmTimeout(msg), nil

	case tuiEditorMsg:
		return m.handleEditor(msg)

	case tuiLaunchMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.msg = "launched: " + msg.id
		}
		return m, nil

	case tea.KeyMsg:
		if m.choosing {
			return m.handleChooseKey(msg)
		}
		if m.closeMode {
			return m.handleCloseKey(msg)
		}
		if m.filterMode {
			return m.handleFilterKey(msg)
		}
		return m.handleKey(msg)
	}

	if m.vpReady {
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m tuiModel) handleKey(msg tea.KeyMsg) (tuiModel, tea.Cmd) {
	wasPendingExit := m.pendingExit
	m.pendingExit = false
	m.msg = ""
	m.err = nil
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.clampCursor()
			m.refreshViewport()
		}

	case "down", "j":
		if m.cursor < len(m.rows)-1 {
			m.cursor++
			m.clampCursor()
			m.refreshViewport()
		}

	case "pgup", "pgdown":
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return m, cmd

	case "enter":
		// On a header row: expand if collapsed, no-op if already expanded.
		if len(m.rows) > 0 && m.cursor < len(m.rows) && m.rows[m.cursor].header != "" {
			key := m.rows[m.cursor].groupKey
			if m.collapsedGroups != nil && m.collapsedGroups[key] {
				delete(m.collapsedGroups, key)
				m.buildRows()
				m.clampCursor()
				m.refreshViewport()
			}
			break
		}
		it := m.selected()
		if it != nil {
			root, bare, project, err := m.metaRootFor(it.ID)
			if err == nil {
				err = wn.WithMetaLock(root, func(meta wn.Meta) (wn.Meta, error) {
					meta.CurrentID = bare
					return meta, nil
				})
			}
			if err != nil {
				m.err = err
			} else {
				m.setCurrent(project, bare)
				m.msg = "current: " + it.ID
			}
		}

	case " ":
		if len(m.rows) > 0 && m.cursor < len(m.rows) {
			row := m.rows[m.cursor]
			if row.header != "" {
				m.toggleGroupCollapse(row.groupKey)
			} else {
				m.collapseItemGroup()
			}
			m.refreshViewport()
		}

	case "g":
		selectedID := ""
		if it := m.selected(); it != nil {
			selectedID = it.ID
		}
		m.groupMode = nextGroupMode(m.groupMode, m.global)
		m.applyFilter()
		m.restoreCursor(selectedID)
		m.refreshViewport()

	case "p":
		return m.toggleScope()

	case "m":
		return m.openMoveChooser()

	case "a":
		if m.global {
			if p := m.addTarget(); p != "" {
				return m.addToProject(p)
			}
			return m.openChooser()
		}
		return m.openEditor(tuiEditorAdd, "")

	case "A":
		if m.global {
			return m.openChooser()
		}
		return m.openEditor(tuiEditorAdd, "")

	case "e":
		if it := m.selected(); it != nil {
			return m.openEditor(tuiEditorEdit, it.ID)
		}

	case "x":
		if it := m.selected(); it != nil {
			if err := wn.SetStatus(m.store, it.ID, wn.StatusDone, wn.StatusOpts{}); err != nil {
				m.err = err
			} else {
				m.msg = "done: " + it.ID
				return m, m.cmdLoad()
			}
		}

	case "-":
		if it := m.selected(); it != nil {
			if err := wn.SetStatus(m.store, it.ID, wn.StatusSuspend, wn.StatusOpts{}); err != nil {
				m.err = err
			} else {
				m.msg = "suspended: " + it.ID
				return m, m.cmdLoad()
			}
		}

	case "X":
		if it := m.selected(); it != nil {
			m.closeMode = true
			m.closeID = it.ID
			m.closeText = ""
		}

	case "u":
		if it := m.selected(); it != nil {
			if err := wn.SetStatus(m.store, it.ID, wn.StatusUndone, wn.StatusOpts{}); err != nil {
				m.err = err
			} else {
				m.msg = "undone: " + it.ID
				return m, m.cmdLoad()
			}
		}

	case "D":
		if it := m.selected(); it != nil {
			id := it.ID
			if err := m.store.Delete(id); err != nil {
				m.err = err
			} else {
				root, bare, project, err := m.metaRootFor(id)
				if err == nil {
					err = wn.WithMetaLock(root, func(meta wn.Meta) (wn.Meta, error) {
						if meta.CurrentID == bare {
							meta.CurrentID = ""
						}
						return meta, nil
					})
				}
				if err != nil {
					m.err = err
				} else {
					m.clearCurrent(project, bare)
				}
				m.msg = "deleted: " + id
				return m, m.cmdLoad()
			}
		}

	case "/":
		m.filterMode = true
		m.filterText = ""

	case "#":
		m.filterMode = true
		m.filterText = "#"

	case "f":
		switch m.statusFilter {
		case tuiFilterAll:
			m.statusFilter = tuiFilterActive
		case tuiFilterActive:
			m.statusFilter = tuiFilterReview
		case tuiFilterReview:
			m.statusFilter = tuiFilterDone
		default:
			m.statusFilter = tuiFilterAll
		}
		m.applyFilter()
		m.cursor = 0
		m.listOffset = 0
		m.refreshViewport()

	case "?":
		m.showHelp = !m.showHelp
		m.refreshViewport()

	case "esc":
		// Esc first resets the view; once nothing is left to reset it arms
		// exit, and a second Esc within tuiExitArmWindow quits.
		if wasPendingExit {
			return m, tea.Quit
		}
		atDefault := m.isDefaultView()
		m.filterMode = false
		m.filterText = ""
		m.statusFilter = tuiFilterActive
		m.groupMode = m.defaultGroupMode()
		m.collapsedGroups = nil
		m.showHelp = false
		m.applyFilter()
		m.cursor = 0
		m.listOffset = 0
		m.refreshViewport()
		if atDefault {
			return m.armExit()
		}

	case "r":
		it := m.selected()
		if it == nil || !it.PromptReady {
			m.err = fmt.Errorf("selected item is not awaiting a response")
			return m, nil
		}
		return m.openEditor(tuiEditorRespond, it.ID)

	case ">":
		if it := m.selected(); it != nil {
			return m, m.cmdLaunch(it.ID)
		}
	}
	return m, nil
}

func (m tuiModel) cmdLaunch(id string) tea.Cmd {
	return func() tea.Msg {
		exe, err := os.Executable()
		if err != nil {
			exe = "wn"
		}
		args, dir := m.launchSpec(id)
		cmd := exec.Command(exe, args...)
		cmd.Dir = dir
		err = cmd.Run()
		return tuiLaunchMsg{id: id, err: err}
	}
}

func (m tuiModel) handleFilterKey(msg tea.KeyMsg) (tuiModel, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.filterMode = false
		m.filterText = ""
		m.applyFilter()
		m.clampCursor()
		m.refreshViewport()
	case "enter":
		m.filterMode = false
		m.clampCursor()
		m.refreshViewport()
	case "backspace", "ctrl+h":
		runes := []rune(m.filterText)
		if len(runes) > 0 {
			m.filterText = string(runes[:len(runes)-1])
			m.applyFilter()
			m.cursor = 0
			m.listOffset = 0
			m.refreshViewport()
		}
	default:
		if len(msg.Runes) > 0 {
			m.filterText += string(msg.Runes)
			m.applyFilter()
			m.cursor = 0
			m.listOffset = 0
			m.refreshViewport()
		}
	}
	return m, nil
}

// handleCloseKey edits the one-line close reason opened by X. Enter closes
// m.closeID with the reason (empty is allowed); Esc cancels.
func (m tuiModel) handleCloseKey(msg tea.KeyMsg) (tuiModel, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.closeMode = false
		m.closeID = ""
		m.closeText = ""
	case "enter":
		id, reason := m.closeID, strings.TrimSpace(m.closeText)
		m.closeMode = false
		m.closeID = ""
		m.closeText = ""
		m.err = nil
		if err := wn.SetStatus(m.store, id, wn.StatusClosed, wn.StatusOpts{DoneMessage: reason}); err != nil {
			m.err = err
			return m, nil
		}
		m.msg = "closed: " + id
		return m, m.cmdLoad()
	case "backspace", "ctrl+h":
		if runes := []rune(m.closeText); len(runes) > 0 {
			m.closeText = string(runes[:len(runes)-1])
		}
	default:
		if len(msg.Runes) > 0 {
			m.closeText += string(msg.Runes)
		}
	}
	return m, nil
}

func (m tuiModel) openEditor(action tuiEditorAction, id string) (tuiModel, tea.Cmd) {
	return m.openEditorFor(action, id, "")
}

func (m tuiModel) openEditorFor(action tuiEditorAction, id, project string) (tuiModel, tea.Cmd) {
	initial := ""
	if action == tuiEditorEdit && id != "" {
		if it, err := m.store.Get(id); err == nil {
			initial = it.Description
		}
	}
	f, err := os.CreateTemp("", "wn-tui-*.txt")
	if err != nil {
		m.err = err
		return m, nil
	}
	tmpFile := f.Name()
	if initial != "" {
		_, _ = f.WriteString(initial)
	}
	_ = f.Close()

	edStr := strings.TrimSpace(os.Getenv("EDITOR"))
	if edStr == "" {
		_ = os.Remove(tmpFile)
		m.err = wn.ErrEditorUnset
		return m, nil
	}
	parts := tuiSplitArgs(edStr)
	args := append(parts[1:], tmpFile)
	cmd := exec.Command(parts[0], args...)
	return m, tea.ExecProcess(cmd, func(execErr error) tea.Msg {
		return tuiEditorMsg{action: action, tmpFile: tmpFile, id: id, project: project, err: execErr}
	})
}

func (m tuiModel) handleEditor(msg tuiEditorMsg) (tuiModel, tea.Cmd) {
	defer func() { _ = os.Remove(msg.tmpFile) }()
	if msg.err != nil {
		m.err = msg.err
		return m, nil
	}
	data, err := os.ReadFile(msg.tmpFile)
	if err != nil {
		m.err = err
		return m, nil
	}
	content := strings.TrimSuffix(string(data), "\n")
	if strings.TrimSpace(content) == "" {
		m.msg = "cancelled (empty)"
		return m, nil
	}
	switch msg.action {
	case tuiEditorAdd:
		if m.global {
			return m.addInProject(msg.project, content)
		}
		id, err := wn.GenerateID(m.store)
		if err != nil {
			m.err = err
			return m, nil
		}
		now := time.Now().UTC()
		item := &wn.Item{
			ID:          id,
			Description: content,
			Created:     now,
			Updated:     now,
			Log:         []wn.LogEntry{{At: now, Kind: "created"}},
		}
		if err := m.store.Put(item); err != nil {
			m.err = err
			return m, nil
		}
		if err := wn.WithMetaLock(m.root, func(meta wn.Meta) (wn.Meta, error) {
			meta.CurrentID = id
			return meta, nil
		}); err != nil {
			m.err = err
		} else {
			m.currentID = id
		}
		m.msg = "added: " + id
	case tuiEditorEdit:
		err := m.store.UpdateItem(msg.id, func(it *wn.Item) (*wn.Item, error) {
			it.Description = content
			it.Updated = time.Now().UTC()
			it.Log = append(it.Log, wn.LogEntry{At: it.Updated, Kind: "updated"})
			return it, nil
		})
		if err != nil {
			m.err = err
			return m, nil
		}
		m.msg = "updated: " + msg.id

	case tuiEditorRespond:
		now := time.Now().UTC()
		trimmed := strings.TrimSpace(content)
		err := m.store.UpdateItem(msg.id, func(it *wn.Item) (*wn.Item, error) {
			it.Done = true
			it.DoneStatus = wn.DoneStatusDone
			it.PromptReady = false
			it.Updated = now
			it.Log = append(it.Log, wn.LogEntry{At: now, Kind: "done", Msg: trimmed})
			if it.Notes == nil {
				it.Notes = []wn.Note{}
			}
			idx := it.NoteIndexByName(wn.NoteNameResponse)
			if idx >= 0 {
				it.Notes[idx].Body = trimmed
			} else {
				it.Notes = append(it.Notes, wn.Note{Name: wn.NoteNameResponse, Created: now, Body: trimmed})
			}
			return it, nil
		})
		if err != nil {
			m.err = err
			return m, nil
		}
		m.msg = "responded: " + msg.id
	}
	return m, m.cmdLoad()
}

// tuiSplitArgs splits an editor command string, handling simple quoting.
func tuiSplitArgs(s string) []string {
	var parts []string
	var b strings.Builder
	quote := false
	for _, r := range s {
		if r == '"' || r == '\'' {
			quote = !quote
			continue
		}
		if !quote && (r == ' ' || r == '\t') {
			if b.Len() > 0 {
				parts = append(parts, b.String())
				b.Reset()
			}
			continue
		}
		b.WriteRune(r)
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return parts
}

// tuiLaunchArgs returns the CLI arguments used to launch an item (id may be qualified).
func tuiLaunchArgs(id string) []string { return []string{"launch", id} }

// launchSpec returns the launch arguments and working directory for an item.
// In project scope the subprocess must resolve the right project regardless of
// the TUI process cwd: registered projects get a qualified id, others run in m.root.
func (m tuiModel) launchSpec(id string) (args []string, dir string) {
	if m.global {
		return tuiLaunchArgs(id), ""
	}
	if m.projectName != "" {
		return tuiLaunchArgs(wn.QualifyID(m.projectName, id)), ""
	}
	return tuiLaunchArgs(id), m.root
}

// metaRootFor returns the root whose meta owns the item, the bare id, and the
// project name (empty in project scope).
func (m tuiModel) metaRootFor(id string) (root, bareID, project string, err error) {
	if m.multi == nil {
		return m.root, id, "", nil
	}
	root, project, bareID, err = m.multi.RootFor(id)
	return root, bareID, project, err
}

func (m *tuiModel) setCurrent(project, bare string) {
	if m.multi == nil {
		m.currentID = bare
		return
	}
	if m.currentIDs == nil {
		m.currentIDs = map[string]string{}
	}
	m.currentIDs[project] = bare
}

func (m *tuiModel) clearCurrent(project, bare string) {
	if m.multi == nil {
		if m.currentID == bare {
			m.currentID = ""
		}
		return
	}
	if m.currentIDs[project] == bare {
		delete(m.currentIDs, project)
	}
}

// openChooser opens the add-project chooser in global scope.
func (m tuiModel) openChooser() (tuiModel, tea.Cmd) {
	projects := m.addProjects()
	if len(projects) == 0 {
		m.msg = "no registered projects; use 'wn project add'"
		return m, nil
	}
	m.chooseChoices = projects
	m.chooseAction = tuiChooseAdd
	m.chooseIdx = m.defaultChooseIdx(projects)
	m.choosing = true
	return m, nil
}

func (m tuiModel) defaultChooseIdx(projects []string) int {
	for _, want := range []string{m.lastAddProject, m.defaultProject} {
		if want == "" {
			continue
		}
		if i := slices.Index(projects, want); i >= 0 {
			return i
		}
	}
	if m.defaultProject == "" && len(projects) > 0 && projects[0] == tuiBootstrapChoice {
		return 0
	}
	if m.homeRoot != "" {
		if reg, err := wn.LoadRegistry(); err == nil {
			for _, ps := range reg.List() {
				if wn.SameRoot(ps.Path, m.homeRoot) {
					if i := slices.Index(projects, ps.Name); i >= 0 {
						return i
					}
				}
			}
		}
	}
	return 0
}

// openMoveChooser opens the move-to-project chooser for the selected item.
func (m tuiModel) openMoveChooser() (tuiModel, tea.Cmd) {
	it := m.selected()
	if it == nil {
		return m, nil
	}
	srcRoot, _, _, err := m.moveSource(it)
	if err != nil {
		m.err = err
		return m, nil
	}
	reg, err := wn.LoadRegistry()
	if err != nil {
		m.err = err
		return m, nil
	}
	var names []string
	for _, ps := range reg.List() {
		if ps.Status == "ok" && !wn.SameRoot(ps.Path, srcRoot) {
			names = append(names, ps.Name)
		}
	}
	if len(names) == 0 {
		m.msg = "no other projects to move to"
		return m, nil
	}
	less := wn.ProjectLess(m.defaultProject)
	sort.Slice(names, func(i, j int) bool { return less(names[i], names[j]) })
	m.chooseChoices = names
	m.chooseAction = tuiChooseMove
	m.chooseMoveID = it.ID
	m.chooseIdx = 0
	m.choosing = true
	return m, nil
}

// moveSource returns the root, project name and bare id of the item to move.
func (m tuiModel) moveSource(it *wn.Item) (root, project, bare string, err error) {
	if m.multi == nil {
		return m.root, m.projectName, it.ID, nil
	}
	root, project, bare, err = m.multi.RootFor(it.ID)
	return root, project, bare, err
}

func (m tuiModel) handleChooseKey(msg tea.KeyMsg) (tuiModel, tea.Cmd) {
	n := len(m.chooseChoices)
	switch msg.String() {
	case "right", "l":
		if n > 0 {
			m.chooseIdx = (m.chooseIdx + 1) % n
		}
	case "left", "h":
		if n > 0 {
			m.chooseIdx = (m.chooseIdx + n - 1) % n
		}
	case "esc", "ctrl+c":
		m.choosing = false
		m.msg = "cancelled"
	case "enter":
		m.choosing = false
		if m.chooseIdx < 0 || m.chooseIdx >= n {
			return m, nil
		}
		choice := m.chooseChoices[m.chooseIdx]
		if m.chooseAction == tuiChooseMove {
			return m.doMove(choice)
		}
		return m.addToProject(choice)
	}
	return m, nil
}

// bootstrapInbox resolves (creating if needed) the default project, refreshing the
// model's stores. It returns the project name.
func (m *tuiModel) bootstrapInbox() (string, error) {
	dp, err := wn.ResolveDefaultProject()
	if err != nil {
		return "", err
	}
	reg, err := wn.LoadRegistry()
	if err != nil {
		return "", err
	}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		return "", err
	}
	m.multi, m.store = multi, multi
	m.defaultProject = dp.Name
	m.loadGlobalMeta()
	return dp.Name, nil
}

// doMove moves the item chosen in openMoveChooser into the named project.
func (m tuiModel) doMove(dstName string) (tuiModel, tea.Cmd) {
	var src *wn.Item
	for _, it := range m.allItems {
		if it.ID == m.chooseMoveID {
			src = it
			break
		}
	}
	if src == nil {
		m.err = fmt.Errorf("item %s not found", m.chooseMoveID)
		return m, nil
	}
	srcRoot, srcName, bare, err := m.moveSource(src)
	if err != nil {
		m.err = err
		return m, nil
	}
	if srcName == "" {
		srcName = srcRoot
	}
	reg, err := wn.LoadRegistry()
	if err != nil {
		m.err = err
		return m, nil
	}
	dstRoot, err := reg.AvailableRoot(dstName)
	if err != nil {
		m.err = err
		return m, nil
	}
	res, err := wn.MoveItem(wn.MoveEndpoint{Root: srcRoot, Name: srcName}, wn.MoveEndpoint{Root: dstRoot, Name: dstName}, bare, wn.MoveOptions{})
	if errors.Is(err, wn.ErrMoveHasDeps) {
		ids := strings.Join(wn.MoveLinkedIDs(err), ", ")
		m.err = fmt.Errorf("item %s has dependencies (%s); run 'wn move --drop-deps %s %s' to unlink and move", bare, ids, wn.QualifyID(srcName, bare), dstName)
		return m, nil
	}
	if err != nil {
		m.err = err
		return m, nil
	}
	newQualified := wn.QualifyID(dstName, res.NewID)
	if m.global {
		m.loadGlobalMeta()
	} else if meta, err := wn.ReadMeta(m.root); err == nil {
		m.currentID = meta.CurrentID
	}
	if err := m.reloadItems(); err != nil {
		m.err = err
		return m, nil
	}
	if m.global {
		m.restoreCursor(newQualified)
	}
	m.refreshViewport()
	m.msg = fmt.Sprintf("moved %s → %s", wn.QualifyID(srcName, bare), newQualified)
	return m, nil
}

// addInProject creates a new item in the named project (global scope) and makes it that project's current.
func (m tuiModel) addInProject(project, content string) (tuiModel, tea.Cmd) {
	if project == tuiBootstrapChoice {
		name, err := m.bootstrapInbox()
		if err != nil {
			m.err = err
			return m, nil
		}
		project = name
	}
	st, err := m.multi.StoreFor(project)
	if err != nil {
		m.err = err
		return m, nil
	}
	id, err := wn.GenerateID(st)
	if err != nil {
		m.err = err
		return m, nil
	}
	now := time.Now().UTC()
	item := &wn.Item{
		ID:          id,
		Description: content,
		Created:     now,
		Updated:     now,
		Log:         []wn.LogEntry{{At: now, Kind: "created"}},
	}
	if err := st.Put(item); err != nil {
		m.err = err
		return m, nil
	}
	if err := wn.WithMetaLock(st.Root(), func(meta wn.Meta) (wn.Meta, error) {
		meta.CurrentID = id
		return meta, nil
	}); err != nil {
		m.err = err
	} else {
		m.setCurrent(project, id)
	}
	m.lastAddProject = project
	m.msg = "added: " + wn.QualifyID(project, id)
	return m, m.cmdLoad()
}

// addProjects lists the projects a global-scope add can target, in display order:
// the default project first, then by name. While no default project is set and no
// project is named inbox, tuiBootstrapChoice leads the list.
func (m tuiModel) addProjects() []string {
	if m.multi == nil {
		return nil
	}
	projects := append([]string(nil), m.multi.Projects()...)
	sort.Slice(projects, func(i, j int) bool { return wn.ProjectLess(m.defaultProject)(projects[i], projects[j]) })
	if m.defaultProject == "" && !slices.Contains(projects, "inbox") {
		projects = append([]string{tuiBootstrapChoice}, projects...)
	}
	return projects
}

// addTarget returns the project the selected row implies for a new item: the
// selected item's project, or the project of a selected project-group header.
// It returns "" when the selection implies no project (a status or tag header,
// or an empty list).
func (m tuiModel) addTarget() string {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return ""
	}
	row := m.rows[m.cursor]
	if row.itemIdx >= 0 {
		return wn.ItemProject(m.items[row.itemIdx])
	}
	if m.groupMode != tuiGroupModeProject || row.header == "" {
		return ""
	}
	if p, ok := strings.CutPrefix(row.groupKey, tuiProjectGroupPrefix); ok {
		return p
	}
	return ""
}

// addToProject opens the editor for a new item in the named project. For
// tuiBootstrapChoice it creates the inbox first, so a failure cannot lose typed text.
func (m tuiModel) addToProject(project string) (tuiModel, tea.Cmd) {
	if project == tuiBootstrapChoice {
		name, err := m.bootstrapInbox()
		if err != nil {
			m.err = err
			return m, nil
		}
		project = name
	}
	return m.openEditorFor(tuiEditorAdd, "", project)
}
