# Multi-project wn — Phase 2: Global list & TUI — design

Date: 2026-11-30
Status: Approved (2026-12-01); clarifications from planning appended
Parent design: `docs/superpowers/specs/2026-11-30-multi-project-design.md`
Depends on: Phase 1 (registry, `ResolveTarget`, `-p/-g`, `proj:id`)

## Goal

See and act on work items from every registered project in one place: `wn list`
/ `wn next` across projects, and a global `wn tui` whose actions (including launch
`>`) run in the selected item's own project.

### Success criteria

- `wn tui` run outside any project (or with `-g`) shows items from all registered
  projects, grouped by project by default.
- In the TUI, `p` toggles between project scope and global scope.
- Launch, done, claim, release, edit, tag, etc. on a global-view item run against
  that item's project root and that project's merged settings.
- `wn list -g` and `wn next -g` work across projects; `--json` output identifies
  each item's project.
- Inside a project with no flags, `wn list`, `wn next`, `wn tui` behave exactly as
  today.

### Decisions (from brainstorming)

| Question | Decision |
|---|---|
| Default organization of the global TUI | New `project` group mode: one collapsible section per project. `g` cycles `project → status → tags → none`; non-project modes show a project prefix on each row. |
| Architecture | `MultiStore`: a `Store` implementation over all registered projects that exposes qualified ids, so existing list/TUI code keeps working. |
| Scope toggle | TUI key `p`. |
| Adding from global TUI | `a` prompts for a project (phase 3 adds the inbox as default). |

## Architecture

### MultiStore (`internal/wn/multistore.go`)

```go
type MultiStore struct { /* name → Store, name → root; registry order sorted by name */ }
func NewMultiStore(reg *Registry, warn io.Writer) (*MultiStore, error) // skips `missing` projects with a stderr warning (same text as phase 1)
func (m *MultiStore) RootFor(qualifiedID string) (root, project, bareID string, err error)
func (m *MultiStore) Projects() []string // registered + available names, sorted
func (m *MultiStore) StoreFor(project string) (Store, error)
// Store interface:
List() ([]*Item, error); Get(id string) (*Item, error); Put(*Item) error
UpdateItem(id string, fn func(*Item) (*Item, error)) error; Delete(id string) error
Root() string // returns "" — callers in global scope must use RootFor
```

- **Id mapping (read):** every item returned by `List`/`Get` is a *copy* whose `ID`
  is `proj:id` and whose `DependsOn` entries are rewritten to `proj:dep`. Since
  dependencies never cross projects, the project is always the item's own.
- **Id mapping (write):** `Put`, `UpdateItem`, `Delete` accept only qualified ids
  (bare id ⇒ error `multistore requires qualified id: <id>`). Before writing, the item
  copy has its `ID` and `DependsOn` stripped back to bare ids. A `DependsOn` entry
  qualified with a *different* project ⇒ error `items are in different projects`
  (same message as phase 1).
- `UpdateItem`'s callback receives the qualified view and its result is stripped
  before persisting, so callers never see bare ids.
- `List` concatenates projects in sorted name order; per-project errors (other
  than a project vanishing mid-session, which is skipped with a warning) are
  returned.
- Notes, logs, and all other fields pass through untouched.

### Item → project helper

`func ItemProject(it *Item) string` — returns the `proj` prefix of a qualified id, or
`""` for bare ids. Used for grouping and display.

## CLI

### `wn list`

- In global scope (`-g`, or auto-global outside a project), `wn list` uses a
  `MultiStore` and user-level settings (`ReadSettingsInRoot("")`) for sort/views.
- Text output: id column shows `proj:id` (column width grows to the longest
  qualified id), and rows are grouped under `proj` header lines by default.
  `--no-group` produces a flat list sorted by the effective sort spec.
- `--json`: same export shape as today; each item's `id` is qualified, plus a new
  top-level-per-item field `project` (string) added in global scope only.
- `-p NAME` (phase 1) still means "exactly one project, unqualified ids" — unchanged.

### `wn next`

- In global scope, `wn next` picks the first available undone item across all
  projects using the user-level sort spec and `next.tag` from user settings, then
  sets it as current *in its own project* (`meta.CurrentID` of that project) and
  prints `proj:id` + description.

### Unchanged in global scope

All other commands keep phase-1 behavior (resolve to one project via `proj:id`).

## TUI

### Scope

- `runTUI` resolves scope via phase-1 `ResolveTarget(scopeOpts, "")`:
  project root ⇒ project scope (today's behavior);
  `ErrNoProjectInScope` (global) ⇒ global scope with a `MultiStore`;
  `ErrNoRoot` ⇒ error as today.
- `tuiModel` gains `global bool`, `multi *MultiStore` (nil in project scope),
  `homeRoot string` (the project root the TUI started in, "" if started outside),
  and `currentIDs map[string]string` (project → current id) in global scope.
- **`p` key** toggles scope:
  - project → global: always available when the registry has ≥1 available
    project; cursor stays on the same item (bare id ⇒ `proj:id`).
  - global → project: switches to the selected item's project (or `homeRoot` if
    no item is selected); cursor stays on the same item.
  - When the registry is empty, `p` shows message `no registered projects; use 'wn project add'`.
- Header shows scope: `wn — <project>` or `wn — all projects (<N>)`.

### Grouping

- New group mode `tuiGroupModeProject = "project"`; default when global.
  Header text `<proj> (<count>)`; collapse key `project:<proj>`.
- `g` cycle in global scope: `project → status → tags → none → project`.
  In project scope the cycle is unchanged (no `project` mode).
