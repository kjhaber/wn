# Multi-project Phase 2 (Global list & TUI) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `wn list -g`, `wn next -g`, and a global `wn tui` that show and act on items from every registered project, while project-scope behavior stays unchanged.

**Architecture:** A new `MultiStore` implements `wn.Store` over all registered projects and exposes qualified ids (`proj:id`), so existing list, filter, blocked-set, dependents and `SetStatus` code works unchanged. The CLI gains a `newScopeCtx` helper that returns either a normal project `cmdCtx` or a global one backed by a `MultiStore`. The TUI gains global fields, a `project` group mode, a `p` scope toggle, and a project chooser for `a`. Only the few code paths that touch `.wn/meta.json` (current item) or generate ids need per-project routing via `MultiStore.RootFor`/`StoreFor`.

**Tech Stack:** Go, cobra, bubbletea/lipgloss, fsnotify.

**Spec:** `docs/superpowers/specs/2026-11-30-multi-project-phase2-design.md` (read its "Clarifications from planning" section). Parent spec is `docs/superpowers/specs/2026-11-30-multi-project-design.md`.

**Base:** Branch from `multi-project-phase1` (phase 1 code must be present: `ResolveTarget`, `scopeOpts`, `ErrNoProjectInScope`, `Registry`, `setupTwoProjects` test helper).

## Global Constraints

- Verify with `wn verify` (runs `make all`: gofmt check, golangci-lint v2.15.0, coverage tests, build). Run it from the worktree's own cwd, not via `--root`.
- Business logic goes in `internal/wn/`, CLI wiring in `cmd/wn/`. `cmd/wn/main.go` must stay small (`TestMainGoIsSmall`).
- Exact error/message strings (verbatim):
  - `multistore requires qualified id: <id>`
  - `items are in different projects` (reuse the existing `errDifferentProjects` text, defining a `wn`-package equivalent `ErrDifferentProjects`)
  - `no registered projects; use 'wn project add'`
  - `skipped project <name>: missing`
  - `--group project requires global scope (-g)`
  - `--group and --no-group cannot be used together`
  - `invalid --group key %q (use: tags, status, project)`
- Skipped-project stderr warning text is the phase 1 text: `wn: skipping project %s: %s has no .wn\n`.
- Inside a project with no flags, `list`, `next` and `tui` output and behavior are byte-for-byte unchanged (the existing suites must pass untouched).
- Tests never touch the real `~/.config/wn`. `TestMain` already sets `WN_CONFIG_DIR`; tests that register projects use `setupTwoProjects` (cmd) or `t.Setenv("WN_CONFIG_DIR", t.TempDir())` + `Registry.Add` + `SaveRegistry` (internal).
- Current item (`meta.CurrentID`) stays per project and always holds a bare id.

## Review Focus

1. **The same bare id in two projects** (`a:abc123` and `b:abc123`, which is what `setupTwoProjects` builds). Expect them to stay distinct everywhere: list rows, TUI cursor restore, current-item star, done/delete. Tests: Task 1 `TestMultiStoreSameBareIDDistinct`, Task 5 `TestGlobalTUIStarPerProject`.
2. **Blocked indicator in the global view.** An item that depends on an undone item in the same project must show as blocked, which needs qualified `DependsOn` to match qualified ids in `BlockedSet`. Test: Task 1 `TestMultiStoreListQualifiesDeps`, Task 4 `TestGlobalTUIBlockedSet`.
3. **Toggling to global from an unregistered project.** The home project's items are absent from the global view. Expect a hint, not a silent empty list. Test: Task 6 `TestToggleScopeUnregisteredHomeHint`.
4. **Persisted state crossing scopes.** A project-scope state file holding `groupMode: "project"` (hand-edited, or from a bug) must load as `status`. Global state must never be written into a project's `.wn`. Test: Task 4 `TestLoadTUIStateProjectModeNormalizedInProjectScope`, `TestGlobalTUIStatePath`.
5. **`wn list -g --json`** must not error on the *default* project grouping. Explicit `--group` with `--json` still errors as today. Test: Task 2 `TestListGlobalJSONIgnoresDefaultGrouping`.

