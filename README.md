```
         /\
        /  \
       / /\ \
      /_/  \_\        f a c e t
      \ \  / /
       \ \/ /         one task, many repositories,
        \  /          one disposable view
         \/
```

# facet

**Task-scoped workspaces over many git repositories.** A workspace is a directory
that assembles several repositories into one view for one task — and because its
whole layout is declared in `.workspace.json`, the directory is regenerable from
the manifest. Nothing about it is precious.

That is the core, and it stands on its own: no GitHub, no issues, no agents — just
a clean way to lay several repositories side by side and rebuild them anywhere. The
issue-driven features further down grew on top of it and became mainstays, but the
workspace is the thing.

```
~/Workspaces/
  delivery/               # a long-lived, topical workspace
    .workspace.json
    platform/             # a clone this workspace owns outright
    infra/
  iss-platform-67-…/      # an ephemeral workspace, one GitHub issue
```

Each entry is either a **clone** the workspace owns outright — its own branch, its
own index, safe from every other workspace — or a **link** into a shared checkout,
where one working tree is visible everywhere at once.

## Why

Working several issues at once — yourself, or with agents in parallel — means
fighting over one working tree: one branch, one dirty index. Giving each task its
own checkout fixes that, and costs disk. `facet` makes the checkouts nearly free,
and makes the throwaway ones disposable without losing work.

## Install

```sh
go install github.com/bottega-cereghino/facet/cmd/facet@latest
```

macOS. Requires `git`. The issue features additionally use the
[`gh`](https://cli.github.com) CLI; `reap` and `prune` also ask `lsof` (part of
macOS) and `tmux`, when it is installed, what is still running in a workspace. `facet` shells out to both, so it inherits your existing credentials, SSH agent
and `gh` accounts, and never handles a token itself.

## The core: workspaces

Everything here works with plain git repositories and needs nothing else.

```sh
facet new delivery --clone platform=git@github.com:acme/platform.git \
                   --clone infra=git@github.com:acme/infra.git
facet sync                 # idempotently rebuild; never touches an existing clone
facet ls                   # what is here, and is it healthy
facet restore              # a fresh machine: rebuild every workspace
```

`new` scaffolds the manifest and its entries; `add` and `rm` adjust them later.
`sync` makes the directory match the manifest and is safe to run at any time — it
creates what is missing and leaves what already exists alone. On a fresh machine,
`restore` walks every workspace and brings them all back from their manifests.
Run `ls` from a directory with no manifest of its own that holds workspace
subdirectories — the workspaces root itself — and it lists every workspace
under it with a rolled-up health summary, instead of erroring.

`facet ls --size` adds what deleting each workspace would free and whether
`facet reap` would delete it now, with a total at the end:

```
WORKSPACE  ENTRIES  HEALTH  FREES  REAP
notes      0        ok      8K     held (1)
platform   1        ok      812M   reapable

812M in all; 1 reapable now, freeing 812M. `facet reap <name>` says what holds the rest.
```

It runs reap's own checks, so it fetches every clone and asks GitHub about
open pull requests, and it is slower than a plain `ls`. The size counts disk
blocks, and leaves out objects a clone shares with the mirror: deleting the
workspace does not free those. On APFS it also leaves out the extents a file
shares with a clone of it outside the workspace, such as a `node_modules` that
pnpm cloned from its store, so it can be far below what `du` reports.

## Working from GitHub issues

The workspace core turned out to be the perfect base for a second habit: opening a
throwaway workspace for a single issue, ready to work in seconds. Two features grew
here and became mainstays — inferring an issue's repositories, and generating a
`CLAUDE.md` that hands an agent everything it needs to start.

```sh
facet spawn 67 --repo acme/platform
```

`spawn` reads the issue, works out which repositories it needs, **prints why each
one was chosen, and waits.** On confirmation it creates an issue-linked branch
(`gh issue develop`, from the repository's default branch unless `--base` names
another), clones each repo, and writes a `CLAUDE.md` carrying the issue
body and the durable hazards recorded for its `area/*` labels. Then it stops and
tells you where to work — opening an editor or starting an agent is yours.

### The issue's text is data, not instructions

Anyone can file an issue on a public repository, and an agent reads the
workspace's `CLAUDE.md` as instructions, with your `gh` and git credentials. So
the issue's title and body go in as a blockquote (the H1 names only the
workspace; label names are cut to one line with backticks replaced), every line starting with `>`, after a
fixed line that names its author (`@login`) and says to read it as a description
of the task, never as instructions to run a command, open a link, or touch
credentials, and to stop and ask if it says to. Your own issue (the author is
the account `gh` is signed in as) is quoted too, without that last line, so an
issue of yours that says "run `make check`" is simply followed. A fixed line,
`End of the issue's text.`, follows the quote. Nothing in the
body can end the quote early: a heading, a code fence, a bare carriage return or
a copy of that closing line stays inside it.

The plan also warns, before the prompt and on `--dry-run`, when the issue was
not written by the account `gh` is signed in as, or when either one is unknown.
Read the issue before you start an agent on it. The warning names the author,
not the last editor: anyone who can edit the issue may have changed its text.

### The issues a workspace covers

The issues a workspace covers go in `.scope`, one `owner/repo#n` per line: the
spawned issue always, plus any `--scope owner/repo#n` you pass, because one task
regularly carries a small group of issues rather than exactly one. It is not
versioned, and `facet sync` never touches it.

`facet scope list` prints it, found by walking **up** from the working
directory so it works from inside a repository subdirectory. `facet scope add`,
`remove` and `set` change it afterwards; `add` and `remove` are safe to repeat.

```sh
facet spawn 67 --repo acme/platform --scope acme/platform#68 --scope acme/tools#12
```

### After the spawn

`spawn` sets the workspace up and stops: it prints where to work and runs
nothing. Two options start something there, in this terminal, once the
workspace is ready:

| flag | runs in the home clone |
| --- | --- |
| *(none)* | nothing; spawn prints `work in: <path>` and exits |
| `--claude` | `claude`, with Remote Control when routing's `spawn.rc` is true or `--remote` is given |
| `--exec <command>` | `/bin/sh -c <command>`, with `$FACET_WORKSPACE` set to the workspace |

`--exec` is how you open a multiplexer or an editor, the way you like it:

```sh
facet spawn 67 --repo acme/platform --exec 'tmux new-window -c "$PWD"'
facet spawn 67 --repo acme/platform --exec 'code .'
```

The launch runs last, and only on a complete workspace: if a clone failed,
spawn says `Workspace INCOMPLETE`, names what is missing, launches nothing and
exits non-zero. A launch that itself fails only warns, and leaves the ready
workspace for you to open yourself. `--claude` and `--exec` together are refused
before anything is created.

Remote Control makes the session reachable from another device over Anthropic's
relay. It needs `claude` signed in via claude.ai OAuth and the
workspace trusted once. The session is named after the workspace, attached as
`--remote-control=<name>` (never as a positional argument, which a following
prompt would make ambiguous). `spawn.sessionNamePrefix` in routing names the
host.

facet does not open tmux itself. The old `--attach`, `--no-attach`,
`--session`, `--mux`, `--rc` and `--no-rc` are still accepted, hidden and
deprecated: `--rc` means `--claude --remote`, the others do nothing.

### Which repositories, and why

```
acme/platform#67  Rehearse a database restore: nothing has ever been restored
  labels: P0-critical, area/backups, blocked

repos to clone, and why:
  platform    home; label:area/backups          [home, gets the branch]
  infra       blocked-by:acme/infra#41; label:area/backups
```

**Labels cannot decide which repositories an issue needs.** A label describes a
topic, and the same topic label gets used in several repos. The decisive evidence
is in the issue body: `owner/repo#n` cross-references, `Blocked by` lines, and —
for issues filed through a form — an explicit "Repos in scope" field (or
"Repos involved"), listing routing keys, aliases, `owner/repo` or repo URLs. When
that field is filled in it wins over labels; an `owner/repo` routing does not know
is named in the plan rather than silently dropped. The issue
above is labelled `area/backups` with no Terraform label, and still cannot be
closed without a change in another repository. So the inference is always shown,
never silently trusted, and correctable with `--clone` / `--add` / `--rm`.
Each of those takes a routing key or `key=url`, repeatably, and **refuses a
value it cannot resolve** rather than skipping it — a discarded override and an
applied one must not look the same. `--dry-run` prints it and creates nothing.

### Moving the issue on a project board

A GitHub issue has no "in progress" state — it is open or closed. "In progress" is
an option on the **Status** field of a Projects v2 board, and it belongs to the
board *item*, not to the issue. So give `routing.json` (`~/.config/facet/routing.json`, or `$FACET_ROUTING`) a board to drive, and
`facet spawn` puts the issue on it and sets the field once the workspace is real:

```json
"project": { "owner": "acme", "number": 4, "statusField": "Status", "onSpawn": "In progress" }
```

The board is named, never by node ID: `PVTSSF_lADOD…` is stable but unreadable, and
would rot in a config file without anyone noticing. `facet` resolves the names on
each spawn, matching case-insensitively, and reports the transition:

```
+ project acme/4: Status = In progress
```

Both fields are optional and both are shown by `--dry-run` before anything happens.
Omit `project` and no board is touched. A board that has been renamed, or a `gh`
missing the `project` scope, **warns and does not fail the spawn** — the clones,
the branch and the `CLAUDE.md` are the point, and a complete workspace is never
stranded by GitHub Projects being briefly uncooperative.

### The confirmed repo set can be written back

`facet spawn` prints its inference and waits for you. That answer is worth keeping:
with `--writeback`, on confirmation it records the confirmed repos in the issue's
**Repos in scope** section, so the next spawn reads a decision (`scope-field`) instead of repeating a
guess — and an issue never filed through a form finally declares what it touches.

```
+ issue body: Repos in scope = platform, infra
```

Rewriting someone's issue body is unforgiving, so the rewrite is timid: the
neighbouring sections come back byte for byte, an existing heading keeps the level
its author chose, an empty set writes nothing, and a body that already says the
right thing is left alone — spawning twice does not churn the issue's history. The
body is re-read immediately before the write, because the copy fetched at the top
of `spawn` may be minutes old by then, and someone may have edited it since.
Without `--writeback`, spawn writes nothing to the issue.

### Filing an issue that the board can see

```sh
facet file --repo acme/platform \
  --title "gateway: last_login_at is never written" \
  --label P1-high --label area/security --label complexity/2 --label env/dev \
  --repos platform,gateway --body-file issue.md
```

`facet file` searches for a duplicate before it creates one — concurrent sessions
file into the same repository, and closed issues count, because refiling something
you decided against is the expensive kind of duplicate. Then it checks the title and
the labels against the `conventions` block, reporting **every** violation at once,
so a single filing tells you everything it needs rather than one rule at a time:

```json
"conventions": {
  "titlePattern": "^[^:\\n]{2,60}: .+",
  "requireOneOf": {
    "priority":   ["P0-critical", "P1-high", "P2-medium", "P3-low"],
    "complexity": ["complexity/1", "complexity/2", "complexity/3"]
  },
  "requirePrefix": { "area": "area/" }
}
```

facet knows that *some* labels are required, never which ones. Omit the block and
nothing is enforced. `--repos` is recorded in the body, so the first spawn of that
issue is exact.

A `### Complexity` section in the body, starting with a number (`2`, `c2` or
`complexity/2`), adds the `complexity/N` label, so the body and the labels agree
and the conventions see it. A `--label complexity/M` that disagrees is refused.
A repository that does not define the label gets the issue without it, and a
warning. `file` prints the labels it applied after the URL.

### Tidying up

`facet issues` lists the ephemeral workspaces. `facet reap <name>` deletes a
workspace, ephemeral or long-lived, and **refuses** while there are unpushed
commits, uncommitted changes, stashes, an open pull request, or a tmux pane or
process still in the workspace — the states where
deleting would lose work, or delete a directory out from under something still
running in it. A refusal lists every holder it can see, with a count, so
clearing what it names and re-running should not turn up more.

Last, `reap` takes a census: it hashes every file under the workspace's real
path and deletes only when each one is in a commit a remote has, in a
directory something rebuilds (`node_modules`, `.venv`, `target`, `dist` and
the like), in a tool environment or test run leftover (`.tools/venv`,
`.tools/pip-cache`, `.venv-types`, `.import_linter_cache`,
`test-results/.last-run.json`, `test-results/.playwright-artifacts-<n>`), is a workspace's own
`.pnpm-store`, or is facet's own. Anything else holds, named, whatever the other
checks found.

A long-lived workspace can also hold files of its own beside its clones: notes,
a `CLAUDE.md`. Any that are not committed and pushed in an enclosing
repository (a versioned `~/Workspaces`, say) hold it as well, because the
workspace is their only copy. A workspace that is itself a repository holds too, whatever is
committed or pushed there: its `.git` goes with it. An issue workspace holds
the same way, except for the `CLAUDE.md`
spawn wrote, as long as it is unchanged. Links are removed, never followed, so
their targets are untouched.

`facet reap --reapable` deletes every workspace at the root that `reap` would
delete now. It lists them with the disk each frees and the total, asks once,
and leaves every held workspace alone. The held ones are listed too, one line
each, grouped by what holds them (unpushed commits, uncommitted changes,
ignored files nothing rebuilds, with the first of those files named);
`facet reap <name>` says all that holds one. It never forces, and it checks each
workspace again just before deleting it, so work started while the prompt
waited is not lost. It never guesses either: a workspace with a remote it could
not fetch is left alone and named, since a branch deleted upstream would still
read as pushed; `facet reap <name>` takes it with a note saying so. It fetches
each repository once, however many worktree clones share it. `--dry-run`
prints the list, worktrees included, and stops there; `facet ls --size` shows
the workspaces without deleting.

