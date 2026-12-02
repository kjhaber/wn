package main

import (
	"errors"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/kjhaber/wn/internal/wn"
)

// loadGlobalMeta fills m.currentIDs and m.projectWidth from the multi store.
func (m *tuiModel) loadGlobalMeta() {
	m.currentIDs = readCurrentIDs(m.multi)
	m.projectWidth = 0
	for _, p := range m.multi.Projects() {
		if n := utf8.RuneCountInString(p); n > m.projectWidth {
			m.projectWidth = n
		}
	}
}

// readCurrentIDs returns each project's current item id from its meta file.
// It does not touch the model, so it is safe to call from a tea.Cmd goroutine.
func readCurrentIDs(multi *wn.MultiStore) map[string]string {
	ids := map[string]string{}
	for _, p := range multi.Projects() {
		st, err := multi.StoreFor(p)
		if err != nil {
			continue
		}
		if meta, err := wn.ReadMeta(st.Root()); err == nil && meta.CurrentID != "" {
			ids[p] = meta.CurrentID
		}
	}
	return ids
}

// reloadItems synchronously loads items from m.store, as cmdLoad does.
func (m *tuiModel) reloadItems() error {
	items, err := m.store.List()
	if err != nil {
		return err
	}
	m.allItems = wn.ApplySort(items, wn.SortSpecFromSettings(m.settings))
	m.blockedSet = wn.BlockedSet(m.allItems)
	m.applyFilter()
	return nil
}

// toggleScope switches between project scope and global scope.
func (m tuiModel) toggleScope() (tuiModel, tea.Cmd) {
	if m.global {
		return m.toGlobalToProject()
	}
	return m.toProjectToGlobal()
}

func (m tuiModel) toProjectToGlobal() (tuiModel, tea.Cmd) {
	reg, err := wn.LoadRegistry()
	if err != nil {
		m.err = err
		return m, nil
	}
	multi, err := wn.NewMultiStore(reg, nil)
	if err != nil {
		m.err = err
		return m, nil
	}
	if len(multi.Projects()) == 0 {
		m.msg = "no registered projects; use 'wn project add'"
		return m, nil
	}
	name := m.projectName
	registered := name != ""
	if !registered {
		for _, ps := range reg.List() {
			if wn.SameRoot(ps.Path, m.root) {
				registered = true
				name = ps.Name
				break
			}
		}
	}
	selectedID := ""
	if it := m.selected(); it != nil && name != "" {
		selectedID = wn.QualifyID(name, it.ID)
	}
	settings, err := wn.ReadSettingsInRoot("")
	if err != nil {
		m.err = err
		return m, nil
	}
	n := newGlobalTUI(multi, m.homeRoot, settings, tuiState{
		StatusFilter: m.statusFilter,
		GroupMode:    tuiGroupModeProject,
	})
	n.width, n.height, n.vp, n.vpReady = m.width, m.height, m.vp, m.vpReady
	n.scopeGen = m.scopeGen + 1
	n.watchCh = m.watchCh
	n.showHelp = m.showHelp
	if n.homeRoot == "" {
		n.homeRoot = m.root
	}
	if err := n.reloadItems(); err != nil {
		m.err = err
		return m, nil
	}
	n.restoreCursor(selectedID)
	n.refreshViewport()
	if !registered {
		n.msg = "this project is not registered; use 'wn project add' to include it"
	}
	return n, nil
}

func (m tuiModel) toGlobalToProject() (tuiModel, tea.Cmd) {
	var root, name, bareID string
	if it := m.selected(); it != nil {
		project, bare, ok := wn.SplitQualifiedID(it.ID)
		if !ok {
			m.err = errors.New("select an item to switch to its project")
			return m, nil
		}
		st, err := m.multi.StoreFor(project)
		if err != nil {
			m.err = err
			return m, nil
		}
		root, name, bareID = st.Root(), project, bare
	} else if m.homeRoot != "" {
		root = m.homeRoot
		if reg, err := wn.LoadRegistry(); err == nil {
			for _, ps := range reg.List() {
				if wn.SameRoot(ps.Path, root) {
					name = ps.Name
					break
				}
			}
		}
	} else {
		m.err = errors.New("select an item to switch to its project")
		return m, nil
	}
	store, err := wn.NewFileStore(root)
	if err != nil {
		m.err = err
		return m, nil
	}
	settings, err := wn.ReadSettingsInRoot(root)
	if err != nil {
		m.err = err
		return m, nil
	}
	meta, _ := wn.ReadMeta(root)
	n := newTUI(store, root, settings, meta.CurrentID, tuiState{
		StatusFilter: m.statusFilter,
		GroupMode:    m.groupMode,
	})
	if m.groupMode == tuiGroupModeProject {
		n.groupMode = tuiGroupModeStatus
	}
	n.projectName = name
	n.homeRoot = m.homeRoot
	n.width, n.height, n.vp, n.vpReady = m.width, m.height, m.vp, m.vpReady
	n.scopeGen = m.scopeGen + 1
	n.watchCh = m.watchCh
	n.showHelp = m.showHelp
	if err := n.reloadItems(); err != nil {
		m.err = err
		return m, nil
	}
	n.restoreCursor(bareID)
	n.refreshViewport()
	return n, nil
}