---

### Task 1: MultiStore

**Files:**
- Create: `internal/wn/multistore.go`, `internal/wn/multistore_test.go`
- Modify: `internal/wn/target.go` (add `ErrDifferentProjects`), `cmd/wn/context.go` (make `errDifferentProjects = wn.ErrDifferentProjects`)

**Interfaces:**
- Produces:
  - `var ErrDifferentProjects = errors.New("items are in different projects")`
  - `func QualifyID(project, id string) string`, which returns `project + ":" + id`
  - `func ItemProject(it *Item) string`, which returns the prefix before the first `:` of `it.ID`, or `""`
  - `type MultiStore struct`, which implements `Store`
  - `func NewMultiStore(reg *Registry, warn io.Writer) (*MultiStore, error)`. It skips projects with status `missing`, writes the phase 1 warning, and records them in `Skipped()`.
  - `func (m *MultiStore) RootFor(qualifiedID string) (root, project, bareID string, err error)`
  - `func (m *MultiStore) Projects() []string`, which returns the available names, sorted
  - `func (m *MultiStore) StoreFor(project string) (Store, error)`, which returns the per-project `FileStore`
  - `func (m *MultiStore) Skipped() []string`, which returns the names skipped by construction or by the most recent `List`
  - `Root()` returns `""`

