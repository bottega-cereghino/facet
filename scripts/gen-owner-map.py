#!/usr/bin/env python3
"""gen-owner-map.py -- rewrite routing.json's ownerRepoToKey from repos[].url.

ownerRepoToKey maps GitHub "owner/repo" strings to routing keys. Keeping it
generated from repos[].url avoids maintaining the same owner/repo pairs in two
places and avoids deriving per-repo owners from project.owner (which names only
the Projects v2 board's owner, not each repository's).

This generator is deliberately separate from scripts/check-routing-parity.sh:
generate, then check, rather than one script that silently rewrites and passes
itself.

Path resolution: first CLI argument, else $FACET_ROUTING, else
${XDG_CONFIG_HOME:-$HOME/.config}/facet/routing.json.

Exit 0 and leave the file unchanged if ownerRepoToKey already matches; exit 0
and rewrite otherwise. Exit 1 on an unparseable URL rather than silently
omitting a repository.
"""

import json
import os
import re
import sys
from pathlib import Path

URL_RE = re.compile(r"github\.com[:/]([^/\s]+)/([^/\s]+?)(?:\.git)?$")


def default_routing_path() -> Path:
    if len(sys.argv) > 1:
        return Path(sys.argv[1])
    env = os.environ.get("FACET_ROUTING")
    if env:
        return Path(env)
    cfg = os.environ.get("XDG_CONFIG_HOME") or str(Path.home() / ".config")
    return Path(cfg) / "facet" / "routing.json"


def main() -> int:
    routing_path = default_routing_path()
    with open(routing_path, encoding="utf-8") as fh:
        routing = json.load(fh)

    repos = routing.get("repos", {})
    generated = {}
    for key, entry in repos.items():
        url = entry.get("url", "")
        match = URL_RE.search(url)
        if not match:
            print(
                f"gen-owner-map: repos.{key}.url is unparseable ({url!r}) -- "
                f"refusing rather than silently omitting it from ownerRepoToKey",
                file=sys.stderr,
            )
            return 1
        owner, repo_name = match.group(1), match.group(2)
        generated[f"{owner}/{repo_name}"] = key

    before = routing.get("ownerRepoToKey", {})
    if before == generated:
        print(
            f"gen-owner-map: ownerRepoToKey already matches repos[].url "
            f"({len(repos)} entries) -- unchanged"
        )
        return 0

    routing["ownerRepoToKey"] = generated
    with open(routing_path, "w", encoding="utf-8") as fh:
        json.dump(routing, fh, indent=2)
        fh.write("\n")

    print(
        f"gen-owner-map: rewrote ownerRepoToKey from repos[].url "
        f"({len(repos)} entries)"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
