# Multi-project Phase 1 (Registry & Addressing) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let `wn` target any explicitly registered project from any directory via `wn project add|rm|list`, `proj:id` qualified ids, `-p/--project`, `-g/--global`, and automatic global scope outside a project.

**Architecture:** A registry file (`$WN_CONFIG_DIR/projects.json`) maps names to project roots. A single resolver, `wn.ResolveTarget`, turns (scope flags, id argument) into a project root plus a bare id; every CLI command obtains its root through it and then runs exactly as today. No storage format changes.

**Tech Stack:** Go, cobra, existing `internal/wn` file store.

**Spec:** `docs/superpowers/specs/2026-11-30-multi-project-design.md`

## Global Constraints

- Registry path: `$WN_CONFIG_DIR/projects.json` if `WN_CONFIG_DIR` set, else `os.UserConfigDir()/wn/projects.json` (same resolution as `SettingsPath()` in `internal/wn/settings.go:160`).
- Registry JSON shape: `{"projects": {"<name>": {"path": "<abs root>"}}}`. Missing file ⇒ empty registry; malformed ⇒ error naming the file; writes atomic (temp file + rename).
- Project names match `^[a-z0-9][a-z0-9._-]*$`; `inbox` is reserved.
- Qualified id syntax `<project>:<id>`, split on first `:`.
- Resolution precedence: qualified id > `-p` > `-g` > `WN_ROOT` > cwd walk-up > auto-global (registry non-empty) > `ErrNoRoot` + hint (registry empty).
- Error strings (exact):
  - `no project in scope; pass <project>:<id> or -p <project>`
  - `item <id> not found in any registered project`
  - `ambiguous id <id>; use one of: <p1>:<id>, <p2>:<id>` (candidates sorted by project name)
  - `items are in different projects`
  - `--project and --global cannot be used together`
- Behavior inside a project with no flags is unchanged; the existing suite must keep passing.
- Business logic in `internal/wn/`, CLI wiring in `cmd/wn/cmd_<feature>.go` (project CLAUDE.md conventions). Run tests with `wn verify` (runs `make all`); never `go build` to the repo root.
- MCP is out of scope for this phase.

## Review Focus

1. **Inside a registered project, a bare id must not trigger a global search.** `wn show abc123` from inside project A must use A even if project B also has `abc123`. Test added in Task 2 (`TestResolveTarget_cwdBeatsGlobalForBareID`).
2. **A qualified id must win over `WN_ROOT`.** Agents launched by `wn launch` have `WN_ROOT` set, and `wn show other:abc123` should still reach `other`. Test added in Task 2 (`TestResolveTarget_qualifiedBeatsWNRoot`).
3. **Note names containing `:` must not be parsed as qualified ids.** For `wn note show <name>` with one argument, the argument is a name. Test added in Task 5 (`TestNoteShowNameWithColonInProject`).
4. **`wn launch <runner>` outside a project must not report "item <runner> not found".** When the single argument is a runner defined in user settings, the error is the no-project-in-scope message. Test added in Task 6 (`TestLaunchRunnerOnlyOutsideProject`).
5. **`wn add` outside a project with no `-p` must fail without creating `.wn` anywhere.** Test added in Task 4 (`TestAddOutsideProjectErrors`).

---

## File Structure

| File | Responsibility |
|---|---|
| `internal/wn/project.go` (new) | Registry types, load/save, name validation, add/remove/lookup/list |
| `internal/wn/project_test.go` (new) | Registry unit tests |
| `internal/wn/root.go` (modify) | Add `ResolveProjectRoot(dir)`, which applies worktree main-checkout preference from an arbitrary dir |
| `internal/wn/target.go` (new) | `TargetOptions`, `Target`, `SplitQualifiedID`, `ResolveTarget`, error values |
| `internal/wn/target_test.go` (new) | Resolver unit tests |
| `cmd/wn/cmd_project.go` (new) | `wn project add|rm|list` |
| `cmd/wn/cmd_project_test.go` (new) | Integration tests for project commands and cross-project addressing |
| `cmd/wn/main.go` (modify) | `-p/-g` persistent flags, populate scope, register `newProjectCmd()` |
| `cmd/wn/context.go` (modify) | `newCmdCtx` routes through `ResolveTarget`; add `newCmdCtxForID` and `newCmdCtxForIDs` |
| `cmd/wn/cmd_*.go`, `cmd/wn/tui_model.go` (modify) | Replace direct root discovery with the context helpers |
| `README.md` (modify) | Command table rows + "Multiple projects" section |

