# Multi-project Phase 4 (MCP across projects & polish) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** MCP tools that read and capture across all registered projects, and that write to other projects only when `mcp.cross_project` is enabled. Plus live TUI stars, `wn pick -g`, shell completion, the settings fixes, and a cleanup batch.

**Architecture:**
- **One resolver.** `resolveMCPTarget` replaces `getStoreWithRoot`/`withStore`/`withItem` for every MCP handler. It applies the CLI's addressing (`proj:id`, `project`, own root, global search) plus the write gate.
- **Handler changes.** Handlers switch to two new helpers, `withTarget` and `withTargetItem`, and use the target's bare id for store calls. They render ids with `t.Display(id)`.
- **Polish tasks** are independent CLI/TUI changes.

**Tech Stack:** Go, cobra, bubbletea, modelcontextprotocol go-sdk.

**Spec:** `docs/superpowers/specs/2026-12-01-multi-project-phase4-design.md`

**Base:** `main` at 2ca83b2. Phases 1–3 are merged.

## Global Constraints

- **Code location:** `wn verify` from the worktree cwd. Business logic goes in `internal/wn/`, CLI wiring in `cmd/wn/`. `main.go` stays small. MCP conventions follow CLAUDE.md: user errors are `IsError: true` results, internal errors are bare `error`.
- **Exact strings:**
  - Gate: `cross-project changes are disabled; set mcp.cross_project=true in your user settings to allow`
  - `wn_next` foreign gate: `next item is %s; cross-project changes are disabled; set mcp.cross_project=true in your user settings to allow`
  - `wn_add` bootstrap suffix: ` (created inbox project at %s)`
  - Phase 1 addressing errors are reused verbatim, through `ResolveTarget`/`AvailableRoot`.
- **Setting:** `mcp.cross_project` is the bool `Settings.MCP.CrossProject` (JSON `mcp` → `cross_project`). It is read only via `ReadSettings()` (user files).
- **Own-project calls are unchanged.** MCP calls without the new params, within the own project, keep their output byte-for-byte, with bare ids. Existing MCP tests pass with assertions unchanged. Any test edit is limited to a mechanical signature change.
- **Fixed root:** a fixed-root server (`mcpFixedRoot`) still ignores the request `root`.
- **Test isolation:** tests never touch the real `~/.config/wn`. MCP tests use a temporary `WN_CONFIG_DIR`.

## Review Focus

1. **Write to a foreign project with the setting off.** It must not change anything: no item write and no meta write. Test: Task 3, `TestMCPWriteGateNoSideEffects`. It snapshots `b`'s items dir and meta before and after `wn_done`/`wn_note_add`/`wn_claim` with `b:id`.
2. **Bare id with no own root, matching in two projects.** It returns the phase 1 ambiguity error and writes nothing. Test: Task 1, `TestResolveMCPTargetAmbiguous`.
3. **Fixed-root server called with `root` pointing at another project.** It still uses the fixed root (no foreign access via `root`). Test: Task 1, `TestResolveMCPTargetFixedRootIgnoresRoot`.
4. **Omitted id with `project: b`.** It resolves to `b`'s current item, not the own project's. Test: Task 1, `TestResolveMCPTargetProjectCurrent`.
5. **`wn_add` with `depends_on` naming an item in another project.** It errors and writes nothing, because dependencies never cross projects. Test: Task 2, `TestMCPAddCrossProjectDepRejected`.

---

### Task 1: MCP target resolution and write gate

**Files:**
- Create: `internal/wn/mcp_target.go`, `internal/wn/mcp_target_test.go`
- Modify: `internal/wn/settings.go` (add the `MCP` settings struct and merge it)
- Test helper: add `setupMCPMulti(t)` to `internal/wn/mcp_target_test.go`. It returns `(ctx, session, aDir, bDir, cleanup)`. It uses a temporary `WN_CONFIG_DIR`, two `InitRoot` projects registered as `a` and `b`, each holding `abc123`, with `b` also holding `def456`. The cwd is `aDir`, so the own project is `a`. Follow the session setup in `mcp_test.go:setupMCPSession`.