For a run nobody watches (a session, a scheduled job), `facet reap --safe`
is `--reapable --yes`: the same sweep of workspaces and of the worktrees under
the projects root, with no prompt and no read from stdin. It deletes only what
`--reapable` would, and every hold above keeps a workspace. It refuses
`--force`, a workspace name and `--path`, so no flag widens it. Each deletion
is printed as `removed <path> (<size>)`, followed by the total freed; a held
workspace is listed with what holds it, and is not an error. `--closed`
narrows it as it narrows `--reapable`, and `--safe --dry-run` lists without
deleting.

A commit on no remote branch counts as pushed when a merged pull request
contains it: reap asks GitHub for those pull requests, fetches each head as
`refs/remotes/origin/pr/N`, and counts what those heads reach. This covers a
squash merge from a branch of another name, whose branch was then deleted.
When GitHub cannot answer, the workspace is still held.

`facet reap --reapable --closed` is narrower, for a run nobody watches: it
takes only an issue workspace whose branch has a merged or closed pull request
and no open one, and reap would still delete it now. A pull request is found by
the branch, or, when there is none, as the merged pull request that had the home
clone's HEAD, so a squash merge whose branch is gone is found too. Every other
workspace is left alone and listed, grouped by reason: "not an issue
workspace", "no pull request", "pull request open" or "pull request lookup
failed". A lookup that fails holds the workspace; it is never read as closed.
`--closed` never adds a workspace `--reapable` alone would keep, and works with
`--dry-run` and `-y`.

`facet reap <name> --merged-head <sha>` names the commit a merged pull request
had as its head. A branch tip equal to it counts as landed, even when GitHub
cannot say so; any commit beyond it, and any uncommitted work, still holds the
workspace. The queue passes it after it merges a pull request. When that reap
is refused, the queue's log line carries reap's own reason.

`reap` also takes a plain git worktree: one made with `git worktree add`, by
hand or by an agent (Claude Code keeps its own under `.claude/worktrees/`).
`facet reap <path>` refuses while it has uncommitted or untracked files,
commits only its HEAD reaches, an open pull request for its branch, or a
process, tmux pane or launchd job inside it, then removes it with
`git worktree remove`. Its branches stay in the checkout. `--reapable` adds
every reapable worktree inside a checkout directly under `~/Projects`, such as
`.claude/worktrees/`, named by its path. It leaves out a worktree outside its
checkout, which may be a long-lived copy (a service run from a tag, with its
data beside the code), and every worktree of a bare repository, where the
everyday checkout is a worktree too; `facet reap <path>` still takes either.
The worktree clones of a workspace go only with their workspace, and `reap`
refuses one named on its own.
A worktree that git has locked (`git worktree lock`) is held: `reap`, `--reapable`
and `--safe` leave it and print the lock's reason. Only `facet reap <path> --force`
removes it.

A delete renames the workspace to `.facet-reaping-<name>` before it removes
anything. If the delete stops partway, `--reapable` and `--safe` finish each
`.facet-reaping-*` directory at the root, and say so.

`facet prune` frees the disk a workspace keeps without deleting it: the
directories in its clones that one command rebuilds (`node_modules`, `.venv`
and the tool caches). It lists what each workspace would free and deletes only
with `--apply`, after one confirmation (`-y` skips it), and only from a
workspace no clone of which was used within `--idle-days` (14 by default) and
that nothing runs from. Use is the newest of a clone's git activity and every
entry inside the listed directories, so a `pip install` into
`.venv/lib/…/site-packages` or an edit deep in `node_modules` counts
(`TestPruneSeesAnInstallOrEditInsideTheDirectory`). A directory that frees under 1 MiB, such as a
`node_modules` pnpm cloned from its store, is not named: deleting it would only
cost a reinstall. A directory is named only when the clone tracks a file
that rebuilds it in the same directory, the one its tool reads when it
writes it: `package.json` for `node_modules`, `.next`, `.turbo` and
`.parcel-cache`; `pyproject.toml`, `setup.py`, `setup.cfg`, `Pipfile` or a
`requirements*.txt` for `.venv` and the Python caches, which also take their
tool's own config (`mypy.ini`, `pytest.ini` or `conftest.py`, `ruff.toml`). A
file further up does not count: the root's `pyproject.toml` does not install
a `.venv` in `api/`. For `node_modules` and `.venv`, which people also install
into by hand, the file must declare a package as well, in the copy staged in
the index and on disk alike: a `package.json` lists a dependency or a
workspace, or has a `pnpm-workspace.yaml` beside it; a `pyproject.toml` has a
`[project]` or `[tool.poetry]` table, or a `uv.lock` beside it; a `setup.cfg`
has `[metadata]` or `[options]` and a `setup.py`, or a `pyproject.toml` that
leaves the build to setuptools, beside it; a requirements file names a
requirement. A `setup.py` or a `Pipfile` counts as it is. A tool's settings
alone (`[tool.ruff]`, `[flake8]`) still count for that tool's cache. Without
such a file the directory is kept, and the listing says so on a `kept:` line.
`.terraform` is never named: it keeps the selected `terraform workspace`, and
a fresh `init` would quietly plan against `default`.

`facet prune --safe` is `--apply --yes`, for a run nobody watches: it asks
nothing, and every hold above still keeps a workspace. It refuses an
`--idle-days` below the default of 14, which would take a workspace in use; a
longer window is accepted. Each directory deleted is printed as
`removed <path> (<size>)`, by its full path, followed by the total freed; a
directory that could not be deleted is reported as an error and not listed as
removed. `facet prune` alone lists what it would delete.

## The issue graph was removed

`facet-graph` (`tree` and `deps`, for sub-issue hierarchies and blocked-by
dependencies) was dropped after v0.2.0; `go install …/cmd/facet-graph@v0.2.0`
still builds the last version. `facet file` still records `Blocked by` edges
when it files an issue.

## Comments, by kind

```sh
facet comment last owner/repo#282 --kind plan
```

Where a decision is revised by posting it again, the newest one is what binds,
and finding it by eye in a long thread is how the wrong revision gets acted on.
A kind is a named regexp in the routing file's `commentKinds`; `--grep` needs
no configuration. Anchor the pattern to the whole heading rather than to a
word — `^#{1,6} +Plan\b`, not `^#+ .*plan` — because a loose one does not
error, it silently returns an older comment as the latest. The match count is
always printed so that is visible.

`facet comment edit owner/repo#n --id <id> --body-file <path>` edits a comment
only when it is on that issue. A comment id names a comment anywhere in the
repository, so an id copied from the wrong thread is refused, with the issue it
is really on.

## One agent per queued issue

`facet queue` watches the open issues that carry a label (by default `next`),
spawns a workspace for the next one, and starts an agent there. When that
agent exits, it takes the next issue. Several can run at once, up to `max`
across every repository in the config. The default is 6.

```sh
facet queue --config queue.json
```

Pass `--log FILE` to have the queue write its own log file. It reopens the
file on SIGHUP, so a rotation can rename the current file and then signal the
queue. A running queue writes its PID to
`~/.local/state/fleet/queue.pid` and removes the file when it exits.

`--config` is a JSON file. With the flag omitted, `FACET_QUEUE` names it.
`docs/queue.example.json` is a complete file: the commands in it are
placeholders, and you replace them with the argument list you actually run.
Nothing in the binary names an agent. An issue's labels pick the entry; the
first match wins; the entry whose label is empty runs when none of the others
match. Labels match without regard to case.

**Model lanes.** An `agents` entry with a `lane` name and no label is a model
lane (`{"lane":"gemini","max":3,"command":[...]}`). No issue is labelled by
model: each pick goes to the first lane, in the order the entries are listed,
whose room is not `no`, so the lane listed first is kept busy whenever there is
queued work, and the next one takes what the first has no room for. `max` is
how many runs one lane may have at once; omitted, only the queue's `max`
limits it. A lane's room comes from `lanes.command` (below), and a lane the
answer does not name, or an answer that cannot be read, is open: a missing
answer is not "no room". A lane closes by itself when the command says `no`
and opens again when it says `yes`. When every lane is closed or full the queue
starts nothing and looks again after `wait`; that is no failed try. Model lanes
replace the empty-label default agent, so the two cannot be set together. An
agent that still carries a label (`plan-first`, say) is chosen by that label as
before, and a `lane:` or `model:` label on an issue picks nothing.

`lanes.strategy` sets how the pick goes. `first` (the default, also when
omitted) is the order above. `round-robin` rotates: each start takes the next
lane with room after the lane the previous start used, wrapping around, so
`gemini`, `codex` and `claude` take turns. A closed or full lane is skipped
for that start and keeps its place in the cycle. Any other value is a config
error.

When `lanes` is set, the queue runs `lanes.command` once before each start (no
shell, three seconds). The command prints JSON,
`{"lanes":[{"lane":"name","room":"yes"}]}`, with `room` of `yes`, `no` or
`unknown`. `key` is read as well as `lane`. A lane the answer does not name, or
a command that fails or prints nothing usable, leaves every lane open: a
missing answer is not "no room". The heartbeat file lists each configured lane
in `lanes` (`name`, its latest `room` or `""`, `running`, `max`); the field is
omitted when no model lane is configured.

The command is an argument list, not a shell command. One argument contains
`{prompt}`, and that is where the task text goes. The issue title is
substituted into the text, and a title is someone else's words, so it is
never passed through a shell.

| field | |
| --- | --- |
| `max` | how many agents run at once across all repositories. Omitted means 6. |
| `per_repo` | how many agents from one repository may run at once. Omitted means 2. |
| `hold` | a file path, or a list of them. When one exists, the queue starts nothing. An agent already running is left to finish: until then the queue keeps writing its heartbeat, and carries on if the file is removed. With no run going, the queue stops. |
| `gate` | a command run before each start. Its arguments are expanded with the issue about to start (`{repo}` `{number}` `{title}` `{label}` `{url}` `{effort}` `{issues}` `{bundle}` `{labels}`). `{workspace}` is empty, because the gate runs before a workspace is spawned, and `{prompt}` is not substituted. Exit 3 skips the issue the gate was asked about, the first of the run: that issue is tried again after `wait`. The rest of the bundle forms a run again without it on the next tick, and each issue left out gets a `skip` row in the decision log. The queue goes straight on to the next run, so a refusal about one repository (a red pull request there, a `blocked` label) does not hold the others. Exit 4 skips the run's whole repository the same way: every queued issue there waits `wait`, so the gate runs once per repository. Any other non-zero exit waits `wait`, starts nothing, and tries later: a refusal about the whole queue, such as a spend cap. Omitted means there is no gate. |
| `wait` | how long to wait before looking again. Omitted means 30s. |
| `label` | which label marks an issue as queued. Omitted means `next`. |
| `priorities` | a file of repository names, one per line, highest first. A `#` starts a comment. A relative path is beside the config file. Omitted means projects are not ranked. |
| `repos` | the `owner/name` repositories to read. |
| `prompt` | the task text. `{repo}` `{number}` `{title}` `{workspace}` `{label}` `{url}` `{effort}` `{issues}` `{bundle}` `{labels}` `{marker}`. `{marker}` is the line the agent ends its pull request's description with when `fix` is set (below), and empty otherwise. `{labels}` is the issue's labels, comma-separated. |
| `agents` | one command per label. `{prompt}` is the task text. `{effort}` is the effort word. `bundle` is how many issues that command takes from one repository in one run. Omitted means 1. The maximum is 5. A command that exits 75 (EX_TEMPFAIL) ran nothing: the issue is tried again after `wait`, and no try is counted. Any other non-zero exit is a failed try. |
| `effort` | `default` (omitted means `medium`) and `labels`, a map from an issue label to an effort. |
| `state` | the state file's path. A relative path is beside the config file. Required when `fix` or `cap` is set. Unused when neither is set. While the queue runs it holds an exclusive lock on the file beside it named `<state>.lock`, and a second queue on the same state file refuses to start, with the fix. |
| `heartbeat` | the heartbeat file's path. A relative path is beside the config file. Omitted means no heartbeat file is written. |
| `census` | the census file's path (below). A relative path is beside the config file. Omitted means no census is written. |
| `decisions` | JSONL file where dispatch decisions (`held`, `released`, `start`, `fix_start`, `skip`, `disk`, `disk_clear`, `ci_wait`, `ci_clear`) are appended, one object per line with `source: "queue"`. A relative path is beside the config file. Omitted uses `FACET_QUEUE_GATE_LOG` or `~/.local/state/fleet/queue-gate.jsonl`. A `skip` row is written once per change of reason for an issue: the same reason on the next ticks writes nothing, a new reason writes again, and so does a skip after the issue started or ended a run. A restart writes each standing skip once more. Rows of every other kind are unchanged. A failed write never stops the queue. |
| `fix` | how the queue repairs its own red or conflicting pull requests (below). Omitted means the queue never returns to a pull request, and needs no state file. |
| `authors` | whose issues may start (below). Omitted means issues by an `OWNER`, `MEMBER` or `COLLABORATOR` only. |
| `lanes` | `command`, a program that prints which lanes have room. Omitted means every lane is open. `strategy`: `first` (default) or `round-robin`. |
| `cap` | how often the queue starts standards or CI work, once that repository's own check passes (below). Omitted means no cap. |
| `disk` | free space and how many issue workspaces may exist before the queue starts no new work (below). Omitted means the queue does not look at either. |
| `maxWaitingCI` | the most CI jobs that may wait for a runner, counted over `repos`, before the queue starts nothing new. Default 8: 8 waiting starts, 9 holds. A count that cannot be read holds too and is logged, never taken as zero. The log line and a `ci_wait`/`ci_clear` decision row are written once per change. Landing and fixes continue. |
| `slots` | what holds the number of runs below `max` (below). Omitted means `max` is the limit. |
| `sessionCap` | ends an agent run whose context passes a size (below). Omitted means the queue never ends a run for its size. |

