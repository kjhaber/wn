# wn: "What's Next"

CLI for tracking work items locally. Use it from your project directory or from agents (e.g. Cursor, Claude Code) to keep a queue of tasks.

## About
Lately I've been working more and more with LLM coding agents and refining my workflow for using them effectively. (Hello from early 2026.)  I've been composing prompts and keeping todo lists in a plain Markdown file, managing dependencies and grouping items and tracking what's done manually.  That works OK for a small number of items at a time, but an actual tool for tracking work items seemed like a natural next step.  Using a heavyweight issue tracker like GitHub issues or JIRA would be overkill for that when it's just me.

There are tons of other "lightweight todo list" tools like 'wn' out there, some of which are even geared toward agentic workflows.  But in a fit of NIH and because I thought it'd be fun, I used Cursor to create `wn` to fit the way I think and work.  I'm still learning Golang and LLM coding agents like Cursor, so this kind of project is perfect for that.  (The fact that there are tons of other todo list apps out there makes LLM coding agents very good at this kind of program!)

In its current state I already find `wn` useful.  I have ideas to improve it for both human and LLM agents to work with it, and I use `wn` to track those ideas.  For example `wn` has MCP support and a temporary "claim" feature to allow agents to treat the work item list as a queue.  So consider `wn` experimental, but feedback and PRs are welcome.


## Install

```bash
brew install kjhaber/tap/wn
```

Or build from source (requires **Go 1.26** or later):

```bash
go install github.com/kjhaber/wn/cmd/wn@latest
# or clone and build
go build -o wn ./cmd/wn
```

Or use the Makefile: `make build` builds the binary to `build/wn`, `make test` runs tests, and `make` (or `make all`) runs format check, lint, coverage, and build.

## Quick start

```bash
wn init
wn add -m "introduce feature X"
wn list
wn next
wn done abc123 -m "Completed in git commit ca1f722"
```

## Commands

