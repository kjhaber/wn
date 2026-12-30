package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/kjhaber/wn/internal/wn"
	"github.com/spf13/cobra"
)

const tuiLeftWidth = 40

var (
	styleCursor       = lipgloss.NewStyle().Background(lipgloss.Color("99")).Foreground(lipgloss.Color("230")).Bold(true)
	styleDone         = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleInProgress   = lipgloss.NewStyle().Foreground(lipgloss.Color("226"))
	styleDivider      = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	styleHeader       = lipgloss.NewStyle().Bold(true)
	styleKey          = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("33"))
	styleFooter       = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	styleErrMsg       = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleTag          = lipgloss.NewStyle().Foreground(lipgloss.Color("32"))
	styleCurrent      = lipgloss.NewStyle().Foreground(lipgloss.Color("220")).Bold(true) // gold star
	styleFilterActive = lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Bold(true)  // green badge
	styleFilterReview = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)  // blue badge
	styleFilterDone   = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Bold(true) // gray badge
	styleGroupHeader  = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Bold(true) // group section header
	styleGroupBadge   = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Bold(true) // group mode badge
)

// statusFilter values
const (
	tuiFilterAll    = ""
	tuiFilterActive = "active"
	tuiFilterReview = "review"
	tuiFilterDone   = "done"
)

// tuiGroup constants define the display priority order (lower = shown first).
const (
	tuiGroupPrompt  = 0 // PromptReady — needs human response
	tuiGroupReview  = 1 // ReviewReady — needs human review
	tuiGroupClaimed = 2 // In progress / claimed
	tuiGroupUndone  = 3 // Undone (available or blocked)
	tuiGroupDone    = 4 // Done / suspended / closed
)

// tuiGroupMode constants control how the list pane groups items.
const (
	tuiGroupModeStatus = "status" // group by item status (default)
	tuiGroupModeTags   = "tags"   // group by primary tag
	tuiGroupModeNone   = "none"   // flat list, no group headers
)

// tuiGroupModeProject groups by owning project; only available in global scope.
const tuiGroupModeProject = "project"

// tuiListRow is one rendered row in the list pane: either a group header or an item.
type tuiListRow struct {
	header   string // non-empty → group header row (item is nil)
	groupKey string // collapse/expand key; set for header rows
	itemIdx  int    // index into m.items; -1 for header rows
}

// tuiState holds TUI display state that is persisted across sessions.
type tuiState struct {
	StatusFilter    string   `json:"statusFilter"`
	GroupMode       string   `json:"groupMode"`
	CollapsedGroups []string `json:"collapsedGroups"`
}

const tuiStateFile = "tui-state.json"

// tuiStatePath returns where TUI state is persisted: <ConfigDir>/tui-state.json
// for global scope (root == ""), otherwise <root>/.wn/tui-state.json.
func tuiStatePath(root string) (string, error) {
	if root == "" {
		dir, err := wn.ConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, tuiStateFile), nil
	}
	return filepath.Join(root, ".wn", tuiStateFile), nil
}

// loadTUIState reads saved TUI state (see tuiStatePath). Returns defaults if
// the file is missing or invalid. In project scope a saved "project" group mode
// is normalized to "status".
func loadTUIState(root string, global bool) tuiState {
	defMode := tuiGroupModeStatus
	if global {
		defMode = tuiGroupModeProject
	}
	def := tuiState{StatusFilter: tuiFilterActive, GroupMode: defMode}
	path, err := tuiStatePath(root)
	if err != nil {
		return def
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return def
	}
	var s tuiState
	if err := json.Unmarshal(data, &s); err != nil {
		return def
	}
	if s.StatusFilter == "" {
		s.StatusFilter = tuiFilterActive
	}
	if s.GroupMode == "" || (!global && s.GroupMode == tuiGroupModeProject) {
		s.GroupMode = defMode
	}
	return s
}

// saveTUIState writes the current TUI state (see tuiStatePath).
func saveTUIState(root string, m tuiModel) {
	collapsed := make([]string, 0, len(m.collapsedGroups))
	for k := range m.collapsedGroups {
		collapsed = append(collapsed, k)
	}
	sort.Strings(collapsed)
	s := tuiState{
		StatusFilter:    m.statusFilter,
		GroupMode:       m.groupMode,
		CollapsedGroups: collapsed,
	}
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	path, err := tuiStatePath(root)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, data, 0o644)
}

