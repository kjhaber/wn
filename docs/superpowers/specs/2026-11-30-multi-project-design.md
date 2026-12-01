# Multi-project wn — design

Date: 2026-11-30
Status: Phase 1 approved for planning; phases 2–3 outlined

## Goal

Make `wn` (CLI and especially TUI) usable across all of the user's projects without
having to `cd` into the right directory first, while keeping storage project-local
(each project keeps its own `.wn/`). Bonus: dispatch agents per project (`wn launch`)
from anywhere.

### Success criteria

- From any directory, the user can look up, update, and launch work items in any
  registered project.
- From any directory, the user can capture a todo — either into a global inbox or
  directly into a named project — and later triage inbox items into projects.
- A global TUI shows items across projects; launching from it runs in the item's
  own project.
- Behavior inside a single project with no flags is unchanged.

### Decisions (from brainstorming)

| Question | Decision |
|---|---|
| Where do todos captured "from anywhere" go? | Both: a global inbox for quick capture, or a chosen project. |
| How does wn learn about projects? | Explicit registration only (`wn project add`). No auto-registration, no directory scanning. |
| Project vs global scope | Contextual: inside a project → project scope; outside any project → global scope automatically. `-g/--global` (and a TUI key, phase 2) switches to global explicitly. |
| Addressing items globally | Bare id searched across all projects; error if ambiguous, asking for `proj:id`. |
| Architecture | Registry + per-project stores (no central store). Inbox is a reserved registered project. |

## Architecture overview

- **Registry**: `$WN_CONFIG_DIR/projects.json` (default `~/.config/wn/projects.json`)
  maps project name → root path.
- **Per-project stores are untouched.** Each project's `.wn/` remains the source of
  truth and stays readable by older wn versions.
- **Resolve-then-run**: global addressing only determines *which project root* a
  command targets. After resolution, commands run exactly as today against that root
  (same `cmdCtx`, store, settings, worktree logic).
- **Global reads** (phase 2) aggregate items from every registered project's store;
  every mutation goes to the item's own project store.
- **Inbox** (phase 3) is a reserved registered project rooted at
  `$WN_CONFIG_DIR/inbox/` — no special storage code.

### Cross-cutting rules

- "Current task" (`meta.CurrentID`) stays per project. Global scope never reads or
  sets it.
- Dependencies never cross projects.
- An item's project changes only via `wn move` (phase 3).

## Phases

1. **Registry & addressing** — detailed below.
2. **Global list & TUI** — `wn list -g` / `wn next -g` with a project column and
   grouping; `wn tui` opens global when outside a project, and a key toggles
   project/global scope; TUI actions (launch `>`, do, claim, done, …) operate on the
   selected item's project root. Gets its own spec.
3. **Inbox & triage** — reserved `inbox` project auto-created on first use; `wn add`
   in global scope without `-p` goes to the inbox; TUI add lets the user pick a
   project (default: inbox when global, current project when project-scoped);
   `wn move <id> <project>` moves an item, re-generating its id only on collision in
   the destination, and refuses items with dependencies/dependents unless
   `--drop-deps`. Gets its own spec.

Each phase is independently useful and shippable.

---

## Phase 1: Registry & addressing (detailed)

### Registry

File: `$WN_CONFIG_DIR/projects.json`, using the same config-dir resolution as
user settings (`WN_CONFIG_DIR`, else `~/.config/wn`).

```json
{
  "projects": {
    "wn":   { "path": "/Users/me/Projects/current/wn/main" },
    "blog": { "path": "/Users/me/Projects/blog" }
  }
}
```

- Missing file ⇒ empty registry (not an error).
- Malformed file ⇒ error naming the file.
- Writes are atomic (write temp file + rename).
- **Name rules**: must match `^[a-z0-9][a-z0-9._-]*$` (so never contains `:`).
  `inbox` is reserved (rejected by `wn project add` with a message that it is
  reserved for the global inbox).
- **Path rules**: stored absolute and cleaned; must be a directory containing `.wn`.
  When the given path is inside a linked git worktree, the registered path is the
  root that `FindRootFromDir`/`FindRoot` would resolve (i.e. the main checkout if it
  has `.wn`), so worktrees don't produce duplicate registrations.

Code: `internal/wn/project.go` (registry types, `LoadRegistry`, `SaveRegistry`,
`RegistryAdd`, `RegistryRemove`, name validation) and
`internal/wn/project_test.go`.

### Commands

CLI wiring in `cmd/wn/cmd_project.go`; `projectCmd` registered in `main.go`.

| Command | Behavior |
|---|---|
| `wn project add [path] [--name N]` | `path` defaults to the current project root (via normal root discovery). `--name` defaults to the lowercased basename of the root, which must still pass name validation (otherwise error suggesting `--name`). Errors: no `.wn` at/above path; name already registered; path already registered (message names the existing entry). Prints `registered <name> → <path>`. |
| `wn project rm <name>` | Removes the registry entry only; never touches the project's `.wn`. Error if name unknown. |
| `wn project list [--json]` | Table of name, path, status (`ok`, or `missing` if the path or its `.wn` no longer exists), sorted by name. `--json` emits an array of `{name, path, status}`. Empty registry prints a hint about `wn project add`. |