**Interfaces:**
- Produces:
  - `type MCPSettings struct{ CrossProject bool \`json:"cross_project,omitempty"\` }`, plus `Settings.MCP MCPSettings \`json:"mcp,omitempty"\``. In the merge, `CrossProject` is true if either side is true.
  - `type mcpScope struct{ Root string \`json:"root,omitempty" jsonschema:"..."\`; Project string \`json:"project,omitempty" jsonschema:"Registered project name; or use <project>:<id> in id fields"\` }`, embedded by later tasks in each input struct. Remove the per-struct `Root` fields as each tool converts.
  - `type mcpTarget struct{ Store Store; Root, ID, Project string; Foreign, Global bool }`
  - `func (t mcpTarget) Display(id string) string`: returns `QualifyID(t.Project, id)` when `(t.Foreign || t.Global) && t.Project != ""`, else `id`.
  - `func mcpOwnRoot(scope mcpScope) (string, error)`: the logic of today's `getStoreWithRoot` minus the store. It returns `("", nil)` when there is no own root (cwd not in a project, no fixed root, no `root`). It keeps the error text that wraps the fixed or request root on other failures.
  - `func resolveMCPTarget(scope mcpScope, idArg string, write bool) (mcpTarget, *mcp.CallToolResult, error)`:
    - It returns a non-nil `*mcp.CallToolResult` for user errors: gate, unknown project, ambiguous id, not found.
    - The empty id resolves to the target project's `meta.CurrentID` via `ResolveItemID`, but only when the caller asks for it, so `ID` stays `""` here. Callers that default to current use `withTargetItem`.
  - `func withTarget(ctx context.Context, scope mcpScope, idArg string, write bool, fn func(mcpTarget) (*mcp.CallToolResult, error)) (*mcp.CallToolResult, any, error)`
  - `func withTargetItem(ctx context.Context, scope mcpScope, idArg string, write bool, fn func(mcpTarget, *Item) (*mcp.CallToolResult, error)) (*mcp.CallToolResult, any, error)`. It resolves an empty id to the target's current item, keeping today's text `no id provided and no current task`, and loads the item.
  - `func mcpCrossProjectEnabled() bool`
- Algorithm, following spec precedence:
  1. Compute `own`.
  2. If `idArg` is qualified, `root = reg.AvailableRoot(proj)`. A conflicting `scope.Project` gives the phase 1 text `item id names project %q but --project is %q`, with `project` in place of `--project`, so: `item id names project %q but project is %q`.
  3. Else if `scope.Project` is set, use `AvailableRoot`.
  4. Else if `own != ""`, use `own`.
  5. Else, with a bare id, search globally via `ResolveTarget(TargetOptions{Global: true}, idArg)`. With no id, return `ErrNoProjectInScope` text as an error result.
  6. `Foreign = own == "" || !SameRoot(root, own)`. `Project = reg.NameForRoot(root)`.
  7. If `write && Foreign && !mcpCrossProjectEnabled()`, return the gate error result.

- [ ] **Step 1: Write the failing tests.** These are unit tests on `resolveMCPTarget` and `mcpOwnRoot`, using the multi fixture's env without going through the session.
  - `TestResolveMCPTargetOwnDefault`: with an empty scope and id `abc123`, the root is `aDir`, `Foreign` is false, and `Display("abc123") == "abc123"`.
  - `TestResolveMCPTargetQualified`: `b:def456` resolves to `bDir` with `Foreign` true, `ID == "def456"` and `Display == "b:def456"`.
  - `TestResolveMCPTargetProjectParam`: `Project: "b"` with id `abc123` resolves to `bDir`.
  - `TestResolveMCPTargetProjectCurrent`: `withTargetItem` with `Project: "b"`, an empty id, and b's meta current `def456` resolves to the item `def456`.
  - `TestResolveMCPTargetConflict`: id `a:abc123` with `Project: "b"` returns the conflict error result.
  - `TestResolveMCPTargetGateOff`: id `b:def456` with `write=true` returns exactly the gate error result.
  - `TestResolveMCPTargetGateOn`: write `mcp.cross_project: true` into the user settings first. The same call succeeds.
  - `TestResolveMCPTargetReadForeignAllowed`: `write=false` on `b:def456` succeeds with the setting off.
  - `TestResolveMCPTargetNoOwnRootGlobal`: chdir to a non-project temp dir. Bare `def456` resolves to `b`. Bare `abc123` errors with the ambiguity text (`ambiguous id abc123; use one of: a:abc123, b:abc123`).
  - `TestResolveMCPTargetAmbiguous`: the ambiguity case with `write=true` returns the error and creates no files.
  - `TestResolveMCPTargetFixedRootIgnoresRoot`: `SetMCPFixedRoot(aDir)` with cleanup that resets it, and `Root: bDir`. The resolved root is `aDir`, and `b:def456` is still reachable for reads.
  - `TestMCPSettingsMerge`: `cross_project` true in either the user or the local file means true.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn -run 'ResolveMCPTarget|MCPSettings'`. Expect a compile failure: `undefined: resolveMCPTarget`.

- [ ] **Step 3: Implement** the resolver as specified.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: MCP target resolution with cross-project write gate`.