- [ ] **Step 1: Write the failing tests** in `multistore_test.go`. Use a helper `setupMulti(t) (*MultiStore, aRoot, bRoot string)` that sets `WN_CONFIG_DIR`, makes two `InitRoot` dirs, and registers them as `a` and `b`. Put `abc123` in both, and in `a` put `def456` with `DependsOn: ["abc123"]`.
  - `TestMultiStoreListQualifiesIDs`: the ids from `List()` are exactly `{a:abc123, a:def456, b:abc123}`, with `a` items before `b`.
  - `TestMultiStoreListQualifiesDeps`: `a:def456`.DependsOn == `["a:abc123"]`, and `BlockedSet(list)["a:def456"]` is true.
  - `TestMultiStoreGet`: `Get("b:abc123")` returns the b item with a qualified id. `Get("abc123")` errors with `multistore requires qualified id: abc123`. `Get("zz:abc123")` errors.
  - `TestMultiStoreUpdateItemRoutesAndStrips`: `UpdateItem("a:def456", fn)`. `fn` sees `ID=="a:def456"` and `DependsOn==["a:abc123"]` and sets Description `"x"`. Reading `a` through `NewFileStore(aRoot)` gives Description `"x"`, ID `"def456"` and DependsOn `["abc123"]`, and `b` is unchanged.
  - `TestMultiStorePutAndDelete`: `Put(&Item{ID:"b:fff000",...})` lands in bRoot as `fff000`. `Delete("b:fff000")` removes it. `Put` with a bare id errors.
  - `TestMultiStoreRejectsCrossProjectDep`: `Put` of `a:fff111` with `DependsOn:["b:abc123"]` returns `errors.Is(err, ErrDifferentProjects)`, and nothing is written.
  - `TestMultiStoreSameBareIDDistinct`: after `UpdateItem("a:abc123", set Description "A")`, `Get("b:abc123").Description` is unchanged.
  - `TestMultiStoreSkipsMissing`: register a third project `c` and then `os.RemoveAll` its `.wn`. `NewMultiStore` writes `wn: skipping project c:` to warn, `Projects()` == `[a b]`, and `Skipped()` == `[c]`. Then remove `b`'s `.wn` and call `List()`. It returns only `a` items, warns about `b`, and `Skipped()` == `[b]`.
  - `TestMultiStoreRootFor`: `RootFor("b:abc123")` returns `(bRoot, "b", "abc123", nil)`. A bare id gives the qualified-id error.
  - `TestItemProject`: `"a:x"` → `"a"`, `"x"` → `""`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn -run 'MultiStore|ItemProject'`. Expect a compile failure: `undefined: NewMultiStore`.

- [ ] **Step 3: Implement `multistore.go`.** Items are qualified as shallow copies with a fresh `DependsOn` slice, and the on-disk item is never mutated. Writes strip the qualifiers from a copy. A `DependsOn` entry that is bare, or qualified with the same project, is accepted. A different project gives `ErrDifferentProjects`. A project counts as vanished mid-session when `os.Stat(<root>/.wn)` fails during `List`. `UpdateItem` delegates to the inner store's `UpdateItem`, qualifies the item before the callback, and strips it after.

- [ ] **Step 4: Run the tests to check they pass.** Run `go test ./internal/wn -run 'MultiStore|ItemProject'`, then `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: add MultiStore over registered projects`.

### Task 2: Global `wn list`

**Files:**
- Modify: `cmd/wn/context.go` (`newScopeCtx`), `cmd/wn/cmd_list.go` (runList, grouping, printing), `internal/wn/export.go` (`Project` field), `README.md`
- Test: `cmd/wn/cmd_list_test.go` (or a new `cmd/wn/cmd_global_test.go`), and `internal/wn/export_test.go`

**Interfaces:**
- Consumes: `NewMultiStore`, `ItemProject`, `LoadRegistry`, `ResolveTarget`, `ErrNoProjectInScope`, `scopeOpts`
- Produces:
  - `type scopeCtx struct { *cmdCtx; Multi *wn.MultiStore }`. A non-nil `Multi` means global scope, with `cmdCtx.Store = Multi`, `Root = ""`, and `Settings = ReadSettingsInRoot("")`.
  - `func newScopeCtx() (*scopeCtx, error)`. It calls `ResolveTarget(scopeOpts, "")`. On `errors.Is(err, wn.ErrNoProjectInScope)` it builds the global context with `warn = os.Stderr`. Any other error is returned. Success gives `buildCmdCtx(t.Root)`.
  - `ExportItem.Project string` with the tag `json:"project,omitempty"`, set by `ItemToExportItem` from `ItemProject(it)`
  - `listFlags.noGroup bool` (`--no-group`)

- [ ] **Step 1: Write the failing tests.** All of them use `setupTwoProjects` (cwd is outside the projects, so the scope is auto-global) unless noted.
  - `TestListGlobalGroupedByProject`: `runCmd(list)` output contains the line `--- a ---` before `--- b ---`. The rows contain `a:abc123`, `b:abc123` and `b:def456`. The id column is padded to the longest id: the line for `a:abc123` starts with `"  a:abc123  "`.
  - `TestListGlobalFlagFromInsideProject`: `t.Chdir(aDir)`. `list -g` output contains `b:def456`, while plain `list` output has no `b:def456` and no `---` header.
  - `TestListGlobalNoGroup`: `list --no-group` has no `---` lines and has the 3 qualified rows.
  - `TestListGlobalGroupStatus`: `list --group status` has status headers and qualified ids.
  - `TestListGroupProjectRequiresGlobal`: inside aDir, `runCmdErr(list --group project)` gives the error `--group project requires global scope (-g)`.
  - `TestListGroupAndNoGroupConflict`: gives the error `--group and --no-group cannot be used together`.
  - `TestListGlobalJSONIgnoresDefaultGrouping`: `list --json` succeeds. Decode it, and every item has a qualified `id` and `project` equal to its prefix.
  - `TestListProjectScopeJSONHasNoProjectField`: inside aDir, the `list --json` output does not contain `"project"`.
  - `TestListGlobalSkipsMissingProject`: remove bDir/.wn. `list` still prints `a:abc123`, and stderr contains `skipping project b` (capture stderr the same way the phase 1 tests did. Grep `cmd_project_test.go` for its stderr helper).

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'TestList(Global|GroupProject|GroupAndNoGroup|ProjectScopeJSON)'`. Expect FAIL: `no project in scope` for the global tests, and an unknown flag for `--no-group`.