---

### Task 1: Project registry

**Files:**
- Create: `internal/wn/project.go`, `internal/wn/project_test.go`
- Modify: `internal/wn/root.go` (add `ResolveProjectRoot`), `internal/wn/root_test.go`

**Interfaces:**
- Produces:
  ```go
  const ReservedInboxName = "inbox"
  type RegistryEntry struct { Path string `json:"path"` }
  type Registry struct { Projects map[string]RegistryEntry `json:"projects"` }
  type ProjectStatus struct { Name string `json:"name"`; Path string `json:"path"`; Status string `json:"status"` } // Status: "ok" | "missing"
  func RegistryPath() (string, error)
  func LoadRegistry() (*Registry, error)
  func SaveRegistry(r *Registry) error
  func ValidateProjectName(name string) error
  func (r *Registry) Add(name, dir string) (addedName, root string, err error) // name=="" ⇒ default
  func (r *Registry) Remove(name string) error
  func (r *Registry) Lookup(name string) (root string, err error)           // unknown ⇒ error listing registered names
  func (r *Registry) List() []ProjectStatus                                  // sorted by Name
  func ResolveProjectRoot(dir string) (string, error)                        // in root.go
  ```

- [ ] **Step 1: Write failing tests** in `internal/wn/project_test.go`. Every test does `t.Setenv("WN_CONFIG_DIR", t.TempDir())` and builds project dirs with `InitRoot(t.TempDir())`.
  - `TestRegistryPath_usesWNConfigDir`: path == `filepath.Join(cfg, "projects.json")`.
  - `TestLoadRegistry_missingFileIsEmpty`: no error, `len(r.Projects)==0`.
  - `TestLoadRegistry_malformed`: write `{not json` ⇒ error whose message contains the file path.
  - `TestRegistryAdd_defaultNameIsLowercaseBasename`: dir `.../MyProj` ⇒ addedName `myproj`, root == abs dir.
  - `TestRegistryAdd_explicitName`, `TestRegistryAdd_invalidName` (`"Bad Name"`, `"a:b"`, `"-x"` ⇒ error), `TestRegistryAdd_reservedInbox` (error contains `reserved`).
  - `TestRegistryAdd_invalidDefaultNameSuggestsFlag`: basename `My Proj` ⇒ error contains `--name`.
  - `TestRegistryAdd_duplicateName`, `TestRegistryAdd_duplicatePath` (error contains existing name), `TestRegistryAdd_noWn` (dir without `.wn` ⇒ error).
  - `TestRegistryAdd_subdirResolvesToRoot`: adding `root/sub` registers `root`.
  - `TestRegistryRemove_unknown`: error. `TestRegistrySaveLoad_roundTrip`: Add, Save, Load ⇒ same entries; no leftover temp files in the config dir.
  - `TestRegistryList_statusMissing`: register, then `os.RemoveAll(root/.wn)` ⇒ status `missing`; others `ok`; sorted by name.
  - `TestRegistryLookup_unknownListsNames`: error message contains each registered name.
  - In `root_test.go`: `TestResolveProjectRoot_linkedWorktreePrefersMain`: reuse the existing worktree test setup pattern in `root_test.go` (main repo with `.wn`, linked worktree that has its own `.wn`). `ResolveProjectRoot(worktreeDir)` returns the main repo root.

- [ ] **Step 2: Run to verify failure.** Run: `go test ./internal/wn/ -run 'Registry|ResolveProjectRoot'`. Expected: compile errors for undefined symbols, then (once stubs exist) FAILs.

- [ ] **Step 3: Implement.**
  - `ResolveProjectRoot(dir)`: abs path, then `findRootMainWhenInLinkedWorktree(abs)`; on `ErrNoRoot` fall back to `findRootFrom(abs)`.
  - `Add`: resolve via `ResolveProjectRoot`, validate the name (default `strings.ToLower(filepath.Base(root))`), and compare paths with `pathsEqualForRoot`.
  - `SaveRegistry`: `MkdirAll` the config dir, `os.CreateTemp` in the same dir, write indented JSON, then `os.Rename`.
  - `List` status: `ok` iff `<path>/.wn` is a directory.
  - Initialise `Projects` to a non-nil map on load.

- [ ] **Step 4: Run tests to verify pass.** Same command as Step 2. Expected: PASS.

- [ ] **Step 5: Commit.** `git add internal/wn/project*.go internal/wn/root*.go && git commit -m "Add project registry"`