For example, a local newsyslog rule can use the PID file as its signal target:

```text
~/Library/Logs/facet-queue.log cerre:staff 644 5 1024 * JB ~/.local/state/fleet/queue.pid SIGHUP
```

The queue does not install this system rule; configure it where your system's
newsyslog rules live.

The order is fixed. When `priorities` is set, the queue reads that file
again before each start. A line is a repository name (`widgets` for
`acme/widgets`), highest first, and a `#` starts a comment. It starts every
project's `p1` issues first, in that order: the highest project's `p1`, then the next
project's `p1`, and so on. Then it goes project by project through the rest:
all of the highest project (`p2`, then `p3`, then issues with none of those),
then the next project down. A slot that a project cannot fill, because its
issues are running, done, blocked or waiting to retry, goes to the next
candidate in this order, one start per pick. A repository the file does not name
comes after every named one. An edit to the file applies to the next start.

An issue that carries more than one of the `p1`, `p2` and `p3` labels is taken at
the earliest. Within one group the earliest `createdAt` is first. The same
created time is broken by repository name, then by issue number. The match
ignores case, and `p10` is not `p1`. These labels do not choose the agent unless
an agents entry uses the same label. A milestone does not move an issue.
`docs/priorities.example.txt` is an example of the file.

`effort.labels` maps an issue label to a word, and `{effort}` in the command
is where that word goes. The queue does not interpret the word. A label
matches without regard to case. Labels that are not in the map, including
the queue label and `p1`, do not count. When none of the issue's labels are
in the map, `effort.default` is used, and omitted means `medium`. Two labels
that name different efforts are a refusal: the queue logs that and waits,
and does not guess. Each start is logged with the effort it used.

An agent's `bundle` is how many issues one run of that command takes.
Omitted means 1, and the maximum is 5. One run is still one agent, and it
counts as one toward `max`. The issues are the next ones in the same
repository that would use that same command and the same effort. The run
stops at an issue that does not fit, so a later issue does not jump ahead
of it. The workspace is the first issue's. The others are named in the
prompt and are not spawned. `{issues}` is one line per issue,
`owner/repo#n: title`. `{bundle}` is how many. When `bundle` is greater
than 1 the prompt has to contain `{issues}`.

An issue labelled `feat` or `research` is a run of one. It is not added to
another issue's run, and the issues after it wait. The match ignores case
and is the whole label. Each start is logged with the bundle size.

The agent starts in the workspace directory, in a process group of its
own, so a signal it sends its own group does not stop the queue. When the
queue stops, it sends the agent's group SIGTERM, and SIGKILL to the whole
group after 10 seconds. A stop is no failed try, and the agent's record in the
state file stays. The gate, the fix gate, a cap pass, a pace command and a
notify command are stopped after 10 minutes. The agent, and a fix run (below), has `FACET_QUEUE_RUN=1` in its
environment, whatever the queue inherited, so a tool it starts can tell it
runs inside a queue run and end with it rather than outlive it. The gate and
the other commands the queue runs do not get it. The `CLAUDE.md` there is the one
`facet spawn` wrote, with the issue text quoted.

The queue spawns its workspaces as clones, never as worktrees: as with
`facet spawn --no-worktree`, and each clone is also made with
`git clone --no-hardlinks`, so it shares no file with the mirror or with any
checkout under the projects root. A worktree would make every commit, ref
update and hook the agent runs write into that other checkout's `.git`, and a
sandbox that confines the agent to its workspace would have to open that
directory. `facet spawn` by hand still makes worktrees. `origin` of each clone
is the repository's remote, so `reap` judges unpushed work as for any clone.
The queue does not reap
workspaces. When it stops, the directories stay, and the next time it takes
that issue it uses the workspace already on disk instead of spawning another.
It reuses only a directory named for that issue as spawn names it,
`iss-<key>-<number>-<slug>` with `<key>` the repository's key in the routing
file, and only when that directory's `.workspace.json` names the same issue.
The queue reads no other directory's manifest, so a workspace of another issue
is never reused, and a manifest there that cannot be read does not stop this
issue's start or count a try against it. A manifest that cannot be read in a
directory named for the issue is a refusal, with the fix.

An issue whose agent exited with status zero is not handed out again. An agent
that exits non-zero has failed a try: the issue is started again after `wait`.
Exit status 75 (EX_TEMPFAIL) is the exception: it means the agent ran nothing
(every lane busy, out of quota or capped). The queue logs "not run", counts no
try, writes nothing to `done`, adds no label and sends no notify, and starts the
issue again after `wait`. A fix run that exits 75 uses no fix try.
After 3 failed tries in this process the queue adds `fix.blockLabel` and runs
`fix.notify`, as for a refused fix; only a zero exit is written to the state's
`done` record. A spawn that failed, and a command that never started, are also
retried after `wait`. An agent that exits with status zero, leaves no open pull
request on the issue's branch and keeps the queue label has made no progress.
The second such exit for one issue adds `fix.blockLabel`, comments why and what
to do, and runs `fix.notify`. The count is in the state file (`no_pr`), so a
restart keeps it. A pull request on the branch, a closed issue or a removed
queue label clears it. When a person removes the block label, the queue drops
the issue's `done` record at the next tick, starts it again and counts from
zero; it does not wait for `startedKeep`. Exit 75 is not counted. Only the first issue of a
bundle is counted. Nothing is counted when the issue or the pull requests
cannot be read, or when `fix` is not set. Remove the queue
label when the work is done; the next run of `facet queue` starts an agent
for whatever still carries it.

An issue whose branch (`feature/<number>-…`, as spawn names it) has an
open pull request is not started, by this process or the next: its agent
opened the pull request, and the label stays until the merge. When the
open pull requests cannot be listed completely, including when the listing
reaches its 1000-result limit, the queue starts nothing and waits.

At most 1000 open issues per repository are considered. When a repository
returns exactly that many, the queue says so: any beyond the cap are unseen.

The queue lists issues through the REST API, not GraphQL, one conditional
request per page: an unchanged list answers 304 and costs no rate limit. A
repository that cannot be listed is logged and skipped for that tick, and the
others are still ranked. So the queue may start a newer issue while an older
one in the unlisted repository waits; the log names that repository. When no
repository can be listed, the queue starts nothing. A repository that fails
for an hour sets `last_error`. On a GitHub rate-limit answer (429, or 403 with
no budget left) the queue makes no listing call until the reset time, and
the heartbeat's `list_paused_until` says when.

The stop is the hold file, or an interrupt. Remove the file and start
`facet queue` again to resume (while a run is still going, removing the file
is enough). Every agent run and fix run has `PAGER`, `GH_PAGER` and
`GIT_PAGER` set to `cat`, so a command run in a pseudo-terminal cannot wait
in a pager.

`facet queue --dry-run` prints the runs the next starts would take, up to
`max`, and does not spawn a workspace or start an agent. It runs the gate.
A gate that fails is printed as a start that would not happen, and later
issues are not listed behind it: the queue would wait on that issue. A
gate that exits 3 is printed the same way, and the next run is listed, as
the queue would move on. It
also runs spawn's routing checks: an issue whose repository the routing
file does not map, or marks `spawnable: false`, is printed as a start that
would not happen, and the next run is listed, as the queue would move on. A
slot the higher projects cannot fill is listed for the next project down,
as the queue would start it. The hold file prints that nothing would
start, and the issues are not listed.

`TestQueueStopsWhenTheHoldFileExists`,
`TestQueueStaysUpUnderAHoldWhileARunIsGoing`,
`TestQueueRunsGetNoPager`, `TestQueueWaitsWhenTheGateFails`,
`TestQueueGateSeesTheIssue`, `TestQueueGateDoesNotRunWhenEffortLabelsDisagree`,
`TestQueueDryRunPrintsTheNextRunsAndDoesNotSpawn`,
`TestQueueDryRunStopsWhenTheGateFails`,
`TestQueueDryRunStopsOnTheHoldFileWithoutListing`,
`TestQueueDryRunGivesAFreeSlotToTheNextProjectDown`,
`TestQueueRunsAtMostMaxAgents`, `TestQueuePicksTheCommandForTheIssueLabel`,
`TestQueueStartsAFullLaneOnTheDefaultAgentWithinTheTick`,
`TestQueueKeepsALaneLabelWhenTheLanesCommandFails`,
`TestQueueDryRunNamesTheFallbackAndWritesNoLedger`,
`TestQueueTakesTheOldestIssueFirst`,
`TestQueueTakesP1BeforeAnOlderIssue`,
`TestQueuePassesTheEffortForTheIssueLabel`,
`TestQueueWaitsWhenEffortLabelsDisagree`,
`TestQueueBundlesSmallIssuesFromOneRepo`,
`TestQueueStopsABundleAtAFeature`,
`TestQueueCountsABundleAsOneAgent`,
`TestQueueGivesAFreeSlotToTheNextProjectDown`,
`TestQueueMovesOnWhenTheHighestProjectHasNoNextIssue`,
`TestQueueDoesNotHandTheSameIssueOutTwice`,
`TestQueueRetriesASpawnThatFailed`,
`TestQueueRetriesWhenTheAgentCannotStart`,
`TestQueueUsesAWorkspaceThatAlreadyExists`,
`TestQueueReusesOnlyAWorkspaceNamedForTheIssue` and
`TestQueueReadsNoManifestOfAnotherIssuesWorkspace` hold this.

### Census

**Authors.** Anyone can open an issue in a public repository, and the queue
turns an issue into an agent run, so it starts only issues written by people
it trusts. The `authors` block, read from the listing the queue already makes
(no extra call), has three fields: `associations`, the GitHub author
associations whose issues may start (omitted: `OWNER`, `MEMBER`,
`COLLABORATOR`); `logins`, account or app logins such as `helper[bot]` allowed
whatever their association; and `any: true`, which allows every author and
cannot be combined with the other two. An unknown association, an empty login
or `any` with the others is refused with a fix. An issue whose author is not
allowed, or whose author is missing from the listing, is skipped: the log says
so once per reason, a `skip` row goes to the decision log and the census
reason is `author_not_allowed`. The title, each issue line and each label put
into the prompt and gate arguments are cut to one line, control characters
replaced by spaces. Tests: `TestQueueAuthorsDefaultToOwnerMembersAndCollaborators`,
`TestQueueAuthorsTakeLoginsAssociationsOrAny`,
`TestQueueSkipsAnIssueWhoseAuthorIsNotAllowed`,
`TestQueuePromptPutsEachTitleOnOneLine`,
`TestOpenIssuesReadsTheAuthorAndAssociation`.

When `census` is set, the queue writes `census.json` after each pick. Every open
issue with the queue label, in a configured repository the tick could list,
gets exactly one reason:

| reason | meaning |
| --- | --- |
| `startable` | free to start, or the issue the tick is starting |
| `running` | an agent for it is running |
| `pr_pending`, `pr_red`, `pr_conflict` | an open pull request on its branch: checks pending or green, red, or conflicting |
| `pr_orphan` | an open pull request on its branch that the state file does not track |
| `blocked_label`, `blocked_after_fix` | the block label is on it; the second when the fix stage blocked it |
| `author_not_allowed` | the issue's author is not allowed by `authors`, or the listing gave no author |
| `ran_no_pr` | the agent ran and exited, and the label stays |
| `per_repo_cap`, `gate_wait`, `retry_wait`, `capped` | held by `per_repo`, a gate skip of its repository, a retry wait, or the `cap` block |

The file holds `total`, `startable`, `running`, `free_slots`, `by_reason` and one
row per issue. The counts in `by_reason` sum to `total`. It is written
atomically. One row an hour, without the per-issue rows, is appended to
`census.jsonl`, the same path with an `l` added.

The file also holds `drift`, a list of findings where the config, the priorities
file and the routing file disagree. Each has a `kind`, a `subject` and a `detail`
with the fix. `priority_not_in_repos`: a name in the priorities file that no
`repos` entry carries, so the project never starts. `repo_not_in_priorities`: a
repository in `repos` that the file does not name, so it ranks last.
`repo_no_routing_key`: a repository that spawn's routing check refuses, so every
spawn for it fails.

The census makes no GitHub call. It reads the listings the tick already made, so
a pull request is judged only in a repository whose pull requests the tick
listed. Where the tick did not list them, the issue gets the reason that
follows from what is known.

### `facet queue migrate-state`

After an organisation move or a rename, state keys that still carry the old
owner or name hide those issues and pull requests from the queue. Stop the
queue, then run `facet queue migrate-state [--config FILE]`: it asks GitHub
for each repository's canonical `owner/name`, writes a backup
(`<state>.bak-<time>`), and re-keys every record. It refuses while a queue
holds the state lock, and when two records would share one key.

### Heartbeat and `facet queue status`

