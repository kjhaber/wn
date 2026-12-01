# Multi-project wn — Phase 3: Inbox & triage — design

Date: 2026-12-01
Status: Draft for review
Parent design: `docs/superpowers/specs/2026-11-30-multi-project-design.md`
Depends on: Phase 1 (registry, `ResolveTarget`, `-p/-g`, `proj:id`) and Phase 2
(`MultiStore`, global list/TUI, the TUI footer chooser)

## Goal

Capture a todo from anywhere without first deciding where it belongs, then triage it
into the right project later from the CLI or the global TUI.

### Success criteria

- `wn add "..."` run outside any project stores the item in a built-in `inbox`,
  creating the inbox if needed. This works even with an empty registry.
- Inbox items appear in `wn list -g`, `wn next -g` and the global TUI like any other
  project. The global TUI lists the inbox group first.
- `wn move <id> <project>` moves an item between projects (inbox included), keeping
  its id unless that id is already taken in the destination.
- In the TUI, `m` moves the selected item to a project chosen with the phase 2 footer
  chooser, and in global scope `a` defaults to the inbox.
- Inside a project with no flags, `wn add` and every other command behave exactly as
  today.

### Decisions (from the parent design's brainstorming)

| Question | Decision |
|---|---|
| Where does global capture go? | A reserved `inbox` project. A chosen project is still available via `-p` or `proj:` addressing. |
| How is the inbox stored? | As an ordinary wn root at `$WN_CONFIG_DIR/inbox/`. No special storage code. |
| Ids on move | Kept, unless that id already exists in the destination. Then a new id is generated and reported. |
| Dependencies on move | Refused while the item has dependencies or dependents, unless `--drop-deps` is passed. |

## Inbox

### Storage and identity (`internal/wn/inbox.go`)

```go
func InboxRoot() (string, error)    // <ConfigDir>/inbox
func EnsureInbox() (string, error)  // InitRoot(InboxRoot()) if missing; returns the root
func InboxExists() bool             // <InboxRoot>/.wn exists
```

- The inbox is **not** written to `projects.json`. It is a built-in, virtual entry:
  - `Registry.List()` includes `{Name: "inbox", Path: <InboxRoot>, Status: "ok"}`
    when `InboxExists()`.
  - `Registry.Lookup("inbox")` calls `EnsureInbox()` and returns its root. So
    `-p inbox` and `inbox:<id>` always work, and an empty inbox simply has no items.
  - `MultiStore` gets the inbox through `Registry.List()`, so global list, next and
    TUI include it with no extra code.
- `wn project rm inbox` gives the error `inbox is built in and cannot be removed`.
- `wn project add` already rejects the name `inbox`. It also rejects the inbox path
  itself, with the error `the inbox is built in; it does not need to be registered`.
- `wn project list` shows the inbox row, marked `(built-in)` in the status column
  (`ok (built-in)`), whenever it exists. `--json` adds `"builtin": true` for that row.

### Scope resolution changes (phase 1's `ResolveTarget`)

- Step 6, auto-global, now triggers when the registry is non-empty **or**
  `InboxExists()`.
- Step 7 (`ErrNoRoot` plus hint) is reached only when the registry is empty and no
  inbox exists. The hint adds: `or capture into the inbox with 'wn add' from any
  directory`.

### `wn add`

| Context | Destination |
|---|---|
| Inside a project, no flags | That project (unchanged) |
| `-p NAME` (including `-p inbox`) | That project |
| `-g`, or outside any project (whatever the registry holds) | The inbox, via `EnsureInbox()` |

- `wn add` never reports `ErrNoRoot` or `ErrNoProjectInScope`. Outside a project, the
  inbox is always the answer.
- Output: when the destination isn't the cwd's project, it prints
  `added entry <project>:<id>`. Otherwise the output is unchanged: `added entry <id>`.
- As today, the new item becomes the current item of the project it was added to.

### Inbox in the global views

- `wn list -g` and the global TUI order project groups by name, except that `inbox`
  always comes first.
- `wn next -g` treats inbox items like any others.

### Launch and worktrees

`launch`, `do` and `worktree` on an inbox item (resolved root equals `InboxRoot()`)
give the error `inbox items can't be launched; move it to a project first (wn move <id>
<project>)`. They fail before any runner or git call.

## `wn move`

### CLI

```
wn move <id> <project> [--drop-deps]
```

- `<id>` follows phase 1 resolution: it is either `proj:id`, or a bare id searched in
  the current scope. Omitting it is not allowed, so there is no current-task default
  and the command takes exactly 2 arguments.
