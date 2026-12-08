# facet

facet builds task-scoped workspaces over many git repositories: a directory
that lays several clones and links side by side for one task, declared in
`.workspace.json` and rebuilt from it. On top of that core it spawns a
workspace from a GitHub issue, files and comments on issues, and reaps
workspaces without losing unpushed work. One user, macOS, Go. The README
explains the commands; `docs/CODE.md` holds the house rules with their
reasons. Read the section of CODE.md you are about to touch.

## Layout

| Path | What |
| --- | --- |
| `cmd/facet/` | the CLI: cobra wiring (`newXCmd`) and command bodies (`runX`) |
| `internal/<pkg>/` | one package per job; its package doc says which |
| `internal/privacy/` | the organisation-name guard, a test and nothing else |
| `testdata/` | fixtures; `testdata/manifests/*.json` are byte-exact golden files |
| `docs/CODE.md` | the house style, numbered so a rule can be cited |
| `docs/design/` | design notes for single behaviours (reap's refusal) |
| `docs/decisions/` | decision records, one file per decision (`NNNN-slug.md`) |
| `scripts/release.sh` | cuts a release with release-please (`docs/RELEASES.md`) |
| `scripts/` | release, routing, test-change and size-check scripts and their tests |
| `scripts/gofmt-on-write.sh` | the PostToolUse hook in `.claude/settings.json`: gofmt a Go file after an agent writes it |

Code moves to `internal/` when a second caller needs it, not before.

## Commands

| Command | What |
| --- | --- |
| `make check` | architecture, fmt, vet, lint, shellcheck, shfmt, test, tidy, vuln: every gate CI's Linux job runs except `make build`. Run it before every push |
| `make test` | `go test ./... -race -shuffle=on -cover`; coverage is printed, never a target |
| `make health` | functions over cognitive complexity 15 and Go files over 400 lines. A budget the review reads, never a gate |
| `make fmt-fix` | `gofmt -s -w .` |
| `make build` | `go build ./...` |
| `go test ./internal/<pkg> -run <Name>` | one test |
| `go test ./internal/routing -run '^$' -fuzz '^FuzzUpsertScope$' -fuzztime 60s` | fuzz one parser longer than `make test`, which runs only the seeds; commit what it finds under `internal/routing/testdata/fuzz` |

golangci-lint and govulncheck are pinned in the Makefile and run with
`go run`. Change a version there and nowhere else. shellcheck is no Go
program: CI installs the release `SHELLCHECK_VERSION` in `ci.yml` names,
checked by its SHA-256, and locally the one on PATH runs
(`brew install shellcheck`). shfmt is the same: CI installs the
`SHFMT_VERSION` release, checked by its SHA-256, and locally the one on PATH
runs (`brew install shfmt`).

## Rules a model would not guess

- **This repository is public.** No private repository names, no references
  of the form `name#123` or `owner/repo#123` to other repos, no
  employer-internal terms, in code, comments, commits or PR text. A bare
  `#123` here is fine. Examples use `acme/…`, `owner/repo`, `o/r`.
- **The privacy guard** (`internal/privacy`) scans the tree for a word list
  that is never committed: `.denylist` at the root (gitignored) or the
  `FACET_DENYLIST` environment variable, comma-separated (a repo secret in
  CI, handed only to the two `make test` steps). Locally it skips without one, so a green `make check` does not prove
  it ran; in CI it fails without one. Never commit the list, and never
  weaken the guard to get green.
- **Tests use the real filesystem and real git repositories**, and `mux`
  drives a real tmux server on its own socket. Fakes sit only at the tool
  seams (`gitx.Runner`, `ghx.Client` or a small local interface; CODE.md
  section 4), and `gitxtest.Runner` is the shared git fake. Slow is accepted;
  a test that silently skips its subject is not.
- **Never point a test or a manual run at the real roots.** facet reads
  `FACET_WORKSPACES` (default `~/Workspaces`), `FACET_PROJECTS`
  (`~/Projects`), `FACET_MIRRORS`, `FACET_ROUTING`
  (`$XDG_CONFIG_HOME/facet/routing.json`, default `~/.config/facet/routing.json`)
  and `FACET_KNOWLEDGE` (`.../facet/knowledge`).
  Set them to a temp directory when you try a command.
- **`sync` never touches an existing clone, and `reap` refuses while work
  could be lost.** These guarantees are listed in the README section
  "Guarantees, and the tests that hold them". A change that weakens one is a
  behaviour change: say so in the PR, with the reason, and change the tests
  that hold it in the same PR.
- **A refusal prints the fix**, not only the failure (`ghx.Problem` is the
  shape).
- **Keep behaviour changes out of refactors.**
- **Golden fixtures are byte-exact.** `.editorconfig` leaves `testdata/`
  alone and `.gitattributes` keeps git off the line endings of
  `testdata/manifests/*.json`; do not reformat either.

## Pull requests

- One issue, one branch `feature/<issue>-<slug>`, one small PR.
- The title is a Conventional Commit: `type(scope): summary`, the scope
  optional. Types: `feat`, `fix`, `perf`, `refactor`, `docs`, `test`,
  `build`, `ci`, `chore`, `revert`.
- `Closes #123` on a line of its own, one issue per line. The keywords are
  parsed greedily, even inside a sentence that denies the closure.
- Docs change in the same PR as the code. The CHANGELOG is not hand-edited:
  release-please writes it from the PR titles, so the title is the line a
  user reads. `feat` lands under Added, `fix` under Fixed, `perf` under
  Changed; a `!` or a `BREAKING CHANGE:` footer is listed first.

## Reference

- `docs/CI.md`: the workflows, the required checks, and the rules for gates.
- `docs/RELEASES.md`: cutting a release with `scripts/release.sh`, and the way back.
- `docs/DEPENDENCIES.md`: how Renovate is set up and what merges itself.

Never add `continue-on-error`, `|| true` or `if: always()` to a gate. A new
gate is seen red once before it is trusted.

This file stays under 6,144 bytes; `make agents-size` enforces it.
