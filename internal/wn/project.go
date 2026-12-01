package wn

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var projectNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// RegistryEntry is one registered project.
type RegistryEntry struct {
	Path string `json:"path"`
}

// Registry maps project names to project roots.
type Registry struct {
	Projects map[string]RegistryEntry `json:"projects"`
}

// ProjectStatus describes a registered project for listing. Status is "ok" or "missing".
type ProjectStatus struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Status string `json:"status"`
}

// ConfigDir returns the user-level wn config directory: WN_CONFIG_DIR if set,
// otherwise <UserConfigDir>/wn.
func ConfigDir() (string, error) {
	if dir := os.Getenv("WN_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "wn"), nil
}

// RegistryPath returns the path to projects.json (see ConfigDir).
func RegistryPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "projects.json"), nil
}

// LoadRegistry reads the registry. A missing file yields an empty registry.
func LoadRegistry() (*Registry, error) {
	p, err := RegistryPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Registry{Projects: map[string]RegistryEntry{}}, nil
		}
		return nil, fmt.Errorf("read %s: %w", p, err)
	}
	var r Registry
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p, err)
	}
	if r.Projects == nil {
		r.Projects = map[string]RegistryEntry{}
	}
	return &r, nil
}

// SaveRegistry writes the registry atomically (temp file + rename).
func SaveRegistry(r *Registry) error {
	p, err := RegistryPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, "projects-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, p); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// ValidateProjectName checks that name is a legal project name.
func ValidateProjectName(name string) error {
	if !projectNameRe.MatchString(name) {
		return fmt.Errorf("invalid project name %q: must match %s", name, projectNameRe.String())
	}
	return nil
}

// Add registers the project containing dir. An empty name defaults to the
// lowercased basename of the project root. It returns the name and root used.
func (r *Registry) Add(name, dir string) (addedName, root string, err error) {
	root, err = ResolveProjectRoot(dir)
	if err != nil {
		return "", "", fmt.Errorf("no wn project found at %s: %w", dir, err)
	}
	if name == "" {
		name = strings.ToLower(filepath.Base(root))
		if verr := ValidateProjectName(name); verr != nil {
			return "", "", fmt.Errorf("default project name %q is not valid (%v); pass --name", name, verr)
		}
	} else if verr := ValidateProjectName(name); verr != nil {
		return "", "", verr
	}
	if r.Projects == nil {
		r.Projects = map[string]RegistryEntry{}
	}
	if _, ok := r.Projects[name]; ok {
		return "", "", fmt.Errorf("project name %q is already registered", name)
	}
	for existing, e := range r.Projects {
		if pathsEqualForRoot(e.Path, root) {
			return "", "", fmt.Errorf("path %s is already registered as %q", root, existing)
		}
	}
	r.Projects[name] = RegistryEntry{Path: root}
	return name, root, nil
}

// Remove unregisters a project by name.
func (r *Registry) Remove(name string) error {
	if _, ok := r.Projects[name]; !ok {
		return fmt.Errorf("project %q is not registered", name)
	}
	delete(r.Projects, name)
	return nil
}

func (r *Registry) names() []string {
	names := make([]string, 0, len(r.Projects))
	for n := range r.Projects {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Lookup returns the root for a registered project name.
func (r *Registry) Lookup(name string) (string, error) {
	e, ok := r.Projects[name]
	if !ok {
		if len(r.Projects) == 0 {
			return "", fmt.Errorf("unknown project %q (no projects registered)", name)
		}
		return "", fmt.Errorf("unknown project %q (registered: %s)", name, strings.Join(r.names(), ", "))
	}
	return e.Path, nil
}

// List returns registered projects sorted by name with their status.
func (r *Registry) List() []ProjectStatus {
	out := make([]ProjectStatus, 0, len(r.Projects))
	for _, n := range r.names() {
		p := r.Projects[n].Path
		status := "missing"
		if info, err := os.Stat(filepath.Join(p, ".wn")); err == nil && info.IsDir() {
			status = "ok"
		}
		out = append(out, ProjectStatus{Name: n, Path: p, Status: status})
	}
	return out
}

// NameForRoot returns the registered name for root, or "" if not registered.
func (r *Registry) NameForRoot(root string) string {
	for _, n := range r.names() {
		if pathsEqualForRoot(r.Projects[n].Path, root) {
			return n
		}
	}
	return ""
}

// AvailableRoot returns the root of a registered project, erroring if the name
// is unknown or its path no longer has a .wn directory.
func (r *Registry) AvailableRoot(name string) (string, error) {
	root, err := r.Lookup(name)
	if err != nil {
		return "", err
	}
	for _, ps := range r.List() {
		if ps.Name == name && ps.Status == "missing" {
			return "", fmt.Errorf("project %q path %s has no .wn (project missing)", name, ps.Path)
		}
	}
	return root, nil
}