// nextGroupMode returns the group mode after cur in the `g` cycle.
func nextGroupMode(cur string, global bool) string {
	switch cur {
	case tuiGroupModeProject:
		return tuiGroupModeStatus
	case "", tuiGroupModeStatus:
		return tuiGroupModeTags
	case tuiGroupModeTags:
		return tuiGroupModeNone
	default:
		if global {
			return tuiGroupModeProject
		}
		return tuiGroupModeStatus
	}
}

// defaultGroupMode is the scope's default group mode.
func (m tuiModel) defaultGroupMode() string {
	if m.global {
		return tuiGroupModeProject
	}
	return tuiGroupModeStatus
}

// isCurrent reports whether it is the active work item of its project.
func (m tuiModel) isCurrent(it *wn.Item) bool {
	if !m.global {
		return it.ID == m.currentID
	}
	_, bare, _ := wn.SplitQualifiedID(it.ID)
	return bare != "" && m.currentIDs[wn.ItemProject(it)] == bare
}

type tuiModel struct {
	store    wn.Store
	root     string
	settings wn.Settings

	defaultProject string // user default_project; listed first in project grouping

	allItems   []*wn.Item
	blockedSet map[string]bool
	items      []*wn.Item
	rows       []tuiListRow // flat list of group headers + item rows for rendering
	cursor     int
	listOffset int
	currentID  string // ID of the active work item (from meta)

	vp      viewport.Model
	vpReady bool

	filterMode   bool
	filterText   string
	statusFilter string // tuiFilterAll / tuiFilterActive / tuiFilterReview / tuiFilterDone

	// Close-with-reason prompt (X): closeID is the item being closed, captured
	// when the prompt opens so a reload cannot change the target.
	closeMode bool
	closeID   string
	closeText string

	groupMode       string          // tuiGroupModeStatus / tuiGroupModeTags / tuiGroupModeNone
	collapsedGroups map[string]bool // group keys that are currently collapsed

	width  int
	height int

	showHelp bool

	global       bool              // global scope: store is a MultiStore over registered projects
	multi        *wn.MultiStore    // non-nil in global scope
	homeRoot     string            // project containing cwd (may be "" in global scope)
	projectName  string            // registry name of root in project scope, or ""
	currentIDs   map[string]string // per-project current (bare) ids in global scope
	projectWidth int               // widest project name, for row prefixes

	scopeGen       int    // incremented on scope toggle; stale loads are ignored
	lastSkippedMsg string // last skipped-project message shown

	choosing       bool // footer project chooser is open (add or move)
	chooseIdx      int  // index into chooseChoices while choosing
	chooseChoices  []string
	chooseAction   tuiChooseAction
	chooseMoveID   string // item id (as shown in the list) being moved
	lastAddProject string // project last added to via the chooser

	watchCh <-chan struct{} // non-nil when fsnotify watcher is active; nil falls back to polling

	pendingExit bool // Esc pressed at the default view; another Esc within tuiExitArmWindow quits
	exitArmSeq  int  // incremented per arm; matches tuiExitArmTimeoutMsg.seq

	msg string
	err error
}

func newTUI(store wn.Store, root string, settings wn.Settings, currentID string, stateArgs ...tuiState) tuiModel {
	groupMode := tuiGroupModeStatus
	statusFilter := tuiFilterActive
	var collapsedGroups map[string]bool
	if len(stateArgs) > 0 {
		state := stateArgs[0]
		if state.GroupMode != "" {
			groupMode = state.GroupMode
		}
		if state.StatusFilter != "" {
			statusFilter = state.StatusFilter
		}
		if len(state.CollapsedGroups) > 0 {
			collapsedGroups = make(map[string]bool)
			for _, k := range state.CollapsedGroups {
				collapsedGroups[k] = true
			}
		}
	}
	defaultProject := ""
	if s, err := wn.ReadSettings(); err == nil {
		defaultProject = s.DefaultProject
	}
	return tuiModel{
		store:           store,
		defaultProject:  defaultProject,
		root:            root,
		settings:        settings,
		currentID:       currentID,
		statusFilter:    statusFilter,
		groupMode:       groupMode,
		collapsedGroups: collapsedGroups,
	}
}

// tuiChooseAction says what the footer chooser will do on confirm.
type tuiChooseAction int

const (
	tuiChooseAdd tuiChooseAction = iota
	tuiChooseMove
)

// tuiBootstrapChoice is the add-chooser label that creates the inbox project.
const tuiBootstrapChoice = "inbox (new)"