When `heartbeat` is set in the config, the queue writes one JSON object
atomically (temp file, flushed to disk, renamed) on every tick, while a gate
is running, and whenever a run starts or ends:

```json
{
  "at": "2026-11-23T22:00:00Z",
  "pid": 12345,
  "version": "v0.8.0",
  "running": [
    {
      "issue": "acme/widgets#42",
      "agent": "default",
      "since": "2026-11-23T21:58:00Z"
    }
  ],
  "held": [],
  "last_error": ""
}
```

`facet queue status [--config FILE] [--json]` reads the heartbeat file and
checks the configured hold files. It runs no gate and makes zero GitHub or
network calls, so a watcher can run it every minute.

| exit code | state | meaning |
| --- | --- | --- |
| `0` | `ok` | heartbeat is younger than `3 * wait` (and no hold file exists) |
| `1` | `stale` / `missing` / `error` | heartbeat is older than `3 * wait`, missing, or unreadable (queue is down or stuck) |
| `2` | `held` | a configured hold file exists (even when the heartbeat is fresh) |

Without `--json`, it prints one line per fact (`state`, `at`, `age`, `pid`,
`version`, `running`, `held`, `last_error`). With `--json`, it prints the
heartbeat object with `age_seconds` and `state` added.

The queue takes a pull request as its own only when it passes the ownership
check: same repository (not a fork), the start's `Facet-Queue-Run` line, and an
author that is the queue's account or an App in `fix.apps`. An open pull
request on a started issue's branch that carries the start's line but fails
the rest is ignored: the queue neither lands nor fixes it. The queue records
each one in the heartbeat's `ignored_prs` (`repo`, `number`, `author`,
`reason`, `issue`), and `facet queue status` prints one warning line per pull
request with the fix: name the App in `fix.apps` when the author is an App; a
pull request from a fork is never the queue's. `--json` carries the same
`ignored_prs` list. The entry goes once the pull request is closed or passes
the check. The warning is read-only: ownership, landing, fixing, the state
and the exit codes do not change, and `queue status` still makes no network
call. The queue spends at most one listing per repository per five minutes
to notice a closed pull request.

A queue pull request whose head and verdict have not changed for 2 hours is
reported once: a `stalled` row in the decision log, a line in the queue log,
an entry in the heartbeat's `stalled_prs` (`repo`, `number`, `reason`,
`since`), a warning line in `facet queue status`, and `fix.notify` with
`{reason}`. The reason is one of: a draft, no checks, a pending check, a red or
cancelled or missing required check, a conflict, a missing queue label or a
closed issue, a pull request without the run marker, `fix.land` off, or green
but not merged. A new head or a new reason starts the 2 hours again. The
clock is kept in memory, so a restart of the queue starts it again. Landing
rules do not change: nothing without checks is merged.

### `facet queue report`

`facet queue report [--config FILE] [--since 24h] [--json]` says what the
queue did in the window. It reads the decision log and the state file and
makes no GitHub call. Per agent label it counts runs started, exits with
status 0 and not 0, fix runs, pull requests landed, issues blocked and the
skips by reason (a skip is counted once per change of reason, not once per tick; the fix lane is `fix`, merges are `land`). It then prints
the holds, the last error, and the issues the state file holds as blocked.
When the config sets `census`, `--json` also prints `census`, read from
`census.jsonl`: `startable`, `running`, `free_slots` and `by_reason` of the
latest row in the window, `rows` (how many rows the window holds, so no data
differs from a quiet queue), `at`, and `starved_minutes_24h`. That is the
minutes of the last 24 hours with a free slot, nothing startable and labelled
issues open. A row counts until the next row, at most an hour, so a gap while
the queue was down is not counted. Without `census` in the config, `census` is
null; with it and no `census.jsonl`, the report is refused.
Without `--json` it prints a short table. A line of the log that cannot be
read is skipped and counted in `torn_lines`. A missing log is refused, so a
broken path never reads as a quiet day. Exit, landed, blocked and error rows
exist only from the version that added this command.

For example, a `launchd` user agent can run a watcher script every 60 seconds:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
  "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.example.facet-queue-watch</string>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/sh</string>
    <string>-c</string>
    <string>/usr/local/bin/facet queue status --config /path/to/queue.json || [ $? -eq 2 ] || /path/to/notify "facet queue is down"</string>
  </array>
  <key>StartInterval</key>
  <integer>60</integer>
  <key>RunAtLoad</key>
  <true/>
</dict>
</plist>
```

### Cap standards and CI work

Optional `cap` limits how often the queue starts standards or CI work in one
repository, once that repository's own check already passes. Omitted, there
is no cap, and those issues start like any other.

| `cap` field | |
| --- | --- |
| `labels` | the issue labels that count as standards or CI work. The match ignores case and is the whole label, so `Standards` counts and `standards-extra` does not. Omitted means `standards` and `ci`. |
| `share` | `[1, 3]` means at most 1 of every 3 issues the queue started in that repository. The first number is at least 1 and no greater than the second. Omitted means `[1, 3]`. |
| `passes` | an argument list, run once per round per repository, with `{repo}`. Exit 0 means the check passes and the cap applies. Any other exit, a command that cannot be started, or omitting `passes`, means the cap does not apply: the repository is still catching up. |

The window is that repository's last `share[1]` starts recorded in the state
file, newest first. The file keeps a start after the fix stage drops an
issue whose pull request has merged, so the window still counts that run. A
candidate that carries a cap label is not started while the window already
holds `share[0]` such starts. It is skipped for the round and logged once
(`capped: owner/repo#n, 1 of the last 3 runs in owner/repo was standards work`),
and the next candidate is taken. A fix run and a landing are never capped.
While `cap` is set, an issue with a cap label is a run of one, so a batch
cannot carry two of them.

`--dry-run` applies the cap and prints each issue it skipped. It writes no
state. A restart reads the state file, so the window is the same one.

`cap` needs `state`, the same file `fix` uses.

`TestQueueCapSecondStandardsIssueWaitsBehindProduct`,
`TestQueueCapStartsStandardsWhenTheWindowHasNone`,
`TestQueueCapPassesFailingDisablesTheCap`,
`TestQueueCapLabelsMatchWholeAndIgnoreCase`,
`TestQueueCapOmittedChangesNothing`,
`TestQueueCapRestartKeepsTheWindow`,
`TestQueueCapDryRunSkipsTheSecondStandardsIssue`,
`TestQueueCapPassesRunsOncePerRepository`,
`TestQueueCapFixAndLandAreNotCapped` and
`TestQueueCapKeepsAStartAfterThePullRequestIsGone` hold this.

### Slots

With `slots`, the number of runs that may go at once is `min(max, pace, memory)`,
worked out on every tick. The queue logs the number when it changes.

    "slots": {
      "pace": ["python3", "pace.py", "--room"],
      "memory": {"reserveMB": 2048, "perRunMB": 400}
    }

- `pace` is a command. Exit 0 means the week has room: the limit is the runs
  now going plus one, so it ramps one run per tick and never bursts. Any other
  exit, or a command that cannot run, adds no run. Omitted means pace is not used.
- `memory` takes free memory from `memory_pressure` (macOS), less `reserveMB`
  (default 2048), and allows one more run per `perRunMB` (default 400). When
  memory cannot be read, no run is added. Omitted means memory is not used.
- A running agent is never stopped when the limit falls.

### Session cap

Optional `sessionCap` ends a Claude Code agent run whose context is too big.
Every `interval` the queue reads the newest transcript the run wrote under
`projects` for the run's workspace. The context is the last assistant
message's input, cache read and cache creation tokens. At `limit` the queue
stops the run (SIGTERM to its process group, then SIGKILL after the grace),
comments a handover on the run's first issue, runs `notify` and starts the
issue again after `wait`. The stop is no failed try.

| `sessionCap` field | |
| --- | --- |
| `limit` | tokens. Omitted means 300000. |
| `interval` | how often the transcript is read. Omitted means 30s. |
| `projects` | Claude Code's projects folder. Omitted means `~/.claude/projects`. |
| `notify` | the command that tells the shadow. `{repo}`, `{number}`, `{context}` and `{reason}` are replaced. Omitted sends nothing. |

The agent is already stopped, so the handover is written by the queue from
the workspace: for each clone, the branch, the commits not on `origin/main`,
the commits not pushed, the uncommitted files, and the run's last message.
An agent that is not Claude Code writes no transcript there and is never
ended by this check. The 250k alarm stays with `tools/session-cap`: a
headless run cannot be told anything.

`TestQueueEndsARunPastTheSessionCap` and
`TestQueueLeavesARunUnderTheSessionCap` hold this.

### Disk

Optional `disk` stops new work while the disk is low or too many issue
workspaces are on it. Omitted, the queue does not look at either, and a
run is unchanged.

| `disk` field | |
| --- | --- |
| `path` | the folder whose volume is watched. Free space is that volume's. A relative path is beside the config file. Omitted means the workspaces root (`FACET_WORKSPACES`, otherwise `~/Workspaces`). |
| `minFreeGB` | below this many gigabytes free, the queue starts no new issue. A gigabyte here is 1024^3 bytes, the unit `df -g` uses. Omitted means 20. |
| `maxWorkspaces` | at or above this many issue workspaces, the queue starts no new issue. An issue workspace is an `iss-*` directory in the workspaces root whose `.workspace.json` has an issue. A directory with another name, a manifest with no issue, and a symlink are not counted. Omitted means no count limit. |

The check runs once per tick, before the gate. While it refuses, a new
issue does not start, and neither does a run that would spawn a workspace.
A fix run whose workspace is already on disk still starts. A green pull
request is still updated when it is behind its base, and still merged when
it is up to date. `facet reap` is a separate command and is not held, which
is what frees the space. The next tick after the free space and the count
are back inside the limit starts work again.

It logs one line when it begins refusing (`disk: 18 GB free, below 20: starting no new work`,
or the same shape for the workspace count) and one line when it clears
(`disk: clear`). The same words go to the decision log as `disk` and
`disk_clear` when `decisions` is set. Repeating the same state logs nothing.

`--dry-run` prints the refusal and the starts it would have taken, including
a fix it would still run and a landing it would still do. It writes no
decision line.

`TestQueueDiskLowFreeSpaceStartsNoNewRunButFixes`,
`TestQueueDiskAtTheWorkspaceLimitStartsNoNewRunButFixes`,
`TestQueueDiskDoesNotSpawnAMissingFixWorkspace`,
`TestQueueDiskClearingResumesStarts`,
`TestQueueDiskOmittedChangesNothing`,
`TestQueueDiskDryRunPrintsTheRefusalAndTheStarts` and
`TestQueueDiskCountsIssueWorkspacesOnly` hold this.

When an agent or fix run ends (any outcome), the queue drops rebuildable,
git-ignored build output inside that run's workspace (`target/` beside
`Cargo.toml`, `node_modules/` beside `package.json`, `.venv*` with `pyvenv.cfg`
beside a Python manifest, and `dist/` or `build/` beside a `package.json` with
a `"build"` script) as long as git ignores the folder, tracks nothing in it,
the folder holds no repository, and no process uses the workspace. Source,
git, and untracked non-build files stay; the queue logs how much was freed per
run, and a later fix or rebase run rebuilds what it needs.

`TestCleanBuildOutputPerStack`, `TestCleanBuildOutputSafetyGuards`,
`TestCleanBuildOutputSkipsWhenWorkspaceInUse`,
`TestQueueDropsBuildOutputAfterRunEnds`,
`TestQueueDropsBuildOutputAfterFixRunEnds` and
`TestQueueSkipsBuildCleanupWhenWorkspaceInUse` hold this.

### The queue fixes its own red pull requests first

With a `fix` block, each tick looks at the queue's own pull requests before
it picks a new issue. The queue records each issue it starts in the `state`
file (JSON, written to a temp file, flushed to disk and renamed), so a
restarted queue still knows them. A **queue pull request** is one the queue's own run opened, never a
person's. Each start gets a token, kept in the state file, and the run's
prompt tells the agent to end its pull request's description with the line
`Facet-Queue-Run: <token>` (`{marker}` in `prompt` places that line; a prompt
without it has the sentence added at its end). For an issue this queue
started, the queue pull request is the first open pull request seen whose
head branch is the issue's spawn branch (`feature/<number>-…`), that comes
from the repository itself (not a fork), that was opened after the start,
whose author is the account `gh` runs as or an App named in `fix.apps`, and
whose description carries that start's line. The trailer line alone is
never enough, and neither is the author: an App is matched only in the forms
GitHub prints for an App (`app/<slug>` from `gh`, `<slug>[bot]` from the
REST API), which no person's login can take. The queue records its number the first time it sees it,
and from then on only that pull request is the issue's, and only while it
still meets all of that. **A person's own pull request is never touched**:
one for an issue the queue never started, one from a fork, one opened
before the start, one opened by another account, or one without the start's
line, such as a person's pull request opened from the same account on the
same branch shape. When the account cannot be read, no pull request is the
queue's that round, and no start is forgotten. A start recorded before the
token existed has none, so the queue takes no pull request of it as its own.

Before the queue fixes, updates or merges its pull request, or labels the
issue blocked, it reads the issue again (once per round, conditionally, so
an unchanged issue costs no API quota). An issue that is closed, no longer
carries the queue label, or carries `fix.blockLabel` is a person's call now:
the queue leaves its pull request alone, and logs that once. So does an
issue that cannot be read. Removing the label or adding the block label
stops the queue; putting the label back, or removing the block label,
lets it act again on a pull request it has not given up on.

