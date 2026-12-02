package wn

import (
	"fmt"
	"os"
	"path/filepath"
)

const inboxProjectName = "inbox"

// DefaultProject is the resolved destination for global capture.
type DefaultProject struct {
	Name    string
	Root    string
	Created bool // true when this call created the inbox directory or its registration
}

// InboxRoot returns the directory of the bootstrapped inbox project (<ConfigDir>/inbox).
func InboxRoot() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, inboxProjectName), nil
}

// SetUserDefaultProject writes default_project into the user settings file. It also
// removes default_project from the user-local settings file so it cannot shadow the main file.
func SetUserDefaultProject(name string) error {
	path, err := userSettingsPath()
	if err != nil {
		return err
	}
	if err := SettingsSetValue(path, "default_project", name); err != nil {
		return err
	}
	return clearUserLocalDefaultProject()
}

// ClearUserDefaultProject removes default_project from the user settings file and the
// user-local settings file.
func ClearUserDefaultProject() error {
	path, err := userSettingsPath()
	if err != nil {
		return err
	}
	if err := SettingsDeleteValue(path, "default_project"); err != nil {
		return err
	}
	return clearUserLocalDefaultProject()
}

// clearUserLocalDefaultProject removes default_project from the user-local settings file, if one is configured.
func clearUserLocalDefaultProject() error {
	named, err := UserSettingsNamedPaths()
	if err != nil {
		return err
	}
	for _, n := range named {
		if n.Name == "user-local" {
			return SettingsDeleteValue(n.Path, "default_project")
		}
	}
	return nil
}

func defaultProjectUnavailable(name, reason string) error {
	return fmt.Errorf("default project %s is not available (%s); set another with 'wn settings set default_project <name>' or pass -p", name, reason)
}

// ResolveDefaultProject returns the project that receives global capture. It reads only
// user-level settings. When default_project is unset it bootstraps an ordinary
// "inbox" project in the config dir, registers it and records it as the default.
func ResolveDefaultProject() (DefaultProject, error) {
	settings, err := ReadSettings()
	if err != nil {
		return DefaultProject{}, err
	}
	reg, err := LoadRegistry()
	if err != nil {
		return DefaultProject{}, err
	}
	name := settings.DefaultProject
	if name != "" {
		for _, p := range reg.List() {
			if p.Name != name {
				continue
			}
			if p.Status == "ok" {
				return DefaultProject{Name: name, Root: p.Path}, nil
			}
			return DefaultProject{}, defaultProjectUnavailable(name, "path missing")
		}
		if name == inboxProjectName {
			root, err := InboxRoot()
			if err != nil {
				return DefaultProject{}, err
			}
			if info, serr := os.Stat(filepath.Join(root, ".wn")); serr == nil && info.IsDir() {
				if _, _, err := reg.Add(inboxProjectName, root); err != nil {
					return DefaultProject{}, err
				}
				if err := SaveRegistry(reg); err != nil {
					return DefaultProject{}, err
				}
				return DefaultProject{Name: name, Root: root}, nil
			}
		}
		return DefaultProject{}, defaultProjectUnavailable(name, "not registered")
	}

	// Unset: bootstrap the inbox.
	root, err := InboxRoot()
	if err != nil {
		return DefaultProject{}, err
	}
	created := false
	if existing, ok := reg.Projects[inboxProjectName]; ok {
		if !pathsEqualForRoot(existing.Path, root) {
			return DefaultProject{}, fmt.Errorf("a project named inbox already exists at %s; set default_project explicitly", existing.Path)
		}
	}
	if info, serr := os.Stat(filepath.Join(root, ".wn", "items")); serr != nil || !info.IsDir() {
		if err := InitRoot(root); err != nil {
			return DefaultProject{}, err
		}
		created = true
	}
	if _, ok := reg.Projects[inboxProjectName]; !ok {
		if _, _, err := reg.Add(inboxProjectName, root); err != nil {
			return DefaultProject{}, err
		}
		if err := SaveRegistry(reg); err != nil {
			return DefaultProject{}, err
		}
		created = true
	}
	if err := SetUserDefaultProject(inboxProjectName); err != nil {
		return DefaultProject{}, err
	}
	return DefaultProject{Name: inboxProjectName, Root: root, Created: created}, nil
}