| Command | Description |
|--------|-------------|
| `wn` | Show current task (or suggest `wn pick` / `wn next`) |
| `wn init` | Create `.wn/` in the current directory |
| `wn add -m "..."` | Add a work item (use `-t tag` for tags; omit `-m` to use `$EDITOR`). Outside a project, or with `-g`, adds to the `default_project` (bootstrapping an `inbox` project if unset); `-p NAME` targets a specific project |
| `wn rm [id ...]` | Remove work item(s). Omit id to remove the current task; pass one or more ids to remove those directly. |
| `wn edit <id>` | Edit description in `$EDITOR` |
| `wn tag add <tag-name> [--wid <id>]` | Add a tag. Omit `--wid` to use the current task. Use `-i` to pick items with fzf and toggle the tag on each. |
| `wn tag rm <tag-name> [--wid <id>]` | Remove a tag. Omit `--wid` to use the current task. |
| `wn tag list [--wid <id>]` | List tags on the work item (one per line). Omit `--wid` to use the current task. |
| `wn project add [path] [--name n] [--default]` | Register a project in the global registry (default: the project containing the current directory); `--default` also sets it as `default_project` |
| `wn project rm <name>` | Unregister a project (its files are untouched); clears `default_project` if it was the default |
| `wn project list [--json]` | List registered projects with name, path, and status; the default project is marked `name*` (`"default": true` in JSON) |
| `wn move <id> <project> [--drop-deps]` | Move an item to another registered project (keeps the id unless it collides; refuses claimed items and items with dependencies unless `--drop-deps`) |
| `wn summary` | Show a summary dashboard: aggregate counts by status and by tag. Useful for a quick project health check without scrolling through all items. |
| `wn list [@view]` | List items (default: undone; dependency order). Status column: undone, blocked, claimed, review, prompt, done, closed, suspend. Use `--review-ready`/`--rr` to list only review items; `--done`, `--all`, `--tag x`, `--json` for machine-readable output; `--sort 'updated:desc,priority,tags'` to sort; `--limit N` and optional `--offset N` for a bounded window; `--group tags`, `--group status` or (global scope) `--group project` to display items in labeled sections; `--no-group` disables the default per-project grouping in global scope. Pass `@name` to apply a named view from `settings.json` (e.g. `wn list @agent`). |
| `wn show [id]` | Show a work item (human-readable by default; `--json` for machine-readable; `--plain` for description text only, suitable for pasting into an agent). Omit id for current task. Control fields with `--fields title,body,status,deps,notes,log` or `--all`. |
| `wn depend add --on <id> [--wid <id>]` | Add dependency (rejects cycles). Omit `--wid` for current task. Use `-i` to pick the depended-on item. |
| `wn depend rm --on <id> [--wid <id>]` | Remove dependency. Omit `--wid` for current task. Use `-i` to pick which dependency to remove. |
| `wn depend list [--wid <id>]` | List dependency ids of the work item, one per line. Omit `--wid` for current task. |
| `wn done <id> -m "..."` | Mark complete (use `--force` if dependencies not done) |
| `wn undone <id>` | Mark not complete |
| `wn status <state> [id]` | Set work item status. State: undone, claimed, review, prompt, done, closed, suspend. Omit id for current task. Use `--for 30m` when setting to claimed; `-m "..."` for done/closed/suspend. Use `--duplicate-of <id>` when setting to closed. |
| `wn claim [id] [--for 30m]` | Mark in progress (item leaves undone list until expiry or release). Omit `--for` to use default 1h; optional `--by` for logging. |
| `wn release [id]` | Clear in progress and mark item **review-ready** (excluded from `wn next` and agent claim until you mark done). |
| `wn review-ready [id]` / `wn rr [id]` | Set item to review-ready state directly. |
| `wn next` | Set the first available undone item (dependency order) as current; excludes review-ready and in-progress. Use `--tag <tag>` to filter (or set `next.tag` in settings). Use `--claim 30m` to also claim it. |
| `wn pick [id\|.\|-]` | Interactively choose current task (fzf if available). Pass an id to set current directly. Pass `.` to select the item for the current directory's git branch (useful when switching between worktrees). Pass `-` to switch to the previously selected item (like `git checkout -`). Filter: `--undone` (default), `--done`, `--all`, `--rr`/`--review-ready`. Use `--picker fzf\|numbered` to override picker. With `-g` (or outside any project) the picker lists items across all registered projects with qualified ids and sets current in the chosen item's project. |
| `wn worktree [id]` | Claim a work item, create its branch and git worktree, and print the worktree path to stdout. Omit id to use current task; use `--next` to claim next from the queue. See [Worktree workflow](#worktree-workflow). |
| `wn do [runner] [id]` | Claim a work item, set up its worktree, run the configured runner command, commit any changes, and release. Omit id to use current task; specify a runner name (e.g. `wn do claude`) or omit to use `agent.default`. Use `--next` to claim next from the queue; `--loop` to process items continuously. See [Agent runners](#agent-runners-wn-do-wn-launch). |
| `wn launch [runner] [id]` | Dispatch a work item to an async runner (e.g. tmux window, IDE) and return immediately. Worktree is created and item stays claimed; the agent or user releases it later via `wn release`. Uses `agent.default_launch`. Use `--next` to dispatch next queue item; `--loop` to dispatch items continuously; `--loop -n N` to stop after N dispatches. See [Agent runners](#agent-runners-wn-do-wn-launch). |
| `wn merge <branch> [-m "msg"]` | Squash-merge a feature branch into the current HEAD, record the commit hash as a `wn:commit` note, and mark the associated work item done. Opens `$EDITOR` for the commit message if `-m` is omitted. Use `--dry-run` to preview without making changes. Worktree-aware: git operations run in the main repo root. |
| `wn cleanup set-merged-review-items-done` | Check all review-ready items; mark done if their `branch` note has been merged to the current branch. Use `--dry-run` to preview; `-b main` to check against a specific ref. |
| `wn cleanup close-done-items [--age 30d]` | Close items that have been in **done** state longer than the configured age. Use `--dry-run` to preview. |
| `wn cleanup worktrees` | Remove git worktrees whose associated wn item is done and whose branch has been merged, and delete their branches. Also finds and deletes orphaned branches (no worktree, but done+merged item). Prompts for confirmation before removing. Use `--worktrees-only` to skip branch deletion; `--force` to skip the prompt; `--dry-run` to preview without removing; `--clean-ignored` to also remove gitignored files (build artifacts, temp config) before removal; `-b <ref>` to check against a specific ref instead of HEAD. |
| `wn log <id>` | Show history for an item. |
| `wn prompt [parent-id] -m "question"` | Create a prompt item (a question for the user) and add it as a dependency of the parent. The parent becomes **blocked** until the user responds with `wn respond`. Omit parent-id for current task; omit `-m` to use `$EDITOR`. See [Agent/human prompt workflow](#agenthuman-prompt-workflow). |
| `wn respond [prompt-id] -m "answer"` | Respond to a prompt item: marks it done and stores the answer as a `response` note. Unblocks the parent item. Omit prompt-id for current task; omit `-m` to use `$EDITOR`. |
| `wn note add <name> [id] -m "..."` | Add or update a note by name (e.g. pr-url, issue-number); omit id for current task, omit `-m` to use `$EDITOR`. Names: alphanumeric, /, _, -, up to 32 chars. Special `wn:` names (e.g. `wn:branch`) are reserved for internal use; `wn:branch` auto-detects the current git branch when `-m` is omitted. |
| `wn note list [id]` | List notes on an item (name, created, body), ordered by create time. |
| `wn note show [id] <name>` | Print the raw body of a named note; omit id for current task. Useful for scripting, e.g. `git checkout $(wn note show branch)`. |
| `wn note edit [id] <name> [-m "..."]` | Edit a note by name; omit `-m` to use `$EDITOR` with current body. |
| `wn note rm [id] <name>` | Remove a note by name. |
| `wn note search <name> [value]` | Search all work items for those having a note named `<name>`. If `<value>` is given, only items where the note body exactly matches are returned. Prints `<id>  <first line>` per match. Use `--first` to return only the oldest match (by created time) or `--latest` for the most recently updated. Use `--id-only` to print just the item ID(s), one per line — useful for scripts (e.g. `wn note search wn:branch <branch> --first --id-only`). |
| `wn settings show` | Print the fully merged effective settings as JSON. |
| `wn settings get <key>` | Print the value of a settings key (dot-notation, e.g. `sort`, `runners.tmux-claude.cmd`). Reads merged effective settings; prints raw string for string values, JSON for other types. |
| `wn settings set <key> <value> --scope <scope>` | Write a value to the settings file for the given scope (`user`, `user-local`, `project`, `project-local`). Dot-notation key creates intermediate objects as needed. Value is stored as JSON if valid (e.g. `true`, `42`), otherwise as a string. |
| `wn settings edit [--user\|--user-local\|--project-file\|--project-local]` | Interactively pick a settings file to open in `$EDITOR` (fzf or numbered). Use a flag to skip the picker and open a specific file directly. Missing files are created as `{}` before opening. `--project-file` was formerly `--project`, which now means the global `-p/--project NAME`. |
| `wn root` | Print the absolute path to the main git repository root, worktree-aware. In a linked worktree, resolves to the main repo rather than the worktree directory. Useful in scripts and hooks: `root=$(wn root); git -C "$root" <command>`. |
| `wn verify [--root]` | Run the shell command configured in `settings.verify` (e.g. `make all`, `npm test`). Useful for agents and humans to confirm the build passes. `--root` runs in the main git worktree root instead of cwd, useful when invoked from a linked git worktree or subdirectory. |
| `wn export [-o file] [--undone\|--done\|--all\|--review-ready] [--tag expr] [--sort spec] [--limit N] [--offset N]` | Export items to JSON (stdout if no `-o`). Supports the same selection flags as `wn list`: filter by status, tag (compound `a,b`/`a\|b`), sort, and paginate. |
| `wn import <file>` | Import items from JSON export. When store has items, use `--append` (add/merge) or `--replace` (replace all). |
| `wn mcp` | Run MCP server on stdio (for Cursor and other MCP clients). |
| `wn help` / `wn completion` | Help and shell completion. |

Work item IDs are 6-character hex prefixes (e.g. `af1234`). The tool finds the wn root by walking up from the current directory until it finds a `.wn` directory. If you are in a linked git worktree and the main checkout also has a `.wn`, that main checkout is used (so a secondary `.wn` under the worktree does not shadow the canonical store).

**Work item status:** Each item has one of the following statuses. Use `wn status <state> [id]` to set any state (omit id for current task). `wn done` and `wn undone` are shortcuts for the common cases.

| Status | Description |
|--------|-------------|
| **undone** | Not complete; available for `wn next` and agent claim. Default for new items. |
| **blocked** | Computed—displayed when an undone or claimed item has at least one dependency that is not yet done. Not a stored state; clears automatically when dependencies complete. |
| **claimed** | In progress—someone has claimed it until a duration expires or they run `wn release`. Excluded from `wn next` and claim until expiry. |
| **review** | Work is done but not yet accepted (e.g. PR open). Excluded from `wn next` and claim; use `wn list --rr` to see review items. Set by `wn release` or `wn review-ready` / `wn rr`. Mark **done** when merged or accepted. |
| **prompt** | Awaiting a human response. Set by `wn prompt` (or `wn status prompt`) to create a blocking question for the user. Excluded from `wn next` and agent claim. Resolved by `wn respond`, which marks the item done and stores the answer. |
| **done** | Completed and accepted. Use `wn done` or `wn status done`. |
| **closed** | Completed and closed (e.g. archived). Terminal state. |
| **suspend** | Deferred—not ready to implement or not sure you want to. Like done (excluded from next/claim) but not retired to closed; use for ideas you might revisit. |

**Review-ready:** When you or an agent runs `wn release`, the item is marked *review-ready*: it stays in the list but is excluded from `wn next` and agent claim so it won't be picked again. Use `wn list --rr` to see review-ready items. Mark it done when work is merged (`wn done` or `wn cleanup set-merged-review-items-done`).

## Multiple projects

`wn` can work across several projects from one machine. Register each project once, then address items from anywhere with a qualified id.

**Registry.** `wn project add|rm|list` manage a registry at `$WN_CONFIG_DIR/projects.json` (default: `<user config dir>/wn/projects.json`, e.g. `~/.config/wn/projects.json`):

```json
{"projects": {"wn": {"path": "/Users/me/src/wn"}}}
```

A missing file is an empty registry; a malformed file is an error naming the file. Names must match `^[a-z0-9][a-z0-9._-]*$`; `inbox` is an ordinary name (the auto-created default project uses it).

```bash
wn project add                       # register the project containing cwd (name = directory name)
wn project add ~/src/wn --name wn    # register a path under an explicit name
# on a linked git worktree, add registers the main checkout
wn project list [--json]             # name, path, status
wn project rm wn                     # unregister (files untouched)
```

**Qualified ids and flags.**

- `<project>:<id>` addresses an item in a registered project, e.g. `wn show wn:abc123`. The id is split on the first `:`.
- `-p, --project <name>` runs a command against that project. Omitted ids mean that project's current task.
- `-g, --global` searches every registered project. A bare id is looked up across all of them; if exactly one project has it, it is used. If several do, you get `ambiguous id <id>; use one of: <p1>:<id>, <p2>:<id>` (sorted by project name). If none do: `item <id> not found in any registered project`.
- `-p` and `-g` cannot be combined (`--project and --global cannot be used together`).
- All id-taking commands accept qualified ids, including `wn worktree [id]` and `tag --wid`. `wn settings` honours `-p`/`-g` as well (for example `wn -p b settings set verify "make" --scope project` writes b's `.wn/settings.json`).

**Which project is used** (first match wins):

1. A qualified id (`proj:id`)
2. `-p/--project`
3. `-g/--global`
4. `WN_ROOT`
5. The `.wn/` found by walking up from the current directory
6. Global scope, automatically, when you are outside any project and the registry is non-empty
7. Otherwise the usual "no project found" error, with a hint to run `wn project add`

Inside a project with no flags, nothing changes.

**Global scope.** There is no global current task, so a command that would default to the current task fails with `no project in scope; pass <project>:<id> or -p <project>`. `wn list -g` (or `wn list` outside any project) lists items from all registered projects, with ids shown qualified (`proj:id`). By default the output is grouped by project under `--- proj ---` headers; use `--no-group` for a flat list, or `--group status|tags|project` to choose the grouping (`--group project` requires global scope). With `--json`, each item carries a `project` field and a qualified `id`. Projects whose directory has lost its `.wn` are skipped with a warning on stderr. `wn next -g` (or `wn next` outside any project) picks the next undone item across all registered projects (dependency order, `--tag` honoured), prints its qualified id, and sets it as current in its own project; `--claim` works too.

**Triage with `wn move`.** `wn move <id> <project>` moves an item from the project it is in (bare ids work outside a project; `proj:id` works anywhere) to another registered project, printing `moved b:def456 → a:def456`. The id is kept unless the destination already has that id, in which case a new id is assigned and a second line says `id changed: abc123 already exists in a`. Claimed items cannot be moved (release them first). Items with dependencies or dependents are refused (`item X has dependencies (Y); use --drop-deps to unlink and move`); pass `--drop-deps` to unlink them and move, which also prints `unlinked: <ids>` listing the removed links. Notes such as `duplicate-of`, `wn:branch`, and `wn:commit` are copied as-is and not rewritten, so they may refer to ids or branches in the old project.

**Capturing from anywhere.** `wn add` run outside any project (or with `-g`) writes to the *default project*, named by the `default_project` setting. When `default_project` is unset, the first such `wn add` bootstraps an ordinary project called `inbox` in the wn config dir (`$WN_CONFIG_DIR/inbox`, default `~/.config/wn/inbox`), registers it, sets `default_project: inbox`, and prints a notice on stderr. Output ids are qualified (`added entry inbox:abc123`) whenever the item lands outside the project you are in. If the default project is not registered or its path is missing, `wn add` fails with a message naming the fix (`wn settings set default_project <name>`) rather than creating anything; `-p <name>` always overrides. `default_project` is read only from user-level settings (a project's `.wn/settings.json` never affects it).

**Multi-id commands** (`rm`, `depend add/rm`) require all ids to be in the same project, otherwise: `items are in different projects`. An omitted `--wid` means the current task of the project in scope (cwd or `-p`) and must be in the same project as the other ids. `wn rm` with several ids checks that all exist before deleting any.

**Launch from anywhere.** `wn launch` and `wn do` accept qualified ids, so you do not need to be in the project:

```bash
wn launch tmux-claude wn:abc123
wn do wn:abc123
```

**Global TUI.** `wn tui` opens the TUI for the project you are in; run it outside any project, or with `-g`, to see all registered projects at once, and use `wn tui -p NAME` for a specific project. `esc` resets the view (filter, status filter, grouping, collapsed groups, help) to its defaults; when the view is already at its defaults, `esc` shows `Press Esc again to exit` for one second, and a second `esc` in that time quits (`q` and `ctrl+c` quit at once). `X` closes the selected item with an optional reason: type it on the `close <id>, reason:` footer line, then press `enter` to close (an empty reason is fine) or `esc` to cancel. The reason is recorded in the item's log, as with `wn status closed -m`, and closed items show `✗` in the list. Press `p` inside the TUI to toggle between the current project and global scope. In global scope items are grouped by project (`g` cycles project, status, tags, none), ids are shown qualified, and each project has its own current item, marked with a star. Actions (`enter` to set current, `e` edit, `x` done, `>` launch, etc.) act on the selected item's own project, and `>` runs the launch command in that item's project directory. When grouped by project, every available project gets a group, shown as `name (0)` when it has no items (or none that pass the current filter), with the default project (`default_project`) first. When no default is set and no `inbox` project exists, an `inbox (new) (0)` group is pinned at the top. `a` (add) adds to the project you are on: the selected item's project, or the project whose group header is selected, in any group mode; on `inbox (new)` it first creates the inbox project, registers it and sets it as `default_project`. Where the selection implies no project (a status or tag header, or an empty list), `a` falls back to the chooser. `A` always shows the chooser line, `add to: <name>`; use left/right (or `h`/`l`) to pick a project, `enter` to confirm and `esc` to cancel. The chooser lists the default project first (or `inbox (new)` while no default is set) and preselects the project you last added to, else the default project, else the project you started in, else the first choice. In project scope `A` adds like `a`. `m` (move) opens the same chooser with `move to: <name>`, listing every other available project (default first); `enter` moves the selected item (like `wn move`, refused if the item has dependencies, with a message suggesting `wn move --drop-deps <src>:<id> <dst>`, or if it is claimed, with a message to release it first) and shows `moved <src>:<id> → <dst>:<newid>`. In project scope the item leaves the list; in global scope the cursor follows it to its new project. Global TUI state (group mode, filters) is stored in the wn config dir (`$WN_CONFIG_DIR`, default `~/.config/wn`) as `tui-state.json`.

## Shell completion

```bash
# zsh
wn completion zsh > "${fpath[1]}/_wn" && compinit

# bash
wn completion bash > /etc/bash_completion.d/wn  # or ~/.local/share/bash-completion/completions/wn
```

Completion covers subcommands and flags, plus registered project names (for `-p`/`--project` and the destination of `wn move`) and item ids. Ids complete as bare ids inside a project (or with `-p NAME`) and as `project:id` outside a project or with `-g`; typing `proj:` completes that project's undone ids. Candidates show the first line of the description.

## MCP server

To use wn from Cursor (or another MCP client), add an MCP server that runs `wn mcp`. The process runs only while the client is connected—no long-lived daemon.

**Project root and guardrail:** You can lock the server to a single project so MCP callers cannot access other `.wn` directories:

- **Spawn-time argument:** `wn mcp /path/to/project` — the server uses that path as the project root and ignores the per-request `root` parameter.
- **Environment variable:** Set `WN_ROOT` to the project root before starting. Same guardrail.

If neither is set, each tool accepts an optional `root` argument; if omitted, the server finds the wn root from the process cwd.

TL;DR: For Cursor set `~/.cursor/mcp.json` to
```json
{
  "mcpServers": {
    "wn": {
      "command": "wn",
      "args": ["mcp", "${workspaceFolder}"]
    }
  }
}
```

Tools: `wn_add`, `wn_list`, `wn_done`, `wn_undone`, `wn_desc`, `wn_show`, `wn_item`, `wn_claim`, `wn_release`, `wn_next`, `wn_pick`, `wn_root`, `wn_depend`, `wn_rmdepend`, `wn_note_search`, `wn_note_add`, `wn_note_edit`, `wn_note_rm`, `wn_duplicate`, `wn_prompt`, `wn_respond`, `wn_merge`, `wn_verify`, `wn_projects`, `wn_move`. Use `wn_item` with a required id to get full item JSON and notes. For `wn_claim`, omit `for` to use default 1h so agents can renew without losing context. For `wn_next`, pass optional `tag` to return the next undone item with that tag, and optional `claim_for` to atomically claim it. For `wn_list`, pass `limit` and optional `offset` or `cursor` for a bounded window. For `wn_add`, pass optional `depends_on` (array of item IDs) to preserve queue order. Use `wn_note_search` to find items by note name/value (returns JSON array of `{id, description}`; supports `first`/`latest` to limit to one result). Use `wn_duplicate` to mark an item as a duplicate of another (sets status to closed, adds `duplicate-of` note). Use `wn_prompt` to create a blocking question for the user (adds a prompt item as a dep of the parent); use `wn_respond` to answer it and unblock the parent. Use `wn_merge` with `branch` and `message` to squash-merge a feature branch, record the commit hash, and mark the item done atomically; pass `dry_run: true` to preview. Use `wn_pick` with an item id to set it as the current task, or pass `"."` to select the item whose `wn:branch` note matches the current git branch. Use `wn_root` to get the main git repository root as JSON `{"root": "/absolute/path"}`; worktree-aware, resolves to the main repo even when called from a linked worktree. Use `wn_verify` to run the project's configured verify command (settings.verify); returns JSON with stdout, stderr, and exit_code. By default runs in the MCP server's cwd; set `at_root: true` to run in the main git worktree root instead (equivalent to `wn verify --root`). Read and capture tools (`wn_list`, `wn_show`, `wn_item`, `wn_note_search`, `wn_root`, `wn_settings_get`, `wn_add`) accept `project` (a registered project name) and `<project>:<id>` ids; `wn_list` also takes `global: true` and is global when the server is outside any project. Items in other projects come back with qualified ids. `wn_add` outside any project captures to the default project (bootstrapping the inbox if needed); `depends_on` ids must be in the same project. Use `wn_projects` to list registered projects as `[{name,path,status,default}]`. Write tools (`wn_done`, `wn_undone`, `wn_desc`, `wn_claim`, `wn_release`, `wn_next`, `wn_pick`, `wn_depend`, `wn_rmdepend`, `wn_note_add`, `wn_note_edit`, `wn_note_rm`, `wn_duplicate`, `wn_prompt`, `wn_respond`, `wn_merge`, `wn_settings_set`, `wn_verify`) accept the same `project` parameter and `<project>:<id>` ids, but changing another project is gated by the user setting `mcp.cross_project` (see below). `wn_next` takes `global: true` to choose the next item across all registered projects; if that item is in another project and the setting is off, it returns an error naming the item (`next item is b:def456; cross-project changes are disabled; ...`) and changes nothing. `wn_depend`, `wn_rmdepend`, `wn_duplicate` and `wn_prompt` require both items to be in the same project (`items are in different projects`); an unqualified `on` id is taken to be in the first item's project. `wn_move` takes `{id, to, drop_deps}` and moves an item to another registered project, with the same rules and reply text as `wn move`.

**Agent reach and `mcp.cross_project`.** By default an MCP agent can *read* and *capture* (`wn_add`) in any registered project, but can only *change* items in its own project. Writes that target another project fail with `cross-project changes are disabled; set mcp.cross_project=true in your user settings to allow`, without touching anything. Moving an item from your own project into another project (`wn_move`) is allowed, since it only adds to the destination; moving an item out of another project is a change and is gated. `wn_verify` counts as a write because it runs a command in the target project. The setting is read only from user-level settings files, never from a project's `.wn/settings.json`. `mcp.*` settings cannot be changed over MCP (`wn_settings_set` refuses them in every scope); only the user can set them, with `wn settings set`. **Limit of the gate:** on a server without a fixed root, the request `root` parameter selects the agent's own project and is not gated, so the gate is a hard boundary only for fixed-root servers (`wn mcp <path>` / `WN_ROOT`) and for calls that do not pass `root`.

More broadly, the gate guards against mistakes and accidental cross-project changes, not against an agent deliberately working around it: agents with shell access, or that can otherwise run commands, are not contained. `mcp.*` and `verify` cannot be changed over MCP (`wn_settings_set` refuses both in every scope), so an agent cannot enable the gate or plant a command for `wn_verify` that way.

## Settings

Settings are loaded in order (later files override earlier ones, field by field):

1. **User settings** — `~/.config/wn/settings.json` (macOS/Linux default, override with `WN_SETTINGS_USER`)
2. **User-local settings** — optional machine-local overrides; set `WN_SETTINGS_USER_LOCAL` to enable
3. **Project settings** — `.wn/settings.json` in your project root
4. **Project-local settings** — `.wn/settings.local.json` (gitignored; personal project overrides)

To use separate shared and machine-local user settings files (e.g. dotfiles + local overrides):

```sh
export WN_SETTINGS_USER="$HOME/.config/wn/settings.json"
export WN_SETTINGS_USER_LOCAL="$HOME/.config-local/wn/settings.json"
```

Missing files are silently skipped. Use `wn settings show` to see the merged effective settings, `wn settings get <key>` to read a specific key, `wn settings set <key> <value> --scope <scope>` to write a key to a specific file, and `wn settings edit` to open any of these files in `$EDITOR`. All settings subcommands (`show`, `get`, `set`, `edit`) honor `-p NAME` (and fail on an unknown project name); outside any project they fall back to user settings.

```json
{
  "sort": "tags,priority,updated,alpha",
  "picker": "fzf",
  "verify": "make all",

  "next": {
    "tag": "agent"
  },

  "worktree": {
    "base": "../worktrees",
    "branch_prefix": "keith/",
    "default_branch": "main",
    "claim": "2h"
  },

  "runners": {
    "cursor": {
      "cmd": "cursor agent --print --trust --approve-mcps \"{{.Prompt}}\""
    },
    "claude": {
      "cmd": "claude {{.ResumeFlag}} --print --dangerously-skip-permissions \"{{.Prompt}}\""
    },
    "tmux-claude": {
      "cmd": "tmux new-window -c {{.Worktree}} 'claude -p \"{{.Prompt}}\"'"
    }
  },

  "agent": {
    "default": "cursor",
    "default_launch": "tmux-claude",
    "delay": "10s",
    "poll": "60s"
  },

  "show": {
    "default_fields": "title,body,deps,notes"
  },

  "cleanup": {
    "close_done_items_age": "30d"
  },

  "views": {
    "agent": "--tag agent --sort priority",
    "review": "--review-ready --group status",
    "all": "--all --group status"
  }
}
```

| Key | Description |
|-----|-------------|
| `sort` | Default sort order for `wn list`, `wn pick`, and interactive lists. See [Sort order](#sort-order). |
| `picker` | Interactive picker: `"fzf"` (always use fzf), `"numbered"` (always use numbered list), or omit for auto-detect (fzf if in PATH). Overridden by `--picker` flag or `WN_PICKER` env var. |
| `default_project` | Name of the registered project that receives `wn add` when no project is in scope (user-level settings only; auto-set to `inbox` on first global add). |
| `mcp.cross_project` | When `true`, MCP agents may change items in projects other than their own (write tools with `project` or `<project>:<id>`, `wn_next` with `global`, `wn_move` out of another project, `wn_verify` and `wn_settings_set` on another project). Default `false`. User-level settings only; a project's `.wn/settings.json` never affects it. |
| `verify` | Shell command to run for `wn verify` (e.g. `"make all"`, `"npm test"`). Set at project level for project-specific build/test commands. |
| `next.tag` | Only consider items with this tag when selecting the next item (`wn next`, `wn worktree --next`, `wn do --next/--loop`). Overridden by `--tag` flag. |
| `worktree.base` | Base directory for git worktrees. Default: parent of the main worktree. |
| `worktree.branch_prefix` | Prefix for generated branch names (e.g. `"keith/"` → `keith/wn-abc123-add-feature`). |
| `worktree.branch_template` | Go template for the branch base name. Vars: `{{.ID}}`, `{{.Slug}}`. Default: `wn-{{.ID}}-{{.Slug}}`. Set to `{{.Slug}}` to omit `wn` and the item ID from branch names entirely. The `branch_prefix` is applied before the result. |
| `worktree.default_branch` | Override default branch detection (e.g. `"main"`). |
| `worktree.claim` | How long to claim an item when setting up a worktree (e.g. `"2h"`). |
| `runners.<name>.cmd` | Command template for a named runner. `{{.Prompt}}`, `{{.Worktree}}`, `{{.Branch}}`, `{{.ItemID}}`, `{{.ResumeFlag}}`, and `{{.SessionID}}` are available. `{{.ResumeFlag}}` expands to `--resume <session-id>` if a `claude-session` note exists on the item, or `""` if not—enabling automatic session resume. |
| `runners.<name>.prompt` | Per-runner prompt template (default `{{.Description}}`). Fields: `{{.ItemID}}`, `{{.Description}}`, `{{.FirstLine}}`, `{{.Worktree}}`, `{{.Branch}}`. |
| `agent.default` | Default runner name for `wn do` (sync). |
| `agent.default_launch` | Default runner name for `wn launch` (async). |
| `agent.delay` | Delay between items in loop mode (e.g. `"10s"`). |
| `agent.poll` | Poll interval when the queue is empty (e.g. `"60s"`). |
| `agent.commit_template` | Go template for auto-commit messages generated by `wn do`. Vars: `{{.ID}}`, `{{.FirstLine}}`. Default: `wn {{.ID}}: {{.FirstLine}}`. Set to `{{.FirstLine}}` to omit `wn` references from commit messages. |
| `show.default_fields` | Default fields for `wn show` / bare `wn`. Comma-separated from: `title`, `body`, `status`, `deps`, `notes`, `log`. |
| `cleanup.close_done_items_age` | Default age threshold for `wn cleanup close-done-items` (e.g. `"30d"`). Accepts `d`, `h`, `m`, `s`. |
| `views.<name>` | Named filter+sort+group combo for `wn list @name`. Value is a flags string (e.g. `"--tag agent --sort priority --group status"`). Supports `--tag`, `--sort`, `--group`, `--done`, `--undone`, `--all`, `--json`, `--limit`, `--offset`. |

All `worktree.*` settings are shared by `wn worktree`, `wn do`, and `wn launch`. Runners and views are merged by key between user and project settings (project overrides same-named entries, unique keys from each are preserved). CLI flags override settings.

## Worktree workflow

`wn worktree` claims a work item, creates its branch and git worktree, and prints the worktree path to stdout. Human-readable info (item id, title, branch) goes to stderr. This makes it easy to script:

```bash
# Claim a specific item and open it in a new tmux window
WORKTREE=$(wn worktree abc123)
tmux new-window -c "$WORKTREE" "cursor $WORKTREE"

# Claim current task
WORKTREE=$(wn worktree)

# Claim next item from the queue
WORKTREE=$(wn worktree --next)
```

**Flags:** `--next` claims the next undone item (respects `next.tag` from settings; override with `--tag`). `--claim <duration>` overrides `worktree.claim`. `--branch-prefix`, `--worktree-base` override the corresponding settings. `--branch <slug>` overrides the auto-generated slug (the full branch name is built via `worktree.branch_template`).

**After the work is done:** run `wn release [id]` to mark the item review-ready (or `wn done` if you want to skip review). The worktree stays until you remove it — `git worktree remove <path>`.

**Branch notes:** The worktree path is derived from the branch name, which is stored as a `wn:branch` note on the item. On a subsequent run the same branch and worktree are reused. To use a specific branch, set the `wn:branch` note before running: `wn note add wn:branch -m "my-branch-name"` (or omit `-m` to auto-detect from the current git branch).

**Switching between worktrees:** When you `cd` into a worktree (e.g. after `wn launch` opens a tmux window), run `wn pick .` to re-select the associated work item as current. This looks up the current git branch and finds the item whose `wn:branch` note matches.

## Agent runners (`wn do`, `wn launch`)

Runners are named command profiles defined in `settings.runners`. Each runner has a `cmd` template (and optionally a `prompt` template). You can define as many as you like and switch between them by name.

### `wn do` — sync runner

For unattended, automated agent runs. Requires `agent.default` to be set in settings (or pass a runner name explicitly).

**`wn do [runner] [id]`** runs the full flow for one item then exits: claim → worktree → run agent → commit any uncommitted changes → release. Omit id to use the current task. Omit runner to use `agent.default`; pass a runner name (e.g. `wn do claude`) to override.

**`wn do --next`** claims the next undone item from the queue, runs the full flow, then exits. Fails immediately if the queue is empty.

**`wn do --loop`** loops continuously, picking the next item each time. When the queue is empty it waits and polls. Interrupted by Ctrl-C. Use `-n N` to stop after N items.

**Flow per item:**
1. Atomically claim the next undone item (filtered by `next.tag` if set).
2. Create a git worktree and branch (name generated from `worktree.branch_template`, default `wn-<id>-<slug>`; or reuse the branch from the item's `wn:branch` note).
3. Record the branch name as a `wn:branch` note on the item.
4. Run the runner's `cmd` in the worktree with `WN_ROOT` set to the main repo, so the subagent's `wn mcp` uses the same queue.
5. Stage and commit any uncommitted changes with a message from `agent.commit_template` (default: `wn <id>: <first line of description>`).
6. Release the claim: if the item is now blocked (e.g. the agent created prompt dependencies via `wn prompt`), only the claim is cleared—the item stays undone until deps resolve. Otherwise the item is marked review-ready.
7. Leave the worktree in place. Remove it later with `wn cleanup worktrees` once the item is done and the branch is merged, or with `git worktree remove <path>`.
8. Wait `agent.delay`, then loop.

**Configuration example** (in `~/.config/wn/settings.json`):
```json
{
  "next": { "tag": "agent" },
  "worktree": { "claim": "2h", "branch_prefix": "keith/" },
  "runners": {
    "cursor": { "cmd": "cursor agent --print --trust --approve-mcps \"{{.Prompt}}\"" },
    "claude": { "cmd": "claude {{.ResumeFlag}} --print --dangerously-skip-permissions \"{{.Prompt}}\"" }
  },
  "agent": { "default": "cursor", "delay": "60s", "poll": "60s" }
}
```

Then: `wn do --loop` (uses `cursor`), `wn do claude --next` (uses `claude` for one item), `wn do --loop -n 5` (at most 5 items).

**Subagent contract:** The agent runs in the worktree with `WN_ROOT` pointing at the main repo. It should implement the work, optionally add follow-up items via `wn` MCP, and call `wn_release` (or `wn release`) when done. The runner will commit any remaining uncommitted changes automatically.

### `wn launch` — async dispatch

For interactive workflows: open a tmux window, launch an IDE, or any command that should run in the background while you continue working.

**`wn launch [runner] [id]`** sets up the worktree and fires the runner's `cmd` without waiting. The item stays claimed; the agent (or you) releases it later via `wn release` or `wn_release`. Omit runner to use `agent.default_launch`.

**`wn launch --next`** dispatches the next undone item from the queue. Fails immediately if the queue is empty.

**`wn launch --loop`** continuously dispatches items from the queue, polling when empty.

**`wn launch --loop -n N`** dispatches N items then exits.

The worktree is kept after `wn launch`. Remove it later with `wn cleanup worktrees` once the item is done and the branch is merged, or with `git worktree remove <path>`.

**Example:** with `tmux-claude` configured as `default_launch`:
```bash
wn launch               # dispatches current item to a new tmux window
wn launch cursor        # uses cursor runner instead
wn launch --next        # dispatches next queue item
wn launch --loop        # dispatches items continuously (one tmux window per item)
wn launch --loop -n 3   # dispatches next 3 items then exits
```

In `wn tui`, press `>` to launch the selected item using `agent.default_launch`.

All git commands and agent invocations are logged with timestamps to stderr.

### Agent/human prompt workflow

Agents sometimes need input before they can continue—a clarifying question, a design decision, or a credential they cannot self-provide. The prompt workflow lets a background agent pause and surface that question to you without blocking other queue items.

**How it works:**

1. **Agent asks a question** — inside `wn do` / `wn launch`, the agent calls `wn prompt` (or via MCP if you wire it up) to create a new *prompt* item and add it as a dependency of its own work item:
   ```
   wn prompt abc123 -m "Should the retry logic use exponential backoff or fixed delay?"
   ```
   This creates a prompt item (e.g. `def456`), sets it to *prompt* status, and adds it as a dep of `abc123`. When the agent finishes its current turn, `wn do` detects that `abc123` is now blocked and clears the claim without marking review-ready—so it stays in the undone queue, blocked.

2. **You see it in `wn list`** — `abc123` shows as *blocked*; `def456` shows as *prompt*. Use `wn show def456` to read the question.

3. **You respond** — run `wn respond def456 -m "Use exponential backoff, cap at 60s"`. This marks `def456` done (unblocking `abc123`) and stores the answer as a `response` note.

4. **Agent resumes** — `abc123` is no longer blocked. On the next `wn do` run it is picked up normally. Configure your runner with `{{.ResumeFlag}}` to automatically resume the prior Claude Code session:
   ```json
   "cmd": "claude {{.ResumeFlag}} --print --dangerously-skip-permissions \"{{.Prompt}}\""
   ```
   If the agent stored its session ID in a `claude-session` note, `{{.ResumeFlag}}` expands to `--resume <id>`; otherwise it is empty and the agent starts fresh.

**Prompt state** is excluded from `wn next` and agent claim (agents don't accidentally pick up their own questions). A prompt item can be transitioned to any other status freely—use `wn status undone def456` if you want to re-open it as a regular task instead.

### Tags and suspend

- **Tags:** Add tags when creating items (`wn add -t priority:high -m "..."`) or after (`wn tag add priority:high`). Filter with `wn list --tag priority:high`, `wn next --tag agent`, or MCP `wn_list` / `wn_next`. Set `next.tag` in settings to permanently scope which items `wn next` and `wn do` consider.
- **Suspend:** For items you might revisit but don't want in the active queue, use `wn status suspend [id] -m "reason"`. Suspended items are excluded from `wn next` and agent claim but stay visible in `wn list`.
- **Dependencies:** When adding follow-up items via MCP, use `wn_add` with `depends_on` (e.g. current task id) to preserve queue order without a separate `wn_depend` call.

## Sort order and grouping

List order and fzf pick order are controlled by:

- **`wn list --sort '...'`** — Comma-separated sort keys; each key may be suffixed with `:asc` or `:desc`. Keys: `created`, `updated`, `priority` (backlog order), `alpha` (description), `tags`. Example: `wn list --sort 'updated:desc,priority,tags'`.
- **`sort` in settings** — Applies to `wn list` when `--sort` is not given, and to fzf/numbered lists for `wn pick`, `wn tag add -i`, and `wn depend -i`.

When no sort preference is set, `wn list` uses dependency order (topological) for undone items.

**Grouping** (`--group <key>`) splits the list into labeled sections. Items are sorted by the group key first, then rendered with a `--- section ---` header between groups:

- `--group tags` — groups by tag set. Items with the same tags appear together; items with no tags are collected under `(no tags)`. Example header: `--- #agent ---`, `--- #agent #backend ---`, `--- (no tags) ---`.
- `--group status` — groups by computed status (e.g. `--- undone ---`, `--- blocked ---`, `--- done ---`).
- `--group project` — global scope only: groups by project (`--- proj ---`); this is the default for `wn list -g`. Use `--no-group` to turn it off.

`--group` is incompatible with `--json`. Example: `wn list --all --group status`.

## Optional: fzf for interactive commands

If `fzf` is in your `PATH`:
- **`wn pick`** uses it for fuzzy selection of the current task.
- **`wn tag add -i <tag>`** uses fzf with multi-select; selected items have the tag toggled.
- **`wn depend add -i`** uses fzf to pick the depended-on item.
- **`wn depend rm -i`** uses fzf to pick which dependency to remove.

Without fzf, a numbered list is shown instead. Picker behavior can be controlled at three levels (highest priority wins):

1. **`WN_PICKER` env var** — `WN_PICKER=numbered` forces numbered list; `WN_PICKER=fzf` forces fzf. Useful for CI scripts.
2. **`--picker` flag** — `wn pick --picker numbered` or `wn pick --picker fzf`. Applies to any command for that invocation.
3. **`picker` in settings** — Set `"picker": "fzf"` or `"picker": "numbered"` in `~/.config/wn/settings.json`. Omit (or set to `""`) for auto-detect.

## Testing

```bash
make          # runs fmt, lint, cover, build (cover uses WN_PICKER=numbered)
go test ./...
go test ./internal/wn/... -cover   # aim for 80%+ coverage
```

When running tests, set `WN_PICKER=numbered` (or use `make test` / `make cover`) so interactive pick uses the numbered list and tests do not block on fzf.

Development follows red/green TDD: write tests first, see expected failures, then implement.

## License

MIT
