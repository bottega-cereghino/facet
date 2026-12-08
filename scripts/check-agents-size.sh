#!/usr/bin/env bash
# Fails if AGENTS.md (or the file named by $1) is over 6,144 bytes (UTF-8).
set -euo pipefail

limit=6144
file="${1:-AGENTS.md}"
size=$(wc -c <"$file" | tr -d '[:space:]')
if [ "$size" -gt "$limit" ]; then
  echo "agents-size: $file is $size bytes, over the $limit-byte cap" >&2
  echo "fix: move reference sections into docs/ and link them" >&2
  exit 1
fi
echo "agents-size: ok ($size of $limit bytes)"