// newGlobalTUI builds a model over all registered projects. The group mode
// defaults to "project".
func newGlobalTUI(multi *wn.MultiStore, homeRoot string, settings wn.Settings, state tuiState) tuiModel {
	m := newTUI(multi, "", settings, "", state)
	if state.GroupMode == "" {
		m.groupMode = tuiGroupModeProject
	}
	m.global = true
	m.multi = multi
	m.homeRoot = homeRoot
	m.loadGlobalMeta()
	return m
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(m.cmdLoad(), tuiWatchCmd(m.watchCh))
}

func (m tuiModel) cmdLoad() tea.Cmd {
	gen := m.scopeGen
	return func() tea.Msg {
		items, err := m.store.List()
		if err != nil {
			return tuiErrMsg{err: err, gen: gen}
		}
		var skipped []string
		if m.multi != nil {
			skipped = m.multi.Skipped()
		}
		spec := wn.SortSpecFromSettings(m.settings)
		msg := tuiLoadedMsg{items: wn.ApplySort(items, spec), skipped: skipped, gen: gen}
		switch {
		case m.global && m.multi != nil:
			msg.currentIDs = readCurrentIDs(m.multi)
		case !m.global && m.root != "":
			if meta, err := wn.ReadMeta(m.root); err == nil {
				msg.currentID, msg.currentRead = meta.CurrentID, true
			}
		}
		return msg
	}
}