- [ ] **Step 3: Implement the changes.**
  - `runList` uses `newScopeCtx()`.
  - In global scope the effective group is `flags.group` if set. Otherwise it is `"project"`, unless `--no-group` or `--json` is set.
  - `applyGroupSort`/`itemGroupKey`/`itemGroupHeader` gain a `"project"` case: a stable sort by `ItemProject`, with the header `--- <proj> ---`.
  - `--group project` outside global scope gives an error. Update the invalid-key message.
  - Replace the hard-coded `%-6s` id column in both print paths with `%-*s`, using `idWidth = max(6, longest id)`. Project-scope output is unchanged because ids are 6 chars.
  - `@view` resolution uses `sc.Settings` (user settings in global scope).

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** In "Multiple projects", replace the phase 1 "list/next/tui not aggregated yet" caveat with a `wn list -g` description: grouped by project, `--no-group`, `--group status|tags|project`, and `--json` with the `project` field. Update the command-table row for `list` with `--no-group`.

- [ ] **Step 6: Commit.** Use the message `feat: global wn list across registered projects`.

### Task 3: Global `wn next`

**Files:**
- Modify: `cmd/wn/cmd_list.go` (runNext), `README.md`
- Test: same file as Task 2

**Interfaces:**
- Consumes: `newScopeCtx`, `MultiStore.RootFor`, `wn.NextUndoneItem(store, tag)`, `wn.WithMetaLock`

- [ ] **Step 1: Write the failing tests.**
  - `TestNextGlobalSetsCurrentInOwningProject`: after `setupTwoProjects`, mark `a:abc123` and `b:abc123` done (`runCmd(done, a:abc123)` and the same for b). `next` prints `b:def456`. `wn.ReadMeta(bDir).CurrentID == "def456"`, and `ReadMeta(aDir).CurrentID` is unchanged.
  - `TestNextGlobalClaim`: `next --claim 30m` sets `InProgressUntil` on the item in its own project's file store.
  - `TestNextGlobalNone`: with everything done, the output is `No next task.`.
  - `TestNextProjectScopeUnchanged`: inside aDir, `next` prints an unqualified id.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run TestNext`. Expect FAIL: `no project in scope`.

- [ ] **Step 3: Implement.** In global scope, `NextUndoneItem(sc.Multi, flags.tag)` is the same algorithm as project scope (see spec clarification C2). Write meta via `RootFor`, claim via `sc.Store.UpdateItem(next.ID, ...)`, and print the qualified id.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** Add one line about `wn next -g`.

- [ ] **Step 6: Commit.** Use the message `feat: global wn next sets current in the owning project`.

### Task 4: Global TUI model, grouping and display

**Files:**
- Modify: `cmd/wn/tui_model.go`, `cmd/wn/tui_view.go`, `cmd/wn/tui_update.go` (only the `g` cycle and `esc` default), `cmd/wn/tui_watch.go`, `internal/wn/project.go` (`ConfigDir`)
- Test: `cmd/wn/tui_test.go` (or a new `cmd/wn/tui_global_test.go`)

**Interfaces:**
- Consumes: `MultiStore`, `ItemProject`, `newScopeCtx`, `LoadRegistry`, `SameRoot`
- Produces:
  - `func ConfigDir() (string, error)` in `internal/wn/project.go`. It returns `WN_CONFIG_DIR`, or `<UserConfigDir>/wn`. `RegistryPath` uses it.
  - `const tuiGroupModeProject = "project"`
  - New `tuiModel` fields:
    - `global bool`
    - `multi *wn.MultiStore`
    - `homeRoot string`
    - `projectName string`: the registry name of `root` in project scope, or `""`
    - `currentIDs map[string]string`
    - `projectWidth int`
  - `func newGlobalTUI(multi *wn.MultiStore, homeRoot string, settings wn.Settings, state tuiState) tuiModel`. It reads `currentIDs` from `ReadMeta(StoreFor(p).Root())` for each project. The group mode defaults to `project`.
  - `func (m tuiModel) isCurrent(it *wn.Item) bool`. In project scope it is `it.ID == m.currentID`. In global scope it is `m.currentIDs[ItemProject(it)] == bare(it.ID)`.
  - `func tuiStatePath(root string) (string, error)`. For `root == ""` it returns `<ConfigDir>/tui-state.json`, otherwise `<root>/.wn/tui-state.json`. `loadTUIState(root string, global bool)` and `saveTUIState` use it.
  - `func tuiStartWatcher(dirs ...string) <-chan struct{}`. One fsnotify watcher over every dir that can be added. It returns nil only if none could be added.
  - `func tuiWatchDirs(homeRoot string, reg *wn.Registry) []string`. It returns `homeRoot`'s items dir (if any) plus every `ok` project's items dir, deduplicated by `SameRoot`.
  - `func nextGroupMode(cur string, global bool) string`

- [ ] **Step 1: Write the failing tests.** Build global models with a helper `setupGlobalTUI(t)` that reuses the Task 1 fixture shape through `setupTwoProjects` plus `wn.NewMultiStore`. The tests call `m.store.List()` and set items through the same path `tuiLoadedMsg` uses: `m.Update(tuiLoadedMsg(items))`.
  - `TestGlobalTUIDefaultsToProjectGrouping`: the headers are `▼ a (1)` then `▼ b (2)`, and the collapse keys are `project:a` and `project:b`.
  - `TestGlobalTUIGroupCycle`: `nextGroupMode` gives project→status→tags→none→project when global. In project scope it gives status→tags→none→status, with no project mode.
  - `TestGlobalTUIEscResetsToProjectGrouping`
  - `TestGlobalTUIRowPrefixInStatusMode`: in status mode, the rendered row for `b:def456` contains `"b "` before the description. In project mode it has no prefix.
  - `TestGlobalTUIStarPerProject`: write `a`'s meta CurrentID=`abc123`. `isCurrent` is true for `a:abc123` and false for `b:abc123`.
  - `TestGlobalTUIBlockedSet`: give `b:def456` a dependency on `b:abc123` before loading. `m.blockedSet["b:def456"]` is true.
  - `TestGlobalTUIStatePath`: `tuiStatePath("")` == `$WN_CONFIG_DIR/tui-state.json`. Saving the global model writes there and nothing under aDir/.wn.
  - `TestLoadTUIStateProjectModeNormalizedInProjectScope`: a `.wn/tui-state.json` with `groupMode:"project"` loads as `status` when `global=false`, and stays `project` when `global=true`.
  - `TestGlobalTUIHeaderBadge`: the global header contains `[all:2]`. A project-scope model with `projectName == "a"` contains `[a]`, and an unregistered one contains neither.
  - `TestTUIWatchDirs`: deduplicates the home root when it is also registered, and skips missing projects.
  - `TestNewTUIProjectScopeUnchanged`: the existing `TestNewTUI_*` tests keep passing as they are. This is a check, not a new test.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'GlobalTUI|TUIWatchDirs|LoadTUIState'`. Expect a compile failure: `undefined: newGlobalTUI`.

