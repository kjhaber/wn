# Multi-project wn — Phase 3: Default project, inbox & triage — design

Date: 2026-12-01
Status: Draft for review (revised: configurable default project replaces built-in inbox)
Parent design: `docs/superpowers/specs/2026-11-30-multi-project-design.md`
Depends on: Phase 1 (registry, `ResolveTarget`, `-p/-g`, `proj:id`) and Phase 2
(`MultiStore`, global list/TUI, the TUI footer chooser)

## Goal

Capture a todo from anywhere without first deciding where it belongs, then triage it
into the right project later, from the CLI or the global TUI.

### Success criteria

- `wn add "..."` run outside any project stores the item in the user's **default
  project**. It works with zero setup: on first use, wn creates an `inbox` project in
  the wn config dir, registers it, and makes it the default.
- The default project can be any registered project. It is set once with
  `wn settings set default_project <name>`, or with `wn project add --default`.
- `wn move <id> <project>` moves an item between projects. The item keeps its id
  unless that id is already taken in the destination.
- In the TUI, `m` moves the selected item to a chosen project. In global scope, `a`
  defaults to the default project.
- Inside a project with no flags, `wn add` and every other command behave exactly as
  today.

### Decisions

| Question | Decision |
|---|---|
| Where does global capture go? | The user-level setting `default_project` names a registered project. Nothing is hard-coded. |
| Zero setup | If `default_project` is unset on first global capture, wn auto-creates `<ConfigDir>/inbox`, registers it as project `inbox`, and sets `default_project=inbox`. |
| Is the inbox special? | No. After it is created it is an ordinary registered project. It can be renamed via rm/add, removed, launched from (if it is a git repo), or replaced as the default. The phase 1 reservation of the name `inbox` is lifted. |
| Ids on move | Kept, unless that id already exists in the destination. Then a new id is generated and reported. |
| Dependencies on move | Refused while the item has dependencies or dependents, unless `--drop-deps` is passed. |

## Default project

### Setting

- New top-level field `Settings.DefaultProject string` with JSON key
  `default_project`. It is settable via the existing `wn settings set default_project
  <name>` (key path `default_project`).
- It is only **read from user-level settings** (`ReadSettingsInRoot("")`). If a
  project's `.wn/settings.json` sets it, that value is ignored, because the default
  matters only outside a project.
- `wn project rm <name>` on the current default project removes the entry and prints
  `note: <name> was the default project; global capture will recreate an inbox`, and
  **removes** `default_project` from the user settings file, so the next global capture
  bootstraps the inbox again. (Planning amendment 2026-12-01: leaving the setting in
  place would make the next capture fail and contradict the note.)

### Resolution: `ResolveDefaultProject` (`internal/wn/defaultproject.go`)

```go
type DefaultProject struct {
	Name    string
	Root    string
	Created bool // true when this call bootstrapped the inbox
}

func InboxRoot() (string, error)                          // <ConfigDir>/inbox
func ResolveDefaultProject() (DefaultProject, error)
```

1. Read `default_project` from user settings.
2. **Set, and the name is registered with status `ok`:** return that project.
3. **Set, but the name is unknown or `missing`:** error
   `default project <name> is not available (<reason>); set another with 'wn settings set default_project <name>' or pass -p`.
   It never silently falls back. Exception: if `<name>` is `inbox`, its registry entry
   is gone, and `InboxRoot()` still holds a `.wn`, re-register it. This covers recovery
   after `wn project rm inbox`.
4. **Unset (bootstrap):**
   - `InitRoot(InboxRoot())` if needed.
   - Register it as `inbox`. If the name `inbox` is already registered to a different
     path, error `a project named inbox already exists at <path>; set default_project explicitly`.
   - Write `default_project=inbox` to the user settings file, via the same writer
     `wn settings set` uses.
   - Return `Created: true`.

### `wn add`

