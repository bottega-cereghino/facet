# Dependency updates

Renovate (`renovate.json`) on `config:best-practices`, weekly between
00:00 and 06:00 on Monday (Europe/Rome), and only releases at least 14 days old. It covers Go modules (then
`go mod tidy`), action SHAs, the Renovate validator image in `ci.yml`, the Makefile tool pins,
the gitleaks and zizmor versions in `security.yml`, shellcheck's in `ci.yml`, and release-please in
`scripts/release/package.json` with its lockfile (the npm manager). The
Makefile, `security.yml` and shellcheck pins are
found through a `# renovate: datasource=… depName=…` comment on the line
above the pin. Patch updates, and digest updates of Go modules, merge
themselves once every check is green. An action's or image's digest changing
under the same version means its tag was moved, so that waits for a look, as
minors and majors wait for a person. A gitleaks, zizmor or shellcheck update stays red until its
`*_SHA256` is updated in the same PR, because Renovate cannot fetch the
checksum. The `go` directive in `go.mod` and setup-go's `go-version` move by
hand, together. The `toolchain` line in `go.mod` is what every build uses,
locally (Go downloads it) and for `go install`; keep it at the newest patch
`make vuln` is clean with, since an older local Go fails that gate.