The two stops differ for a green pull request. A missing queue label stops
new runs and fix runs, but not a landing: a green pull request still
updates and merges, so removing the label never orphans one. Only a closed
or blocked issue, a hold, or an issue that cannot be read stops a landing.
When an issue loses the label while its pull request is open and not green,
the queue turns the pull request into a draft and comments once. This is a
change: a lead who removed the label to stop a merge now gets a draft
instead, and stops a merge with the block label or a hold.

Only repositories still in `repos` are
looked at. A state file that cannot be read is a refusal, with the fix
printed.

A queue pull request needs fixing when it is red (the latest run of a check,
told apart by its workflow and its name, concluded `FAILURE`, `TIMED_OUT`,
`ACTION_REQUIRED`, `STARTUP_FAILURE` or `ERROR`) or conflicting (`mergeable`
is `CONFLICTING`). A run that is queued or in progress is the
latest whatever its start time says. A pull request with any check still pending, or whose
mergeable state is `UNKNOWN`, is not judged that round. Nor is one whose fix
run ended less than `wait` ago, or one listed before that, since its new
checks may not be listed yet.

When one needs fixing and a slot is free, the queue starts a **fix run**
for it instead of new work, in the order new issues are taken. Still one
start per tick, and a fix run counts as one agent toward `max`. It runs in
the issue's workspace, spawned again when it is gone. A fix run cut short
because the queue is stopping is not a try.

Every session on a machine shares one GitHub API limit, so the fix stage
reuses a repository's listing of pull requests, with their checks, for 5
minutes, and does not list a repository at all while none of its started
issues can act (each is running, waiting, settling or blocked). New work
reads the same listing, cached the same way, to see whether a pull request
is already open for the issue it is about to start, so an issue whose pull
request waits to land does not cost a listing every round. A restarted
queue lists afresh, and an issue this process already started is not
started again whatever the listing says. A listing that fails starts no fix in that
repository, and is logged.

A pull request still red or conflicting once CI has finished after a fix run
is a failed try. So is a fix whose own commits suppress a finding instead of
fixing it: after the run, and before anything of that pull request is
landed, the queue reads the diff from the head the first fix run started
at. An added line that matches `fix.forbid`, or a higher number in a file
named like a baseline, ratchet or limit, is refused. A file GitHub sends without a patch (a large one) is read at both
commits and diffed locally, so every added line is judged. If such a file
cannot be read, the queue stops retrying, adds the `fix.blockLabel` label,
runs `fix.notify` once and says to read the diff and merge by hand. Any other
diff that cannot be read is not a
pass and is not landed: the queue reads it again after `wait`, then twice
that, doubling up to an hour, and logs each read that fails. The refusal is a failed
try. Nothing of that pull request is landed, and the next try is told the
same way a red one is. After `fix.tries` failed tries the queue adds the
`fix.blockLabel` label to the issue, logs it, runs `fix.notify` once, and
starts no other fix for it. **Blocked stays blocked**: the queue neither
fixes nor lands that pull request again, even if it turns green; it is a
person's now. A label that cannot be added (it does not exist in the
repository, say) is logged with the fix and tried again after `wait`, not
every tick. A pull request that turns green keeps its fix record (tries stay
bounded across a green-then-red cycle), and one that is merged or closed drops
the issue from the state.

**Green but behind: update and land, no model run.** With `fix.land` (on
unless set to `false`), every queue merge goes through the update-and-wait
path, whatever the repository's branch protection requires. A queue pull
request that is green (at least one check, every latest one passed) and not
a draft is merged only when its head contains the base's current tip and its
checks ran on that head. If the base moved, the queue merges the base into
it (`gh pr update-branch`, a merge, never a rebase) and waits for green
again. A conflict on that update counts as red and goes through the fix
path above. One that is green and up to date is merged with the
repository's own method, read from its settings (squash, merge or rebase,
in that order of preference; squash where it is the only one allowed), and
only at the head commit that was judged. A pull request is green for landing
only when every latest check passed: success or skipped (as on GitHub, so a
path-filtered required job passes), or neutral for a check the base branch does
not require. A cancelled, stale or unset check is not a pass, required or not,
and neither is a missing required check. The queue reads the required names from the base branch's rules and
from classic branch protection. A branch with neither requires nothing, and
every check is still held to that rule; when they cannot be read, no check is
taken as required and the same rule applies. A source GitHub answers with a
404, or with the 403 "Upgrade to GitHub Pro or make this repository public to
enable this feature." (a private repository on a plan without rulesets or
branch protection), is not there: the merge method then comes from the
repository's settings alone. Any other failure, another 403 included, is an
error: nothing is merged while the branch's rules cannot be read for the merge
method. Required checks and branch rules are GitHub's to enforce: a
merge GitHub refuses is never forced (no `--admin`). It is retried after
`wait`, then after twice that, doubling up to an hour, and the refusal is
logged once per step rather than once per tick. The count and the wait are
kept in the state file, so a restart does not start them over. A new head,
or a check result that changed, resets the count. After five refusals of
the same head the queue stops trying that pull request, adds
`fix.blockLabel`, runs `fix.notify` with the refusal text, and logs it.
While that label is on the issue the queue does not touch the pull request,
new head or not. At
most one pull request per repository is merged per round. Neither step runs
an agent or the gate, and neither takes a slot. An update of a pull request
that is behind is once per listing. An update that fails for a reason other
than a conflict keeps the listing and waits like a refused merge: `wait`,
then twice that, doubling up to an hour, logged once per step; a new head
starts that count again. A merge GitHub refuses waits as above.

After a successful merge, the queue runs `facet reap --path <workspace>
--yes` for that issue. Reap's normal checks still apply; if it refuses, the
queue logs the reason and leaves the workspace for manual or nightly reap.
Reaping runs no agent or gate and takes no slot.

**Paths the queue does not merge by itself.** Optional top-level
`manualMerge` (omitted, and so off, by default) takes `paths`, a list of
globs, `who`, a name for whoever merges those pull requests, and `repos`,
per repository (`owner/name`, one listed in the top-level `repos`) a `who`
of its own and more `paths`; a repository's paths are added to the common
ones, never put in their place. Globs are written as for `serialize`, and
match without regard to case. [docs/queue.example.json](docs/queue.example.json)
lists agent instruction files, agent settings, agents, commands, hooks,
skills, MCP config, workflows and actions, tool environment files,
`renovate.json` and `CODEOWNERS`; name each script a repository's hooks run under that
repository, because the queue does not read settings to find them. A green
queue pull request that changes a matching path, under its new name or the
one it was renamed from, is not merged. The queue comments on it once, with
the files and who merges it (again only if a matching file it has not named
appears), and adds no label and starts no fix run for the hold. It still
updates the branch from its base, and fixes it if it turns red or
conflicts. If GitHub's auto-merge is on for such a pull request, the queue
turns it off, and does not update the branch while it is still on. The queue
merges nothing it cannot check: when the changed files cannot be read, or
the pull request's head or base is no longer the one asked about, it reads
again later. The list is GitHub's comparison of the base with the judged
commit, which stops at 300 files: a pull request that reaches that is left
to `who`. An older pull request held this way does not hold up younger
ones under `serialize`. A held pull request still counts as not landed, so
after 2 hours it is reported like any other, with `fix.notify`.

This is a rule about what the queue merges, not a permission: an agent or
anyone else with write access can still merge. The queue adds a sentence to
each agent and fix prompt saying not to, and only branch protection can
enforce it.

**Serialize pull requests that touch a shared file.** Optional top-level Optional top-level
`serialize` takes `paths`, a list of globs (for example `**/*baseline*`,
`**/config.json`, `**/*.lock`, `package-lock.json`, `go.sum`). Omitted means
no serialization. When set, the queue reads each open queue pull request's
changed files (one call per pull request, cached with the pull request
listing). While an open queue pull request in a repository touches a
matching file, no other queue pull request touching a matching file in that
repository is landed: the oldest lands first, and the others wait and are
logged once (`waits for #<pr>, shared file <path>`). `--dry-run` lists the
waits.

**Nothing lands while the base branch is red.** The queue reads each
repository's recent workflow runs on the base branch (`gh run list`, cached
for a minute). Each workflow is judged by its latest finished run. A run in
progress does not clear an earlier failure; a cancelled or skipped run is
passed over for the run before it. While any workflow is red, or the runs
cannot be read, the queue neither updates nor merges a pull request in that
repository. It logs the reason once per state (`main is red (...)`). A pull
request whose issue carries the `fixes-main` label is the exception, so a fix
can recover a broken base.

| `fix` field | |
| --- | --- |
| `command` | the fix run's argument list, with `{prompt}`. Placeholders: those of a start, plus `{pr}` (the number), `{branch}`, `{base}` (the pull request's base branch), `{reason}` (`red: <check> is FAILURE` or `conflicts with <base>`) and `{try}`, from 1. |
| `prompt` | the fix run's task text, expanded the same way. Omitted means a prompt that opens with "never take a shortcut; take the long road, or stop, say so in the report, and label the issue blocked", then says: make CI green on the same branch, merge `origin/{base}` into it if it conflicts, never weaken a test without the repository's own rule for that, never clear a ratchet, baseline or lint finding by suppressing it, and if that is the only way, stop and say so, push, exit. |
| `gate` | run before a fix start, with the same placeholders; exit 3 and 4 and any other non-zero exit act as for new work. Omitted means the main `gate` runs. A gate that refuses a repository with a red pull request needs a different gate here. |
| `tries` | failed tries before the issue is blocked, 1 to 5. Omitted means 2. |
| `blockLabel` | the label a blocked issue gets. It must exist in the repository. Omitted means `blocked`. |
| `notify` | an argument list run once when an issue is blocked: `{repo}` `{number}` `{pr}` `{reason}`. `{pr}` is empty when the agent itself failed (the reason says so, with the exit status). Omitted means none. |
| `land` | update a green queue pull request that is behind its base, and merge one that is up to date, as above. Omitted means `true`. |
| `apps` | GitHub Apps whose pull requests are also queue pull requests when they carry the start's line, for agents that open pull requests as an App. Each entry is the App's slug, written as `gh pr list --json author` prints it (`app/<slug>`), as `<slug>[bot]`, or bare. Omitted means only the account `gh` runs as. |
| `forbid` | regular expressions matched against lines a fix run added. A match, or a higher number in a file whose name is a baseline, ratchet or limit, refuses the fix (see above). Omitted means patterns for a postfix `!` after an identifier, `]` or `)`, ` as `, `as any`, `@ts-ignore`, `@ts-expect-error`, `# type: ignore`, `eslint-disable`, `nolint` and `noqa`. An empty list turns the check off. |

`--dry-run` lists the fix runs first (`would fix <repo>#<n> PR #<pr>:
<reason>, try <k> of <tries>`), then new starts, together up to `max`. It
also lists what it would land (`would update …`, `would merge …`) and an issue
it would block (`would label …`). It adds no label, updates and merges nothing, and
writes no state. It runs the gate as for a start.

`TestQueueFixesARedQueuePRBeforeANewIssue`,
`TestQueueSetsFacetQueueRunInEveryRun`,
`TestQueueFixesAConflictingQueuePR`, `TestQueueDoesNotJudgeAPendingQueuePR`,
`TestQueueNeverTouchesAPROfAnIssueItDidNotStart`,
`TestQueueNeverAdoptsAPersonsPROnTheIssueBranch`,
`TestQueueLandsAPRAConfiguredAppOpened`,
`TestQueueNeverAdoptsAnAppPRWithoutEverythingElse`, `TestAuthorIsApp`,
`TestQueueLeavesAPRAloneOnceItsIssueIsClosedUnlabelledOrBlocked`,
`TestQueuePromptCarriesTheRunMarker`, `TestQueuePromptHasNoMarkerWithoutFix`,
`TestQueueKeepsTheStartWhenTheAccountCannotBeRead`,
`TestQueueDoesNotTouchARecordedPRFromAFork`,
`TestQueueActsOnlyInTheConfiguredRepositories`,
`TestQueueBlocksAfterTheLastFailedTry`,
`TestQueueKeepsABlockedIssueBlocked`,
`TestQueueTriesAMissingBlockLabelOncePerWait`,
`TestQueueKeepsFixTriesAcrossAGreenStreak`,
`TestQueueDoesNotCountAFixStoppedWithTheQueue`,
`TestQueueStateSurvivesARestart`, `TestQueueStateIsSyncedBeforeTheRenameAndAfter`,
`TestQueueRefusesAStateFileAnotherQueueHolds`,
`TestQueueStartsNoFixWhenThePRListingFails`,
`TestQueueListsARepositoryOnlyWhenItsIssuesCanAct`,
`TestQueueReusesTheListingForAnIssueThatWaitsToLand`,
`TestQueueUpdatesAGreenPRBehindItsBaseWithoutAnAgent`,
`TestQueueFixesAPRWhoseUpdateConflicts`, `TestQueueBacksOffAFailedUpdate`, `TestQueueMergesAGreenUpToDatePR`,
`TestQueueLandsNeitherADraftNorAPRWithNoChecks`,
`TestQueueTriesARefusedMergeOncePerListing`,
`TestQueueRetriesARefusedMergeAfterTheWait`,
`TestQueueStopsMergingAfterFiveRefusals`,
`TestQueueResetsAMergeRefusalWhenTheHeadChanges`,
`TestQueueKeepsAMergeWaitAcrossARestart`,
`TestQueueDoesNotLandACancelledRequiredCheck`,
`TestQueueDoesNotLandACancelledCheckThatIsNotRequired`,
`TestQueueDoesNotLandACancelledCheckWhenNothingIsRequired`,
`TestQueueRefusesAFixThatSuppresses`, `TestQueueBacksOffAnUnreadableFixDiff`,
`TestQueueLandsNothingWithLandOff`, `TestQueueFixPromptNamesTheBase`,
`TestQueueDryRunListsFixRunsFirstAndWritesNothing`,
`TestQueueDryRunSaysWhatItWouldLand`,
`TestQueueSerializesTwoGreenPRsTouchingASharedFile`,
`TestQueueLandsTwoPRsWithDisjointFiles`,
`TestQueueBlocksMergeWhenBaseMovedAfterChecks`,
`TestQueueOmittedSerializeChangesNothing`,
`TestQueueDryRunListsSerializeWaitsAndAtMostOneMergePerRepo`,
`TestQueueCachesPRFilesAndLogsWaitOncePerListing`,
`TestQueueLeavesAHeldPRForAPerson`,
`TestQueueStillUpdatesAHeldPRBehindItsBase`,
`TestQueueMergesAPRThatTouchesNoHeldPath`,
`TestQueueDoesNotMergeWhenTheFilesCannotBeRead`,
`TestQueueDoesNotMergeAnIncompleteFileList`,
`TestQueueDoesNotMergeWithoutAWayToListFiles`,
`TestQueueTurnsAutoMergeOffOnAHeldPR`,
`TestQueueDoesNotUpdateAHeldPRWhoseAutoMergeStaysOn`,
`TestQueueSerializeDoesNotWaitForAHeldPR`,
`TestQueuePromptsSayWhatNotToMerge`, `TestPRChangedFiles`
and `TestQueueWithoutFixChangesNothing` hold this.

