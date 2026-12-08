# CI

- `ci.yml`: `linux` runs each `make` target as its own step; `macos` runs
  build and test after linux passes, and skips on draft PRs and on PRs not
  based on `main`; `renovate` validates `renovate.json` and only warns; `ci` needs
  `linux` and `macos` and is the one result for this workflow. A new blocking
  job goes into `ci`'s `needs`. Every job's `timeout-minutes` is 5 or less
  (fleet standard ci-time).
- `security.yml`: gitleaks on the PR's commits (full history on main and
  weekly) and zizmor on the workflows. A separate workflow, so its two jobs
  ("Committed secrets", "Workflow audit") are required by the ruleset by
  name rather than through `ci`.
- `pr-title.yml`, rerun when the PR's title or body is edited: `pr-title`,
  the title is a Conventional Commit; `test-change`, a PR that weakens the
  tests (`scripts/test-change.sh` says what counts) has a line
  `Test-change: <why>` in its body.
- `codeql.yml`: CodeQL on the Go code (`security-and-quality`), on PRs and
  main. The job only uploads; code scanning's own "CodeQL" check on the PR
  fails on a new alert of error severity or of high security severity and
  above. It was seen red on a planted command injection (#223). It is not a
  required check, so read it before merging.
- The `main` ruleset requires `linux`, `macos`, `ci`, `pr-title`, `test-change`,
  "Committed secrets" and "Workflow audit", a PR,
  linear history and an up-to-date branch. Squash is the only merge method,
  and the squash commit takes the PR title.
- Jobs run on GitHub-hosted runners, an exception to the self-hosted-only
  rule the author's other repositories follow: hosted minutes are free for a
  public repository, and a self-hosted runner here would run code from
  strangers' pull requests on the author's machine. Keep it that way.
- Actions are pinned to a full SHA with the version in a comment. Checkout
  sets `persist-credentials: false`. Every job has `timeout-minutes`.
- Never add `continue-on-error`, `|| true` or `if: always()` to a gate. The
  one `if: always()` is on `ci`, where it makes a failure count.
- A new gate is seen red once before it is trusted: plant a failure, link
  the red run in the PR, revert the plant.
