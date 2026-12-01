package main

import (
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/fsnotify/fsnotify"
	"github.com/kjhaber/wn/internal/wn"
)

const tuiRefreshInterval = 10 * time.Second

// tuiWatchMsg is sent when the items directory changes (or on each poll tick
// when filesystem watching is unavailable).
type tuiWatchMsg struct{}

// tuiWatchDirs returns the items dirs to watch: homeRoot's (if it has one)
// plus every available registered project's, deduplicated by SameRoot.
func tuiWatchDirs(homeRoot string, reg *wn.Registry) []string {
	var roots []string
	add := func(root string) {
		for _, r := range roots {
			if wn.SameRoot(r, root) {
				return
			}
		}
		roots = append(roots, root)
	}
	if homeRoot != "" {
		if info, err := os.Stat(filepath.Join(homeRoot, ".wn", "items")); err == nil && info.IsDir() {
			add(homeRoot)
		}
	}
	for _, ps := range reg.List() {
		if ps.Status == "ok" {
			add(ps.Path)
		}
	}
	dirs := make([]string, len(roots))
	for i, r := range roots {
		dirs[i] = filepath.Join(r, ".wn", "items")
	}
	return dirs
}

// tuiStartWatcher starts one filesystem watcher over dirs and returns a channel
// that receives a signal whenever any file in any of them changes.  Events are
// coalesced so at most one signal is buffered at a time.  Returns nil if no
// directory could be watched, in which case the caller should fall back to
// periodic polling.
func tuiStartWatcher(dirs ...string) <-chan struct{} {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	added := 0
	for _, d := range dirs {
		if fw.Add(d) == nil {
			added++
		}
	}
	if added == 0 {
		_ = fw.Close()
		return nil
	}
	ch := make(chan struct{}, 1)
	go func() {
		defer func() { _ = fw.Close() }()
		for {
			select {
			case _, ok := <-fw.Events:
				if !ok {
					return
				}
				// Coalesce: only buffer one pending signal.
				select {
				case ch <- struct{}{}:
				default:
				}
			case _, ok := <-fw.Errors:
				if !ok {
					return
				}
				// ignore watcher errors; next event will retry
			}
		}
	}()
	return ch
}

// tuiWatchCmd returns a tea.Cmd that fires tuiWatchMsg when the items directory
// changes.  If watchCh is non-nil it blocks until the watcher goroutine sends a
// signal; otherwise it falls back to a periodic poll at tuiRefreshInterval.
func tuiWatchCmd(watchCh <-chan struct{}) tea.Cmd {
	if watchCh != nil {
		return func() tea.Msg {
			<-watchCh
			return tuiWatchMsg{}
		}
	}
	return tea.Tick(tuiRefreshInterval, func(time.Time) tea.Msg {
		return tuiWatchMsg{}
	})
}