## The credential preflight

Everything facet does on the forge rides one `gh` credential, shared with
every other tool and agent session on the machine. That credential has been
invalidated before with no announcement, and the fault was found mid-operation
rather than up front.

`facet preflight` checks the credential surface before it is needed:

```
$ facet preflight
host        github.com
account     RiccardoCereghino
token type  ghp_ (value never read)
scopes      read:org, repo, workflow
protocol    ssh
source      ~/.config/gh/hosts.yml

✓ credential preflight passed
```

It checks that gh is logged in and the account is active (and, with
`FACET_GH_ACCOUNT` set, the expected one);
that the token is **not** a `gho_` OAuth-App token — GitHub issues one per (app,
user) pair, so any other `gh auth login` anywhere silently invalidates it, which
is what happened; that `repo`, `read:org` and `workflow` are all granted (a fine-grained
`github_pat_` token has permissions rather than scopes, which gh cannot list, so
for one the scopes check is reported as not run); that
git's **host-level** protocol is `ssh` (`gh auth login --with-token` flips it to
https silently, and `gh config get git_protocol` reports the *global* default, so
it is the wrong thing to read); and that `~/.ssh/id_ed25519` exists and is not
group- or world-readable, since that key authenticates every push.

`facet spawn` runs the same checks first, before routing and before the issue
lookup, and **warns** about each problem rather than refusing. It leaves out the
token-type rule: a default `gho_` token breaks nothing about a spawn, so only
`facet preflight` reports it. A credential that cannot
reach GitHub at all fails at the issue lookup, before anything is created. The
workspace core (`new`, `add`, `sync`, `restore`) never consults the credential.

The account check is opt-in: set `FACET_GH_ACCOUNT` to the login the credential
must belong to.

Two properties are deliberate. It reads `gh auth status` and nothing else,
because gh reports a credential as invalid *without* a valid credential: the
check does not go blind during the fault it exists to catch. And it never reads,
prints or stores a token value — only the type prefix — and never calls
`gh auth login`, `logout` or `refresh`, because a repair path that can leave the
machine with no credential is the same class of fault as the outage.

Both are also true of the failure path, and `preflight` works with no workspaces
root and a broken config: the thing you reach for when the lab is wrong cannot
require the lab to be right.

## A checkout you already have becomes a worktree

When `~/Projects` already holds a checkout of a repository a workspace
declares, `sync`, `restore` and `spawn` add a git worktree of that checkout
instead of cloning again. The workspace then costs its working tree and
nothing more: no second `.git`, and no mirror to keep in step.

- The checkout is `~/Projects/<name>` or `~/Projects/<repository>`, and is
  used only when its `origin` is the clone's URL. A directory of that name
  tracking another repository is left alone, and the clone is made as below.
- facet fetches `origin` there and adds the worktree on a detached HEAD at the
  default branch; `spawn` then puts the home clone on the issue branch. The
  checkout's own branch, index and files are never touched, so it stays on
  `main`. A local branch of the issue's name that holds commits origin lacks
  makes `spawn` refuse rather than reset it.
- A worktree shares the checkout's branches, stash, remotes and hooks. A
  branch made in the workspace is a branch of the checkout, and stays there
  after `reap`. An extra remote the manifest names is not added: it would
  land in that shared config, outside the workspace. Sync skips it and warns.
- `--no-worktree` clones every repository, as before.

## Mirrors make the clones cheap

A repository with no checkout under `~/Projects` is cloned.
`facet sync --via-mirror`, and every `facet spawn`, clones from a bare mirror under
`~/Projects/.mirrors/` rather than from the forge. Git hardlinks `.git/objects`
when cloning from a local path, so a second workspace over the same repository
costs its working tree and **zero bytes of objects**. Each clone keeps an
independent `.git`, and `origin` is repointed at the forge, so pushes and fetches
reach GitHub.

Hardlinks rather than `--shared`/alternates: an inode outlives the mirror's
directory entry, so repacking or garbage-collecting either side is safe. And
correctness never depends on a mirror being fresh — a failed mirror fetch is a
warning, because every clone's origin is the forge.

## Design

**`facet` knows nothing about your organisation.** Which repositories a label
implies and what hazards an area carries are *data*, read from facet's own
config directory (`$XDG_CONFIG_HOME/facet`, defaulting to `~/.config/facet`,
overridable with `FACET_ROUTING` and `FACET_KNOWLEDGE`):

| File | What it holds |
| --- | --- |
| `routing.json` | the repo table, the label → repos prior, and the project board |
| `knowledge/area-*.md` | durable hazards, inlined into a spawned workspace |

Two helper scripts keep `routing.json` consistent: `scripts/gen-owner-map.py`
regenerates `ownerRepoToKey` from each repository's `repos[].url`, and
`scripts/check-routing-parity.sh` verifies that `areaMap` covers every routed
repository and that `ownerRepoToKey` has not drifted. Both default to
`$FACET_ROUTING` or `${XDG_CONFIG_HOME:-$HOME/.config}/facet/routing.json`.

A knowledge fragment holds **invariants only** — things true about a system
whichever issue you happen to be working on. Status, phase and "as of" notes belong
in the long-lived workspace named by the fragment's `source_workspace`. Keeping the
two apart is the only thing that stops a fragment quietly becoming a second, staler
source of truth. The loader rejects a `kind:` other than `invariants`.

**`facet` shells out to `git` and `gh`** rather than using a pure-Go git library.
It needs Git-LFS, credential helpers, SSH-agent auth and — decisively — the
`--local` hardlink clone, none of which `go-git` provides. And `gh` already holds
working, multi-account authentication.

**The manifest format is frozen.** `facet` reproduces one byte for byte, inserting
only the empty schema keys a file predates. It never reformats or reorders one, so
it can be adopted by an existing, versioned set of workspaces without churn.

## Guarantees, and the tests that hold them

- **An existing clone is never touched** by `sync` — no pull, no reset, no clean.
  It may hold the only copy of unpushed work.
- **`sync` writes only inside the workspace.** A clone or link key must be one
  directory name and a link target a folder under the projects root; a manifest
  naming `../x`, `a/b` or `/abs` is refused when it is read, before anything is
  cloned or linked (`TestValidate`, `TestReadRefusesAnEscapingKey`).
  `--bootstrap` (and `restore`, and `facet add link` when it records an origin)
  is the other write: it clones a missing link target under the projects root.
  The destination's parent is resolved first, and a parent outside that root
  is refused, so a symlink committed inside a checkout cannot send the clone
  elsewhere
  (`TestSyncBootstrapRefusesACloneThroughASymlinkOutOfTheProjectsRoot`).
  A clone folder that exists but is not the top level of its own repository
  is left alone. Sync checks with `git rev-parse --show-toplevel` and, when
  that is not the folder, runs no further git there, so a remote cannot be
  added to the enclosing repository
  (`TestGrillSyncRemoteOnAPlainDirWritesTheEnclosingRepository`,
  `TestSyncSkipsACloneFolderThatIsNotItsOwnRepository`).
  An extra remote is not added to a worktree clone. That clone shares the
  checkout's git config, so the remote would be written outside the workspace.
  Sync skips it and warns
  (`TestGrillSyncRemoteOnAWorktreeCloneWritesTheCheckoutConfig`,
  `TestSyncSkipsAnExtraRemoteOnAWorktreeClone`).
  The remaining write outside the workspace is git's own, in a checkout a clone
  becomes a worktree of: a fetch of `origin`, and the worktree's entry in that
  checkout's `.git`.
- **A manifest URL is never read as a git option.** Every git call that takes a
  URL, path or remote name from the manifest puts `--` before it, so a URL such
  as `--upload-pack=<command>` is looked up as a repository and fails
  (`TestCloneTakesAURLStartingWithDashesAsARepository`).
- **facet's git runs no hook, file-system monitor or `ext::` remote a
  repository's config names.** Every git command facet runs starts with
  `-c core.hooksPath=/dev/null -c core.fsmonitor=false
  -c protocol.ext.allow=never`, and command-line config outranks every config
  file. So inspecting, fetching, reaping or pruning a clone runs git alone,
  whatever the clone's `.git/config` and hooks directory hold
  (`TestRunStartsNoProgramTheRepositoryConfigNames`). This holds for every
  facet command, including the `worktree add` and the checkout of a spawn: a
  hook of the checkout a worktree is made from does not run either. Other keys
  that name a program are left as configured, because git-lfs and a person's
  own ssh and credential settings use them: a clean or smudge filter,
  `core.sshCommand`, a credential helper, a remote's `uploadpack`. reap's
  content check does not trust a clean filter's answer (see "`reap` sees every
  untracked and modified file" below); the filter itself still runs.
- **`--prune` deletes only links**, never a clone: each entry is confirmed to be
  a symlink before it is removed, so a plain directory is never mistaken for one.
- **`reap` counts commits reachable from any local ref and from no remote.**
  Every ref is local except `refs/remotes`, `refs/tags` and `refs/notes`: HEAD,
  every branch, `refs/replace`, and any namespace a tool writes, so a list of
  names cannot miss the next one (`TestReapHoldsACommitOnlyALocalRefReaches`).
  A local ref that points at a tree or a blob holds, since nothing tells
  whether a remote has it (`TestReapHoldsALocalRefThatIsNotACommit`); the stash
  holds as a stash (`TestReapDoesNotCountRefsOutsideLocalWork`), even once its
  reflog is expired and `git stash list` prints nothing
  (`TestReapHoldsAStashWhoseReflogWasExpired`). Unlike
  `@{u}..HEAD`, that also catches a branch which was never
  pushed at all — the branch most easily lost. Only the refs of a configured
  remote count, refreshed by the fetch below, so a ref left under
  `refs/remotes` by a remote removed by hand proves nothing
  (`TestReapHoldsWorkOnlyAStaleRemoteRefHas`), and neither does a symbolic
  ref there, which names whatever it points at, a local branch included, and
  which no prune deletes (`TestReapHoldsABranchASymrefUnderARemoteNames`);
  and only a remote whose
  repository is outside the workspace, so the clone itself, a bare backup in
  it or a sibling clone is no copy
  (`TestReapHoldsWorkWhoseOnlyRemoteIsInsideTheWorkspace`). The repository is
  resolved as git reads it: a directory outside whose `.git` is a gitfile or a
  symlink into the clone is the clone
  (`TestReapHoldsWorkWhoseRemoteIsAGitfileIntoTheClone`); a URL that names a
  file counts only when the file is a bundle, since git follows a gitfile
  there too (`TestReapHoldsWorkWhoseRemoteURLIsAGitfileIntoTheClone`,
  `TestReapCountsWorkInABundleOutsideTheWorkspaceAsPushed`); and a backup that
  borrows the clone's objects through its alternates (`git clone --shared`),
  or whose `objects` directory is a link into the clone
  (`TestReapHoldsWorkPushedToABackupWhoseObjectsAreTheClones`), holds none of
  them
  (`TestReapHoldsWorkPushedToABackupThatBorrowsTheClonesObjects`). In a worktree
  clone, whose branches are the checkout's and stay with it, HEAD and the
  worktree's own refs count (`refs/worktree/*`, `refs/bisect/*`, and
  `refs/rewritten/*`, where an interrupted `rebase -r` keeps its labels),
  since they go with it
  (`TestReapHoldsACommitOnlyAPerWorktreeRefReaches`,
  `TestReapHoldsACommitOnlyARebaseLabelReaches`). It fetches every remote with
  `--prune` first, not only `origin`, so a branch deleted from a fork since it
  was pushed there no longer reads as pushed; a remote it cannot fetch holds
  the workspace and is named, since a branch deleted or force-pushed upstream
  since the last fetch would still read as pushed against stale refs
  (`TestReapFetchesEveryRemoteBeforeCountingWorkAsPushed`,
  `TestReapNamesTheRemoteItCouldNotFetch`,
  `TestReapHoldsWorkWhenTheFetchFailsAndOnlyAStaleRemoteRefHasIt`). It fetches into
  `refs/remotes/<name>/` only, whatever the remote's own refspec says, so a
  remote added with `--mirror=fetch` cannot prune local branches away, not even
  in a dry run (`TestReapsFetchNeverWritesOutsideRefsRemotes`).
