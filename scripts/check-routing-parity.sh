#!/usr/bin/env bash
# check-routing-parity.sh -- assert routing.json's areaMap and ownerRepoToKey
# agree with repos.
#
# Checks three invariants:
#   1. Every key in `repos` appears in at least one `areaMap` entry (a repo in
#      no area is invisible to `facet spawn`'s label inference).
#   2. Every key named in `areaMap` exists in `repos` (catches typos before
#      `facet spawn` rejects the file).
#   3. `ownerRepoToKey` matches each repo's own owner and name parsed from
#      `repos[key].url` (never from `project.owner`, which names only the board).
#
# Deliberately separate from scripts/gen-owner-map.py: generate, then check.
#
# Path resolution: first CLI argument, else $ROUTING, else $FACET_ROUTING, else
# ${XDG_CONFIG_HOME:-$HOME/.config}/facet/routing.json.
#
# Exit 0 when all three checks hold; 1 with a named list when any does not.
set -eu

default_routing() {
  if [ -n "${FACET_ROUTING:-}" ]; then
    printf '%s\n' "$FACET_ROUTING"
  else
    printf '%s/facet/routing.json\n' "${XDG_CONFIG_HOME:-$HOME/.config}"
  fi
}

ROUTING="${1:-${ROUTING:-$(default_routing)}}"

if [ ! -r "$ROUTING" ]; then
  echo "check-routing-parity: cannot read $ROUTING" >&2
  exit 1
fi

python3 - "$ROUTING" <<'PY'
import json
import re
import sys

path = sys.argv[1]
with open(path, encoding="utf-8") as fh:
    routing = json.load(fh)

repos_full = routing.get("repos", {})
repos = list(repos_full)
area_map = routing.get("areaMap", {})

mapped = set()
for names in area_map.values():
    mapped.update(names if isinstance(names, list) else [names])

unmapped = [r for r in repos if r not in mapped]
unknown = sorted(mapped - set(repos))

for repo in unmapped:
    print(
        f"UNMAPPED  {repo}: in `repos`, in no areaMap entry -- "
        f"invisible to facet spawn's label inference"
    )
for repo in unknown:
    areas = sorted(
        a for a, n in area_map.items() if repo in (n if isinstance(n, list) else [n])
    )
    print(
        f"UNKNOWN   {repo}: named by {', '.join(areas)}, absent from `repos` -- "
        f"probably a typo"
    )

URL_RE = re.compile(r"github\.com[:/]([^/\s]+)/([^/\s]+?)(?:\.git)?$")
owner_map = routing.get("ownerRepoToKey", {})

owner_bad = []
expected = {}
for key, entry in repos_full.items():
    url = entry.get("url", "")
    match = URL_RE.search(url)
    if not match:
        owner_bad.append(
            f"UNPARSEABLE repos.{key}.url ({url!r}) -- cannot derive its owner/repo"
        )
        continue
    expected[f"{match.group(1)}/{match.group(2)}"] = key

for want_key, want_val in expected.items():
    if want_key not in owner_map:
        owner_bad.append(
            f"MISSING   {want_key}: repos has `{want_val}`, ownerRepoToKey has no matching entry"
        )
    elif owner_map[want_key] != want_val:
        owner_bad.append(
            f"MISMATCH  {want_key} -> {owner_map[want_key]!r}, expected {want_val!r}"
        )
for got_key, got_val in owner_map.items():
    if got_val in repos_full and got_key not in expected:
        want_key_for_repo = next((k for k, v in expected.items() if v == got_val), None)
        owner_bad.append(
            f"STALE     {got_key}: `{got_val}`'s own url says {want_key_for_repo!r} -- "
            f"either this repo moved and the entry was never updated, or the entry names "
            f"the wrong owner"
        )

for line in owner_bad:
    print(line)
if owner_bad:
    print(f"  fix: scripts/gen-owner-map.py {path}")

if unmapped or unknown or owner_bad:
    print()
    print(
        f"routing parity FAILED: {len(unmapped)} unmapped, {len(unknown)} unknown, "
        f"{len(owner_bad)} ownerRepoToKey mismatch(es) against repos[].url "
        f"({len(repos)} repos, {len(area_map)} areas)"
    )
    sys.exit(1)

print(
    f"routing parity ok: {len(repos)} repos, all covered by {len(area_map)} areas, "
    f"ownerRepoToKey matches each repo's own url"
)
PY
