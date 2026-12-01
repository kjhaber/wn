package wn

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrNoProjectInScope is returned when no project can be determined and no id was given to search for.
var ErrNoProjectInScope = errors.New("no project in scope; pass <project>:<id> or -p <project>")

// ErrDifferentProjects is returned when items from different projects are
// combined in an operation that requires a single project (e.g. dependencies).
var ErrDifferentProjects = errors.New("items are in different projects")

// TargetOptions are the scope flags for resolving a command's target.
type TargetOptions struct {
	Project string    // -p
	Global  bool      // -g
	Warn    io.Writer // stderr for skipped-project warnings; nil means io.Discard
}

// Target is the resolved project root and bare item id.
type Target struct {
	Root    string // project root (dir containing .wn)
	ID      string // bare id ("" if none given)
	Project string // registry name if known, else ""
}

// SplitQualifiedID splits "<project>:<id>" on the first colon.
func SplitQualifiedID(arg string) (project, id string, qualified bool) {
	i := strings.Index(arg, ":")
	if i < 0 {
		return "", arg, false
	}
	return arg[:i], arg[i+1:], true
}

// registryRoot returns the root of a registered project, erroring if the name
// is unknown or its path no longer has a .wn directory.
func registryRoot(reg *Registry, name string) (string, error) {
	root, err := reg.Lookup(name)
	if err != nil {
		return "", err
	}
	for _, ps := range reg.List() {
		if ps.Name == name && ps.Status == "missing" {
			return "", fmt.Errorf("project %q path %s has no .wn (project missing)", name, ps.Path)
		}
	}
	return root, nil
}

// ResolveTarget decides which project a command applies to. Precedence:
// qualified id > -p > -g > WN_ROOT > cwd walk-up > auto-global (registry
// non-empty) > ErrNoRoot with a hint.
func ResolveTarget(opts TargetOptions, idArg string) (Target, error) {
	if opts.Project != "" && opts.Global {
		return Target{}, errors.New("--project and --global cannot be used together")
	}
	warn := opts.Warn
	if warn == nil {
		warn = io.Discard
	}

	if proj, id, ok := SplitQualifiedID(idArg); ok {
		if proj == "" {
			return Target{}, fmt.Errorf("missing project name before %q", idArg)
		}
		if id == "" {
			return Target{}, fmt.Errorf("missing item id after %q", proj+":")
		}
		if opts.Project != "" && opts.Project != proj {
			return Target{}, fmt.Errorf("item id names project %q but --project is %q", proj, opts.Project)
		}
		reg, err := LoadRegistry()
		if err != nil {
			return Target{}, err
		}
		root, err := registryRoot(reg, proj)
		if err != nil {
			return Target{}, err
		}
		return Target{Root: root, ID: id, Project: proj}, nil
	}

	if opts.Project != "" {
		reg, err := LoadRegistry()
		if err != nil {
			return Target{}, err
		}
		root, err := registryRoot(reg, opts.Project)
		if err != nil {
			return Target{}, err
		}
		return Target{Root: root, ID: idArg, Project: opts.Project}, nil
	}

	if opts.Global {
		return resolveGlobal(idArg, warn)
	}

	root, err := FindRootForCLI()
	if err == nil {
		return Target{Root: root, ID: idArg}, nil
	}
	if !errors.Is(err, ErrNoRoot) {
		return Target{}, err
	}

	reg, lerr := LoadRegistry()
	if lerr != nil {
		return Target{}, lerr
	}
	if len(reg.Projects) == 0 {
		return Target{}, fmt.Errorf("%w (to use wn outside a project, register projects with 'wn project add')", ErrNoRoot)
	}
	return resolveGlobal(idArg, warn)
}

// resolveGlobal searches every registered project for a bare id.
func resolveGlobal(id string, warn io.Writer) (Target, error) {
	if id == "" {
		return Target{}, ErrNoProjectInScope
	}
	reg, err := LoadRegistry()
	if err != nil {
		return Target{}, err
	}
	var matches []Target
	for _, ps := range reg.List() {
		if ps.Status == "missing" {
			_, _ = fmt.Fprintf(warn, "wn: skipping project %s: %s has no .wn\n", ps.Name, ps.Path)
			continue
		}
		store, err := NewFileStore(ps.Path)
		if err != nil {
			return Target{}, err
		}
		if _, err := store.Get(id); err != nil {
			continue
		}
		matches = append(matches, Target{Root: ps.Path, ID: id, Project: ps.Name})
	}
	switch len(matches) {
	case 0:
		return Target{}, fmt.Errorf("item %s not found in any registered project", id)
	case 1:
		return matches[0], nil
	}
	qualified := make([]string, len(matches))
	for i, m := range matches {
		qualified[i] = m.Project + ":" + id
	}
	return Target{}, fmt.Errorf("ambiguous id %s; use one of: %s", id, strings.Join(qualified, ", "))
}
