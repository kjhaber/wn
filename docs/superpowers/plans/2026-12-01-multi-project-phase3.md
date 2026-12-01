# Multi-project Phase 3 (Default project, inbox & triage) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Capture from anywhere into a configurable default project (bootstrapping an `inbox` project on first use), and triage items between projects with `wn move` and the TUI `m` key.

**Architecture:**
- **Default project.** A user-level `default_project` setting names a registered project. `ResolveDefaultProject` reads it, or bootstraps a plain `inbox` project under the wn config dir and registers it. After that the inbox is an ordinary registered project.
- **`wn add`.** It falls back to the default project whenever scope resolution yields no project.
- **Moving items.** `MoveItem` copies the item into the destination store and then deletes it from the source. It handles id collisions, dependencies and the source's current-item pointer.
- **TUI.** The phase 2 footer chooser is generalized so it can serve "add to" and "move to".

**Tech Stack:** Go, cobra, bubbletea/lipgloss.

**Spec:** `docs/superpowers/specs/2026-12-01-multi-project-phase3-design.md`. This includes the planning amendment: `wn project rm` of the default project removes the setting.

**Base:** Branch from `main` after phase 2 (`multi-project-phase2`) has merged. That branch provides `MultiStore`, `ConfigDir`, `newScopeCtx`, the global TUI, and the footer chooser (`choosing`, `chooseIdx`, `lastAddProject`, `handleChooseKey`, footer kind `"choose"`).

## Global Constraints

- **Verification.** Use `wn verify` (`make all`), run from the worktree cwd.
- **Code layout.** Business logic goes in `internal/wn/`, CLI wiring in `cmd/wn/`. Keep `cmd/wn/main.go` small (`TestMainGoIsSmall`). Every new command gets a README update.
- **Exact strings.** Use these verbatim. `<name>` inside quoted `wn settings set ...` hints is literal text.
  - `default project %s is not available (%s); set another with 'wn settings set default_project <name>' or pass -p`. The reason is `not registered` or `path missing`.
  - `a project named inbox already exists at %s; set default_project explicitly`
  - stderr: `created inbox project at %s and set it as default_project (change with 'wn settings set default_project <name>')`
  - `added entry %s:%s` (qualified), or the unchanged `added entry %s`
  - `set %s as default_project`
  - `note: %s was the default project; global capture will recreate an inbox`
  - `item %s is already in %s`
  - `item %s is claimed; release it before moving`
  - `item %s has dependencies (%s); use --drop-deps to unlink and move`. The ids are sorted and joined with `, `.
  - `moved copy written to %s:%s but removing %s:%s failed: %v`
  - `moved %s:%s → %s:%s`
  - `id changed: %s already exists in %s`
  - `no other projects to move to`
  - TUI chooser prompts: `add to:` and `move to:`. The bootstrap choice label is `inbox (new)`.
  - TUI group header suffix: ` (default)`. Help line: `[m]  move to project`.
- **Setting scope.** `default_project` is read only via `wn.ReadSettings()` (user files). A project's `.wn/settings.json` never affects it.
- **Read commands never bootstrap.** Only `wn add`, the TUI `a` key, and `wn project add --default` may create or register the inbox or write the setting.
- **Unchanged behavior.** Inside a project with no flags, all commands behave exactly as today.
- **Current item.** `meta.CurrentID` and `PreviousID` hold bare ids.
- **Test isolation.** Tests isolate `WN_CONFIG_DIR`, which `TestMain` already does. Tests that write settings use the user settings path under that dir.

## Review Focus

