# Releases

release-please, run from a machine logged in with `gh`, not from a workflow:
the org does not let Actions open pull requests, and a PR opened with
`GITHUB_TOKEN` would never run its required checks (#219). The script needs
`node` and `npm`: each run installs release-please and its dependencies from
`scripts/release/package-lock.json` with `npm ci --ignore-scripts` into a
temporary directory, so every package the gh token is handed to is pinned by
version and checksum. Never replace that with `npx`, which resolves the tree
afresh.

1. `scripts/release.sh pr` opens or updates the release PR from the commits
   on `main` since the last tag. Below 1.0 a breaking change bumps the minor.
2. Merge it like any PR, once its checks are green. To reword the notes, edit
   `CHANGELOG.md` on the release branch before merging; a new `pr` run
   rewrites the branch.
3. `scripts/release.sh tag` tags the merge commit `vX.Y.Z`, publishes the
   GitHub release, and copies the version's CHANGELOG entry into the release
   notes (release-please would write them from the commit titles instead).
   `go install …/cmd/facet@vX.Y.Z` then works.
4. `scripts/release.sh ship` does step 3, then installs the tag with
   `go install` into `$FACET_INSTALL_ROOT/<tag>/` (default
   `$HOME/.local/lib/facet`), copies the binary to `<root>/current/`, and
   runs the command named in `FACET_SWAP_CMD` with the new tag and the
   previous tag. That command is the operator's: this repository holds no
   service manager, label or path. With it unset, `ship` prints that the
   service was not swapped. After a swap it checks that `<root>/current/facet
   version` reports the new tag, which proves the binary, not the running
   process. Every step stops the script on failure and prints the way back as
   one line: install the previous tag, copy it to `current/`, run the swap
   command with the tags reversed. `scripts/release_ship_test.go` runs it
   against fakes of `gh`, `npm`, `go` and the swap command.

The way back from a bad release is the previous tag:
`go install github.com/bottega-cereghino/facet/cmd/facet@<previous tag>`.
Tags up to v0.3.0 declare the module's old name, so for those it is
`go install github.com/RiccardoCereghino/facet/cmd/facet@<tag>`.