| Context | Destination |
|---|---|
| Inside a project, no flags | That project (unchanged) |
| `-p NAME` | That project |
| `-g`, or outside any project (whatever the registry holds) | `ResolveDefaultProject()` |

- `wn add` never reports `ErrNoRoot` or `ErrNoProjectInScope`. Outside a project, the
  default project is the answer.
- Output: when the destination isn't the cwd's project, it prints
  `added entry <project>:<id>`. Otherwise the output is unchanged: `added entry <id>`.
  When `Created` is true, it first prints to stderr:
  `created inbox project at <path> and set it as default_project (change with 'wn settings set default_project <name>')`.
- As today, the new item becomes the current item of its project.

### `wn project add --default`

- A new flag. After registering, it also writes `default_project=<name>` and prints
  `set <name> as default_project`.
- `wn project list` marks the default with `*` after its name in text output, and
  with `"default": true` in `--json`.

### Scope resolution

No change to phase 1's `ResolveTarget`. The inbox, once created, is a registered
project, so auto-global behavior follows from the registry being non-empty.
Bootstrapping happens only in `wn add` and the TUI `a` key, never in read commands.

### Global views

- `wn list -g` and the global TUI order project groups by name, except that the
  **default project** comes first.
- In the TUI, the default project's group header gets the suffix ` (default)`:
  `inbox (default) (3)`.

### Phase 1 change

Remove `ReservedInboxName` and the `inbox` rejection in `wn project add`. Update its
test to assert that `inbox` is now accepted.

## `wn move`

### CLI

```
wn move <id> <project> [--drop-deps]
```

- `<id>` follows phase 1 resolution: either `proj:id`, or a bare id searched in the
  current scope. Exactly 2 arguments; there is no current-task default.
- `<project>` must be a registered name with status `ok`. Unknown names give the
  phase 1 error that lists registered names.
- On success it prints `moved <src>:<id> → <dst>:<newid>`. If the id changed, it also
  prints a second line: `id changed: <id> already exists in <dst>`.

CLI wiring is in `cmd/wn/cmd_move.go`. Business logic is in `internal/wn/move.go`:

```go
type MoveOptions struct{ DropDeps bool }

type MoveResult struct {
	NewID       string
	IDChanged   bool
	DroppedDeps []string // ids whose links were removed
}

func MoveItem(srcRoot, id, dstRoot string, opts MoveOptions) (MoveResult, error)
```

The CLI prints labels using project names from the registry, or the path when the
root isn't registered.

### Rules, checked before anything is written

| Situation | Result |
|---|---|
| Source and destination are the same root (`SameRoot`) | Error `item <id> is already in <project>` |
| Item is claimed (`IsInProgress`) | Error `item <id> is claimed; release it before moving` |
| Item has `DependsOn` or dependents, without `--drop-deps` | Error `item <id> has dependencies (<ids>); use --drop-deps to unlink and move` |
| `--drop-deps` | Clear the item's `DependsOn`, and remove `<id>` from each dependent's `DependsOn` in the source. Each touched item gets a log entry `dependency_removed` with msg `moved to <dst>`. |

### Procedure

1. Do every check above, and pick the destination id: keep `id` if `dst.Get(id)`
   fails, otherwise use `GenerateID(dst)`.
2. Write the destination copy:
   - all fields preserved, including `Created`, notes, tags and review/prompt flags
   - `ID` set to the new id
   - `Updated` set to now
   - a `moved` log entry appended, with msg `from <src> to <dst>`
3. If `--drop-deps` is set, unlink the dependencies in the source.
4. Delete the item from the source.
5. In the source's `meta.json`, clear `CurrentID` and `PreviousID` if either equals
   `id`. The destination's current item is left untouched.

If step 4 fails after step 2 succeeded, `MoveItem` returns the error
`moved copy written to <dst>:<newid> but removing <src>:<id> failed: <err>`. No
rollback is attempted.

