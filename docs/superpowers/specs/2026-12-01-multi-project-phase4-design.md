# Multi-project wn — Phase 4: MCP across projects & polish — design

Date: 2026-12-01
Status: Draft for review (design approved in conversation 2026-12-01)
Parent design: `docs/superpowers/specs/2026-11-30-multi-project-design.md`
Depends on: Phases 1–3. Phase 1 gave `proj:id` and `ResolveTarget`; phase 2 gave
`MultiStore` and the global views; phase 3 gave `default_project`, `MoveItem` and
`wn move`.

## Goal

Let agents use wn across projects through MCP, safely: they can read anywhere and
capture anywhere, and they can change other projects only when you opt in. Phase 4
also clears the polish items left over from phases 1–3.

### Success criteria

- An agent can:
  - list or show items in any registered project
  - add todos to any project, or to the default project
  - list projects

  It needs no extra configuration for any of these.
- With `mcp.cross_project: true`, an agent can also change items in other projects:
  done, claim, notes, move and the rest. Without it, those calls fail with a clear
  message, and its own project works exactly as today.
- Todos that span projects can live in the default project, for example the inbox.
  Any agent can see them, and with the setting enabled any agent can update them.
- The global TUI's current-item stars stay accurate when other processes change a
  project's current item.
- `wn pick -g` works across projects, and shell completion knows project names and
  `proj:id`.
- The parked phase 1 `settings` issues are fixed.

### Decisions

| Question | Decision |
|---|---|
| Agent reach | Reads and capture work in any project. Changes in other projects need the user setting `mcp.cross_project: true`. |
| Addressing | The same as the CLI: `proj:id` in any id field, plus an optional `project` parameter. `root` keeps working. |
| Fixed-root servers (`wn mcp <path>` / `WN_ROOT`) | The fixed root is the agent's **own project**. `proj:id` and `project` can still reach other projects under the reach rule. The fixed root still ignores the request `root` parameter. |
| Cross-project dependencies | Still not supported. A todo that spans projects lives in one project, typically the default project. |
| Out of scope | Agent loops (`wn do --loop`, `wn agent`) that pick work across repos, and rewriting `duplicate-of` notes on move. |

## MCP

### Target resolution (`internal/wn/mcp_target.go`)

```go
type mcpTarget struct {
	Store   Store
	Root    string
	ID      string // bare id ("" if none given)
	Project string // registry name of Root, "" if unregistered
	Foreign bool   // Root is not the server's own project
}

func resolveMCPTarget(ctx context.Context, in mcpScope, idArg string, write bool) (mcpTarget, error)
```

- `mcpScope` is embedded in every tool's input struct:
  ```go
  type mcpScope struct {
  	Root    string `json:"root,omitempty"`    // existing
  	Project string `json:"project,omitempty"` // new
  }
  ```
- **Own root:** `mcpFixedRoot`, else `in.Root`, else the process cwd. This is today's
  `getStoreWithRoot` logic. "Own root" may be absent, for a server started outside
  any project.
- **Precedence:**
  1. `proj:id` in the id argument
  2. `project`
  3. own root
  4. global search for a bare id, when there is no own root (the phase 1 rules,
     including the ambiguity error)

  A `proj:id` that conflicts with `project` gives the phase 1 error text.
- **`Foreign`** is true when the resolved root isn't `SameRoot` as the own root, or
  when there is no own root.
- **The gate:** when `write && Foreign` and the user setting `mcp.cross_project`
  isn't true, return a tool error (`IsError: true`):
  `cross-project changes are disabled; set mcp.cross_project=true in your user settings to allow`.
  Like `default_project`, the setting is read only via `ReadSettings()` (user files).
- Every existing handler that calls `getStoreWithRoot` + `ResolveItemID` switches to
  `resolveMCPTarget`. Omitting the id still means the target project's current item.

### Tool classification

| Class | Tools |
|---|---|
| Read (never gated) | `wn_list`, `wn_show`, `wn_item`, `wn_note_search`, `wn_root`, `wn_settings_get`, `wn_projects` (new) |
| Capture (never gated) | `wn_add` |
| Write (gated when foreign) | `wn_done`, `wn_undone`, `wn_desc`, `wn_claim`, `wn_release`, `wn_next`, `wn_pick`, `wn_depend`, `wn_rmdepend`, `wn_note_add`, `wn_note_edit`, `wn_note_rm`, `wn_duplicate`, `wn_prompt`, `wn_respond`, `wn_merge`, `wn_settings_set`, `wn_verify`, `wn_move` (new) |

- `wn_verify` runs a command in the target project, so it counts as a write.
- `wn_respond` and `wn_prompt` are writes. With the setting enabled, an agent can
  answer prompts in other projects.

### New and changed tools

- **`wn_projects`** (read) returns
  `[{name, path, status, default}]`, the same data as `wn project list --json`.
- **`wn_list`** gains `global bool`:
  - `true` lists every project through `MultiStore`, with qualified ids and a
    `project` field on each item.
  - It is also global automatically when there is no own root and no `project`.