1. **`inbox` registered by hand at a different path, with no default set.** Bootstrap must error with the exact conflict message and must not touch the registry or settings. Test: Task 1 `TestResolveDefaultProjectInboxConflict`.
2. **`inbox` already registered at `InboxRoot()` with no default set** (for example after `project rm` cleared the setting and the user re-added it). Bootstrap must just set the default, with no duplicate-registration error. Test: Task 1 `TestResolveDefaultProjectInboxAlreadyRegistered`.
3. **Moving an item that is the source's `PreviousID`, not only its `CurrentID`.** `wn pick -` must not later resolve to a vanished id. Test: Task 4 `TestMoveClearsSourcePrevious`.
4. **`wn add -p <name>` where `<name>` is the cwd's own project.** The output stays unqualified, because the destination is the cwd's project. Test: Task 2 `TestAddProjectFlagSameAsCwdUnqualified`.
5. **A TUI move in global scope where the destination already has the same id.** The cursor must follow the *new* qualified id. Test: Task 7 `TestGlobalTUIMoveCollisionCursorFollows`.

---

### Task 1: Default project setting and resolution

**Files:**
- Create: `internal/wn/defaultproject.go`, `internal/wn/defaultproject_test.go`
- Modify:
  - `internal/wn/settings.go`: add the `DefaultProject` field and merge it in `MergeSettings`
  - `internal/wn/settings_getset.go`: add `SettingsDeleteValue`
  - `internal/wn/project.go`: remove `ReservedInboxName` and its check in `ValidateProjectName`; add `NameForRoot`
  - `internal/wn/project_test.go`: change the reserved-name test to assert that `inbox` is accepted

**Interfaces:**
- Consumes: `ConfigDir()`, `LoadRegistry`, `SaveRegistry`, `(*Registry).Add(name, dir) (addedName, root string, err error)`, `(*Registry).List()`, `InitRoot`, `SameRoot`, `ReadSettings`, `SettingsSetValue(path, key, value)`, `userSettingsPath()`
- Produces:
  - `Settings.DefaultProject string` with JSON `default_project,omitempty`. In `MergeSettings` a non-empty override wins.
  - `func InboxRoot() (string, error)`, which returns `<ConfigDir>/inbox`
  - `type DefaultProject struct{ Name, Root string; Created bool }`
  - `func ResolveDefaultProject() (DefaultProject, error)`
  - `func SetUserDefaultProject(name string) error`, which writes `default_project` into the user settings file
  - `func ClearUserDefaultProject() error`
  - `func SettingsDeleteValue(path, key string) error`. Deleting a missing key or file is a no-op.
  - `func (r *Registry) NameForRoot(root string) string`, which returns `""` if not registered

- [ ] **Step 1: Write the failing tests.** Each one sets `WN_CONFIG_DIR` to `t.TempDir()`.
  - `TestResolveDefaultProjectBootstrap`. With an empty config:
    - `Created == true` and `Name == "inbox"`.
    - `Root` == `InboxRoot()`, and `<Root>/.wn/items` exists.
    - The registry has `inbox` → `Root`.
    - `ReadSettings().DefaultProject == "inbox"`.
  - `TestResolveDefaultProjectSecondCallNotCreated`: the second call returns `Created == false` with the same root.
  - `TestResolveDefaultProjectConfigured`: register project `b`, then `SetUserDefaultProject("b")`. It returns `b` with `Created == false`, and no inbox dir exists.
  - `TestResolveDefaultProjectUnknown`: with the setting `zz`, the error is `default project zz is not available (not registered); set another with 'wn settings set default_project <name>' or pass -p`.
  - `TestResolveDefaultProjectMissingPath`: register `b`, set it as default, then remove `b/.wn`. The error contains `(path missing)`.
  - `TestResolveDefaultProjectInboxRecovery`: bootstrap, then delete the `inbox` registry entry while keeping the dir, with the setting still `inbox`. It re-registers and returns `Created == false`.
  - `TestResolveDefaultProjectInboxConflict`: register a different dir as `inbox`, with no setting. The error is `a project named inbox already exists at <thatpath>; set default_project explicitly`. The registry is unchanged and the setting is still unset.
  - `TestResolveDefaultProjectInboxAlreadyRegistered`: `InitRoot(InboxRoot())` and register it as `inbox`, with no setting. It succeeds, the setting becomes `inbox`, and `Created == false`.
  - `TestResolveDefaultProjectIgnoresProjectSetting`: inside a project whose `.wn/settings.json` has `default_project: "b"`, with no user setting, bootstrap still makes the inbox.
  - `TestSettingsDeleteValue`: deletes a nested key and a top-level key. A missing file is a no-op.
  - `TestValidateProjectNameInboxAllowed`: replaces the old reserved-name test.
  - `TestRegistryNameForRoot`: returns the name for a registered root and `""` otherwise.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn -run 'DefaultProject|SettingsDeleteValue|InboxAllowed|NameForRoot'`. Expect a compile failure: `undefined: ResolveDefaultProject`.

- [ ] **Step 3: Implement.**
  - Follow the spec's numbered resolution exactly.
  - `Created` is true only when this call ran `InitRoot` or `Add` for the inbox, i.e. when it created a dir or a registration.
  - On the not-available path, `<reason>` is `not registered` when the lookup fails and `path missing` when the status is `missing`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: default_project setting with inbox bootstrap`.