- [ ] **Step 3: Implement.**
  - **Sorting.** `tuiFilteredSortedItems` with `project` mode does a stable sort by `ItemProject`. The input is already in sort-spec order, so the order within a group is preserved.
  - **Rows.** `tuiBuildRows` gains a `project` case: key `project:<p>`, label `<p>`.
  - **Row prefix.** In global non-project modes, `tuiRenderItemRow` prefixes the project name padded to `m.projectWidth` plus a space, and reduces `available` by the same amount.
  - **Header.** `tuiRenderHeader` takes the scope badge in `tuiHeaderLayout` (`scopeBadge string`).
  - **Group badges.** These show when the mode is not the scope default: `[group:status]` in global, and the existing badges in project scope.
  - **Star and current.** Use `isCurrent` in place of both `it.ID == m.currentID` comparisons (row star and header).
  - **Watchers.** `newTUI` no longer starts a watcher. `runTUI` sets `m.watchCh = tuiStartWatcher(tuiWatchDirs(homeRoot, reg)...)` before `tea.NewProgram`.
  - **runTUI.**
    - It uses `newScopeCtx()`. `Multi != nil` gives `newGlobalTUI`.
    - `homeRoot` comes from `wn.FindRootForCLI()`, with errors ignored.
    - `projectName` is set from the registry entry whose path `SameRoot`s the root.
    - `--reset-state` defaults depend on scope.
    - On quit, it saves to `tuiStatePath(""` if `final.global`, else `final.root)`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS, with every existing TUI test unchanged.