- **`wn_next`** gains `global bool`. It works like `wn next -g`. It is a write, so a
  result in a foreign project needs the setting. If the next item is foreign and the
  setting is off, it returns the gate error naming the item (`next item is <proj:id>;
  cross-project changes are disabled; …`) and doesn't set current anywhere.
- **`wn_add`** with no `project`, no `proj:` context and no own root uses
  `ResolveDefaultProject()`, with the same inbox bootstrap as the CLI. The reply text
  adds `(created inbox project at <path>)` when it bootstraps. With a `project`, it
  adds to that project, which is always allowed.
- **`wn_move`** takes `{id, to, drop_deps, root, project}` and wraps `MoveItem`. It
  is gated if the *source* is foreign. A foreign destination is allowed, as capture.
- **IDs in responses:** when a result's project is foreign, or the call was global,
  the ids are qualified. Own-project results keep bare ids, as today.

### Tool descriptions

Each changed tool's description mentions `proj:id` and `project`. The write tools
mention the `mcp.cross_project` gate.

## Polish

1. **Live current-item stars in the global TUI.** On each load, `cmdLoad` re-reads
   each project's `meta.CurrentID` in the goroutine and returns it in the load
   message. The `tuiLoadedMsg` handler replaces `currentIDs`, subject to the same
   `gen` check. In project scope `currentID` is refreshed the same way.
2. **`wn pick -g`.** In global scope (`-g`, or outside a project), the interactive
   picker lists items from the `MultiStore` with qualified ids and sets current in the
   chosen item's project. `pick -`, `pick .` and `pick <id>` behave as in phase 1.
3. **Shell completion.**
   - `-p/--project` and `wn move`'s second argument complete registered project
     names.
   - Id arguments complete `proj:id` when the typed prefix contains `:`, or when in
     global scope. They complete bare ids in project scope, as today if completion
     exists. Otherwise `proj:id` completion is new.
   - This uses cobra `ValidArgsFunction` / `RegisterFlagCompletionFunc`.
4. **`wn settings edit --project` shadows `-p`.** Rename the local bool flag to
   `--project-file` and keep `--project` as a hidden, deprecated alias for one release.
   The deprecation message is `--project is deprecated for settings edit; use --project-file`.
   `-p NAME` then means "that project" for `settings edit` too. Update the README.
5. **`wn -p typo settings …`** errors with the phase 1 unknown-project message instead
   of falling back to user settings. The fallback to user settings applies only when
   there is no project in scope.
6. **Cleanup batch.** Each item below came from a review. The plan lists them, so you
   can veto any.
   - **Settings file handling:**
     - `SetUserDefaultProject`/`Clear` should handle a `default_project` that is set in
       the user-local settings file.
     - `wn project list` should still work when the user settings file can't be read.
       It should just show no default.
   - **Small TUI fixes:**
     - the TUI's current-project label padding counts runes, so non-ASCII names line up
     - `addInProject` and `D` should report meta errors
     - `tuiErrMsg` should be ignored by the generation check for stale loads, like
       other load results
   - **Dead code:** remove `tuiRoot()` and its test.
   - **Move error message:** when unlinking dependents fails partway through
     `MoveItem`, the error says the destination copy exists.
   - **`wn move` and default-project tests:**
     - `--drop-deps` together with an id collision
     - the delete-failure test is skipped when running as root
     - `-g` where the default project is the cwd's project

## Out of scope

- Cross-repo agent loops.
- Cross-project dependencies.
- Rewriting notes on move.
- Any MCP authentication or authorization beyond the one user setting.

## Testing

MCP (`internal/wn/mcp_*_test.go`, using `setupMCPSession`, a temporary
`WN_CONFIG_DIR` and two registered projects):
- `wn_show` of `b:id` from a session whose own root is `a`: allowed.
- `wn_add` with `project: b`: allowed.
- `wn_add` with no project and no own root: goes to the default, with the bootstrap.
- `wn_done` on `b:id` with the setting off: the gate error, and nothing changes.
- `wn_done` on `b:id` with the setting on: done in `b`.
- `wn_list` with `global: true`: qualified ids and a `project` field.
- `wn_next` with `global` when the item is foreign and the setting is off: the gate
  error, and no meta changes.
- `wn_move` with a foreign source, setting off: gated.
- `wn_move` from own to foreign: allowed.
- `wn_projects`: rows include `default`.
- Fixed-root server: the `root` parameter is still ignored, while `proj:id` reaches
  another project for reads.
- Own-project calls with no new parameters: unchanged output. Existing tests pass
  untouched.

CLI and TUI:
- `pick -g`.
- Completion functions, unit tested by calling them directly.
- `settings edit --project-file` and the deprecated alias.
- `-p typo settings get`.
- Stars refresh: a meta change between loads updates `currentIDs`.
- One test per cleanup item.

## Documentation

- README MCP section: `proj:id` and `project`, global list/next, `wn_projects`,
  `wn_move`, the `mcp.cross_project` setting, and the reach rule.
- Settings reference: `mcp.cross_project`.
- README: `wn pick -g`, shell completion notes, and the `settings edit --project-file`
  rename.