// tuiFilteredSortedItems returns items matching status/text filters, sorted for the given group mode.
func tuiFilteredSortedItems(allItems []*wn.Item, blockedSet map[string]bool, filterText, statusFilter, groupMode string, now time.Time, defaultProject string) []*wn.Item {
	var out []*wn.Item

	tagOnly := strings.HasPrefix(filterText, "#")
	search := strings.ToLower(strings.TrimPrefix(filterText, "#"))

	for _, it := range allItems {
		switch statusFilter {
		case tuiFilterActive:
			if it.Done {
				continue
			}
		case tuiFilterReview:
			if !it.ReviewReady {
				continue
			}
		case tuiFilterDone:
			if !it.Done {
				continue
			}
		}

		if search != "" {
			if tagOnly {
				matched := false
				for _, t := range it.Tags {
					if strings.Contains(strings.ToLower(t), search) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			} else {
				matchDesc := strings.Contains(strings.ToLower(it.Description), search)
				matchTag := false
				for _, t := range it.Tags {
					if strings.Contains(strings.ToLower(t), search) {
						matchTag = true
						break
					}
				}
				if !matchDesc && !matchTag {
					continue
				}
			}
		}
		out = append(out, it)
	}

	mode := groupMode
	if mode == "" {
		mode = tuiGroupModeStatus
	}
	switch mode {
	case tuiGroupModeProject:
		less := wn.ProjectLess(defaultProject)
		sort.SliceStable(out, func(i, j int) bool {
			return less(wn.ItemProject(out[i]), wn.ItemProject(out[j]))
		})
	case tuiGroupModeStatus:
		sort.SliceStable(out, func(i, j int) bool {
			gi := tuiGroupKey(out[i], blockedSet[out[i].ID], now)
			gj := tuiGroupKey(out[j], blockedSet[out[j].ID], now)
			return gi < gj
		})
	case tuiGroupModeTags:
		sort.SliceStable(out, func(i, j int) bool {
			ti, tj := "", ""
			if len(out[i].Tags) > 0 {
				ti = out[i].Tags[0]
			}
			if len(out[j].Tags) > 0 {
				tj = out[j].Tags[0]
			}
			return ti < tj
		})
	}
	return out
}

func (m *tuiModel) applyFilter() {
	now := time.Now().UTC()
	m.items = tuiFilteredSortedItems(m.allItems, m.blockedSet, m.filterText, m.statusFilter, m.groupMode, now, m.defaultProject)
	m.buildRows()
}

// tuiGroupKey returns the display-priority group for an item (lower = shown first).
func tuiGroupKey(it *wn.Item, blocked bool, now time.Time) int {
	if it.Done {
		return tuiGroupDone
	}
	if it.PromptReady {
		return tuiGroupPrompt
	}
	if it.ReviewReady {
		return tuiGroupReview
	}
	if wn.IsInProgress(it, now) {
		return tuiGroupClaimed
	}
	return tuiGroupUndone // includes blocked items
}

// tuiGroupLabel returns the display label for a group.
func tuiGroupLabel(g int) string {
	switch g {
	case tuiGroupPrompt:
		return "Needs Response"
	case tuiGroupReview:
		return "Review Ready"
	case tuiGroupClaimed:
		return "In Progress"
	case tuiGroupUndone:
		return "Undone"
	case tuiGroupDone:
		return "Done"
	default:
		return ""
	}
}

// tuiProjectGroupPrefix prefixes project-group keys (groupKey and collapsed state).
const tuiProjectGroupPrefix = "project:"

// tuiProjectGroupLabel is a project group's header label, marking the default project.
func tuiProjectGroupLabel(p, defaultProject string) string {
	if defaultProject != "" && p == defaultProject {
		return p + " (default)"
	}
	return p
}

// tuiBuildRows builds the flat display-row list (group headers + item rows) from filtered items.
// In project mode, projectGroups (in display order) each get a header even when no
// item belongs to them.
func tuiBuildRows(items []*wn.Item, groupMode string, collapsedGroups map[string]bool, blockedSet map[string]bool, now time.Time, defaultProject string, projectGroups []string) []tuiListRow {
	mode := groupMode
	if mode == "" {
		mode = tuiGroupModeStatus
	}
	if mode != tuiGroupModeProject {
		projectGroups = nil
	}
	if len(items) == 0 && len(projectGroups) == 0 {
		return nil
	}

	if mode == tuiGroupModeNone {
		rows := make([]tuiListRow, len(items))
		for i := range items {
			rows[i] = tuiListRow{itemIdx: i}
		}
		return rows
	}

	type section struct {
		key   string
		label string
		items []int
	}
	var sections []section
	sectionIdx := map[string]int{}
	for _, p := range projectGroups {
		sectionIdx[tuiProjectGroupPrefix+p] = len(sections)
		sections = append(sections, section{key: tuiProjectGroupPrefix + p, label: tuiProjectGroupLabel(p, defaultProject)})
	}

	for i, it := range items {
		var key, label string
		switch mode {
		case tuiGroupModeStatus:
			g := tuiGroupKey(it, blockedSet[it.ID], now)
			key = strconv.Itoa(g)
			label = tuiGroupLabel(g)
		case tuiGroupModeProject:
			p := wn.ItemProject(it)
			key = tuiProjectGroupPrefix + p
			label = tuiProjectGroupLabel(p, defaultProject)
		default: // tuiGroupModeTags
			if len(it.Tags) == 0 {
				key = ""
				label = "(no tags)"
			} else {
				key = it.Tags[0]
				label = "#" + it.Tags[0]
			}
		}
		if idx, ok := sectionIdx[key]; ok {
			sections[idx].items = append(sections[idx].items, i)
		} else {
			sectionIdx[key] = len(sections)
			sections = append(sections, section{key: key, label: label, items: []int{i}})
		}
	}

	var rows []tuiListRow
	for _, sec := range sections {
		collapsed := collapsedGroups != nil && collapsedGroups[sec.key]
		indicator := "▼"
		if collapsed {
			indicator = "▶"
		}
		header := fmt.Sprintf("%s %s (%d)", indicator, sec.label, len(sec.items))
		rows = append(rows, tuiListRow{header: header, groupKey: sec.key, itemIdx: -1})
		if !collapsed {
			for _, idx := range sec.items {
				rows = append(rows, tuiListRow{itemIdx: idx})
			}
		}
	}
	return rows
}

func (m *tuiModel) buildRows() {
	now := time.Now().UTC()
	var groups []string
	if m.global {
		groups = m.addProjects()
	}
	m.rows = tuiBuildRows(m.items, m.groupMode, m.collapsedGroups, m.blockedSet, now, m.defaultProject, groups)
}

// clampCursor ensures m.cursor is within m.rows bounds and adjusts m.listOffset for scrolling.
func (m *tuiModel) clampCursor() {
	n := len(m.rows)
	if n == 0 {
		m.cursor = 0
		m.listOffset = 0
		return
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	bh := m.bodyHeight()
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
		// Keep the preceding group header visible if cursor is the first item in a group.
		if m.listOffset > 0 && m.rows[m.listOffset-1].header != "" {
			m.listOffset--
		}
	}
	if m.cursor >= m.listOffset+bh {
		m.listOffset = m.cursor - bh + 1
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
}

// restoreCursor moves m.cursor to the row for the item with the given ID, or clamps if not found.
func (m *tuiModel) restoreCursor(id string) {
	if id != "" {
		for i, row := range m.rows {
			if row.itemIdx >= 0 && m.items[row.itemIdx].ID == id {
				m.cursor = i
				m.clampCursor()
				return
			}
		}
	}
	m.clampCursor()
}

// toggleGroupCollapse toggles the collapsed state of the given group key and rebuilds rows.
func (m *tuiModel) toggleGroupCollapse(key string) {
	if m.collapsedGroups == nil {
		m.collapsedGroups = make(map[string]bool)
	}
	if m.collapsedGroups[key] {
		delete(m.collapsedGroups, key)
	} else {
		m.collapsedGroups[key] = true
	}
	m.buildRows()
}

// collapseItemGroup collapses the group containing the currently selected item
// and moves the cursor to that group's header row.
func (m *tuiModel) collapseItemGroup() {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	row := m.rows[m.cursor]
	if row.itemIdx < 0 {
		return // already on a header row
	}
	// Walk back to find the preceding header row.
	headerKey := ""
	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].header != "" {
			headerKey = m.rows[i].groupKey
			break
		}
	}
	if headerKey == "" {
		return
	}
	if m.collapsedGroups == nil {
		m.collapsedGroups = make(map[string]bool)
	}
	m.collapsedGroups[headerKey] = true
	m.buildRows()
	// Move cursor to the header row for the collapsed group.
	for i, r := range m.rows {
		if r.groupKey == headerKey {
			m.cursor = i
			break
		}
	}
	m.clampCursor()
}