### Addressing & scope

New persistent root flags:

- `-p, --project NAME` — target one registered project from anywhere. Unknown name ⇒
  error listing registered names.
- `-g, --global` — force global scope.
- `-p` and `-g` together ⇒ error.

New qualified id syntax accepted anywhere an item id argument is accepted:
`<project>:<id>` (e.g. `wn show wn:abc123`, `wn launch wn:abc123`). Split on the
first `:`; the project part must be a registered name, otherwise error.

**Resolution** — new function `ResolveTarget(opts, idArg) (root, id string, err error)`
in `internal/wn/resolve.go` (or a new `target.go`), used by `newCmdCtx` and by
commands that take an id. Precedence:

1. Qualified id `proj:id` ⇒ that project's root, bare `id`. (Overrides cwd, `-p`,
   `WN_ROOT`. If `-p` names a different project ⇒ error.)
2. `-p NAME` ⇒ that project's root.
3. `-g` ⇒ global scope (step 6).
4. `WN_ROOT` env ⇒ as today.
5. Walk up from cwd (existing `FindRoot`, including worktree handling) ⇒ as today.
6. **Global scope** (reached via `-g`, or when step 5 finds no `.wn` and the
   registry is non-empty):
   - Bare id given ⇒ `Get(id)` in each registered project with status `ok`
     (projects whose path/`.wn` is missing are skipped, with a one-line warning on
     stderr).
     - 0 matches ⇒ `item <id> not found in any registered project`.
     - 1 match ⇒ that project's root.
     - \>1 match ⇒ `ambiguous id <id>; use one of: wn:abc123, blog:abc123`.
   - No id given (command would default to current task, or doesn't take an id)
     ⇒ error: `no project in scope; pass <project>:<id> or -p <project>`.
     (Phase 2 adds global-aware behavior for `list`, `next`, `tui`.)
7. If no `.wn` is found and the registry is empty ⇒ existing `ErrNoRoot` message,
   extended with a hint about `wn project add`.

After resolution, the command proceeds exactly as today with the resolved root
(same store, settings merge, worktree/launch behavior). This means
`wn launch wn:abc123`, `wn do wn:abc123`, `wn show`, `wn done`, `wn note add`, etc.
all work from any directory with no per-command logic beyond passing the id through
the resolver.

Commands taking multiple ids (e.g. `depend`, `merge`) must resolve all ids to the
same project; otherwise error `items are in different projects`.

### Out of scope for phase 1

- Global `list` / `next` / `tui` views (phase 2).
- Inbox and `wn move` (phase 3).
- MCP changes. MCP tools already accept `root`; a `project` parameter and
  `proj:id` support can be added later.
- Auto-registration and directory scanning (explicitly rejected).

### Error handling summary

| Situation | Result |
|---|---|
| `projects.json` missing | Empty registry. |
| `projects.json` malformed | Error naming the file. |
| Registered path missing / no `.wn` | `project list` shows `missing`; global lookup skips it with a stderr warning; `-p`/`proj:` targeting it errors. |
| Unknown project in `-p` or `proj:id` | Error listing registered names. |
| Ambiguous bare id in global scope | Error listing qualified candidates. |
| `-p` with `-g` | Error. |
| Multi-id command spanning projects | Error. |

### Testing

Unit (`internal/wn/project_test.go`, resolver tests), using a temp `WN_CONFIG_DIR`
and temp project dirs:

- Registry: load missing/empty/malformed; add (default name, explicit name, invalid
  name, reserved `inbox`, duplicate name, duplicate path, path without `.wn`,
  worktree path resolves to main checkout); rm known/unknown; atomic save.
- `ResolveTarget`: every precedence step; qualified id overrides cwd; `-p` vs
  qualified-id conflict; global 0/1/many matches; missing project skipped; no id in
  global scope; empty registry outside a project ⇒ `ErrNoRoot` with hint.

Integration (`cmd/wn/main_test.go`, running the binary):

- `wn project add/list/rm` happy paths and `--json`.
- From a non-project temp dir: `wn show proj:id`, `wn show id` (auto-global),
  ambiguous id error, `wn -p proj add "..."` creates the item in that project.
- Inside a project with no flags: existing behavior unchanged (covered by the
  existing suite passing).
- `wn launch proj:id` from outside the project uses that project's root
  (with a stub runner command that records its cwd/args).

Verification: `wn verify` (runs `make all`).

### Documentation

README: new "Multiple projects" section (registry, `wn project` commands,
`proj:id`, `-p`/`-g`, scope rules) and rows for `wn project add|rm|list` in the
command table.
