package wn

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// QualifyID returns "<project>:<id>".
func QualifyID(project, id string) string { return project + ":" + id }

// ItemProject returns the project prefix of a qualified item id, or "".
func ItemProject(it *Item) string {
	project, _, ok := SplitQualifiedID(it.ID)
	if !ok {
		return ""
	}
	return project
}

type multiProject struct {
	name  string
	root  string
	store Store
}

// MultiStore is a Store spanning all available registered projects. Item ids
// (and depends_on entries) are qualified as "<project>:<id>".
type MultiStore struct {
	projects []multiProject // sorted by name
	mu       sync.Mutex
	skipped  []string // skipped at construction
	vanished []string // found missing by the most recent List
	warn     io.Writer
}

// NewMultiStore opens every registered project whose .wn exists. Missing
// projects are skipped with a warning written to warn (nil means io.Discard).
func NewMultiStore(reg *Registry, warn io.Writer) (*MultiStore, error) {
	if warn == nil {
		warn = io.Discard
	}
	m := &MultiStore{warn: warn}
	for _, ps := range reg.List() {
		if ps.Status == "missing" {
			m.skipped = append(m.skipped, m.skip(ps.Name, ps.Path))
			continue
		}
		s, err := NewFileStore(ps.Path)
		if err != nil {
			return nil, err
		}
		m.projects = append(m.projects, multiProject{name: ps.Name, root: ps.Path, store: s})
	}
	return m, nil
}

func (m *MultiStore) skip(name, path string) string {
	m.mu.Lock()
	w := m.warn
	m.mu.Unlock()
	_, _ = fmt.Fprintf(w, "wn: skipping project %s: %s has no .wn\n", name, path)
	return name
}

// SetWarn replaces the writer for skipped-project warnings (nil discards).
func (m *MultiStore) SetWarn(w io.Writer) {
	if w == nil {
		w = io.Discard
	}
	m.mu.Lock()
	m.warn = w
	m.mu.Unlock()
}

// Root returns "" because a MultiStore has no single root.
func (m *MultiStore) Root() string { return "" }

// Projects returns the names of available projects, sorted.
func (m *MultiStore) Projects() []string {
	names := make([]string, len(m.projects))
	for i, p := range m.projects {
		names[i] = p.name
	}
	return names
}

// Skipped returns the names of all currently unavailable projects: those skipped
// at construction plus those found missing by the most recent List, sorted.
func (m *MultiStore) Skipped() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	out = append(out, m.skipped...)
	out = append(out, m.vanished...)
	sort.Strings(out)
	return out
}

func (m *MultiStore) find(project string) (*multiProject, error) {
	for i := range m.projects {
		if m.projects[i].name == project {
			return &m.projects[i], nil
		}
	}
	return nil, fmt.Errorf("unknown project %q", project)
}

// StoreFor returns the per-project store.
func (m *MultiStore) StoreFor(project string) (Store, error) {
	p, err := m.find(project)
	if err != nil {
		return nil, err
	}
	return p.store, nil
}

func (m *MultiStore) resolve(qualifiedID string) (*multiProject, string, error) {
	project, id, ok := SplitQualifiedID(qualifiedID)
	if !ok || project == "" || id == "" {
		return nil, "", fmt.Errorf("multistore requires qualified id: %s", qualifiedID)
	}
	p, err := m.find(project)
	if err != nil {
		return nil, "", err
	}
	return p, id, nil
}

// RootFor resolves a qualified id to its project root, project name, and bare id.
func (m *MultiStore) RootFor(qualifiedID string) (root, project, bareID string, err error) {
	p, id, err := m.resolve(qualifiedID)
	if err != nil {
		return "", "", "", err
	}
	return p.root, p.name, id, nil
}

func qualifyItem(project string, it *Item) *Item {
	c := *it
	c.ID = QualifyID(project, it.ID)
	if it.DependsOn != nil {
		c.DependsOn = make([]string, len(it.DependsOn))
		for i, d := range it.DependsOn {
			c.DependsOn[i] = QualifyID(project, d)
		}
	}
	return &c
}

// stripItem returns a copy with qualifiers removed, rejecting dependencies on
// other projects.
func stripItem(project string, it *Item) (*Item, error) {
	c := *it
	_, c.ID, _ = SplitQualifiedID(it.ID)
	if it.DependsOn != nil {
		c.DependsOn = make([]string, len(it.DependsOn))
		for i, d := range it.DependsOn {
			dp, did, ok := SplitQualifiedID(d)
			if ok && dp != project {
				return nil, fmt.Errorf("%w: %s depends on %s", ErrDifferentProjects, it.ID, d)
			}
			c.DependsOn[i] = did
		}
	}
	return &c, nil
}

// List returns all items from all available projects with qualified ids,
// projects in name order. A project whose .wn vanished is skipped with a warning.
func (m *MultiStore) List() ([]*Item, error) {
	var vanished []string
	var out []*Item
	for _, p := range m.projects {
		if info, err := os.Stat(filepath.Join(p.root, ".wn")); err != nil || !info.IsDir() {
			vanished = append(vanished, m.skip(p.name, p.root))
			continue
		}
		items, err := p.store.List()
		if err != nil {
			return nil, err
		}
		sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
		for _, it := range items {
			out = append(out, qualifyItem(p.name, it))
		}
	}
	m.mu.Lock()
	m.vanished = vanished
	m.mu.Unlock()
	return out, nil
}

// Get returns the item with a qualified id.
func (m *MultiStore) Get(id string) (*Item, error) {
	p, bare, err := m.resolve(id)
	if err != nil {
		return nil, err
	}
	it, err := p.store.Get(bare)
	if err != nil {
		return nil, err
	}
	return qualifyItem(p.name, it), nil
}

// Put stores an item whose id is qualified; dependencies must be in the same project.
func (m *MultiStore) Put(item *Item) error {
	p, _, err := m.resolve(item.ID)
	if err != nil {
		return err
	}
	c, err := stripItem(p.name, item)
	if err != nil {
		return err
	}
	return p.store.Put(c)
}

// UpdateItem applies fn to the qualified item and stores the stripped result.
func (m *MultiStore) UpdateItem(id string, fn func(*Item) (*Item, error)) error {
	p, bare, err := m.resolve(id)
	if err != nil {
		return err
	}
	return p.store.UpdateItem(bare, func(it *Item) (*Item, error) {
		res, err := fn(qualifyItem(p.name, it))
		if err != nil || res == nil {
			return res, err
		}
		return stripItem(p.name, res)
	})
}

// Delete removes the item with a qualified id.
func (m *MultiStore) Delete(id string) error {
	p, bare, err := m.resolve(id)
	if err != nil {
		return err
	}
	return p.store.Delete(bare)
}

var _ Store = (*MultiStore)(nil)