---

### Task 2: Target resolver

**Files:**
- Create: `internal/wn/target.go`, `internal/wn/target_test.go`

**Interfaces:**
- Consumes: `LoadRegistry`, `(*Registry).Lookup`, `(*Registry).List` (Task 1); existing `FindRootForCLI`, `NewFileStore`, `ErrNoRoot`.
- Produces:
  ```go
  var ErrNoProjectInScope = errors.New("no project in scope; pass <project>:<id> or -p <project>")
  type TargetOptions struct {
      Project string    // -p
      Global  bool      // -g
      Warn    io.Writer // stderr for skipped-project warnings; nil ⇒ io.Discard
  }
  type Target struct {
      Root    string // project root (dir containing .wn)
      ID      string // bare id ("" if none given)
      Project string // registry name if known, else ""
  }
  func SplitQualifiedID(arg string) (project, id string, qualified bool)
  func ResolveTarget(opts TargetOptions, idArg string) (Target, error)
  ```

- [ ] **Step 1: Write failing tests** in `target_test.go`. The helper `setupProjects(t, names...)` sets `WN_CONFIG_DIR`, creates and registers a project per name, and returns a `map[string]root`. Use `t.Chdir(t.TempDir())` to simulate "outside any project", and `t.Setenv("WN_ROOT", "")` by default.
  - `TestSplitQualifiedID`: `"wn:abc123"` ⇒ `("wn","abc123",true)`; `"abc123"` ⇒ `("","abc123",false)`; `"a:b:c"` ⇒ `("a","b:c",true)`.
  - `TestResolveTarget_qualifiedID`: from outside ⇒ Root==roots["a"], ID=="abc123", Project=="a".
  - `TestResolveTarget_qualifiedBeatsCwd`: chdir into project b, `"a:x"` ⇒ root a.
  - `TestResolveTarget_qualifiedBeatsWNRoot`: `WN_ROOT=roots["b"]`, `"a:x"` ⇒ root a.
  - `TestResolveTarget_qualifiedUnknownProject`: error lists registered names.
  - `TestResolveTarget_qualifiedConflictsWithProjectFlag`: `Project:"b"`, `"a:x"` ⇒ error.
  - `TestResolveTarget_projectFlag`: `Project:"a"`, idArg `""` ⇒ root a, ID `""`.
  - `TestResolveTarget_projectAndGlobal`: error equals `--project and --global cannot be used together`.
  - `TestResolveTarget_cwdUnchanged`: inside project a with no flags, `""` ⇒ root a.
  - `TestResolveTarget_cwdBeatsGlobalForBareID`: items `abc123` in a and b, chdir into a, `"abc123"` ⇒ root a.
  - `TestResolveTarget_autoGlobalSingleMatch`: outside, item only in b ⇒ root b, Project `"b"`.
  - `TestResolveTarget_globalFlagInsideProject`: inside a, `Global:true`, item only in b ⇒ root b.
  - `TestResolveTarget_globalNotFound`: error == `item zzz999 not found in any registered project`.
  - `TestResolveTarget_globalAmbiguous`: error == `ambiguous id abc123; use one of: a:abc123, b:abc123`.
  - `TestResolveTarget_globalNoID`: `errors.Is(err, ErrNoProjectInScope)`.
  - `TestResolveTarget_globalSkipsMissingProject`: remove b's `.wn`; item in a ⇒ root a; Warn buffer contains `b`.
  - `TestResolveTarget_emptyRegistryOutsideProject`: `errors.Is(err, ErrNoRoot)` and message contains `wn project add`.
  - `TestResolveTarget_projectFlagMissingPath`: `-p b` after removing b's `.wn` ⇒ error mentioning `b`.

- [ ] **Step 2: Run to verify failure.** Run: `go test ./internal/wn/ -run 'ResolveTarget|SplitQualified'`. Expected: FAIL (undefined).

- [ ] **Step 3: Implement `ResolveTarget`** following the Global Constraints precedence.
  - Steps 4–5 reuse `FindRootForCLI()`.
  - Global lookup iterates `List()`, skips `missing` entries with `fmt.Fprintf(warn, "wn: skipping project %s: %s has no .wn\n", name, path)`, and calls `NewFileStore(path).Get(id)`.
  - Wrap the empty-registry case as `fmt.Errorf("%w (to use wn outside a project, register projects with 'wn project add')", ErrNoRoot)`.