- [ ] **Step 5: Commit.** Use the message `feat: global TUI scope with project grouping`.

### Task 5: TUI actions in global scope

**Files:**
- Modify: `cmd/wn/tui_update.go`, `cmd/wn/tui_model.go` (`cmdLoad` skipped message)
- Test: TUI test file

**Interfaces:**
- Consumes: `MultiStore.RootFor`, `isCurrent`, `currentIDs`
- Produces:
  - `func (m tuiModel) metaRootFor(id string) (root, bareID, project string, err error)`. In project scope it returns `(m.root, id, "", nil)`. In global scope it delegates to `m.multi.RootFor`.
  - `func tuiLaunchArgs(id string) []string`, which returns `[]string{"launch", id}`. `cmdLaunch` uses it.

- [ ] **Step 1: Write the failing tests** on the global fixture.
  - `TestGlobalTUIEnterSetsCurrentInOwningProject`: put the cursor on `b:def456` and press `enter`. `ReadMeta(bDir).CurrentID == "def456"`, a's meta is unchanged, `m.currentIDs["b"] == "def456"`, and the message is `current: b:def456`.
  - `TestGlobalTUIDoneRoutesToProject`: press `x` on `a:abc123`. `a`'s file store shows the item Done, and `b`'s `abc123` is not done.
  - `TestGlobalTUIDeleteClearsOwningProjectCurrent`: with `b` current=`def456`, press `D` on `b:def456`. The item is gone from `b`, b's CurrentID is `""`, and a's meta is unchanged.
  - `TestGlobalTUIEditAndRespondRoute`: call `handleEditor` with the `tuiEditorEdit` action and id `a:abc123`, using a temp file holding `"new text"`. a's item description is `"new text"` and b's is unchanged.
  - `TestTUILaunchArgsQualified`: `tuiLaunchArgs("b:def456")` == `["launch","b:def456"]`.
  - `TestGlobalTUISkippedProjectMessage`: remove bDir/.wn, run `cmdLoad()()` then `Update`. The message is `skipped project b: missing` and the items include only `a`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'GlobalTUI(Enter|Done|Delete|Edit|Skipped)|TUILaunchArgs'`. Expect FAIL: the meta is written to `m.root` (`""`), and the message is missing.

- [ ] **Step 3: Implement.**
  - The `enter` and `D` handlers use `metaRootFor`. In global scope they update `m.currentIDs[project]`, and in project scope `m.currentID`.
  - `x`, `-`, `u`, `e` and `r` already go through `m.store` and need no change beyond what the tests reveal.
  - In the `tuiLoadedMsg` handler, when `m.multi != nil && len(m.multi.Skipped()) > 0`, set `m.msg` to the skipped message. If several projects are skipped, join the names with `, `: `skipped project a, c: missing`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: TUI actions act on the selected item's project in global scope`.

### Task 6: `p` scope toggle

**Files:**
- Modify: `cmd/wn/tui_update.go`, `cmd/wn/tui_model.go`, `cmd/wn/tui_view.go` (help text and compact hints if they list keys)
- Test: TUI test file

**Interfaces:**
- Consumes: `newGlobalTUI`-style setup, `ReadMeta`, `ReadSettingsInRoot`, `NewFileStore`, `NewMultiStore`, `LoadRegistry`
- Produces: `func (m tuiModel) toggleScope() (tuiModel, tea.Cmd)`. It loads items synchronously, by the same path as `cmdLoad`, so the cursor can be restored in the same call.