- `<project>` is a registered name or `inbox`. Unknown names give the phase 1 error
  that lists registered names.
- On success it prints `moved <src>:<id> → <dst>:<newid>`. If the id changed, it also
  prints a second line: `id changed: <id> already exists in <dst>`.

CLI wiring is in `cmd/wn/cmd_move.go`. Business logic is in `internal/wn/move.go`:

```go
type MoveOptions struct{ DropDeps bool }
type MoveResult struct{ NewID string; IDChanged bool; DroppedDeps []string /* ids whose links were removed */ }
func MoveItem(srcRoot, id, dstRoot string, opts MoveOptions) (MoveResult, error)
```

### Rules, checked before anything is written

| Situation | Result |
|---|---|
| Source and destination are the same root (`SameRoot`) | Error `item <id> is already in <project>` |
| Item is claimed (`IsInProgress`) | Error `item <id> is claimed; release it before moving` |
| Item has `DependsOn` or dependents, without `--drop-deps` | Error `item <id> has dependencies (<ids>); use --drop-deps to unlink and move` |
| `--drop-deps` | Clear the item's `DependsOn`, and remove `<id>` from each dependent's `DependsOn` in the source. Each touched item gets a log entry `dependency_removed` with msg `moved to <dst>`. |

### Procedure

1. Do every check above, and pick the destination id: keep `id` if
   `dst.Get(id)` fails, otherwise use `GenerateID(dst)`.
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
`moved copy written to <dst>:<newid> but removing <src>:<id> failed: <err>`, so the
user knows a duplicate exists. No rollback is attempted.

Not rewritten: `duplicate-of` notes in other items that point at the moved id, and
`wn:branch`/`wn:commit` notes, which refer to the source repository. This limitation is
documented. Inbox items, the main use case, rarely have either.

## TUI

- **`a` in global scope:** the chooser's default becomes `inbox`. After that, the
  default is the last project used in this TUI session, as in phase 2. `inbox` comes
  first in the chooser. `a` in project scope is unchanged.
- **`m` (move), in either scope**, on a selected item:
  - It opens the phase 2 footer chooser with the prompt `move to:`, listing every
    available project except the item's own, with `inbox` first.
  - Enter calls `MoveItem` with `DropDeps: false`.
  - It shows `moved <src>:<id> → <dst>:<newid>` on success, or the error in the status
    line. For the dependency refusal, the text suggests `wn move --drop-deps`.
  - In project scope the moved item leaves the list after reload. In global scope it
    reappears under its new project, and the cursor follows it to its new qualified id.
  - With no other project available, it shows the message `no other projects to move
    to`.
- **Help:** the help screen gets the line `[m]  move to project`.

## Out of scope

- MCP changes (no `wn_move` tool yet).
- Moving several items at once.
- Rewriting cross-item references (`duplicate-of`) or git branch notes on move.

## Testing

Unit tests:
- `internal/wn/inbox_test.go`:
  - `EnsureInbox` creates the dirs.
  - `Registry.List` includes the inbox only once it exists.
  - `Lookup("inbox")` creates it.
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
- `internal/wn/target_test.go`:
  - Auto-global triggers when only the inbox exists.
  - The `ErrNoRoot` hint includes the inbox text.

Integration tests (`cmd/wn/`):
- `wn add` from a non-project dir with an empty registry creates the inbox and prints
  `added entry inbox:<id>`.
- `wn add` inside a project is unchanged.
- `wn add -g` from inside a project goes to the inbox.
- `wn project rm inbox` errors.
- `wn project add <inbox path>` errors.
- `wn project list` shows `ok (built-in)`.
- `wn move inbox:<id> a` works from anywhere.
- A collision prints the id-changed line.
- `--drop-deps` behaves as specified.
- The dependency refusal message is exact.
- `wn launch inbox:<id>` gives the inbox error before calling a runner.
- `wn list -g` puts `--- inbox ---` first.

TUI tests:
- In global scope, `a` defaults to `inbox`.
- `m` opens the chooser, which excludes the item's own project and lists inbox first.
- Confirming moves the item, and the cursor follows in global scope.
- The dependency refusal shows the error.
- With only one project, `m` shows `no other projects to move to`.

## Documentation

- README "Multiple projects" section:
  - an inbox paragraph covering capture from anywhere, `-p inbox` / `inbox:<id>` and
    where it is stored
  - `wn move` with its id-collision and `--drop-deps` rules
  - the TUI `m` key
  - the launch restriction
- Command table: a `wn move` row, and an updated `wn add` row.