Not rewritten: `duplicate-of` notes in other items that point at the moved id, and
`wn:branch`/`wn:commit` notes, which refer to the source repository. This limitation is
documented.

## TUI

- **`a` in global scope:** the chooser's initial selection is the default project.
  - If `default_project` is unset, the chooser shows `inbox (new)` as the first
    choice. Picking it runs the bootstrap: `ResolveDefaultProject`, then add.
  - After the first add, the default is the last project used in this TUI session,
    as in phase 2.
  - The default project is listed first.
  - `a` in project scope is unchanged.
- **`m` (move), in either scope**, on a selected item:
  - It opens the phase 2 footer chooser with the prompt `move to:`, listing every
    available project except the item's own, with the default project first.
  - Enter calls `MoveItem` with `DropDeps: false`.
  - It shows `moved <src>:<id> → <dst>:<newid>` on success, or the error in the status
    line. For the dependency refusal, the text suggests `wn move --drop-deps`.
  - In project scope the moved item leaves the list after reload. In global scope it
    reappears under its new project, and the cursor follows it to its new qualified id.
  - With no other project available, it shows the message `no other projects to move
    to`.
- **Help:** the help screen gets the line `[m]  move to project`.

## Out of scope

- MCP changes (no `wn_move` tool, no default-project capture via MCP yet).
- Moving several items at once.
- Rewriting cross-item references or git branch notes on move.

## Testing

Unit tests:
- `internal/wn/defaultproject_test.go`:
  - With the setting unset, `ResolveDefaultProject` creates the inbox dir, registers
    `inbox`, writes the setting, and returns `Created`.
  - A second call returns `Created=false`.
  - A set, registered name is returned.
  - A set, unknown name gives the exact error.
  - A missing path gives the exact error.
  - The `inbox` re-registration recovery works.
  - `inbox` registered elsewhere gives the conflict error.
  - A project-level `default_project` is ignored.
- `internal/wn/move_test.go`:
  - Moves keep the id.
  - A collision generates a new id and sets `IDChanged`.
  - Fields and notes are preserved.
  - A `moved` log entry is added.
  - The source meta current/previous are cleared.
  - Moving to the same project errors.
  - A claimed item errors.
  - Dependencies or dependents error without `DropDeps`.
  - With `DropDeps`, both sides are unlinked and the log entries added.
- `internal/wn/project_test.go`: the name `inbox` is now accepted.

Integration tests (`cmd/wn/`):
- With an empty registry and no setting, `wn add` from a non-project dir creates and
  registers the inbox, prints the stderr notice, and prints `added entry inbox:<id>`.
  A second `wn add` prints no notice.
- With `default_project=b`, `wn add` from outside goes to `b`.
- `wn add -g` inside a project goes to the default project.
- `wn add` inside a project is unchanged.
- `wn project add --default` sets the setting, and `wn project list` shows `*`.
- `wn project rm` of the default prints the note.
- `wn move inbox:<id> a` works from anywhere.
- A collision prints the id-changed line.
- `--drop-deps` behaves as specified.
- The dependency refusal message is exact.
- `wn list -g` puts the default project's group first.

TUI tests:
- In global scope, `a` preselects the default project.
- With the setting unset, `a` offers `inbox (new)`, and picking it bootstraps.
- `m` opens the chooser, which excludes the item's own project and lists the default
  first.
- Confirming moves the item, and the cursor follows in global scope.
- The dependency refusal shows the error.
- With only one project, `m` shows `no other projects to move to`.
- The default group header shows `(default)`.

## Documentation

- README "Multiple projects" section:
  - a "Capturing from anywhere" paragraph covering the default project, inbox
    bootstrap, `default_project` and `wn project add --default`
  - `wn move` with its id-collision and `--drop-deps` rules
  - the TUI `m` key
- Command table: a `wn move` row, and updated `wn add` and `wn project add` rows.
- Settings reference: `default_project`.
