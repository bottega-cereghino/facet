# facet: what exists now

Keeper: the facet lead
Checked: 2026-12-09 (rows read against the code; a check is a test path, or `unchecked`)

Level-1 living spec ([capitolato RULES.md](https://github.com/bottega-cereghino/capitolato/blob/main/RULES.md)). Feature detail stays in [`FEATURES.md`](FEATURES.md). Contracts come later, when a change touches them. No geode `spec/facet/` exists yet.

## Capabilities

| ID | Capability | Check | Features |
| --- | --- | --- | --- |
| K01 | Declare workspaces in `.workspace.json` and lay clones and links side by side: `new`, `add`, `rm`, `sync`, `restore` | `cmd/facet/sync_test.go`, `internal/manifest/manifest_test.go` | F01, F03 |
| K02 | List workspaces with health, size and reap verdict (`ls`, `--size`) | `cmd/facet/ls_test.go` | F02 |
| K03 | Keep a shared mirror of repos and make clones from it | `internal/mirror/mirror_test.go` | F03, F08 |
| K04 | Serialise concurrent runs with a lockfile | `internal/lockfile/lockfile_test.go` | F06 |
| K05 | Spawn an ephemeral workspace from an issue (branch, CLAUDE.md quoting the issue); runs nothing unless opted in | `cmd/facet/spawn_test.go` | F10-F12 |
| K06 | Route an issue: scope and repos involved, read from its body | `internal/routing/routing_test.go` | F13 |
| K07 | File and comment on issues, with complexity labels and blocked-by dependencies | `cmd/facet/file_test.go`, `cmd/facet/comment_test.go` | F14 |
| K08 | Wrap `gh` so errors name their query and unknown answers refuse | `internal/ghx/ghx_test.go` | F15 |
| K09 | Preflight the shared GitHub credential; core stands without it | `cmd/facet/preflight_test.go` | F04, F05 |
| K10 | `reap` refuses to delete a workspace holding unpushed work; `--reapable`, `--dry-run` | `cmd/facet/reap_test.go`, `cmd/facet/reapable_test.go` | F17-F19, F24 |
| K11 | `prune` frees rebuildable directories of idle workspaces, only what the listing named | `cmd/facet/prune_test.go` | F20, F21 |
| K12 | `queue`: one configured agent per `next` issue, with gate, hold, cap, fix and land of its own PRs; model lanes take `lanes.strategy` `first` (default) or `round-robin` | `cmd/facet/queue_test.go` and `queue_*_test.go` | F28-F30, F45 |
| K13 | CI gates on every PR: gitleaks, zizmor, CodeQL, shellcheck, title and test-change checks; release-please releases | `.github/workflows/` | F32, F33 |

## Contracts

None listed yet (level 1).

## Unverified

- `FEATURES.md` rows marked in progress or planned are not capabilities yet and are left out here.
- K13: release-please flow is `unchecked`; each CI gate's scope was not re-read.
- Status issue and geode specs were not consulted: none found for facet.