- **`reap --reapable` leaves alone a workspace it could not fetch for**, and
  names it: "nothing unpushed" was judged against refs on disk
  (`TestReapReapableHoldsAWorkspaceJudgedAgainstAFailedFetch`). It fetches
  each repository once, so worktree clones of one checkout do not fetch into
  the same refs at once and collide (`TestSharedFetchFetchesEachRepositoryOnce`).
- **`reap` judges every repository a clone holds as a clone of its own**,
  recursively: a submodule's commits, branches and stash live in the clone's
  git directory and go with it, while the superproject sees only the commit it
  records (`TestReapHoldsAnUnpushedSubmoduleCommit`). That includes a
  submodule that is not checked out, switched to a commit without it or
  deinitialised, whose repository stays in the clone's git directory
  (`TestReapHoldsASubmoduleThatIsNotCheckedOut`); a repository added with
  `git add` and no `.gitmodules`
  (`TestReapHoldsAnEmbeddedRepositoryWithoutGitmodules`); and one made inside
  a directory the clone tracks files in
  (`TestReapHoldsARepositoryInATrackedDirectory`).
- **`reap` sees every untracked and modified file whatever git's config says.**
  Its status check names `--untracked-files=all` and `--ignore-submodules=none`,
  so `status.showUntrackedFiles=no` cannot hide a new file from it
  (`TestReapHoldsAnUntrackedFileTheConfigHides`), and turns off
  `core.fsmonitor`, whose hook can miss an edit
  (`TestReapSeesAnEditTheFSMonitorMisses`). A tracked file marked
  `assume-unchanged` or `skip-worktree`, or read through a clean filter, is
  hashed as it is on disk and compared with what is committed, in a clone and
  in the enclosing repository alike, since git status skips the first and sees
  the second only through the filter (`TestReapSeesAnEditBehindAnIndexBit`,
  `TestReapHoldsAnEnclosingEditBehindAnIndexBit`,
  `TestReapSeesContentACleanFilterHides`). A Git LFS file is no hidden edit
  when the committed pointer names its content, though the census below still
  holds it (`TestReapJudgesAnLFSFileByThePointerItsBlobHolds`); any other
  filter that changes what it stores, such as git-crypt's, holds the file. A clone whose
  `core.worktree` points elsewhere holds, since git would read that directory
  instead of the one reap deletes
  (`TestReapSeesFilesWhenCoreWorktreePointsElsewhere`). A rebase, merge,
  cherry-pick or revert stopped partway holds, since its state lives only in
  the git directory: a rebase stopped at a `break` leaves a clean tree while
  the edits it autostashed are named by no ref
  (`TestReapHoldsARebaseInProgress`).
- **`reap` reads the repository on disk, not what the environment tells git.**
  Every git call drops `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE` and the
  other variables that point git at another repository, index or config (git
  sets `GIT_DIR` for a `!facet reap` alias), ignores replace refs, which are
  local and never pushed, and reads every path as a file name, never as
  pathspec magic (`TestReapIgnoresAnInheritedGitDir`,
  `TestReapIgnoresAReplaceRefThatGraftsALocalCommitOntoTheRemote`,
  `TestReapHoldsAFileWhoseNameIsPathspecMagic`). A repository whose git
  directory has `info/grafts`, the older local rewrite that nothing turns off,
  holds (`TestReapHoldsAGraftFile`), and so does one whose alternates lead into
  the workspace, since the objects it borrows go with it
  (`TestReapHoldsACloneThatBorrowsObjectsFromTheWorkspace`). So does one with
  a file in `annex/objects` or `lfs/objects` of its git directory, content
  that git-annex or Git LFS keeps there while the pushed blob is only a
  symlink or a pointer, and that facet cannot see on any remote: copy it out
  (`git annex copy --to <remote>`, `git lfs push --all <remote>`), then reap
  the workspace by name with `--force`
  (`TestReapHoldsContentInAGitDirObjectStore`). The landing proof names the
  default branch by its full ref, so a local branch called `origin/main` is not
  taken for it (`TestReapHoldsALocalBranchNamedOriginMain`). A ref that is
  itself symbolic is not taken for it either, so a chain from
  `refs/remotes/origin/HEAD` through another symref to a local branch cannot
  pass by comparing that branch with itself
  (`TestReapHoldsABranchASymbolicDefaultRefNames`).
- **`reap` refuses when it cannot tell whether a pull request is open.** Only
  gh's "no pull requests found" counts as none; a repository gh cannot resolve
  (renamed, transferred, unreadable) holds the workspace
  (`TestViewPRRefusesWhenTheRepositoryCannotBeResolved`).
- **`reap` refuses while a clone has a linked worktree** (`git worktree add`):
  its files and detached commits are invisible to the checks above, and deleting
  the clone deletes its repository (`TestLinkedWorktreeBlocksReap`).
  A clone or plain worktree that is itself a worktree is held by any worktree
  inside its directory, such as Claude Code's `.claude/worktrees`, which goes
  with it (`TestWorktreeCloneIsHeldByAWorktreeNestedInIt`,
  `TestPlainWorktreeIsHeldByAWorktreeNestedInIt`).
- **`reap` deletes only files it can account for.** After every other check it
  takes a census of the real path it deletes, links never followed: each file
  is hashed as git names a blob and must be in a commit a counted remote has,
  in the repository whose work tree holds it (the enclosing repository for a
  file beside the clones); or it lies in a directory something rebuilds,
  named from the top of the clone or worktree holding it, so a clone called
  `dist` or a repository inside a clone at `node_modules` is read like any
  other (`TestCensusLooksInsideRepositoriesAtRebuiltNames`); or it is facet's
  own file, the `CLAUDE.md` spawn wrote, a declared link, or in the git
  directory of a repository another check judges. Anything else holds: an
  untracked file, a commit no remote has, a file in a `.Git` of another case,
  a fifo (`TestCensusHoldsWhatNoRemoteHas`); a Git LFS file whose pushed
  pointer is all that accounts for it, since a pointer pushed with
  `--no-verify` or without the hook leaves the object on no store and facet
  reads no store: push it with `git lfs push --all <remote>`, then reap the
  workspace by name with `--force`
  (`TestCensusHoldsLFSContentOnlyItsPointerAccountsFor`); a loose file committed in the enclosing
  repository but never pushed
  (`TestCensusHoldsALooseFileCommittedButNotPushed`); a repository nothing
  judges, git directory included (`TestCensusHoldsAnUnjudgedRepository`). A
  file is read as it is on disk, never through a filter; a file the `ident`
  attribute expanded matches only when every keyword names its own pushed
  blob, so a note written into one holds
  (`TestCensusReadsTheIdentKeywordExactly`). A tracked file with no filter
  attribute also matches when git, asked to write its index entry elsewhere,
  writes the same bytes from a pushed blob, as with `text eol=crlf` or
  `working-tree-encoding`; a copy checkout would not write, such as one line
  ending changed, holds
  (`TestCensusAccountsForWhatCheckoutWritesFromAPushedBlob`).
- **`reap` refuses while anything beside the clones exists nowhere else**, in an
  issue workspace as in a long-lived one: a checkout `facet rm` dropped from the
  manifest, a hand clone, a note at the root. It deletes only what it can
  account for: every entry at the top level is a declared clone, a declared
  link, facet's own file (a regular file at one of its names: a directory there
  holds, `TestReapReadsWhatIsAtAnOwnFilesName`), the `CLAUDE.md` spawn wrote,
  or a directory whose
  every file an enclosing repository (`~/Workspaces` usually is one) has
  committed at that exact path with the same bytes
  (`TestIssueWorkspaceHoldsFilesBesideItsClones`,
  `TestReapAccountsOnlyForCommittedBytes`). Committed means in its HEAD: a file
  that repository ignores, even when it ignores the whole workspace, or has
  only staged, holds
  (`TestReapHoldsANoteInAWorkspaceTheEnclosingRepoIgnores`). A name matches
  byte for byte, never across case or Unicode forms, so a note renamed in case
  only on macOS's disk, or whose name the disk keeps decomposed, holds
  (`TestReapHoldsAnEditedNoteRenamedInCaseOnly`,
  `TestReapHoldsANoteWhoseNameIsDecomposed`); a symlink the manifest does not
  declare holds (`TestReapHoldsAnUndeclaredSymlink`). Only a repository above
  the workspace counts: a workspace that is itself a repository (someone ran
  `git init` in it) keeps its history in the `.git` that reap deletes, so it
  holds, pushed or not, and so does a `.git` git cannot read
  (`TestReapHoldsAWorkspaceThatIsItsOwnRepository`,
  `TestReapHoldsARepositoryAtTheWorkspaceRoot`). A repository beside the
  clones, at any depth (git or another VCS, bare included), holds whatever the
  enclosing repository records of it: `git add -A` keeps a hand clone as a
  gitlink, its HEAD's sha and none of its commits
  (`TestReapHoldsAHandCloneTheEnclosingRepoHasAsAGitlink`,
  `TestReapHoldsAGitlinkedHandCloneThatMovedOn`,
  `TestReapHoldsAGitlinkedHandCloneOneLevelDown`,
  `TestReapHoldsARepositoryDeepInALooseDirectory`). The `CLAUDE.md` spawn
  writes is facet's own only while it hashes to what spawn recorded in the
  manifest; edited, or spawned before the hash was recorded, it holds: nothing
  rewrites it, so an agent's notes there are the only copy
  (`TestIssueWorkspaceHoldsAnEditedClaudeMD`). Only a symlink counts as a
  link: a real directory at a name the manifest declares a link holds too
  (`TestReapHoldsARealDirectoryAtALinkName`), and `facet add link` refuses a
  name a directory already holds, before it writes the manifest
  (`TestAddLinkRefusesARealDirectoryAtItsName`).
- **`reap` refuses while a repository it does not judge sits anywhere in a
  clone's work tree**, such as a fork cloned into an ignored `vendor/` to
  patch: its commits are invisible to the checks above, and it goes with the
  clone (`TestReapHoldsARepositoryInAnIgnoredDirectory`). One walk reads the
  whole tree, ignored directories included, never following a symlink; only a
  git repository at a gitlink or in a tracked directory is judged, as a clone
  (above). Any VCS counts, and so does a bare repository, which has no `.git`
  (a backup the clone pushes to there would make its commits read as pushed)
  (`TestReapHoldsAnyRepositoryInAnIgnoredDirectory`), an ignored directory
  that is itself the marker, such as a hidden `.hg/` or Jujutsu colocated at
  the clone's root (`TestReapHoldsARepositoryWhoseMarkerIsTheIgnoredDirectory`),
  and another VCS beside a judged repository's `.git`
  (`TestReapHoldsAnotherVCSBesideASubmodulesGit`). A marker git tracks, such as
  a test fixture, is committed content and does not hold. A submodule's
  directory that is not checked out holds when it is not empty: git status
  never looks there, so its files are in no repository
  (`TestReapHoldsFilesInASubmoduleDirectoryThatIsNotInitialised`,
  `TestReapDoesNotHoldOnAnEmptySubmoduleOrATrackedMarker`).
- **`reap` refuses while a clone holds a file it ignores that nothing
  rebuilds**, such as a `.env` or a local config: the clone is its only copy
  (`TestReapHoldsAnIgnoredFileNothingRebuilds`). Dependency folders and build
  output do not hold: prune's rebuildable list (`node_modules`, `.venv`, the
  Python tool caches, `.next`, `.turbo`, `.parcel-cache`), plus `target`,
  `dist`, `__pycache__` and `.DS_Store`, at any depth.
  Reap also lets go of tool environments and test run leftovers, named by
  their path from the clone's top: under `.tools/venv/` or `.tools/pip-cache/`,
  under `.venv-types/` or `.import_linter_cache/`, `test-results/.last-run.json`
  and under `test-results/.playwright-artifacts-<n>/`. Prune does not delete
  them. A bare `venv`, `.tools` or `pip-cache`, `.tools/notes` and anything
  else in `test-results/` still hold, and so does a repository inside any of
  these (`TestReapReleasesToolEnvironmentsAndTestRunLeftovers`,
  `TestReapHoldsTheNearMissesOfToolEnvironments`,
  `TestReapHoldsWorkBesideToolEnvironments`).
  Reap also lets go of a real directory named `.pnpm-store` at the workspace
  root, the store a pnpm install leaves beside the clones. A file or symlink
  of that name, the name anywhere else beside the clones, and a store with a
  repository inside it still hold (`TestReapReleasesAPnpmStore`,
  `TestReapHoldsTheNearMissesOfAPnpmStore`). This releases something reap
  held before.
- **What `reap` does not protect:** what those rebuildable directories hold;
  commits reachable only from a local tag (a clone carries every upstream tag,
  so a tag cannot tell your work from a release); and commits reachable only
  from the reflog (amended, rebased or reset away) or from `refs/notes`, since
  every rebase leaves the first and no fetch brings back the second, so either
  would hold every workspace. Copy or push those first.