### Task 2: `wn add` routes to the default project

**Files:**
- Modify: `cmd/wn/cmd_add.go`, `README.md`
- Test: `cmd/wn/cmd_add_test.go`

**Interfaces:**
- Consumes: `wn.ResolveTarget(scopeOpts, "")` (with `Target.Project`), `ErrNoProjectInScope`, `ErrNoRoot`, `ResolveDefaultProject`, `FindRootForCLI`, `SameRoot`, `buildCmdCtx(root)`
- Produces: nothing new for other tasks

- [ ] **Step 1: Write the failing tests.** Use `t.Setenv("WN_CONFIG_DIR", t.TempDir())`, and `t.Chdir` to a non-project temp dir unless noted. Use `captureStderr` from `cmd/wn/cmd_global_list_test.go` for stderr.
  - `TestAddBootstrapsInbox`, with an empty registry:
    - `runCmd(add -m hello)` stdout matches `^added entry inbox:[0-9a-f]{6}\n$`.
    - stderr contains `created inbox project at`.
    - The item exists in the `InboxRoot()` store.
    - The inbox meta CurrentID is the new bare id.
  - `TestAddSecondTimeNoNotice`: a second add prints no stderr notice.
  - `TestAddToConfiguredDefault`: use `setupTwoProjects`, then `SetUserDefaultProject("b")`. `add -m x` prints `added entry b:<id>` and the item is in bDir.
  - `TestAddGlobalFlagInsideProjectGoesToDefault`: `t.Chdir(aDir)` with the default set to `b`. `add -g -m x` goes to b.
  - `TestAddInsideProjectUnchanged`: `t.Chdir(aDir)`. `add -m x` prints `added entry <id>` unqualified and lands in aDir.
  - `TestAddProjectFlagSameAsCwdUnqualified`: `t.Chdir(aDir)`. `add -p a -m x` prints an unqualified id.
  - `TestAddProjectFlagOtherProjectQualified`: `t.Chdir(aDir)`. `add -p b -m x` prints `added entry b:<id>`.
  - `TestAddDefaultUnavailableErrors`: set the default to `zz`. `runCmdErr(add -m x)` returns the exact not-available error, and no inbox is created.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'TestAdd'`. Expect FAIL: `ErrNoRoot` or `no project in scope`.

- [ ] **Step 3: Implement.**
  - `runAdd` resolves via `ResolveTarget(scopeOpts, "")`.
  - On `ErrNoProjectInScope` or `ErrNoRoot` (`errors.Is`), it uses `ResolveDefaultProject()`. On `Created`, it writes the notice to stderr.
  - Any other error is returned unchanged.
  - The output is qualified, with the project name, exactly when the destination root is not `SameRoot` as `FindRootForCLI()`'s root (errors ignored).

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** Add a "Capturing from anywhere" paragraph in "Multiple projects" covering:
  - the default project
  - the inbox bootstrap and its location
  - `default_project`

  Update the `wn add` command-table row. Add `default_project` to the settings reference.

- [ ] **Step 6: Commit.** Use the message `feat: wn add outside a project captures into the default project`.

### Task 3: `wn project` default marking: `add --default`, `list`, `rm`

**Files:**
- Modify: `cmd/wn/cmd_project.go`, `README.md`
- Test: `cmd/wn/cmd_project_test.go`

**Interfaces:**
- Consumes: `SetUserDefaultProject`, `ClearUserDefaultProject`, `ReadSettings`
- Produces: `wn project list --json` rows gain `"default": true` (`omitempty`). Use a CLI-local struct that embeds or extends `ProjectStatus`; do not change `wn.ProjectStatus`.

- [ ] **Step 1: Write the failing tests.**
  - `TestProjectAddDefault`: `project add <dir> --name p --default` prints `registered p → <path>` and then `set p as default_project`. `ReadSettings().DefaultProject == "p"`.
  - `TestProjectListMarksDefault`: with the default `b`, the text row for `b` shows the name as `b*`. In `--json`, `b` has `"default":true` and `a` has no `default` key.
  - `TestProjectRmDefaultClearsSetting`: with the default `b`, `project rm b` prints `note: b was the default project; global capture will recreate an inbox`. Afterwards `ReadSettings().DefaultProject == ""`.
  - `TestProjectRmNonDefaultNoNote`

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'TestProject(AddDefault|ListMarksDefault|Rm)'`. Expect FAIL: unknown flag `--default`.