- [ ] **Step 4: Run tests to verify pass.** Same command. Expected: PASS.

- [ ] **Step 5: Commit.** `git commit -m "Add cross-project target resolver"` (adding both files).

---

### Task 3: `wn project add|rm|list`

**Files:**
- Create: `cmd/wn/cmd_project.go`, `cmd/wn/cmd_project_test.go`
- Modify: `cmd/wn/main.go` (add `newProjectCmd()` to `root.AddCommand`), `README.md` (three rows in the command table)

**Interfaces:**
- Consumes: Task 1 registry API.
- Produces: `func newProjectCmd() *cobra.Command`.

- [ ] **Step 1: Write failing integration tests** in `cmd_project_test.go`, using `runCmd` / a `runCmdErr` helper. If no helper exists that returns the error, add one next to `runCmd` in `main_test.go`: `func runCmdErr(t *testing.T, args []string) (string, error)`.
  - `TestProjectAddListRm`: `WN_CONFIG_DIR` temp. `project add <dir> --name foo` prints `registered foo → <dir>`. `project list` contains `foo`, `<dir>` and `ok`. `project rm foo`, then `project list` contains `wn project add` (empty hint), and `<dir>/.wn` still exists.
  - `TestProjectAddDefaultsToCwdProject`: chdir into a project subdir; `project add` with no path registers the root.
  - `TestProjectListJSON`: `--json` parses as `[]wn.ProjectStatus` with one `{foo, dir, ok}`.
  - `TestProjectAddErrors`: no `.wn` ⇒ error; duplicate name ⇒ error.

- [ ] **Step 2: Run to verify failure.** Run: `go test ./cmd/wn/ -run TestProject`. Expected: FAIL (`unknown command "project"`).

- [ ] **Step 3: Implement** the cobra commands:
  - `add [path]` with `--name`: path defaults to `os.Getwd()`; Load, `Add`, then Save.
  - `rm <name>`: Load, `Remove`, then Save.
  - `list` with `--json`: plain output is aligned `name  path  status` lines. When there are no projects, print `no projects registered; use 'wn project add [path]'`.
  - Write output via `cmd.OutOrStdout()`.

- [ ] **Step 4: Run tests to verify pass.** Expected: PASS.

- [ ] **Step 5: Commit** (`cmd/wn/cmd_project*.go`, `main.go`, `main_test.go`, `README.md`): `"Add wn project add/rm/list"`.

---

### Task 4: Scope flags and context plumbing

**Files:**
- Modify: `cmd/wn/main.go`, `cmd/wn/context.go`, `cmd/wn/cmd_list.go` (show, log), `cmd/wn/cmd_done.go` (done, undone), `cmd/wn/cmd_add.go`
- Test: `cmd/wn/cmd_project_test.go`

**Interfaces:**
- Consumes: `wn.TargetOptions`, `wn.ResolveTarget`, `wn.ErrNoProjectInScope` (Task 2).
- Produces (package `main`):
  ```go
  var scopeOpts wn.TargetOptions // reset in newRootCmd, populated in PersistentPreRunE from -p/-g; Warn=os.Stderr
  func newCmdCtx(rootFlag string) (*cmdCtx, error)                  // now: rootFlag!="" as before, else ResolveTarget(scopeOpts, "")
  func newCmdCtxForID(idArg string) (*cmdCtx, string, error)         // returns ctx for resolved root + bare id ("" if idArg=="")
  ```
  Callers keep the existing `wn.ResolveItemID(meta.CurrentID, bareID)` fallback. In global scope, `newCmdCtxForID("")` already returns `ErrNoProjectInScope`, so no global current-task lookup happens.

- [ ] **Step 1: Write failing integration tests** in `cmd_project_test.go`. The helper `setupTwoProjects(t)` creates projects `a` and `b` via `setupWnRoot` (both with item `abc123`), adds item `def456` to b only, registers both, and chdirs into a temp non-project dir.
  - `TestShowQualifiedOutsideProject`: `show b:abc123` succeeds and output contains b's description (give b's `abc123` a distinct description).
  - `TestShowBareIDAutoGlobal`: `show def456` succeeds.
  - `TestShowAmbiguousOutsideProject`: `show abc123` error == `ambiguous id abc123; use one of: a:abc123, b:abc123`.
  - `TestDoneQualified`: `done b:def456`; b's store shows the item Done.
  - `TestBareWnQualified`: `wn b:def456` (runCurrent path) shows the item.
  - `TestProjectFlagAdd`: `-p a add -m "hello"` creates an item in a's store.
  - `TestAddOutsideProjectErrors`: `add -m "x"` from the non-project dir ⇒ `errors.Is(err, wn.ErrNoProjectInScope)`; no `.wn` created in cwd.
  - `TestGlobalFlagInsideProject`: chdir into a; `-g show def456` succeeds.
  - `TestProjectAndGlobalFlags`: `-p a -g show abc123` ⇒ error `--project and --global cannot be used together`.
  - `TestDoneNoIDOutsideProject`: `done` ⇒ `ErrNoProjectInScope`.