- In non-`project` modes in global scope, each row is prefixed with the project name
  (padded to the longest project name).
- Within a project group, items are ordered by the existing sort spec.

### Current item

- In global scope the gold star marks each project's current item
  (`currentIDs[proj] == bareID`). `enter`/pick sets current in that item's project.

### Actions

- Every action that today uses `m.root` or `m.settings` instead uses the selected
  item's context in global scope: `root, project, bareID := multi.RootFor(id)` and
  `settings := ReadSettingsInRoot(root)` (merged user + that project).
  This covers: launch `>`, done `x`/`D`, undone `u`, claim/release, edit `e`,
  review, and anything else that shells out or reads runner/worktree settings.
- Store mutations go through `m.store` (the MultiStore) using qualified ids.
- **`a` (add)** in global scope opens a project picker listing `Projects()`,
  defaulting to the most recently used project in this TUI session (initially
  `homeRoot`'s project if registered, else the first project). The new item is
  created in that project. In project scope `a` is unchanged.

### Watching & state

- Global scope starts one fsnotify watcher per available project's `.wn/items/`
  directory, merged into the single `watchCh`; polling fallback unchanged.
- Global TUI state (group mode, status filter, collapsed groups) is persisted at
  `$WN_CONFIG_DIR/tui-state.json` (same config-dir resolution as the registry);
  project-scope state stays in `<root>/.wn/tui-state.json`.

## Error handling

| Situation | Result |
|---|---|
| A project becomes unavailable mid-session | Its items disappear on next reload; status line shows `skipped project <name>: missing`. |
| Action on an item whose project vanished | Error in status line; TUI keeps running. |
| Bare id passed to MultiStore write | Error `multistore requires qualified id: <id>`. |
| Cross-project dependency attempted via MultiStore | Error `items are in different projects`. |
| `p` with empty registry | Message `no registered projects; use 'wn project add'`. |

## Out of scope

- Inbox and `wn move` (phase 3); `a` default becomes inbox then.
- MCP changes.
- Per-project hiding/archiving in the global view (collapse state covers it).

## Testing

Unit (`internal/wn/multistore_test.go`):
- List qualifies ids and deps; Get by qualified id; Get by bare id errors.
- UpdateItem routes to the right project; callback sees qualified view; file on disk
  has bare ids.
- Put/Delete route correctly; cross-project dep rejected.
- Same bare id in two projects stays distinct (`a:abc123` vs `b:abc123`).
- Missing project skipped with warning.

TUI model (`cmd/wn/tui_test.go`):
- Global model groups by project by default; `g` cycle includes `project`.
- `p` toggles scope both directions and preserves cursor item.
- Launch on a global item uses that project's root and runner settings (stub runner
  that records cwd/args).
- `x` on a global item marks done in the right project.
- `a` in global scope creates the item in the chosen project.
- Star shows each project's current item.
- Global state persists to `$WN_CONFIG_DIR/tui-state.json`.

Integration (`cmd/wn/`):
- `wn list -g` text output grouped by project with qualified ids; `--no-group`;
  `--json` includes `project`.
- `wn next -g` picks across projects and sets current in the right project.
- Inside a project with no flags: existing list/next/tui tests unchanged.

## Clarifications from planning (2026-12-01)

Reading the code turned up these points. They refine the sections above, and where they differ, they win.

- **C1 Header.** The TUI left header keeps ` Items (N)` and adds a scope badge: `[all:<projects>]` in global scope, and `[<name>]` in project scope when the root is a registered project. An unregistered project shows no badge, so its header is unchanged. A group-mode badge shows only when the mode differs from the scope's default (`project` in global, `status` in project scope).
- **C2 `wn next -g`** uses the same algorithm as project-scope `wn next` (`NextUndoneItem`: dependency order, with the `--tag` flag), run over the MultiStore. Project-scope `next` uses neither the sort spec nor `next.tag`, so global `next` doesn't either. This replaces "user-level sort spec and `next.tag`" above.
- **C3 `wn list` grouping.** `wn list` already has `--group tags|status`. In global scope the default group is `project`, and `--group` overrides it. `--group project` outside global scope is an error. `--no-group` gives a flat list. `--json` ignores the *default* grouping, while `--json` with an explicit `--group` stays an error as today.
- **C4 Per-item settings in the TUI.** The TUI reads settings only for sorting, which uses user-level settings in global scope. Launch `>` already runs `wn launch <id>` as a subprocess, so passing the qualified id makes phase 1 resolution pick that project's root and runner settings. Only current-item (`meta.json`) updates and id generation need explicit routing via `RootFor`/`StoreFor`.
- **C5 Watchers.** `runTUI` starts a single fsnotify watcher once, covering the home project and every available registered project, and keeps it across `p` toggles. In project scope, events from other projects just trigger a harmless reload.
- **C6 State file.** On quit, state is saved for the scope active at that moment. Loading a project-scope state with `groupMode: "project"` normalizes it to `status`.
- **C7 `p` edge cases.** Switching global → project with no item selected uses `homeRoot`. If `homeRoot` is also empty, it shows the error `select an item to switch to its project`. Switching project → global from an unregistered project shows the message `this project is not registered; use 'wn project add' to include it`.
- **C8 `a` chooser.** The project chooser is a footer line: `add to: <name>  (←/→ choose, enter confirm, esc cancel)`.

## Documentation

README "Multiple projects" section gains: global list/next, global TUI, `p` toggle,
project grouping, launch-from-global behavior; TUI key help (`?`) lists `p`.