- [ ] **Step 3: Implement** the changes above.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** Update the `wn project add`, `list` and `rm` rows.

- [ ] **Step 6: Commit.** Use the message `feat: wn project --default, default marking, rm clears default`.

### Task 4: `MoveItem`

**Files:**
- Create: `internal/wn/move.go`, `internal/wn/move_test.go`

**Interfaces:**
- Consumes: `NewFileStore`, `GenerateID`, `Dependents(store, id)`, `IsInProgress`, `WithMetaLock`, `SameRoot`
- Produces:
  - `type MoveEndpoint struct{ Root, Name string }`. `Name` is used only in messages; callers pass the registry name or, failing that, the root path.
  - `type MoveOptions struct{ DropDeps bool }`
  - `type MoveResult struct{ NewID string; IDChanged bool; DroppedDeps []string }`
  - `func MoveItem(src, dst MoveEndpoint, id string, opts MoveOptions) (MoveResult, error)`. This refines the spec's signature: endpoints carry names, so the messages are exact.

- [ ] **Step 1: Write the failing tests.** Use two `InitRoot` temp dirs, `s` and `d`.
  - `TestMoveKeepsID`:
    - The result has `NewID == id` and `IDChanged == false`.
    - The item is gone from `s` and present in `d`, with the same Description, Created, Tags and Notes.
    - `Updated` has advanced.
    - The last log entry is `{Kind:"moved", Msg:"from s to d"}`.
  - `TestMoveIDCollision`: `d` already has the same id. The result has `IDChanged`, a `NewID` that differs and is 6 hex characters, and `d`'s original item is untouched.
  - `TestMoveClearsSourceCurrent`: when `s` meta CurrentID == id, it is cleared afterwards. `d`'s meta is unchanged.
  - `TestMoveClearsSourcePrevious`: the same, for `PreviousID`.
  - `TestMoveSameProjectErrors`: when src and dst roots are the same, the error is `item <id> is already in d`.
  - `TestMoveClaimedErrors`: with `InProgressUntil` in the future, the error is exact, and nothing is written.
  - `TestMoveWithDepsRefused`: the item depends on `x`, and `y` depends on the item. The error is `item <id> has dependencies (x, y); use --drop-deps to unlink and move`, and nothing is written.
  - `TestMoveDropDeps`: in the same setup with `DropDeps`:
    - The moved item has an empty `DependsOn`.
    - `y.DependsOn` no longer contains id, and `y` gained a log entry `{Kind:"dependency_removed", Msg:"moved to d"}`.
    - `DroppedDeps` == `["x","y"]`.
  - `TestMoveDeleteFailureReportsDuplicate` is only feasible if deletion can be made to fail. Do it by making `s/.wn/items` read-only after the dst write: chmod inside the test via a package-level hook var `moveBeforeDelete func()` that defaults to nil. Assert the error text prefix `moved copy written to d:`. Skip on Windows.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn -run TestMove`. Expect a compile failure: `undefined: MoveItem`.

- [ ] **Step 3: Implement.** Follow the spec's "Procedure" order exactly. All checks happen before the first write.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: MoveItem moves items between projects`.