### Task 2: Read and capture tools

**Files:**
- Modify: `internal/wn/mcp_list.go` (`wn_list`), `internal/wn/mcp_items.go` (`wn_add`, `wn_show`, `wn_item`), `internal/wn/mcp_notes.go` (`wn_note_search`), `internal/wn/mcp_root.go`, `internal/wn/mcp_settings.go` (`wn_settings_get`), `internal/wn/mcp.go` (register `wn_projects`)
- Create: `internal/wn/mcp_projects.go`, `internal/wn/mcp_crossproject_test.go`

**Interfaces:**
- Consumes: Task 1, `NewMultiStore`, `ResolveDefaultProject`, `LoadRegistry`, `ReadSettings`
- Produces:
  - `wn_projects` returns JSON `[{name,path,status,default}]`.
  - `listItemOut.Project string \`json:"project,omitempty"\``
  - `wnListIn.Global bool \`json:"global,omitempty"\``

- [ ] **Step 1: Write the failing tests.** Use `setupMCPMulti` and call the tools through the session.
  - `TestMCPShowForeign`: `wn_show` with `b:def456` returns its description.
  - `TestMCPItemProjectParam`: `wn_item` with `{project:"b", id:"def456"}` works.
  - `TestMCPListGlobal`: `wn_list {global:true}` contains `a:abc123`, `b:abc123` and `b:def456`, each with a `project` field.
  - `TestMCPListProjectParam`: `wn_list {project:"b"}` returns ids in qualified form, because the target is foreign.
  - `TestMCPListOwnUnchanged`: `wn_list {}` returns a bare `abc123` with no `project` key.
  - `TestMCPListNoOwnRootIsGlobal`: from a non-project cwd, `wn_list {}` is global.
  - `TestMCPAddToProject`: `wn_add {project:"b", description:"x"}` succeeds with the setting off. The item lands in bDir, and the reply id is qualified.
  - `TestMCPAddDefaultBootstrap`: from a non-project cwd with no default, `wn_add {description:"x"}` creates the inbox. The reply contains ` (created inbox project at `.
  - `TestMCPAddCrossProjectDepRejected`: `wn_add {project:"b", depends_on:["a:abc123"]}` returns an error result, and b's item count is unchanged.
  - `TestMCPProjects`: the rows include `a` and `b`, and the default flag is shown after `SetUserDefaultProject("b")`.
  - `TestMCPNoteSearchForeign`, `TestMCPRootProjectParam` (`wn_root {project:"b"}` returns bDir), `TestMCPSettingsGetProjectParam`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn -run 'TestMCP(Show|Item|List|Add|Projects|NoteSearch|Root|SettingsGet)'`. Expect FAIL.

- [ ] **Step 3: Implement.**
  - Convert these handlers to `withTarget`/`withTargetItem` with `write=false`. For `wn_add`, `write=false` because capture is always allowed.
  - **`wn_add` resolution:** use `resolveMCPTarget`. On "no project in scope", with no own root, no `project` and no `proj:` context, call `ResolveDefaultProject()`.
  - **`wn_add` dependencies:** `depends_on` entries may be bare (meaning the target project) or qualified. A qualified entry for another project gives an error result: `items are in different projects`.
  - Update the tool descriptions to mention `project`, `proj:id` and `global`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS, with every existing MCP test unchanged.

- [ ] **Step 5: Commit.** Use the message `feat: MCP read and capture tools work across projects`.

### Task 3: Write tools, global `wn_next`, and `wn_move`

**Files:**
- Modify: `internal/wn/mcp_items.go` (done, undone, desc), `internal/wn/mcp_workflow.go` (claim, release, prompt, respond, merge), `internal/wn/mcp_deps.go` (depend, rmdepend, duplicate), `internal/wn/mcp_notes.go` (note add/edit/rm), `internal/wn/mcp_list.go` (next, pick), `internal/wn/mcp_settings.go` (settings_set), `internal/wn/mcp_verify.go`, `internal/wn/mcp.go` (register `wn_move`), `README.md` (MCP section and settings reference)
- Create: `internal/wn/mcp_move.go`
- Test: `internal/wn/mcp_crossproject_test.go`

**Interfaces:**
- Consumes: Task 1, `MoveItem`, `MoveEndpoint`, `NewMultiStore`, `NextUndoneItem`
- Produces:
  - `wnNextIn.Global bool`
  - `wn_move` input `{id, to, drop_deps, root, project}`

- [ ] **Step 1: Write the failing tests.**
  - `TestMCPWriteGateNoSideEffects`: with the setting off, calling `wn_done`, `wn_note_add`, `wn_claim`, `wn_depend` and `wn_settings_set` with `project:"b"` or a `b:` id each returns the exact gate error. A byte comparison of b's `.wn` tree before and after shows it unchanged.
  - `TestMCPDoneForeignWithSetting`: with the setting on, `wn_done b:def456` marks it done in bDir, and the reply says `marked b:def456 done`.
  - `TestMCPDoneOwnUnchanged`: `wn_done abc123` replies `marked abc123 done`. This is the existing text.
  - `TestMCPDependSameProjectRequired`: `wn_depend {id:"b:def456", on:"a:abc123"}` (setting on) gives `items are in different projects`.
  - `TestMCPNextGlobalForeignGated`: from aDir with a's item done, `wn_next {global:true}` gives `next item is b:def456; cross-project changes are disabled; …`, and no meta changes.
  - `TestMCPNextGlobalWithSetting`: the setting on sets b's current to `def456`.
  - `TestMCPMoveIntoForeignAllowed`: `wn_move {id:"abc123", to:"b"}` with the setting off moves a's item to b. The reply uses the same text as the CLI `moved a:abc123 → b:<id>`, and the id changes because b has `abc123`.
  - `TestMCPMoveFromForeignGated`: `wn_move {id:"b:def456", to:"a"}` with the setting off gives the gate error.
  - `TestMCPVerifyForeignGated`: `wn_verify {project:"b"}` with the setting off gives the gate error.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn -run 'TestMCP(WriteGate|DoneForeign|DoneOwn|DependSame|NextGlobal|Move|VerifyForeign)'`. Expect FAIL.