- [ ] **Step 2: Run to verify failure.** Run: `go test ./cmd/wn/ -run 'Qualified|AutoGlobal|Ambiguous|ProjectFlag|GlobalFlag|OutsideProject|ProjectAndGlobal'`. Expected: FAIL (unknown flags, not found).

- [ ] **Step 3: Implement the plumbing.**
  - Add `-p/--project` (string) and `-g/--global` (bool) persistent flags on the root.
  - `PersistentPreRunE` sets `scopeOpts`. For picker mode, read settings from `ResolveTarget(scopeOpts,"")`'s root when it resolves, ignoring errors.
  - Note that `settings edit` has a local `--project` bool flag, which shadows the persistent one on that subcommand only. That is acceptable; leave it.
  - Convert `runCurrent`, `show`, `log`, `done`, `undone` to `newCmdCtxForID(explicitID)` and use the returned bare id in place of `explicitID`.
  - `add` keeps `newCmdCtx("")`, which now honors `-p` and errors in global scope.

- [ ] **Step 4: Run tests to verify pass**, then the full suite: `wn verify`. Expected: PASS, and existing tests unaffected.

- [ ] **Step 5: Commit**: `"Add -p/-g scope flags and qualified ids for show/done/undone/log"`.

---

### Task 5: Remaining single-id commands

**Files:**
- Modify: `cmd/wn/cmd_status.go` (status, claim, release, review-ready), `cmd/wn/cmd_util.go` (archive, edit), `cmd/wn/cmd_note.go` (add, show, list, edit, rm), `cmd/wn/cmd_agent.go` (prompt parent-id, respond), `cmd/wn/cmd_list.go` (pick), `cmd/wn/cmd_depend.go` (`resolveTagWid` + tag add/rm/list, `depend list --wid`)
- Test: `cmd/wn/cmd_project_test.go`

**Interfaces:**
- Consumes: `newCmdCtxForID` (Task 4).

- [ ] **Step 1: Write failing tests**, using `setupTwoProjects`, from outside any project:
  - `TestClaimReleaseQualified`: `claim b:def456 --for 1h` (match the existing claim flags) then `release b:def456`; assert via b's store.
  - `TestStatusQualified`: `status review b:def456` ⇒ ReviewReady in b.
  - `TestNoteAddQualified`: `note add foo b:def456 -m bar` ⇒ note present on b's item.
  - `TestNoteShowNameWithColonInProject`: chdir into a; `note add k:v abc123 -m x`, then `note show k:v` (one arg, a name) ⇒ prints `x`, no "unknown project" error.
  - `TestTagAddQualifiedWid`: `tag add urgent --wid b:def456` ⇒ tag on b's item.
  - `TestPickQualified`: `pick b:def456` sets b's `meta.CurrentID` to `def456`, and a's meta is unchanged.

- [ ] **Step 2: Run to verify failure.** Run: `go test ./cmd/wn/ -run 'ClaimRelease|StatusQualified|NoteAddQualified|NoteShowNameWithColon|TagAddQualified|PickQualified'`. Expected: FAIL.

- [ ] **Step 3: Convert each command** to `newCmdCtxForID(<the id argument as currently parsed>)`.
  - Only the value already identified as the id goes through the helper. Note-name and tag-name arguments never do.
  - `resolveTagWid` is replaced by `newCmdCtxForID(p.wid)` + `ResolveItemID`.
  - `pick` with `.`/`-`/no arg keeps using `newCmdCtx("")`.

- [ ] **Step 4: Run tests**, then `wn verify`. Expected: PASS.

- [ ] **Step 5: Commit**: `"Accept qualified ids in remaining single-id commands"`.

---

### Task 6: Multi-id commands, launch/do, TUI root