### Task 5: `wn move` CLI

**Files:**
- Create: `cmd/wn/cmd_move.go`
- Modify: `cmd/wn/main.go` (register the command only), `README.md`
- Test: `cmd/wn/cmd_move_test.go`

**Interfaces:**
- Consumes: `newCmdCtxForID(idArg)` (resolves the source and bare id), `LoadRegistry`, `Registry.Lookup`, `List` (status), `NameForRoot`, `MoveItem`
- Produces: `wn move <id> <project> [--drop-deps]` with `cobra.ExactArgs(2)`

- [ ] **Step 1: Write the failing tests.** Use `setupTwoProjects` (cwd outside the projects).
  - `TestMoveCmdQualified`: `move b:def456 a` prints `moved b:def456 → a:def456`. The item is in aDir and gone from bDir.
  - `TestMoveCmdBareAutoGlobal`: `move def456 a` works the same way.
  - `TestMoveCmdCollision`: `move b:abc123 a`. Both projects have `abc123`, so the output's second line is `id changed: abc123 already exists in a`.
  - `TestMoveCmdUnknownProject`: the error comes from the phase 1 unknown-project path, so it lists `a, b`.
  - `TestMoveCmdDepsRefusedThenDropDeps`: the exact refusal, then success with `--drop-deps`.
  - `TestMoveCmdMissingArgs`: `move b:def456` gives a cobra args error.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run TestMoveCmd`. Expect FAIL: unknown command.

- [ ] **Step 3: Implement.**
  - Resolve the destination with `reg.Lookup` and reuse phase 1's `registryRoot`-equivalent status check. If `registryRoot` is unexported in package `wn`, add an exported `func (r *Registry) AvailableRoot(name string) (string, error)` in `project.go` that wraps it, and make `ResolveTarget` use it.
  - The source label is `NameForRoot(cc.Root)`, or `cc.Root` if that is empty.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** Add the `wn move` command row and a triage paragraph covering the id-collision and `--drop-deps` rules and the not-rewritten-notes limitation.

- [ ] **Step 6: Commit.** Use the message `feat: wn move command`.

### Task 6: Default project first in global views

**Files:**
- Modify:
  - `internal/wn/multistore.go` or a new `internal/wn/projectorder.go`: the ordering helper
  - `cmd/wn/cmd_list.go`: global project grouping
  - `cmd/wn/tui_model.go`: project-mode sort and group header
- Test: `internal/wn/projectorder_test.go`, `cmd/wn/cmd_global_list_test.go`, `cmd/wn/tui_global_test.go`

**Interfaces:**
- Produces:
  - `func ProjectLess(defaultName string) func(a, b string) bool`. The default sorts first, then names ascending.
  - `tuiModel.defaultProject string`, set at construction in both constructors from `wn.ReadSettings()` (errors ignored) and updated by Task 7's bootstrap.

- [ ] **Step 1: Write the failing tests.**
  - `TestProjectLess`: with default `m`, sorting `[a m z]` gives `[m a z]`. With an empty default the order is plain.
  - `TestListGlobalDefaultGroupFirst`: with the default `b`, `--- b ---` precedes `--- a ---`.
  - `TestGlobalTUIDefaultGroupFirstAndLabeled`: with the default `b`, the first header is `▼ b (default) (2)`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./internal/wn ./cmd/wn -run 'ProjectLess|DefaultGroupFirst'`. Expect FAIL.

- [ ] **Step 3: Implement.** Global list uses `wn.ReadSettings().DefaultProject` (user level). The TUI uses `m.defaultProject`.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: Commit.** Use the message `feat: default project listed first in global views`.