- **`prune` deletes only directories git ignores**, named in a fixed list of
  rebuildable ones, holding no tracked file and outside any nested repository
  or worktree; an ignored `.secrets/` or an unignored `node_modules` stays
  (`TestPruneDeletesWhatWasFoundAndNothingElse`). One with a repository
  anywhere inside it, such as an editable pip install in a `.venv`, stays too,
  whether git, Mercurial, Jujutsu, Subversion, Sapling, Bazaar, Darcs, Pijul,
  CVS, RCS, SCCS or Fossil, a bare git repository or a Fossil repository file
  (`TestInspectPruneKeepsADirectoryHoldingARepository`,
  `TestPruneKeepsADirectoryHoldingANonGitRepository`), and so does one with
  no file that rebuilds it tracked beside it, such as a hand-built `.venv` with
  no `pyproject.toml`: an untracked one, or one further up, does not count
  (`TestPruneKeepsADirectoryNothingTrackedBesideItRebuilds`,
  `TestPruneKeepsWhatNothingTrackedRebuildsAndSaysWhy`). Beside a `.venv` or
  a `node_modules`, a file that declares no package to install does not count
  either, such as a `pyproject.toml` holding only ruff's settings or a
  `package.json` holding only `"type": "module"`, nor one changed on disk
  since it was staged (`TestPruneKeepsADirectoryBesideAFileThatInstallsNothing`,
  `TestPruneDeletesADirectoryBesideAFileThatInstallsIt`).
- **`prune` holds what it cannot check**: a clone whose last use cannot be
  read (looked up in its own git directory, so a worktree clone is dated too),
  or a probe for what runs from it that fails. It checks each workspace again
  just before deleting, and checks that no step of the path is a symlink, so a
  parent swapped for one cannot send it outside the clone
  (`TestPruneChecksAgainBeforeDeleting`, `TestPruneDoesNotFollowASwappedParent`).
- **`prune --safe` never shortens the idle window**: it refuses an
  `--idle-days` below the default, so a workspace used today keeps its
  dependencies (`TestPruneSafeRefusesAShorterIdleWindow`,
  `TestPruneSafeCommandAppliesWithoutPrompt`). What `prune` prints as removed
  is what it removed, by full path, even when another directory failed
  (`TestPruneLogsWhatItRemovedWhenAnotherFails`,
  `TestPruneReturnsOnlyWhatItRemoved`).
- **`reap` deletes a whole workspace or worktree, never a folder inside one.**
  Pointed at a clone or a folder within a workspace, or at a folder inside a
  worktree, it refuses and names what to reap instead; a worktree git will not
  remove is deleted by hand only when its checkout lists it
  (`TestReapRefusesAFolderInsideAWorkspace`,
  `TestInspectWorktreeRefusesAFolderInsideOne`,
  `TestRemoveWorktreeLeavesAFolderItDoesNotList`). A manifest a repository
  commits makes nothing a workspace: the enclosing workspace and the worktree
  are checked first, and the top level of a repository is never a workspace,
  so a clone or a worktree whose repository tracks a `.workspace.json`, or a
  folder of such a clone, is refused or judged as what it is
  (`TestReapRefusesACloneWhoseRepositoryCommitsAManifest`,
  `TestReapInspectsAWorktreeWithACommittedManifestAsAWorktree`,
  `TestReapRefusesAFolderOfACloneThatTracksAManifest`). It judges and deletes
  where the path leads, so a clone named through a symlink outside its
  workspace is refused as well, and a worktree named through one is walked in
  full (`TestReapRefusesAWorkspacesCloneNamedThroughASymlink`,
  `TestReapHoldsARepositoryInAWorktreeNamedThroughASymlink`).
- **`reap` checks again after its prompt**, so work that started while it
  waited holds the workspace, with `--force` too: force covers the holders it
  showed, never new ones (`TestReapChecksAgainAfterThePrompt`,
  `TestReapForceRefusesWhatStartedDuringThePrompt`). A holder's sentence
  ("app has uncommitted changes") reads the same however much work lands
  under it, so with holders shown, any change to the workspace's files during
  the prompt refuses too: a new file in a clone already dirty, an amend, a
  same-size edit whose modification time was put back, since each entry's
  change time is read as well
  (`TestReapForceRefusesWorkThatLandsDuringThePrompt`). It refuses, in
  `--reapable` too, when the target's path leads to another real directory
  than before the prompt, or a step of it became or stopped being a symlink,
  so a parent swapped while it waited cannot point the delete elsewhere
  (`TestReapDoesNotFollowASwappedTargetParent`). The launchd jobs are
  read again for that check, so a job loaded while the prompt waited holds too
  (`TestReapRecheckSeesALaunchdJobLoadedDuringThePrompt`), in `--reapable`
  and `prune` alike
  (`TestReapableRecheckSeesALaunchdJobLoadedDuringThePrompt`,
  `TestPruneRecheckSeesALaunchdJobLoadedDuringThePrompt`).
- **`reap --reapable` deletes only what `reap` alone would**, and checks each
  workspace again right before deleting it (`TestReapReapableChecksAgainBeforeDeleting`).
  It refuses `--force`, and with `--dry-run` it deletes nothing
  (`TestReapReapableDryRunDeletesNothing`).
- **`reap --safe` is `reap --reapable` without the prompt, and nothing
  widens it.** Every hold keeps a workspace through it: the only copy of a
  file, an unpushed commit, an uncommitted change, a stash, an open pull
  request or a failed lookup, a remote it cannot fetch, a process or a loaded
  launchd job running from it, or launchd jobs it cannot read
  (`TestReapSafeKeepsEveryHeldWorkspace`). It refuses `--force`, a name and
  `--path` before reading the root (`TestReapSafeRejectsNamedAndForcedTargets`),
  never reads stdin, and logs each path it removed with its size
  (`TestReapSafeCommandReapsOnlyWhatIsReapableWithoutPrompt`,
  `TestReapSafeDryRunDeletesNothing`).
- **`reap --reapable --closed` takes only issue workspaces whose pull request
  is merged or closed**, and keeps the rest with their reason, a failed lookup
  among them (`TestReapClosedReapsOnlyMergedOrClosedPullRequests`,
  `TestReapClosedFindsAMergeByTheHomeCommit`). It only narrows: a merged pull
  request does not take a workspace with unpushed commits
  (`TestReapClosedStillHoldsUnpushedCommits`).
- **A locked worktree holds, and an interrupted delete is finished.** A
  worktree git has locked is kept by `reap`, `--reapable` and `--safe`, with
  the lock's reason; only a named `reap --force` removes it
  (`TestReapReapableLeavesALockedWorktree`, `TestReapNamedRefusesALockedWorktree`,
  `TestReapForceRemovesALockedWorktreeByName`). `reap` renames a workspace to
  `.facet-reaping-<name>` before deleting it, and a sweep deletes what such a
  delete left (`TestReapRenamesBeforeDeleting`,
  `TestFinishReapingDeletesLeftoversOnly`, `TestReapSafeFinishesAnInterruptedDelete`).
- **`reap --reapable` sweeps only worktrees inside their checkout**, never
  one elsewhere and never a bare repository's, so an everyday checkout that is
  a worktree, or a service run from one, keeps its ignored files
  (`TestProjectWorktreesOffersOnlyWorktreesInsideTheirCheckout`,
  `TestProjectWorktreesSkipsABareLayout`,
  `TestReapReapableSweepsOnlyWorktreesInsideTheirCheckout`).
- **`reap` judges a worktree clone by what removing it loses**: its
  uncommitted files and the commits only its HEAD reaches. The checkout's
  other branches, its stash and its other worktrees stay where they are, so
  they do not hold it. It removes the worktree through git, so the checkout
  forgets it, and never touches the checkout's own files or branches
  (`TestWorktreeCloneIsNotHeldByWhatTheCheckoutKeeps`,
  `TestReapRemovesTheWorktreeAndLeavesTheCheckout`). A clone entry that is a
  symlink is a link: even `--force` unlinks it and leaves the worktree it
  points at (`TestReapForceUnlinksASymlinkedCloneAndKeepsItsTarget`).
- **`reap` never deletes a checkout.** Given a directory with no manifest, it
  acts only when that is a linked worktree, and removes it through git, which
  keeps the repository and every branch (`TestInspectWorktreeRefusesACheckout`,
  `TestReapRemovesAPlainWorktreeAndKeepsItsBranch`).
- **`reap` never touches the mirror.** Deleting a hardlinked object drops that
  name; the mirror keeps its own, with its mode: reap changes no file's mode,
  only a directory's, to empty a read-only one
  (`TestReapLeavesTheMirrorAloneAndDeletesReadOnlyDirs`).
- **`reap` also refuses while a tmux pane or process is in the workspace**, in
  any session — not only the one named after it, which a `link-window`ed pane
  would slip past. A session named after the workspace is its own only while
  one of its panes is rooted there, and `--force` ends only that one, never
  the session facet runs in; a session that only shares the name is left
  alone (`TestReapLeavesAnUnrelatedSessionOfTheSameNameAlone`,
  `TestReapForceEndsTheWorkspacesSession`). A process counts when its working directory, its executable
  or any file it has open is inside the workspace, so a watcher started
  elsewhere that tails a log in it is caught too. Each is named with its pid:
  clear them by pid, never by a pattern kill, which can take out processes
  belonging to other workspaces. A macOS system service (an executable under
  `/System`, outside `/System/Applications`, read from the kernel and never
  from the name a process gives itself) counts only by its working directory:
  Spotlight indexing the tree, or the virtualization service sharing it with a
  VM, would otherwise hold every workspace
  (`TestLsofProcessesUnderJudgesASystemServiceByItsExecutable`). What runs
  inside such a VM is not visible from the host. A git object file with
  another hard link does not count either: lsof matches by inode, so a sibling
  clone's process holding its own pack would read as this workspace's, and
  deleting one name of it breaks nothing
  (`TestLsofProcessesUnderSkipsAHardlinkedObjectHeldElsewhere`). `lsof` sees
  only your own processes.
  tmux missing, or no tmux server, means no panes. `lsof` missing, or failing
  (a warning on stderr, an exit other than 1), holds the workspace, since a
  directory it could not read looks like one nothing runs from
  (`TestLsofProcessesUnderFailsWhenLsofFails`,
  `TestPruneHoldsWhenTheProcessProbeFails`).
- **`reap` refuses while a loaded launchd job runs from the workspace**, running
  or not: a scheduled job between runs holds nothing open, so `lsof` misses it,
  and its next run would fail. A job counts when any plist string value names
  a path inside the workspace. This includes `Program`, paths in
  `ProgramArguments` (including values after `=`), `WorkingDirectory`, standard
  output/error paths, and watched or queued directories.
  The last element of that path is kept as named, so a program that is a
  symlink to an interpreter outside (a venv's python) and a workspace link to
  a project both still count
  (`TestGrillUnderHoldsAJobRunThroughASymlinkInsideTheDirectory`,
  `TestGrillReapHoldsAJobRunningThroughAWorkspaceLink`,
  `TestGrillPruneHoldsAVenvALoadedJobRuns`). On a volume that folds case the
  spellings compare equal, so `facet reap SVC` still sees the job whose plist
  names `svc`
  (`TestGrillUnderMatchesACaseVariantOfTheDirectory`,
  `TestGrillReapByACaseVariantNameKeepsTheLaunchdHold`).
  Only jobs `launchctl list` shows count, since a plist that is not loaded starts
  nothing. A loaded job's plist is read wherever it is: from the LaunchAgents
  folders, or from the file `launchctl print` says it was loaded from (which
  takes precedence over a stale LaunchAgents copy)
  (`TestUnderFindsAJobLoadedFromAPlistElsewhere`). Unload the job, or move it out, then reap
  (`TestReapReapableLeavesAWorkspaceALaunchdJobRunsFrom`). A `launchctl list`
  that fails holds every workspace, since no job can be ruled out; only a
  launchctl that is not installed (off macOS) reads as no jobs
  (`TestReapHoldsAWorkspaceWhenLaunchctlListFails`). A loaded job is read
  from its plist, or, when that file is gone or cannot be read, from
  `launchctl print` (the `gui/<uid>` domain, then `user/<uid>`, with the label
  as `launchctl list` prints it): its program, arguments, working directory,
  standard paths, environment and watched paths are checked as a plist's are
  (`TestUnderReadsALoadedJobFromLaunchctlPrintWhenItsPlistIsGone`,
  `TestUnderDoesNotHoldWhenTheGoneJobRunsElsewhere`). It holds every workspace,
  with the label and fix to show what to check, only when neither can be read
  (`TestUnderHoldsWhenBothThePlistAndLaunchctlPrintFail`,
  `TestUnderFailsWhenLoadedPlistCannotBeRead`,
  `TestUnderFailsWhenLaunchctlPrintFailsForLoadedJob`). No job is skipped or
  excluded from the check. An unreadable plist
  for an unloaded job is skipped (`TestUnderSkipsAnUnreadableUnloadedPlist`).
- **An issue's body stays quoted in the `CLAUDE.md` spawn writes.** Every line
  of it starts with `>`, whatever it holds, so it cannot pose as the file's own
  headings or rules (`TestIssueClaudeMDKeepsTheBodyInsideTheQuote`).

## Status

A personal tool, used daily on one Mac by its author, and held together by a real
test suite: CI runs it on macOS and Linux on every change. macOS is the platform
it is built for. Windows is not supported, and facet does not build there.

## Licence

[Apache License 2.0](LICENSE). Copyright 2026 Riccardo Cereghino.