**Files:**
- Modify: `cmd/wn/context.go`, `cmd/wn/cmd_util.go` (`rm [id ...]`), `cmd/wn/cmd_depend.go` (depend add/rm `--wid` + `--on`), `cmd/wn/cmd_launch.go`, `cmd/wn/cmd_do.go`, `cmd/wn/tui_model.go` (`runTUI` root via `ResolveTarget(scopeOpts,"")`)
- Test: `cmd/wn/cmd_project_test.go`

**Interfaces:**
- Produces:
  ```go
  func newCmdCtxForIDs(idArgs []string) (*cmdCtx, []string, error) // all resolve to same root, else "items are in different projects"; empty strings pass through as ""
  func resolveRunnerAndID(args []string) (cc *cmdCtx, runnerName, workID string, err error) // shared by launch and do
  ```
  Rules for `resolveRunnerAndID`:
  - **2 args:** runner = args[0], cc/id from `newCmdCtxForID(args[1])`.
  - **1 arg containing `:`:** treated as an id.
  - **1 unqualified arg:** first `newCmdCtx("")`. On success, apply today's rule: runner if it's in `cc.Settings.Runners`, else id.
    - If that returns `ErrNoProjectInScope`: when args[0] is a runner in user-level settings (`wn.ReadSettingsInRoot("")`), return `ErrNoProjectInScope`; otherwise `newCmdCtxForID(args[0])`.
  - **0 args:** `newCmdCtx("")`.

- [ ] **Step 1: Write failing tests**, using `setupTwoProjects` from outside any project:
  - `TestDependAddCrossProjectRejected`: `depend add --wid a:abc123 --on b:def456` ⇒ error `items are in different projects`.
  - `TestDependAddQualifiedSameProject`: `depend add --wid b:abc123 --on b:def456` succeeds; dependency recorded in b.
  - `TestRmMultipleQualified`: `rm b:abc123 b:def456` removes both from b; `rm a:abc123 b:def456` ⇒ different-projects error, nothing removed.
  - `TestLaunchQualifiedOutsideProject`: `writeLaunchRunnerSettings(t, roots["b"], "rec", "pwd > <tmpfile>")` (adapt to the helper's signature); `launch rec b:def456` from outside. The recorded cwd is inside b's worktree base, and the item is claimed in b. Mirror the git setup used by the existing `TestLaunch*` tests in `cmd_agent_test.go` (b must be a git repo).
  - `TestLaunchRunnerOnlyOutsideProject`: user settings in `WN_CONFIG_DIR` define runner `rec`; `launch rec` from outside ⇒ `errors.Is(err, wn.ErrNoProjectInScope)`.
  - `TestTUIProjectFlagResolvesRoot`: unit-level test that `runTUI`'s root resolution (extract a `tuiRoot() (string, error)` helper) returns b's root with `scopeOpts.Project="b"`.

- [ ] **Step 2: Run to verify failure.** Run: `go test ./cmd/wn/ -run 'DependAdd|RmMultiple|LaunchQualified|LaunchRunnerOnly|TUIProjectFlag'`. Expected: FAIL.

- [ ] **Step 3: Implement** `newCmdCtxForIDs` and `resolveRunnerAndID`.
  - Replace the duplicated runner/id switch in `runLaunch` and `runDo` with `resolveRunnerAndID`.
  - Convert `rm` and depend add/rm.
  - Route TUI root resolution through `tuiRoot()`.

- [ ] **Step 4: Run tests**, then `wn verify`. Expected: PASS.

- [ ] **Step 5: Commit**: `"Support qualified ids in multi-id commands, launch/do, and TUI -p"`.

---

### Task 7: Documentation and final verification

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Add a "Multiple projects" section to the README.** It covers:
  - the registry location and JSON shape
  - `wn project add|rm|list` (incl. `--name`, `--json`)
  - `proj:id` syntax
  - `-p/--project` and `-g/--global`
  - the precedence list from Global Constraints
  - auto-global outside a project
  - the reserved `inbox` name
  - an example of launching from anywhere: `wn launch tmux-claude wn:abc123`

  Mention `-p`/`-g` in the global flags area if the README has one.

- [ ] **Step 2: Verify.** Run: `wn verify`. Expected: format, lint, coverage, and build all pass.

- [ ] **Step 3: Manual smoke test.** `make build`, then from `$HOME` with a temp `WN_CONFIG_DIR`: `./build/wn project add <this repo> --name wn`, `./build/wn project list`, `./build/wn show wn:<some id>`. Expected: item shown.

- [ ] **Step 4: Commit**: `"Document multi-project usage"`.