### Task 7: TUI `a` defaulting/bootstrap and `m` move

**Files:**
- Modify: `cmd/wn/tui_update.go`, `cmd/wn/tui_model.go`, `cmd/wn/tui_view.go`, `README.md`
- Test: `cmd/wn/tui_global_test.go`

**Interfaces:**
- Consumes:
  - the phase 2 chooser (`choosing`, `chooseIdx`, `handleChooseKey`, footer kind `"choose"`, `lastAddProject`)
  - `ResolveDefaultProject`, `MoveItem`, `MoveEndpoint`, `ProjectLess`, `m.defaultProject`
  - `MultiStore.RootFor`, `StoreFor`, `Projects`, `NameForRoot`
- Produces:
  - `type tuiChooseAction int` with `tuiChooseAdd` and `tuiChooseMove`
  - model fields `chooseAction tuiChooseAction`, `chooseChoices []string` (display labels) and `chooseMoveID string`
  - `const tuiBootstrapChoice = "inbox (new)"`

  The phase 2 chooser's choice list moves into `chooseChoices`, and its footer prompt is chosen by action.

- [ ] **Step 1: Write the failing tests.**
  - `TestGlobalTUIAddPreselectsDefault`: with the default `b`, the first `a` selects `b`, which comes first in the choices.
  - `TestGlobalTUIAddOffersInboxBootstrap`:
    - With no default set, `chooseChoices[0] == "inbox (new)"` and it is preselected.
    - Confirming, then `handleEditor` with add content, runs `ResolveDefaultProject`.
    - The item lands in `InboxRoot()`, and `m.defaultProject == "inbox"`.
    - The next `a` lists `inbox` and no `inbox (new)`.
  - `TestTUIMoveOpensChooserExcludingOwn`: in global scope, `m` on `a:abc123` lists `[b]` with the prompt `move to:`. In project scope (aDir, registry a, b), `m` lists `[b]`.
  - `TestGlobalTUIMoveMovesAndCursorFollows`: on `b:def456`, `m` then enter. The item is now in aDir, the message is `moved b:def456 → a:def456`, and the selected id is `a:def456`.
  - `TestGlobalTUIMoveCollisionCursorFollows`: moving `b:abc123` to `a` selects `a:<newid>`, and the message ends with `→ a:<newid>`.
  - `TestTUIMoveDepsRefused`: the item has a dependency. After `m` and enter, `m.err` contains `use --drop-deps`, and the item has not moved.
  - `TestTUIMoveNoOtherProjects`: with a registry of only `a`, project scope on aDir, `m` gives the message `no other projects to move to`.
  - `TestProjectTUIMoveLeavesList`: in project scope, after moving, the item is no longer in `m.items`.
  - `TestTUIHelpContent_ContainsAllShortcuts`: also requires `[m]`.

- [ ] **Step 2: Run the tests to check they fail.** Run `go test ./cmd/wn -run 'TUIAdd|TUIMove|TUIHelpContent'`. Expect FAIL.

- [ ] **Step 3: Implement.**
  - **Add.** The `a` choices are `Projects()` ordered by `ProjectLess(m.defaultProject)`, with `inbox (new)` prepended when `m.defaultProject == ""` and `inbox` is not registered. Preselect `lastAddProject` if set, else `m.defaultProject`, else index 0.
  - **Move.** The `m` choices are the available registered projects (from `LoadRegistry().List()`, status `ok`) minus the item's own root, ordered by `ProjectLess`.
  - **After a move.** Reload synchronously and `restoreCursor` to the new qualified id in global scope.

- [ ] **Step 4: Run the tests to check they pass.** Run `wn verify`. Expect PASS.

- [ ] **Step 5: README.** In the TUI paragraph, add the `m` key and the `a` defaulting and bootstrap. Add `m` to the TUI key table if one exists.

- [ ] **Step 6: Commit.** Use the message `feat: TUI move key and default-project add`.