func (m tuiModel) bodyHeight() int {
	h := m.height - 2 // header row + footer row
	if h < 1 {
		return 1
	}
	return h
}

// selected returns the currently highlighted item, or nil if the cursor is on a header row.
func (m tuiModel) selected() *wn.Item {
	if len(m.rows) == 0 || m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	row := m.rows[m.cursor]
	if row.itemIdx < 0 {
		return nil // cursor is on a header row
	}
	return m.items[row.itemIdx]
}

func (m *tuiModel) refreshViewport() {
	if !m.vpReady {
		return
	}
	if m.showHelp {
		m.vp.SetContent(tuiHelpContent())
		m.vp.GotoTop()
		return
	}
	it := m.selected()
	if it == nil {
		m.vp.SetContent(m.headerDetail())
		return
	}
	m.vp.SetContent(tuiItemDetail(it, m.blockedSet[it.ID], m.store, m.vp.Width))
	m.vp.GotoTop()
}

type tuiFlags struct {
	resetState bool
}

func newTUICmd() *cobra.Command {
	flags := &tuiFlags{}
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Interactive TUI for managing work items",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI(cmd, args, flags)
		},
	}
	cmd.Flags().BoolVar(&flags.resetState, "reset-state", false, "Start with default TUI state (ignore saved state)")
	return cmd
}

func runTUI(cmd *cobra.Command, args []string, flags *tuiFlags) error {
	sc, err := newScopeCtx()
	if err != nil {
		return err
	}
	homeRoot, _ := wn.FindRootForCLI()
	reg, _ := wn.LoadRegistry()
	global := sc.Multi != nil
	var state tuiState
	if flags.resetState {
		state = tuiState{StatusFilter: tuiFilterActive, GroupMode: tuiGroupModeStatus}
		if global {
			state.GroupMode = tuiGroupModeProject
		}
	} else {
		state = loadTUIState(sc.Root, global)
	}
	var m tuiModel
	if global {
		m = newGlobalTUI(sc.Multi, homeRoot, sc.Settings, state)
	} else {
		meta, _ := wn.ReadMeta(sc.Root)
		m = newTUI(sc.Store, sc.Root, sc.Settings, meta.CurrentID, state)
		m.homeRoot = homeRoot
		if reg != nil {
			for _, ps := range reg.List() {
				if wn.SameRoot(ps.Path, sc.Root) {
					m.projectName = ps.Name
					break
				}
			}
		}
	}
	if reg == nil {
		reg = &wn.Registry{Projects: map[string]wn.RegistryEntry{}}
	}
	m.watchCh = tuiStartWatcher(tuiWatchDirs(homeRoot, reg)...)
	// Warnings on stderr would corrupt the alt-screen; the TUI surfaces skips itself.
	if m.multi != nil {
		m.multi.SetWarn(nil)
	}
	finalModel, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	if finalM, ok := finalModel.(tuiModel); ok {
		if finalM.global {
			saveTUIState("", finalM)
		} else {
			saveTUIState(finalM.root, finalM)
		}
	}
	return err
}

// headerDetail is the detail-pane text when no item is selected: on a project-group
// header in global scope it says what 'a' will do there.
func (m tuiModel) headerDetail() string {
	switch p := m.addTarget(); {
	case !m.global || p == "":
		return "(no items)"
	case p == tuiBootstrapChoice:
		return "press a to create the inbox project and add an item"
	default:
		return "press a to add an item to " + p
	}
}
