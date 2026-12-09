#!/usr/bin/env bash
# test-change.sh BASE HEAD: fail when HEAD weakens the tests BASE has, unless
# the pull request body, read from PR_BODY, has a line "Test-change: <why>".
#
# A coding agent under pressure deletes or skips a test instead of fixing the
# code. This does not judge whether a change is right; it makes the author say
# why in the PR, where the review reads it. Weakening means: a _test.go file
# deleted; fewer test or fuzz functions, or fewer t.Fatal/t.Error calls, in
# the _test.go files than BASE has; a Skip added; the `go test` line of the
# Makefile changed; fewer steps or jobs in the workflows.
#
# It also guards lint and build suppression: an added //nolint,
# //go:build ignore, // +build ignore or `# shellcheck disable=`, or a
# .golangci.yml change that adds exclusions or disables linters, needs a line
# "Lint-change: <why>". A one-word filler reason (fix, ok, todo, ...) on either
# line does not count.
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "usage: $0 BASE HEAD" >&2
  exit 2
fi
base=$1
head=$2

reasons=()

while IFS= read -r f; do
  reasons+=("it deletes $f")
done < <(git diff --name-only --diff-filter=D "$base" "$head" -- '*_test.go')

# count REV REGEX PATHSPEC: how many lines match REGEX in PATHSPEC at REV.
count() {
  { git grep -hcE "$2" "$1" -- "$3" || [ "$?" -eq 1 ]; } | awk -F: '{ n += $NF } END { print n + 0 }'
}

# fewer WHAT REGEX PATHSPEC: note it when HEAD has fewer matches than BASE.
fewer() {
  local before after
  before=$(count "$base" "$2" "$3")
  after=$(count "$head" "$2" "$3")
  if [ "$after" -lt "$before" ]; then
    reasons+=("it leaves $after $1, where $before were")
  fi
}

fewer "test, benchmark, fuzz and example functions" '^func (Test|Benchmark|Fuzz|Example)' '*_test.go'
fewer "t.Fatal, t.Error and t.Fail calls" '\.(Fatal|Fatalf|Fail|FailNow|Error|Errorf)\(' '*_test.go'
fewer "workflow steps" '^ *- (name|run|uses):' '.github/workflows/*.yml'
fewer "workflow jobs" '^ *runs-on:' '.github/workflows/*.yml'

if git diff -U0 "$base" "$head" -- '*_test.go' | grep -qE '^\+.*\.Skip(Now|f)?\('; then
  reasons+=("it adds a Skip")
fi
if git diff -U0 "$base" "$head" -- Makefile | grep -qE '^[-+].*go test'; then
  reasons+=("it changes the go test line of the Makefile")
fi

# This script and its test name the markers they look for, so they are not scanned.
self=(':(exclude)scripts/test-change.sh' ':(exclude)scripts/test_change_test.go')
# added PATHSPEC...: the lines added between BASE and HEAD in PATHSPEC.
added() {
  git diff -U0 "$base" "$head" -- "$@" "${self[@]}" | grep -E '^\+[^+]' || true
}

lint_reasons=()
if added '*.go' | grep -qE '//nolint'; then
  lint_reasons+=("it adds a //nolint")
fi
if added '*.go' | grep -qE '^\+ *(//go:build +ignore|// \+build +ignore)'; then
  lint_reasons+=("it adds a build-ignore constraint")
fi
if added '*.sh' '*.bash' 'Makefile' '.github/workflows/*.yml' | grep -qE '# *shellcheck +disable='; then
  lint_reasons+=("it adds a '# shellcheck disable='")
fi
if added '.golangci.yml' | grep -vE '^\+ *#' | grep -qiE 'exclu|disable|skip-(dirs|files)|nolint'; then
  lint_reasons+=("it adds exclusions or disables linters in .golangci.yml")
fi

if [ ${#reasons[@]} -eq 0 ] && [ ${#lint_reasons[@]} -eq 0 ]; then
  echo "The tests are not weakened."
  exit 0
fi

# reason LABEL: the text after "LABEL:" on the body's last such line.
reason() {
  printf '%s\n' "${PR_BODY:-}" | tr -d '\r' | sed -nE "s/^$1: *//p" | tail -n 1
}
# genuine LABEL: succeed when the body has a LABEL line that is not filler.
genuine() {
  local v
  v=$(reason "$1" | tr '[:upper:]' '[:lower:]' | sed -E 's/^[^[:alnum:]]+//; s/[^[:alnum:]]+$//')
  case "$v" in
    '' | fix | ok | yes | todo | wip | temp | needed | none | n/a) return 1 ;;
  esac
  return 0
}

echo "Fix the root cause: do not delete or skip tests, or add lint ignores, to get green."
echo "Use Test-change: or Lint-change: in the pull request body only when the change is genuinely intended, with a real reason."
failed=0
if [ ${#reasons[@]} -gt 0 ]; then
  printf 'This pull request weakens the tests:\n'
  printf '  - %s\n' "${reasons[@]}"
  if genuine Test-change; then
    echo "The body says why (Test-change), so it passes."
  else
    echo "Add a line 'Test-change: <why>' to the pull request body (a one-word filler such as fix, ok or todo does not count); the check runs again when the body is edited."
    failed=1
  fi
fi
if [ ${#lint_reasons[@]} -gt 0 ]; then
  printf 'This pull request suppresses lint or build checks:\n'
  printf '  - %s\n' "${lint_reasons[@]}"
  if genuine Lint-change; then
    echo "The body says why (Lint-change), so it passes."
  else
    echo "Add a line 'Lint-change: <why>' to the pull request body (a one-word filler such as fix, ok or todo does not count); the check runs again when the body is edited."
    failed=1
  fi
fi
exit "$failed"