- [ ] **Step 3: Implement.**
  - **Conversion:** convert every listed handler to `withTarget`/`withTargetItem` with `write=true`, using `t.ID` for store calls and `t.Display` in replies.
  - **Second-id tools** (merge, depend, rmdepend, duplicate, prompt's parent):
    - Resolve the second id with `resolveMCPTarget(scope, other, true)`.
    - Require `SameRoot` with the first. A mismatch gives `items are in different projects`.
  - **`wn_next`:**
    - With `global`, use `NewMultiStore(reg, nil)` and `NextUndoneItem`.
    - Find the owner with `RootFor`. If it is foreign and the setting is off, give the foreign-next gate error before writing.
    - Otherwise set the current item in the owner. Claim through the MultiStore.
  - **`wn_move`:** gate on the source only, then call `MoveItem`.
  - **`wn_verify`:** honor the new scope. It previously passed `""` as root, so it ignored `root`; now it uses `withTarget(scope, "", true)`. With an empty scope, its behavior is unchanged.
  - **Descriptions:** update the tool descriptions to mention the gate.
  - **README:** the MCP section covers:
    - `proj:id` / `project`
    - global list/next
    - `wn_projects`, `wn_move`
    - the reach rule and `mcp.cross_project`

    The settings reference row is `mcp.cross_project`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS, with existing tests unchanged.

- [ ] **Step 5: Commit.** Use the message `feat: MCP write tools across projects behind mcp.cross_project`.

### Task 4: Live current-item stars in the TUI

**Files:**
- Modify: `cmd/wn/tui_model.go` (`cmdLoad`), `cmd/wn/tui_update.go` (`tuiLoadedMsg` handler)
- Test: `cmd/wn/tui_global_test.go`

**Interfaces:**
- Produces: `tuiLoadedMsg` gains `currentIDs map[string]string` (global) and `currentID string` (project scope), filled in the `cmdLoad` goroutine.

- [ ] **Step 1: Write the failing tests.**
  - `TestGlobalTUIStarsRefreshOnLoad`: on a global model, write b's meta CurrentID=`def456` after construction. Deliver `m.cmdLoad()()` through `Update`. Then `m.isCurrent(b:def456)` is true.
  - `TestProjectTUICurrentRefreshOnLoad`: the same, in project scope.
  - `TestStaleLoadDoesNotTouchCurrent`: a load message from an old generation changes neither `currentIDs` nor `currentID`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'StarsRefresh|CurrentRefresh|StaleLoadDoesNot'`. Expect FAIL.

- [ ] **Step 3: Implement.** Reuse the per-project meta reading in `loadGlobalMeta`, factoring it so it can run inside the goroutine without mutating the model.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `fix: TUI current-item stars refresh on reload`.

### Task 5: `wn pick -g`

**Files:**
- Modify: `cmd/wn/cmd_list.go` (`runPick`), `README.md`
- Test: `cmd/wn/cmd_global_list_test.go`

**Interfaces:**
- Consumes: `newScopeCtx`, `MultiStore.RootFor`, `wn.PickInteractive(items)`. The picker returns the chosen id. Tests use `WN_PICKER=numbered` (the Makefile sets it) and feed stdin.

- [ ] **Step 1: Write the failing tests.**
  - `TestPickGlobalSetsCurrentInOwningProject`: use `setupTwoProjects` with the cwd outside the projects. Run `pick` with stdin choosing the row for `b:def456`; find its index from the numbered list order the picker prints. b's meta CurrentID becomes `def456`, and the output contains `b:def456`.
  - `TestPickGlobalFilters`: `pick -g --done` lists only done items across projects.
  - `TestPickGlobalDashErrors`: `pick -` outside a project gives the existing `no project in scope` error.
  - `TestPickProjectScopeUnchanged`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run TestPick`. Expect FAIL with `no project in scope` for global.

- [ ] **Step 3: Implement.**
  - With no args in global scope (`newScopeCtx().Multi != nil`), build the candidates from the MultiStore with the same filter functions and pick.
  - Then set the current item via `RootFor`, with a bare id.
  - Print using the existing format, with the qualified id.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** Add one line on `wn pick -g`.

- [ ] **Step 6: Commit.** Use the message `feat: wn pick -g picks across projects`.

### Task 6: Shell completion for projects and ids

**Files:**
- Create: `cmd/wn/completion.go`, `cmd/wn/completion_test.go`
- Modify: `cmd/wn/main.go`. It gets one registration call, `registerCompletions(root)`, defined in `completion.go`, to keep `main.go` small.
- Modify: `README.md`

**Interfaces:**
- Produces:
  - `func completeProjectNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective)`. It returns the registered names with status `ok` that have the prefix `toComplete`, with `ShellCompDirectiveNoFileComp`.
  - `func completeItemIDs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective)`:
    - If `toComplete` contains `:`, it completes `proj:id` for that project's undone items.
    - Else, in project scope, it completes bare undone ids.
    - Else, in global scope, it completes qualified ids.
    - Each candidate is `id\tfirst line of description`, using cobra's description syntax.
  - `func registerCompletions(root *cobra.Command)`. It registers these:
    - `-p` (persistent flag) uses `completeProjectNames`.
    - `move` arg 0 uses ids and arg 1 uses project names.
    - These commands get `ValidArgsFunction = completeItemIDs`: show, done, undone, claim, release, log, launch (for arg 1, or arg 0 when it contains `:`), do, rm, pick, edit, worktree.

    Look the commands up by name on `root`. A missing command is skipped silently, so renames don't panic.

- [ ] **Step 1: Write the failing tests.** Call the functions directly with `setupTwoProjects` and scope set.
  - `TestCompleteProjectNames`: the prefix `b` returns `[b]`.
  - `TestCompleteItemIDsQualifiedPrefix`: `b:` returns `b:abc123\t…` and `b:def456\t…`.
  - `TestCompleteItemIDsGlobal`: outside a project, `""` returns all qualified ids.
  - `TestCompleteItemIDsProjectScope`: in aDir, it returns a bare `abc123\t…`.
  - `TestRegisterCompletionsWires`: after `registerCompletions(newRootCmd())`, `show` has a non-nil `ValidArgsFunction` and `-p` has a completion function.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'Complete|RegisterCompletions'`. Expect a compile failure.

- [ ] **Step 3: Implement.** If some commands are constructed in `newRootCmd`, call `registerCompletions` at the end of `newRootCmd`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS, including `TestMainGoIsSmall`.

- [ ] **Step 5: README.** In the completion section, note that project names and `proj:id` complete.

- [ ] **Step 6: Commit.** Use the message `feat: shell completion for project names and item ids`.

### Task 7: settings fixes

**Files:**
- Modify: `cmd/wn/cmd_util.go` (the `settings edit` flag and `settingsRoot`), `README.md`
- Test: `cmd/wn/cmd_scope_fix_test.go` or a settings test file

**Planning ruling (deviates from the spec):**
- **What the spec says:** keep `--project` as a hidden deprecated alias.
- **Why I'm not:** pflag resolves a local `--project` before the persistent `--project/-p`, so keeping the alias would keep the shadowing bug.
- **What instead:** remove the local `--project` bool outright and add `--project-file`. `wn settings edit --project` then means the global `--project NAME`.
- **Error for old usage:** bare `--project` with no value gets cobra's flag-needs-an-argument error. The README states the rename.

**Interfaces:**
- Produces: `func settingsRoot() (string, error)`. It returns `("", nil)` only when `ResolveTarget` gives `ErrNoProjectInScope` or `ErrNoRoot`, and returns other errors unchanged. All callers propagate the error.

- [ ] **Step 1: Write the failing tests.**
  - `TestSettingsEditProjectFileFlag`: `settings edit --project-file` edits `.wn/settings.json`. Use `EDITOR` set to a script that appends a marker, and assert the project file changed.
  - `TestSettingsEditHonorsProjectFlag`: from outside, `-p b settings edit --project-file` edits `bDir/.wn/settings.json`.
  - `TestSettingsUnknownProjectErrors`: `-p typo settings get sort` gives the unknown-project error listing the registered names.
  - `TestSettingsOutsideProjectFallsBack`: outside any project with no `-p`, `settings get` still reads the user settings, which is existing behavior.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run TestSettings`. Expect FAIL.

- [ ] **Step 3: Implement** as described.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** Document the `settings edit --project-file` rename, and that `-p` works with all settings subcommands.

- [ ] **Step 6: Commit.** Use the message `fix: settings honor -p; settings edit --project-file`.

### Task 8: Cleanup batch

**Files:** as listed per item. Tests sit beside each item.

Each item is small. Write one failing test or assertion per item, then fix it. Commit once at the end with the message `chore: phase 4 cleanup batch`. Items:

1. **`internal/wn/defaultproject.go`: user-local settings.** `SetUserDefaultProject` and `ClearUserDefaultProject` also remove `default_project` from the user-local settings file (`WN_SETTINGS_USER_LOCAL`) when present, so it can't shadow the main file. Test: `TestClearDefaultProjectAlsoClearsLocal`.
2. **`cmd/wn/cmd_project.go` `list`: unreadable settings.** An unreadable or malformed user settings file prints a warning on stderr, `wn: could not read settings: <err>`, and lists with no default. `rm` still errors. Test: `TestProjectListToleratesBadSettings`.
3. **`cmd/wn/tui_model.go`: project label width.** Compute `projectWidth` with `utf8.RuneCountInString`. Test: `TestProjectWidthCountsRunes`.
4. **`cmd/wn/tui_update.go`: surface meta errors.** `addInProject` and the project-scope add set `m.err` when `WithMetaLock` fails, and so does `D` when `metaRootFor` fails after a delete. Test: a meta file made unwritable gives `m.err != nil`. Skip on Windows or when running as root.
5. **`cmd/wn/tui_update.go`: stale error messages.** `tuiErrMsg` carries a `gen`, and stale errors are dropped. Test: `TestStaleErrIgnoredAfterToggle`.
6. **Remove dead code.** Delete `tuiRoot()` and its test (`TestTUIProjectFlagResolvesRoot`). If that test covers `-p` resolution for the TUI, replace it with an equivalent assertion on `newScopeCtx`.
7. **`internal/wn/move_test.go`: missing tests.**
   - `TestMoveDropDepsWithCollision`
   - `TestMoveDropDepsNoLinks` (`DroppedDeps` empty)
   - extra assertions in `TestMoveDropDeps`: the source is deleted and `x` is untouched
8. **`cmd/wn/cmd_add_test.go`.** Add `TestAddGlobalFlagDefaultIsCwdProjectUnqualified`.

- [ ] **Step 1:** Write the failing tests for items 1–5 and confirm they fail. Items 6–8 are deletions or test-only changes.
- [ ] **Step 2:** Implement the fixes.
- [ ] **Step 3:** Run `wn verify`. Expect PASS.
- [ ] **Step 4:** Commit.