- [ ] **Step 1: Write the failing tests.**
  - `TestToggleScopeProjectToGlobal`: a project-scope model on aDir with `projectName="a"` and the cursor on `abc123`. After `p`, `m.global` is true, the selected id is `a:abc123`, and the group mode is `project`.
  - `TestToggleScopeGlobalToProject`: a global model with the cursor on `b:def456`. After `p`, `m.global` is false, `SameRoot(m.root, bDir)`, the selected id is `def456`, `m.currentID == ReadMeta(bDir).CurrentID`, and the group mode is `status`. Group mode `tags` stays `tags`.
  - `TestToggleScopeGlobalToProjectNoSelection`: on a header row with `homeRoot=aDir`, it switches to aDir. With `homeRoot=""`, `m.err` is `select an item to switch to its project`.
  - `TestToggleScopeEmptyRegistry`: a project-scope model with an empty registry. `p` sets the message `no registered projects; use 'wn project add'`, and the scope is unchanged.
  - `TestToggleScopeUnregisteredHomeHint`: a project-scope model whose root is not registered, and a registry holding `b`. After `p` the model is global, and the message is `this project is not registered; use 'wn project add' to include it`.
  - `TestTUIHelpContent_ContainsAllShortcuts`: extend the existing test to require `[p]`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'ToggleScope|TUIHelpContent'`. Expect FAIL.

- [ ] **Step 3: Implement.**
  - Project → global builds `m.multi` lazily. If `NewMultiStore` gives `Projects()` empty, show the empty-registry message.
  - Global → project rebuilds `store`, `root`, `settings`, `currentID` and `projectName`. If `projectName` is empty, it uses `homeRoot`'s registry lookup.
  - The help line is `[p]  toggle project / all projects`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: p toggles TUI between project and global scope`.

### Task 7: `a` add with a project chooser, plus docs

**Files:**
- Modify: `cmd/wn/tui_update.go`, `cmd/wn/tui_model.go`, `cmd/wn/tui_view.go` (footer kind `"choose"`), `README.md`
- Test: TUI test file

**Interfaces:**
- Consumes: `MultiStore.StoreFor`, `Projects()`, `wn.GenerateID(store)`. Pass the per-project store: `GenerateID` on the MultiStore would skip its collision check, because a bare `Get` always errors.
- Produces:
  - model fields `choosing bool`, `chooseIdx int`, `lastAddProject string`
  - `tuiEditorMsg.project string`
  - `func (m tuiModel) handleChooseKey(msg tea.KeyMsg) (tuiModel, tea.Cmd)`

- [ ] **Step 1: Write the failing tests.**
  - `TestGlobalTUIAddOpensChooser`: in a global model, `a` sets `m.choosing`. The footer layout kind is `"choose"`, and the footer text is `add to: a  (←/→ choose, enter confirm, esc cancel)`, with the chosen name highlighted. The default is `homeRoot`'s project if it is registered, else `Projects()[0]`.
  - `TestGlobalTUIChooserCycles`: `right`/`l` moves to `b` and wraps. `left`/`h` moves back. `esc` cancels, with `choosing=false` and the message `cancelled`.
  - `TestGlobalTUIAddCreatesInChosenProject`: choose `b` and press enter. This returns an editor cmd; do not run it. Instead call `handleEditor(tuiEditorMsg{action: tuiEditorAdd, project: "b", tmpFile: <file with "hello">})`. A new item with Description `hello` exists in b's file store under a bare 6-hex id. b's meta CurrentID is that id, `m.currentIDs["b"]` is set, `m.lastAddProject == "b"`, and the message is `added: b:<id>`.
  - `TestGlobalTUIAddDefaultsToLastProject`: after the add above, the next `a` preselects `b`.
  - `TestProjectTUIAddUnchanged`: in project scope, `a` does not set `choosing`. This is the existing behavior.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'TUIAdd|Chooser'`. Expect FAIL.

- [ ] **Step 3: Implement.** In `Update`, `choosing` takes key precedence over `filterMode`. Enter calls `openEditor(tuiEditorAdd, "")`, carrying the chosen project into `tuiEditorMsg.project`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** The "Multiple projects" section gains a global TUI paragraph covering:
  - opening it from anywhere or with `-g`
  - `p` toggle
  - project grouping and the `g` cycle
  - star per project
  - launch `>` runs in the item's project
  - `a` chooses a project
  - global TUI state lives in `$WN_CONFIG_DIR/tui-state.json`

  Remove any remaining "not aggregated yet" wording. Add `p` to the TUI key table if the README has one.

- [ ] **Step 6: Commit.** Use the message `feat: TUI add chooses a project in global scope; document global TUI`.
