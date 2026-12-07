# Changelog

All notable changes to this project are documented here. The project follows
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). From 0.3.0,
release-please writes each entry from the Conventional Commit titles on `main`
(AGENTS.md, section Releases); the entries before it were written by hand in the
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) format.

## [0.28.0](https://github.com/bottega-cereghino/facet/compare/v0.27.0...v0.28.0) (2026-12-04)


### Added

* **queue:** drop rebuildable build output when an agent run ends ([#644](https://github.com/bottega-cereghino/facet/issues/644)) ([4ac8a85](https://github.com/bottega-cereghino/facet/commit/4ac8a85948a781c48be26a5e63aab327c70c4fda))
* **queue:** leave pull requests on configured paths to a person to merge ([#650](https://github.com/bottega-cereghino/facet/issues/650)) ([9a6628c](https://github.com/bottega-cereghino/facet/commit/9a6628c5a4ac35c805c18d7fdc3607709e0d0df8))


### Fixed

* **core:** small defects in rm/add, restore, writeback, new, routing, spawn and release ([#641](https://github.com/bottega-cereghino/facet/issues/641)) ([1d616dc](https://github.com/bottega-cereghino/facet/commit/1d616dc3968717cc1f3bf1057aa57efd2985cb33))
* **spawn:** report failed clones from Sync so a failed checkout is not ready ([#642](https://github.com/bottega-cereghino/facet/issues/642)) ([0be733b](https://github.com/bottega-cereghino/facet/commit/0be733bc7fb1b5b89f3c096b9dd50e79d3428d1a))

## [0.27.0](https://github.com/bottega-cereghino/facet/compare/v0.26.0...v0.27.0) (2026-12-03)


### Added

* **config:** default routing and knowledge to XDG config dir ([#631](https://github.com/bottega-cereghino/facet/issues/631)) ([2e49fd0](https://github.com/bottega-cereghino/facet/commit/2e49fd07a4edd0d7bd6ebbf1f911fd5f09a90a2b))

## [0.26.0](https://github.com/bottega-cereghino/facet/compare/v0.25.0...v0.26.0) (2026-12-02)


### Added

* **queue:** end a headless run past the session cap with a handover ([#625](https://github.com/bottega-cereghino/facet/issues/625)) ([30d8f9a](https://github.com/bottega-cereghino/facet/commit/30d8f9a0b69c53bb07080795572e7db309926345))


### Fixed

* **queue:** stay up under a hold while runs go, and give runs no pager ([#634](https://github.com/bottega-cereghino/facet/issues/634)) ([de59cf2](https://github.com/bottega-cereghino/facet/commit/de59cf2a0729dd2637cb94fb56e8d59ac5cba9d9))
* **queue:** tidy up open-PR log, exit 75 ledger, pid lock, report and README ([#632](https://github.com/bottega-cereghino/facet/issues/632)) ([ebe6d1f](https://github.com/bottega-cereghino/facet/commit/ebe6d1f9dcbb63e91dd15020272e9e32c44454ae))
* **reap:** a locked worktree holds, and an interrupted delete is finished by the next sweep ([#624](https://github.com/bottega-cereghino/facet/issues/624)) ([04ebefd](https://github.com/bottega-cereghino/facet/commit/04ebefdf1d06a4829c9787b771229a6261867707))

## [0.25.0](https://github.com/bottega-cereghino/facet/compare/v0.24.0...v0.25.0) (2026-12-02)


### Added

* **queue:** one lane per model instead of model labels ([#627](https://github.com/bottega-cereghino/facet/issues/627)) ([e544d01](https://github.com/bottega-cereghino/facet/commit/e544d014bede09fe1fd8969c89e195ee78bb31cb))


### Fixed

* **queue:** wait for the notification in the five-refusals test ([#628](https://github.com/bottega-cereghino/facet/issues/628)) ([ed28904](https://github.com/bottega-cereghino/facet/commit/ed28904441ebfbf9f8e0f437c8fb5c1954a3e2d0))

## [0.24.0](https://github.com/bottega-cereghino/facet/compare/v0.23.0...v0.24.0) (2026-12-02)


### Added

* **queue:** take every project's p1 first, then go project by project ([#617](https://github.com/bottega-cereghino/facet/issues/617)) ([0a2ddb5](https://github.com/bottega-cereghino/facet/commit/0a2ddb5d7224b191889e34149b5730bc04c80b5b))
* **queue:** tie the number of concurrent runs to weekly pace and memory ([#615](https://github.com/bottega-cereghino/facet/issues/615)) ([278daf6](https://github.com/bottega-cereghino/facet/commit/278daf6068421a6b4eaf6aad4e5b7dacc20211eb))


### Fixed

* **gitx:** run git without repository hooks, fsmonitor or ext remotes ([#610](https://github.com/bottega-cereghino/facet/issues/610)) ([fa2f61d](https://github.com/bottega-cereghino/facet/commit/fa2f61daeaa03961dd1a5a7565323fc868ee4278))
* **queue:** reuse only a workspace named for the issue ([#608](https://github.com/bottega-cereghino/facet/issues/608)) ([6bdeb2a](https://github.com/bottega-cereghino/facet/commit/6bdeb2a77acb26f899cbb1fe543429f1ea333418))

## [0.23.0](https://github.com/bottega-cereghino/facet/compare/v0.22.0...v0.23.0) (2026-11-30)


### Added

* **reap:** let a workspace's .pnpm-store go with the clone ([#595](https://github.com/bottega-cereghino/facet/issues/595)) ([c20a55b](https://github.com/bottega-cereghino/facet/commit/c20a55bcbfaf42e3653a64e80526d0c2065795cf))


### Fixed

* **reap:** a bare or other repository inside .pnpm-store must hold ([#597](https://github.com/bottega-cereghino/facet/issues/597)) ([71138ae](https://github.com/bottega-cereghino/facet/commit/71138aead94e29e843157fbfae5b73b1a8f9af3b))

## [0.22.0](https://github.com/bottega-cereghino/facet/compare/v0.21.0...v0.22.0) (2026-11-28)


### Added

* **reap:** let tool environments and test run leftovers go with a clone ([#592](https://github.com/bottega-cereghino/facet/issues/592)) ([eba8c19](https://github.com/bottega-cereghino/facet/commit/eba8c19e68461a2223337c9352292da7c0647205))

## [0.21.0](https://github.com/bottega-cereghino/facet/compare/v0.20.0...v0.21.0) (2026-11-27)


### Added

* **queue:** a run that twice exits without a pull request is blocked ([#589](https://github.com/bottega-cereghino/facet/issues/589)) ([c520de0](https://github.com/bottega-cereghino/facet/commit/c520de0333393be4ea9b122ff1386ca578d35a40))


### Fixed

* **queue:** log a skip once per change of reason ([#588](https://github.com/bottega-cereghino/facet/issues/588)) ([dfeb05a](https://github.com/bottega-cereghino/facet/commit/dfeb05a5dabc3631a52ce17933268ec9cc387d06))

## [0.20.0](https://github.com/bottega-cereghino/facet/compare/v0.19.4...v0.20.0) (2026-11-27)


### Added

* **queue:** a census of every queued issue each tick ([#581](https://github.com/bottega-cereghino/facet/issues/581)) ([d9a4caf](https://github.com/bottega-cereghino/facet/commit/d9a4caf7f69a660f55a5fdc73146a3310d5e4bc7))
* **queue:** report --json carries the census and starved minutes ([#584](https://github.com/bottega-cereghino/facet/issues/584)) ([de66187](https://github.com/bottega-cereghino/facet/commit/de661870ddfb9787a7d745ea9ea654f5a9da3ce7))
* **queue:** the census reports configuration drift ([#583](https://github.com/bottega-cereghino/facet/issues/583)) ([783ac96](https://github.com/bottega-cereghino/facet/commit/783ac96670cded6a49f59b2712da09681dd5ef99))
* **release:** ship tags, installs the tag and swaps the queue onto it ([#576](https://github.com/bottega-cereghino/facet/issues/576)) ([01b0f17](https://github.com/bottega-cereghino/facet/commit/01b0f17ddd1c252c87b6e9c1b1088b62d5cf2cb5))
* **release:** ship tags, installs the tag and swaps the queue onto it ([#582](https://github.com/bottega-cereghino/facet/issues/582)) ([01b0f17](https://github.com/bottega-cereghino/facet/commit/01b0f17ddd1c252c87b6e9c1b1088b62d5cf2cb5))

## [0.19.4](https://github.com/bottega-cereghino/facet/compare/v0.19.3...v0.19.4) (2026-11-26)


### Fixed

* **queue:** count a spawn failure like an agent failure and block the third ([#577](https://github.com/bottega-cereghino/facet/issues/577)) ([605bc59](https://github.com/bottega-cereghino/facet/commit/605bc59053caf08d007b78730aa6714f5d59d1a7))
* **queue:** reap after a merge gets the merged head and its reason is logged ([#574](https://github.com/bottega-cereghino/facet/issues/574)) ([112154a](https://github.com/bottega-cereghino/facet/commit/112154a7800f06121aa28396fd0867b812caf2f2))
* **queue:** report a queue pull request that stays unlanded for 2 hours ([#579](https://github.com/bottega-cereghino/facet/issues/579)) ([09ea3aa](https://github.com/bottega-cereghino/facet/commit/09ea3aa3637d64c65c149ce0e2b7423e1dc9cff2))
* **reap:** --closed does not run git in a home clone directory that is gone ([#578](https://github.com/bottega-cereghino/facet/issues/578)) ([d000ca7](https://github.com/bottega-cereghino/facet/commit/d000ca7542252bc1f8d46302b18812a5258f8bf8))

## [0.19.3](https://github.com/bottega-cereghino/facet/compare/v0.19.2...v0.19.3) (2026-11-25)


### Fixed

* **queue:** an agent that ran nothing (exit 75) is deferred, not a failed try ([#573](https://github.com/bottega-cereghino/facet/issues/573)) ([f70ca91](https://github.com/bottega-cereghino/facet/commit/f70ca911683fa5398391673ffdca2bd810417c95))

## [0.19.2](https://github.com/bottega-cereghino/facet/compare/v0.19.1...v0.19.2) (2026-11-25)


### Fixed

* **queue:** read a file GitHub sends without a patch from its two blobs ([#566](https://github.com/bottega-cereghino/facet/issues/566)) ([7daa96b](https://github.com/bottega-cereghino/facet/commit/7daa96b5daf2a9ee1279679a44fffbf1f218bc3f))

## [0.19.1](https://github.com/bottega-cereghino/facet/compare/v0.19.0...v0.19.1) (2026-11-25)


### Fixed

* **queue:** an agent that exits non-zero is retried later, not marked done ([#562](https://github.com/bottega-cereghino/facet/issues/562)) ([e6280ba](https://github.com/bottega-cereghino/facet/commit/e6280ba98eb588d04a0ed51ee6bd85f4f2f236c9))

## [0.19.0](https://github.com/bottega-cereghino/facet/compare/v0.18.1...v0.19.0) (2026-11-25)


### Added

* **queue:** queue status warns about a queue-run pull request the queue ignores ([#559](https://github.com/bottega-cereghino/facet/issues/559)) ([4cee3d2](https://github.com/bottega-cereghino/facet/commit/4cee3d2002e13e8570c8b57c239869317d3a0b2a))


### Fixed

* **queue:** a gate skip of one issue defers only that issue ([#558](https://github.com/bottega-cereghino/facet/issues/558)) ([b15774a](https://github.com/bottega-cereghino/facet/commit/b15774a788bb5c40b40a60e34096cd3846d88f10))
* **queue:** list issues through conditional REST and skip a repository that fails ([#554](https://github.com/bottega-cereghino/facet/issues/554)) ([31d15e1](https://github.com/bottega-cereghino/facet/commit/31d15e1452295b26639056de5e0d4bd66fa1064d))
* **queue:** spawn queue workspaces as clones that share no files with their source ([#553](https://github.com/bottega-cereghino/facet/issues/553)) ([55420b6](https://github.com/bottega-cereghino/facet/commit/55420b687a5087b7f343750843e3e61a01183bcc))
* **reap:** name the signal or start failure behind a git exit status of -1 ([#555](https://github.com/bottega-cereghino/facet/issues/555)) ([eddf57f](https://github.com/bottega-cereghino/facet/commit/eddf57f4c78276084c6a2f8ea6ded7c4bd78b81a))
* **release:** the tag step dies before setting the release notes ([#549](https://github.com/bottega-cereghino/facet/issues/549)) ([7cd0bdc](https://github.com/bottega-cereghino/facet/commit/7cd0bdcec38cba6eb9a60e87c38909937caa5e42))

## [0.18.1](https://github.com/bottega-cereghino/facet/compare/v0.18.0...v0.18.1) (2026-11-25)


### Fixed

* **queue:** merge in a repository whose plan has no rulesets ([#548](https://github.com/bottega-cereghino/facet/issues/548)) ([dcacabf](https://github.com/bottega-cereghino/facet/commit/dcacabfcad23a5950936841706bbdf22395d3bc6)), refs [#547](https://github.com/bottega-cereghino/facet/issues/547)

## [0.18.0](https://github.com/bottega-cereghino/facet/compare/v0.17.0...v0.18.0) (2026-11-25)


### Added

* **queue:** reap workspaces after merge ([#513](https://github.com/bottega-cereghino/facet/issues/513)) ([88ea359](https://github.com/bottega-cereghino/facet/commit/88ea359231ee00e08b88edf1ba5ed32b7f1d80b4))
* **queue:** set FACET_QUEUE_RUN in each agent run and fix run ([#544](https://github.com/bottega-cereghino/facet/issues/544)) ([d387bc9](https://github.com/bottega-cereghino/facet/commit/d387bc9e1fa0371bd17f8d436734b79c04a97c4d)), refs [#541](https://github.com/bottega-cereghino/facet/issues/541)


### Fixed

* **queue:** harden landing compare diff, serialization, merge rules, and restart state ([#508](https://github.com/bottega-cereghino/facet/issues/508)) ([de310ed](https://github.com/bottega-cereghino/facet/commit/de310ed445cb3cc875de40349406f82bdb3e464c))
* **queue:** judge only the lines a fix run added to the pull request ([#537](https://github.com/bottega-cereghino/facet/issues/537)) ([ca10ef8](https://github.com/bottega-cereghino/facet/commit/ca10ef8fb966f1f93853910c56ef15d88fe155cc))
* **queue:** land and fix pull requests opened by a configured GitHub App ([#543](https://github.com/bottega-cereghino/facet/issues/543)) ([3dc1c27](https://github.com/bottega-cereghino/facet/commit/3dc1c27f0ced725fc8321ef9fd6c8fe1c5f361dc)), refs [#542](https://github.com/bottega-cereghino/facet/issues/542)
* **reap:** --closed says why a pull request lookup failed, and an unknown commit is no pull request ([#538](https://github.com/bottega-cereghino/facet/issues/538)) ([d34a473](https://github.com/bottega-cereghino/facet/commit/d34a4734687aa4164a31d716935fb6a6f60aa770))

## [0.17.0](https://github.com/bottega-cereghino/facet/compare/v0.16.0...v0.17.0) (2026-11-24)


### Added

* **queue:** a report of the last day's runs as JSON, for dashboards ([#523](https://github.com/bottega-cereghino/facet/issues/523)) ([811851d](https://github.com/bottega-cereghino/facet/commit/811851d1e37d0cd290b82894955c8617ee43ab69))


### Fixed

* **reap:** read a loaded job from launchctl print when its plist is gone ([#516](https://github.com/bottega-cereghino/facet/issues/516)) ([784b153](https://github.com/bottega-cereghino/facet/commit/784b153fd63f9b9361ea284460ad9e6264fc79ec))

## [0.16.0](https://github.com/bottega-cereghino/facet/compare/v0.15.0...v0.16.0) (2026-11-24)


### Added

* add safe unattended reap and prune modes ([#472](https://github.com/bottega-cereghino/facet/issues/472)) ([7325c51](https://github.com/bottega-cereghino/facet/commit/7325c517143154b0c59493b4bd06caa7d373ce99))


### Fixed

* **queue:** guard landing against a person's pull request and an unchecked merge ([#506](https://github.com/bottega-cereghino/facet/issues/506)) ([1eedc4d](https://github.com/bottega-cereghino/facet/commit/1eedc4da23c262cab33de160a1c6c881041082dd))

## [0.15.0](https://github.com/bottega-cereghino/facet/compare/v0.14.0...v0.15.0) (2026-11-24)


### Added

* **queue:** a lane label is a preference; fall back to a plan with room ([#475](https://github.com/bottega-cereghino/facet/issues/475)) ([f87add7](https://github.com/bottega-cereghino/facet/commit/f87add7b354bf3f172e453cb17f7c686b956afe1))
* **queue:** cap concurrent runs per repository ([#461](https://github.com/bottega-cereghino/facet/issues/461)) ([ae62f54](https://github.com/bottega-cereghino/facet/commit/ae62f54428dfc8efab772ad1ba9b682fd4aa8f1d))
* **queue:** cap standards and CI work once a repository's check passes ([4b3f162](https://github.com/bottega-cereghino/facet/commit/4b3f162c09b0ba0977c588138a79ef643b06e536))
* **queue:** cap standards and CI work to 1 in 3 runs once the check passes ([#489](https://github.com/bottega-cereghino/facet/issues/489)) ([4b3f162](https://github.com/bottega-cereghino/facet/commit/4b3f162c09b0ba0977c588138a79ef643b06e536))
* **queue:** land one pull request at a time per repository on shared files ([#483](https://github.com/bottega-cereghino/facet/issues/483)) ([7e4670e](https://github.com/bottega-cereghino/facet/commit/7e4670e10e8a59f08d205a632bc2e799963aebe7))
* **queue:** record dispatch decisions in queue-gate.jsonl ([#488](https://github.com/bottega-cereghino/facet/issues/488)) ([08c45eb](https://github.com/bottega-cereghino/facet/commit/08c45eb9df363e4298ed84a396624a0f1b0274df))
* **queue:** reopen log on SIGHUP ([#468](https://github.com/bottega-cereghino/facet/issues/468)) ([0bd5231](https://github.com/bottega-cereghino/facet/commit/0bd52310cd068eb23a8754a1b0c4167e5b1c98a5))
* **queue:** start no new work while disk is low ([#499](https://github.com/bottega-cereghino/facet/issues/499)) ([dfbba2f](https://github.com/bottega-cereghino/facet/commit/dfbba2f5008cb720c3005a28f5a3647989037d53))
* **queue:** write heartbeat file and add facet queue status ([#495](https://github.com/bottega-cereghino/facet/issues/495)) ([15fdd9c](https://github.com/bottega-cereghino/facet/commit/15fdd9cdeef8657c10b8469b0002448b26152a22))


### Fixed

* allow justified zero-count test changes ([#462](https://github.com/bottega-cereghino/facet/issues/462)) ([01a52e2](https://github.com/bottega-cereghino/facet/commit/01a52e2f07358fd4063eb0168ddcf36d4564416d))
* keep a workspace a launchd job runs through a symlink or another case ([#476](https://github.com/bottega-cereghino/facet/issues/476)) ([738606b](https://github.com/bottega-cereghino/facet/commit/738606b8b5b6d2aa696989c86614d5dcaef81a64))
* **launchd:** hold on loaded job probe failures ([#493](https://github.com/bottega-cereghino/facet/issues/493)) ([dd38a1b](https://github.com/bottega-cereghino/facet/commit/dd38a1b2e962c453c3d6cc2f9a0f4645413030ca))
* **launchd:** inspect every loaded plist path ([#477](https://github.com/bottega-cereghino/facet/issues/477)) ([a91f33a](https://github.com/bottega-cereghino/facet/commit/a91f33a9ca76020838f345ecbfba3c637addec26))
* mark merged feature map entries shipped ([#460](https://github.com/bottega-cereghino/facet/issues/460)) ([d601a7c](https://github.com/bottega-cereghino/facet/commit/d601a7c50488d42eab512c8f4a0b2162f01c2b5d))
* **queue:** refuse a suppressing fix and back off a refused merge ([#490](https://github.com/bottega-cereghino/facet/issues/490)) ([edab272](https://github.com/bottega-cereghino/facet/commit/edab272e5d268e707a1217b00480c8b49346d291))
* **queue:** refuse saturated open pull request lists ([#465](https://github.com/bottega-cereghino/facet/issues/465)) ([d4f7ddf](https://github.com/bottega-cereghino/facet/commit/d4f7ddfc693da7fafe77a4b7e558c19cdba0e3ea))
* **reap:** hold workspace when a remote fetch fails ([#496](https://github.com/bottega-cereghino/facet/issues/496)) ([644cd88](https://github.com/bottega-cereghino/facet/commit/644cd882cd5e91dd759210330601a24e321047cc))
* refuse a bootstrap clone through a symlink outside the projects root ([#474](https://github.com/bottega-cereghino/facet/issues/474)) ([45e8a4c](https://github.com/bottega-cereghino/facet/commit/45e8a4ce269f9b1123206ef016e8ee0cd3d9ecaa))
* refuse a symbolic ref as the landing proof's default branch ([#478](https://github.com/bottega-cereghino/facet/issues/478)) ([69e1080](https://github.com/bottega-cereghino/facet/commit/69e1080f5bf616421f1fe7263ea4e97ee92bf5f0))
* **sync:** skip an extra remote that would land outside the workspace ([#494](https://github.com/bottega-cereghino/facet/issues/494)) ([9db329c](https://github.com/bottega-cereghino/facet/commit/9db329c352169ae6e5aa4a8ced4a06b17dcdfe9f))
* **sync:** stage clones and worktrees in a temp dir before renaming into place ([#487](https://github.com/bottega-cereghino/facet/issues/487)) ([ad6c36d](https://github.com/bottega-cereghino/facet/commit/ad6c36dbe736048b11d07ccf7cf7529f569dc25b))

## [0.14.0](https://github.com/bottega-cereghino/facet/compare/v0.13.0...v0.14.0) (2026-11-23)


### Added

* **queue:** fix its own red or conflicting pull requests before new work ([#452](https://github.com/bottega-cereghino/facet/issues/452)) ([e1be009](https://github.com/bottega-cereghino/facet/commit/e1be0099e727cb06a3eabbf5e2e44e333f1da775))
* **reap:** add --closed to limit --reapable to merged or closed pull requests ([#435](https://github.com/bottega-cereghino/facet/issues/435)) ([01e28a1](https://github.com/bottega-cereghino/facet/commit/01e28a1c9db1ea8d2477e5023a53bd5d6b6bb71a)), refs [#429](https://github.com/bottega-cereghino/facet/issues/429)


### Fixed

* **issues:** say reapable offline and stale fetch where the check did not run in full ([#449](https://github.com/bottega-cereghino/facet/issues/449)) ([57ea8a1](https://github.com/bottega-cereghino/facet/commit/57ea8a16fddb21b5a6773d1fd7d54cc80b4de5cd))
* mirror temp dir and prune symlink checks ([#447](https://github.com/bottega-cereghino/facet/issues/447)) ([b9f9125](https://github.com/bottega-cereghino/facet/commit/b9f9125532884935ab3ae6c438462bdeab5cdb60))
* **prune:** delete only what the confirmed listing named ([#445](https://github.com/bottega-cereghino/facet/issues/445)) ([0347198](https://github.com/bottega-cereghino/facet/commit/0347198545e08f855cb51c2424ac6abed1d7d1be))
* **sync:** prune keeps a declared link whose name differs only in case ([#448](https://github.com/bottega-cereghino/facet/issues/448)) ([cf76347](https://github.com/bottega-cereghino/facet/commit/cf76347c4480afae4913318a39d1bc6d4982aa73))

## [0.13.0](https://github.com/bottega-cereghino/facet/compare/v0.12.0...v0.13.0) (2026-11-23)


### Added

* **queue:** gate exit 4 skips a whole repository for the round ([#434](https://github.com/bottega-cereghino/facet/issues/434)) ([32954f2](https://github.com/bottega-cereghino/facet/commit/32954f24ad0ba53844f297a30ef9e7c3f5bcf869))


### Fixed

* spawn quote hazards (VT/FF/RS, title, labels) and reap origin aliases ([#436](https://github.com/bottega-cereghino/facet/issues/436)) ([adf4b97](https://github.com/bottega-cereghino/facet/commit/adf4b974a30ca3170883d3960387f9e529f6ee4d))

## [0.12.0](https://github.com/bottega-cereghino/facet/compare/v0.11.0...v0.12.0) (2026-11-22)


### Added

* **queue:** let the gate skip one run with exit 3 and move on ([#431](https://github.com/bottega-cereghino/facet/issues/431)) ([22cea59](https://github.com/bottega-cereghino/facet/commit/22cea59d6eb1ca8bad308f3494ec49cab07f38b2)), refs [#430](https://github.com/bottega-cereghino/facet/issues/430)


### Fixed

* **queue:** have --dry-run check that spawn can route each start ([#428](https://github.com/bottega-cereghino/facet/issues/428)) ([e53f879](https://github.com/bottega-cereghino/facet/commit/e53f879cf930dd8b155f48ceb5a43fe25126bbc6)), refs [#427](https://github.com/bottega-cereghino/facet/issues/427)

## [0.11.0](https://github.com/bottega-cereghino/facet/compare/v0.10.0...v0.11.0) (2026-11-22)


### Added

* **queue:** let hold name a list of stop files ([#424](https://github.com/bottega-cereghino/facet/issues/424)) ([7429af0](https://github.com/bottega-cereghino/facet/commit/7429af0eebc705c92a174da4853717736cdc84d0)), refs [#422](https://github.com/bottega-cereghino/facet/issues/422)


### Fixed

* **queue:** do not start an issue whose branch has an open pull request ([#425](https://github.com/bottega-cereghino/facet/issues/425)) ([2048568](https://github.com/bottega-cereghino/facet/commit/2048568085125ab0cac8e288b938503d21d4db19)), refs [#421](https://github.com/bottega-cereghino/facet/issues/421)
* **queue:** give a free slot to the next project down ([#419](https://github.com/bottega-cereghino/facet/issues/419)) ([5f2fae8](https://github.com/bottega-cereghino/facet/commit/5f2fae86c13fa7ee51dc749bef711d2c6675aca3))
* **queue:** run each agent in a process group of its own ([#423](https://github.com/bottega-cereghino/facet/issues/423)) ([a35115e](https://github.com/bottega-cereghino/facet/commit/a35115e3eca592188fb8b81fb1bbf14531af81ca)), refs [#420](https://github.com/bottega-cereghino/facet/issues/420)

## [0.10.0](https://github.com/bottega-cereghino/facet/compare/v0.9.0...v0.10.0) (2026-11-22)


### Added

* **queue:** pass the next issue to the gate ([#416](https://github.com/bottega-cereghino/facet/issues/416)) ([749fa91](https://github.com/bottega-cereghino/facet/commit/749fa912b7b7cf1c6c449f768975c7e10c83e10f))
* run one configured agent for each queued issue ([#414](https://github.com/bottega-cereghino/facet/issues/414)) ([423ad32](https://github.com/bottega-cereghino/facet/commit/423ad326d4704c9a9b89b2d763eb79fe360bd333))


### Fixed

* **reap:** account for a file that is what checkout writes from a pushed blob ([#406](https://github.com/bottega-cereghino/facet/issues/406)) ([1db0c90](https://github.com/bottega-cereghino/facet/commit/1db0c90c41276fff0a965afdef6c2e4a7d745fc1))
* **reap:** count no symbolic ref under refs/remotes as pushed ([#407](https://github.com/bottega-cereghino/facet/issues/407)) ([b0b03c7](https://github.com/bottega-cereghino/facet/commit/b0b03c779b8c98b1ff5e5954c98b8069090783d3))
* **reap:** hold LFS content that only its pushed pointer accounts for ([#404](https://github.com/bottega-cereghino/facet/issues/404)) ([b9bfa1b](https://github.com/bottega-cereghino/facet/commit/b9bfa1b5df61c6003670f6f158961ba545f3ab36))
* **reap:** hold on annex or LFS content kept in the git directory ([#409](https://github.com/bottega-cereghino/facet/issues/409)) ([e634b1a](https://github.com/bottega-cereghino/facet/commit/e634b1a13daaac739035813f62a07cbfb65df070))
* **reap:** let facet's own names go only as regular files ([#403](https://github.com/bottega-cereghino/facet/issues/403)) ([5d57b04](https://github.com/bottega-cereghino/facet/commit/5d57b04be010d6f82b15b0458732f5c21b883e27))
* **reap:** name what is rebuilt from the work tree that holds it ([#405](https://github.com/bottega-cereghino/facet/issues/405)) ([2d5b103](https://github.com/bottega-cereghino/facet/commit/2d5b1038195068292e65b0d5b060034ae7dc30f3))

## [0.9.0](https://github.com/bottega-cereghino/facet/compare/v0.8.0...v0.9.0) (2026-11-22)


### ⚠ BREAKING CHANGES

* **reap:** hold every file no pushed commit or rebuildable directory accounts for ([#393](https://github.com/bottega-cereghino/facet/issues/393))

### Added

* **reap:** hold every file no pushed commit or rebuildable directory accounts for ([#393](https://github.com/bottega-cereghino/facet/issues/393)) ([a62efa3](https://github.com/bottega-cereghino/facet/commit/a62efa30d7338f13c6ff0edb97c1b7904b847893))
* **reap:** list the workspaces --reapable leaves alone, grouped by what holds them ([#377](https://github.com/bottega-cereghino/facet/issues/377)) ([bf56fb5](https://github.com/bottega-cereghino/facet/commit/bf56fb5cc2907cdedd955de1abddcf371bcdc2ff))


### Fixed

* **reap:** a backup whose objects directory links into the clone is no copy ([#391](https://github.com/bottega-cereghino/facet/issues/391)) ([3300269](https://github.com/bottega-cereghino/facet/commit/33002690988c6928550b1f524319b67af1a04dd6)), refs [#382](https://github.com/bottega-cereghino/facet/issues/382)
* **reap:** count a remote that names a file only when the file is a bundle ([#390](https://github.com/bottega-cereghino/facet/issues/390)) ([b8f516c](https://github.com/bottega-cereghino/facet/commit/b8f516c318c1212f80871bf64c542142cf57807a)), refs [#380](https://github.com/bottega-cereghino/facet/issues/380)
* **reap:** count a same-named tmux session only while one of its panes runs in the workspace ([#373](https://github.com/bottega-cereghino/facet/issues/373)) ([8083567](https://github.com/bottega-cereghino/facet/commit/80835673db17bd89fae211daff9014991ab6a9fe))
* **reap:** count a session of the workspace's name only while a pane of it runs there ([8083567](https://github.com/bottega-cereghino/facet/commit/80835673db17bd89fae211daff9014991ab6a9fe)), refs [#330](https://github.com/bottega-cereghino/facet/issues/330)
* **reap:** count a stash whose reflog was expired ([#388](https://github.com/bottega-cereghino/facet/issues/388)) ([17153c6](https://github.com/bottega-cereghino/facet/commit/17153c6bc6d16c04f88360dd9705f5fe9263b1c4)), refs [#378](https://github.com/bottega-cereghino/facet/issues/378)
* **reap:** finish a worktree git half-removed, and drop only its own entry ([#376](https://github.com/bottega-cereghino/facet/issues/376)) ([48407e4](https://github.com/bottega-cereghino/facet/commit/48407e4c99f36b228c1ef59b0478b28f3601f831))
* **reap:** hold while a rebase, merge, cherry-pick or revert is stopped partway ([#389](https://github.com/bottega-cereghino/facet/issues/389)) ([edd9898](https://github.com/bottega-cereghino/facet/commit/edd9898887e8f15721ffdb630ce1ee914e0ddf27))
* **reap:** judge a system service by its executable, and skip git objects another link keeps ([#375](https://github.com/bottega-cereghino/facet/issues/375)) ([7e0c9de](https://github.com/bottega-cereghino/facet/commit/7e0c9de8a20f8b6d5412256da696b2b063d87224))
* **reap:** judge and delete a target where its path leads ([#394](https://github.com/bottega-cereghino/facet/issues/394)) ([d308d3f](https://github.com/bottega-cereghino/facet/commit/d308d3f46e89f30689df0dab5812173956cb8650))
* **reap:** notice a same-size edit whose modification time was put back ([#395](https://github.com/bottega-cereghino/facet/issues/395)) ([d68bf26](https://github.com/bottega-cereghino/facet/commit/d68bf2644cc2941ea812a7a211b867a896038a3c))
* **reap:** read a name starting with .. as inside its directory ([#374](https://github.com/bottega-cereghino/facet/issues/374)) ([362dc9e](https://github.com/bottega-cereghino/facet/commit/362dc9e93a30fa065effea91f394d29d90c6f8fc)), refs [#317](https://github.com/bottega-cereghino/facet/issues/317)
* **reap:** unlink a clone entry that is a symlink instead of removing the worktree it points at ([c330bfd](https://github.com/bottega-cereghino/facet/commit/c330bfdf95225c3b5391e196798166107f2f2780)), refs [#323](https://github.com/bottega-cereghino/facet/issues/323)
* **reap:** unlink a symlinked clone instead of removing the worktree it points at ([#372](https://github.com/bottega-cereghino/facet/issues/372)) ([c330bfd](https://github.com/bottega-cereghino/facet/commit/c330bfdf95225c3b5391e196798166107f2f2780))

## [0.8.0](https://github.com/bottega-cereghino/facet/compare/v0.7.7...v0.8.0) (2026-11-22)


### ⚠ BREAKING CHANGES

* **reap:** reap now refuses a workspace whose clones hold ignored files outside the rebuildable list; the README listed them as unprotected.

### Fixed

* **reap:** check the enclosing workspace and worktree first, and pin the target's path across the prompt ([#369](https://github.com/bottega-cereghino/facet/issues/369)) ([a98c9f2](https://github.com/bottega-cereghino/facet/commit/a98c9f239392241d507dbce4e86c6e005dd35101)), refs [#363](https://github.com/bottega-cereghino/facet/issues/363) [#313](https://github.com/bottega-cereghino/facet/issues/313)
* **reap:** count commits any local ref reaches, not a list of namespaces ([#365](https://github.com/bottega-cereghino/facet/issues/365)) ([b45b077](https://github.com/bottega-cereghino/facet/commit/b45b07739019837a6fac4219ed80a1cfbab9692e))
* **reap:** count commits only refs/rewritten reaches ([#362](https://github.com/bottega-cereghino/facet/issues/362)) ([7e68a04](https://github.com/bottega-cereghino/facet/commit/7e68a04259734ea87012450933e1f7d032402073)), refs [#361](https://github.com/bottega-cereghino/facet/issues/361)
* **reap:** hold on an ignored file nothing rebuilds ([#370](https://github.com/bottega-cereghino/facet/issues/370)) ([ec6ffee](https://github.com/bottega-cereghino/facet/commit/ec6ffee2f8f7a8da6226e90f12a500847e62dd49))
* **reap:** hold on any top-level file the enclosing repo has not committed byte for byte ([#366](https://github.com/bottega-cereghino/facet/issues/366)) ([336b599](https://github.com/bottega-cereghino/facet/commit/336b59948f4cc1cfe56f09cc5d08c7d8366a5a4a))
* **reap:** hold on grafts and borrowed objects, and resolve a remote as git reads it ([#368](https://github.com/bottega-cereghino/facet/issues/368)) ([c60c30c](https://github.com/bottega-cereghino/facet/commit/c60c30c5c51ebec1a0560805dfecbe9eb02f1446)), refs [#358](https://github.com/bottega-cereghino/facet/issues/358) [#359](https://github.com/bottega-cereghino/facet/issues/359) [#360](https://github.com/bottega-cereghino/facet/issues/360)
* **reap:** hold when lsof is missing or fails, instead of reading it as nothing running ([#351](https://github.com/bottega-cereghino/facet/issues/351)) ([e5a38b4](https://github.com/bottega-cereghino/facet/commit/e5a38b4eb21b204fa1f9cc2476821a1f2d0a699b)), refs [#303](https://github.com/bottega-cereghino/facet/issues/303)
* **reap:** read the launchd jobs again for the check after the prompt ([#352](https://github.com/bottega-cereghino/facet/issues/352)) ([cbdda16](https://github.com/bottega-cereghino/facet/commit/cbdda16d5b982fb8508e58f09b334494f1eff16a)), refs [#324](https://github.com/bottega-cereghino/facet/issues/324)
* **reap:** walk each clone's whole work tree for repositories no check judges ([#367](https://github.com/bottega-cereghino/facet/issues/367)) ([e6d914f](https://github.com/bottega-cereghino/facet/commit/e6d914fb63e0ac76cd49c6e7e689b1885c99b4b8)), refs [#356](https://github.com/bottega-cereghino/facet/issues/356) [#357](https://github.com/bottega-cereghino/facet/issues/357)

## [0.7.7](https://github.com/bottega-cereghino/facet/compare/v0.7.6...v0.7.7) (2026-11-22)


### Fixed

* **reap:** count as pushed only refs of configured remotes outside the workspace ([#349](https://github.com/bottega-cereghino/facet/issues/349)) ([3e85326](https://github.com/bottega-cereghino/facet/commit/3e85326c854a88d00a4a294cee6274746b420836))
* **reap:** judge every repository a clone holds, checked out or not ([#348](https://github.com/bottega-cereghino/facet/issues/348)) ([3b9fe1a](https://github.com/bottega-cereghino/facet/commit/3b9fe1ae13a6cf91b1f91a860e200f6aa7bdb4e3)), refs [#311](https://github.com/bottega-cereghino/facet/issues/311)

## [0.7.6](https://github.com/bottega-cereghino/facet/compare/v0.7.5...v0.7.6) (2026-11-22)


### Fixed

* **prune:** date a rebuildable directory by the newest entry inside it ([#342](https://github.com/bottega-cereghino/facet/issues/342)) ([9fface9](https://github.com/bottega-cereghino/facet/commit/9fface937b5b08003cb8202b33ef4af1cbdc8a66)), refs [#304](https://github.com/bottega-cereghino/facet/issues/304)
* **reap:** --force refuses when the workspace changed during its prompt ([#346](https://github.com/bottega-cereghino/facet/issues/346)) ([c927b2b](https://github.com/bottega-cereghino/facet/commit/c927b2b03b988d7f0a8a7f05080f59dddafa25eb)), refs [#322](https://github.com/bottega-cereghino/facet/issues/322)
* **reap:** hold on a repository beside the clones, gitlinked or not ([#343](https://github.com/bottega-cereghino/facet/issues/343)) ([b7fe0f4](https://github.com/bottega-cereghino/facet/commit/b7fe0f4a08ce283f8860442d83aecf05c725134d)), refs [#319](https://github.com/bottega-cereghino/facet/issues/319)
* **reap:** hold on any repository in a directory a clone ignores ([#344](https://github.com/bottega-cereghino/facet/issues/344)) ([0865188](https://github.com/bottega-cereghino/facet/commit/0865188b7dfff66cf05bb1fe1254ef6e4a121e26)), refs [#336](https://github.com/bottega-cereghino/facet/issues/336)
* **reap:** see a note renamed in case only beside the clones ([#345](https://github.com/bottega-cereghino/facet/issues/345)) ([beca622](https://github.com/bottega-cereghino/facet/commit/beca622568b3f6eb068c0f88ed0d18beb708f03d)), refs [#320](https://github.com/bottega-cereghino/facet/issues/320)

## [0.7.5](https://github.com/bottega-cereghino/facet/compare/v0.7.4...v0.7.5) (2026-11-22)


### Fixed

* **prune:** count a rebuild file beside a .venv or node_modules only when it declares a package ([#339](https://github.com/bottega-cereghino/facet/issues/339)) ([f50b9a7](https://github.com/bottega-cereghino/facet/commit/f50b9a7dbe03bb2da3d51562404f721ae9659838)), refs [#302](https://github.com/bottega-cereghino/facet/issues/302)
* **prune:** keep a directory holding a repository of any VCS, not only git ([#335](https://github.com/bottega-cereghino/facet/issues/335)) ([6079e50](https://github.com/bottega-cereghino/facet/commit/6079e501ce1164b6ec4a8f1363516baab4c4e142)), refs [#300](https://github.com/bottega-cereghino/facet/issues/300)
* **reap:** count commits a worktree's own refs reach ([#340](https://github.com/bottega-cereghino/facet/issues/340)) ([ad7ed19](https://github.com/bottega-cereghino/facet/commit/ad7ed19378a35127fdbaeaa00d48486bb2998f85)), refs [#315](https://github.com/bottega-cereghino/facet/issues/315)
* **reap:** hold a workspace that is itself a git repository ([#338](https://github.com/bottega-cereghino/facet/issues/338)) ([276ee26](https://github.com/bottega-cereghino/facet/commit/276ee26fbb447d7cd2c1327bc9735063cb0ed4ec)), refs [#312](https://github.com/bottega-cereghino/facet/issues/312)
* **reap:** see edits git status hides behind index marks, clean filters, fsmonitor and core.worktree ([#337](https://github.com/bottega-cereghino/facet/issues/337)) ([b6c0160](https://github.com/bottega-cereghino/facet/commit/b6c0160030b1c06d266a6bf8718b3180334bf13e)), refs [#318](https://github.com/bottega-cereghino/facet/issues/318)

## [0.7.4](https://github.com/bottega-cereghino/facet/compare/v0.7.3...v0.7.4) (2026-11-22)


### Fixed

* **reap:** read the repository on disk, not what the environment tells git ([#333](https://github.com/bottega-cereghino/facet/issues/333)) ([2fa8445](https://github.com/bottega-cereghino/facet/commit/2fa8445fd40cc52a23772fe2720d8aedcd969a20)), refs [#314](https://github.com/bottega-cereghino/facet/issues/314) [#310](https://github.com/bottega-cereghino/facet/issues/310)

## [0.7.3](https://github.com/bottega-cereghino/facet/compare/v0.7.2...v0.7.3) (2026-11-21)


### Fixed

* **reap:** fetch into refs/remotes only, so a mirror remote cannot prune local branches ([#327](https://github.com/bottega-cereghino/facet/issues/327)) ([75b9616](https://github.com/bottega-cereghino/facet/commit/75b9616e65f8adc69507e7c03041222937fb3449))

## [0.7.2](https://github.com/bottega-cereghino/facet/compare/v0.7.1...v0.7.2) (2026-11-21)


### Fixed

* **reap:** --reapable holds a workspace judged against a failed fetch, and fetches each repository once ([#294](https://github.com/bottega-cereghino/facet/issues/294)) ([5da2c2f](https://github.com/bottega-cereghino/facet/commit/5da2c2f05f28b6f4c9a4d5fbe7ec3b9ed265b0a5))
* **reap:** --reapable sweeps only worktrees inside their checkout, never a bare layout's ([#287](https://github.com/bottega-cereghino/facet/issues/287)) ([4eb0612](https://github.com/bottega-cereghino/facet/commit/4eb0612f78bfdc4bc35a2a253a5f445595ff60f7)), refs [#275](https://github.com/bottega-cereghino/facet/issues/275)
* **reap:** an edited CLAUDE.md in an issue workspace holds it ([#285](https://github.com/bottega-cereghino/facet/issues/285)) ([b01a873](https://github.com/bottega-cereghino/facet/commit/b01a873fba4332a0a9ce751711a949ce03e22a0c))
* **reap:** check initialised submodules for unpushed commits, stashes and changes ([#289](https://github.com/bottega-cereghino/facet/issues/289)) ([23b0175](https://github.com/bottega-cereghino/facet/commit/23b017520abc32a54c81a4268d66b442f787686d))
* **reap:** fetch every remote before counting work as pushed ([#290](https://github.com/bottega-cereghino/facet/issues/290)) ([0195a12](https://github.com/bottega-cereghino/facet/commit/0195a121e2db9a0ff4486e9d49bb1c66349e5f1b))
* **reap:** hold on a git repository inside an ignored directory of a clone ([#288](https://github.com/bottega-cereghino/facet/issues/288)) ([65d1c67](https://github.com/bottega-cereghino/facet/commit/65d1c67ef0721b34edf5f2d0d4a731e9d845520d))
* **reap:** hold when the probe for panes and processes fails ([#293](https://github.com/bottega-cereghino/facet/issues/293)) ([7278382](https://github.com/bottega-cereghino/facet/commit/727838214867d5793b6206ba873c2c30635360ac))
* **reap:** judge a real directory that sits where the manifest declares a link ([#286](https://github.com/bottega-cereghino/facet/issues/286)) ([aaac288](https://github.com/bottega-cereghino/facet/commit/aaac28832c4d2a2ceda3f102f0ce6390b7a70758))

## [0.7.1](https://github.com/bottega-cereghino/facet/compare/v0.7.0...v0.7.1) (2026-11-21)


### Fixed

* **prune:** keep a rebuildable directory when nothing tracked beside it rebuilds it ([#280](https://github.com/bottega-cereghino/facet/issues/280)) ([491f69e](https://github.com/bottega-cereghino/facet/commit/491f69ed705e779ea32c80ac1fbbfb18e9ad73f0))
* **reap:** a failed launchctl list holds the workspace instead of reading as no jobs ([#279](https://github.com/bottega-cereghino/facet/issues/279)) ([454c281](https://github.com/bottega-cereghino/facet/commit/454c2813fcbf4182dd2b46efb28b2a02be5577a6))
* **reap:** check again after the prompt, as --reapable does ([#282](https://github.com/bottega-cereghino/facet/issues/282)) ([b0a4c95](https://github.com/bottega-cereghino/facet/commit/b0a4c9575ebd4ed919abbb3af2353873e64de9f5))
* **reap:** hold on a worktree nested inside a worktree clone or a plain worktree ([#281](https://github.com/bottega-cereghino/facet/issues/281)) ([e99ae0f](https://github.com/bottega-cereghino/facet/commit/e99ae0f3a8d9da8826f81136c56d4d787fc95e0c))
* **reap:** read untracked files and dirty submodules whatever the git config says ([#278](https://github.com/bottega-cereghino/facet/issues/278)) ([11380cc](https://github.com/bottega-cereghino/facet/commit/11380cccc05820b98e41c029b1a3ccf604cf0e8f))
* **reap:** refuse a folder inside a workspace or a worktree, instead of deleting it alone ([#283](https://github.com/bottega-cereghino/facet/issues/283)) ([fe65a10](https://github.com/bottega-cereghino/facet/commit/fe65a10921c3c5c4414f8e64b7889e7f8155c8ae))

## [0.7.0](https://github.com/bottega-cereghino/facet/compare/v0.6.1...v0.7.0) (2026-11-21)


### Added

* **reap:** --dry-run prints what --reapable would delete and stops ([#263](https://github.com/bottega-cereghino/facet/issues/263)) ([d8274de](https://github.com/bottega-cereghino/facet/commit/d8274dee10a905dd93d643d38d93ae56f5a20c85))

### Removed

* The Windows code paths, unsupported since July: facet no longer builds for Windows ([#262](https://github.com/bottega-cereghino/facet/issues/262))

## [0.6.1](https://github.com/bottega-cereghino/facet/compare/v0.6.0...v0.6.1) (2026-11-21)


### Fixed

* **reap:** say so when a clone was judged against a stale fetch ([#260](https://github.com/bottega-cereghino/facet/issues/260)) ([cf6fd8a](https://github.com/bottega-cereghino/facet/commit/cf6fd8a08eb04ffa20c407987fe3cdd95d50c906))
* **reap:** see a loaded launchd job whose plist is outside the LaunchAgents folders ([#258](https://github.com/bottega-cereghino/facet/issues/258)) ([7465138](https://github.com/bottega-cereghino/facet/commit/7465138c20ef1f8d034651e04b640249fa8ac362))

## [0.6.0](https://github.com/bottega-cereghino/facet/compare/v0.5.0...v0.6.0) (2026-11-21)


### Added

* **prune:** free the rebuildable directories of idle workspaces ([#255](https://github.com/bottega-cereghino/facet/issues/255)) ([d09e223](https://github.com/bottega-cereghino/facet/commit/d09e223e4af22e69ee19500b68baa2e80a30d045))
* **reap:** check and remove plain git worktrees, Claude Code's included ([#249](https://github.com/bottega-cereghino/facet/issues/249)) ([b9205c7](https://github.com/bottega-cereghino/facet/commit/b9205c70bd724979a9e093f3e14593c68974d22d))


### Fixed

* **size:** leave out extents a file shares with an APFS clone ([#251](https://github.com/bottega-cereghino/facet/issues/251)) ([7a8c8b8](https://github.com/bottega-cereghino/facet/commit/7a8c8b81dbecbdbc98a0283fc00549d1fb2a759c))

## [0.5.0](https://github.com/bottega-cereghino/facet/compare/v0.4.1...v0.5.0) (2026-11-21)


### Added

* **sync:** make a clone a worktree of its ~/Projects checkout ([#248](https://github.com/bottega-cereghino/facet/issues/248)) ([264a4b0](https://github.com/bottega-cereghino/facet/commit/264a4b0325d085bfe8d5e185d2af698dbb8b516c))


### Fixed

* harden git arguments, manifest keys, the CI secret, the release install and the lockfile ([#244](https://github.com/bottega-cereghino/facet/issues/244)) ([71af217](https://github.com/bottega-cereghino/facet/commit/71af217c64711539197d97041306ebce0afe7dc2))
* **reap:** leave the mirror alone, and hold for worktrees and files beside an issue workspace's clones ([#237](https://github.com/bottega-cereghino/facet/issues/237)) ([2bb46dd](https://github.com/bottega-cereghino/facet/commit/2bb46ddaad2e88cc052b1e4935c90d8034acd8a0))
* **reap:** reap from inside the workspace, and test the refusal through the command ([#241](https://github.com/bottega-cereghino/facet/issues/241)) ([2c0c738](https://github.com/bottega-cereghino/facet/commit/2c0c738c096e77a78f7ae34ebdf409b0fd286507))
* refuse where gh could not tell, and say why GitHub refused ([#242](https://github.com/bottega-cereghino/facet/issues/242)) ([b356ad5](https://github.com/bottega-cereghino/facet/commit/b356ad51c3606c7db351d81018273fec08c09557))
* **routing:** read CRLF fences, H1 headings, fenced sections and issue links right ([#243](https://github.com/bottega-cereghino/facet/issues/243)) ([4b5aa41](https://github.com/bottega-cereghino/facet/commit/4b5aa41e9e9a5797be80b2827e6320d6e0b80576))
* **spawn:** quote the issue body in CLAUDE.md and warn about a stranger's issue ([#240](https://github.com/bottega-cereghino/facet/issues/240)) ([feda698](https://github.com/bottega-cereghino/facet/commit/feda6982abc5cbb346c28521ae1bd28b548a75fa))

## [0.4.1](https://github.com/bottega-cereghino/facet/compare/v0.4.0...v0.4.1) (2026-11-21)


### Fixed

* **reap:** hold a workspace that a loaded launchd job runs from ([#235](https://github.com/bottega-cereghino/facet/issues/235)) ([ce67fdf](https://github.com/bottega-cereghino/facet/commit/ce67fdfe6e258c00d0fe7cf0548aec05b3401f4b)), refs [#234](https://github.com/bottega-cereghino/facet/issues/234)

## [0.4.0](https://github.com/bottega-cereghino/facet/compare/v0.3.0...v0.4.0) (2026-11-21)


### ⚠ BREAKING CHANGES

* install with go install github.com/bottega-cereghino/facet/cmd/facet; tags up to v0.3.0 keep the old name.

### Added

* **reap:** --reapable deletes every workspace reap would delete now, after one confirmation ([#227](https://github.com/bottega-cereghino/facet/issues/227)) ([7d0bac7](https://github.com/bottega-cereghino/facet/commit/7d0bac7f4dbc60796e803ffd78a6057fd502d5d2))


### Build

* rename the Go module to github.com/bottega-cereghino/facet ([#232](https://github.com/bottega-cereghino/facet/issues/232)) ([7e55d0b](https://github.com/bottega-cereghino/facet/commit/7e55d0b4a866dfb413079c7a87d1698590040c09))

## [0.3.0](https://github.com/bottega-cereghino/facet/compare/v0.2.0...v0.3.0) (2026-11-20)

### ⚠ BREAKING CHANGES

- `facet spawn` no longer accepts `--seat` or `--seat-issue` (#215).
- The `facet-graph` binary is gone; `go install …/cmd/facet-graph@v0.2.0`
  still builds the last one (#214).

### Added

- **`facet ls --size`** shows, for each workspace at the root, how much disk
  deleting it would free and whether `facet reap` would delete it now
  (`reapable`, or `held (n)`), with a total. In one workspace it prints the
  same as a footer. It runs reap's checks, a few workspaces at a time (#218).

### Changed

- **The size `reap` and `issues` print is what deleting frees.** It used to
  add up apparent file sizes, so a clone's objects hardlinked from the mirror
  counted in full although they stay on disk. It now counts disk blocks, once
  per file, and only files with no name outside the workspace (#218).
- **Releases come from release-please** (#220). This changelog is written from
  the commit titles from here on.

### Fixed

- **Spawn's scope write-back is idempotent again, and reads back as written**
  (#224). A bare `##` line hid the scope section, so spawn appended a new one
  on every run; a `Repos in scope` heading quoted in a code block was
  rewritten; and with both `Repos involved` and `Repos in scope` present,
  spawn wrote one and read the other. The scope is now the first of the two
  sections in the body, outside code blocks, for reading and writing alike.
- **`#0` in a "Blocked by" section is ignored** rather than filed as a
  dependency on issue 0 (#224).
- **The duplicate search in `facet file` drops every colon** from the title,
  not only the first, so GitHub does not read `word:word` as a qualifier
  (#224).

### Removed

- **`spawn --seat` and `--seat-issue`**, hidden and without effect since
  v0.2.0. Reap still treats `.seat`, `.seat-issue` and `.catalog.json` as
  facet's own files, so workspaces that carry them are not held by them (#215).
- **`facet-graph` (`tree`, `deps`) and the code only it used**: the issue
  hierarchy checks, the `structure` validation in the routing file, and the
  graph calls in the GitHub client. It was frozen, and nothing in `facet`
  depended on it. A routing file that still has a `structure` key loads as
  before; the key is ignored. v0.2.0 is the last release that has it (#214).

## [0.2.0] - 2026-10-26

### Added

- **`facet spawn --exec <command>`** runs a shell command in the home clone
  once the workspace is ready, with `$FACET_WORKSPACE` set. It is how to open a
  multiplexer or an editor now that facet does not open one itself.

- **`facet reap` deletes long-lived workspaces too** (#135, #120). A workspace
  `facet new` made used to be refused as "not an issue workspace", and nothing
  else removed one. It now gets the same clone checks as an issue workspace,
  plus one of its own: files beside the clones that are not committed in an
  enclosing repository hold the reap. Links are removed, never followed.

### Fixed

- **A repo field written as `owner/repo` is read** (spawn). The `Repos in scope`
  / `Repos involved` field accepted only routing keys and aliases, so
  `acme/gateway` or a repo URL was dropped without a word and spawn fell back to
  labels, which can pull in every repo an area label maps to. Those spellings
  now resolve through `ownerRepoToKey`, and one routing has no key for is named
  in the plan.

- **The spawn plan says why a knowledge fragment is stale.** A fragment with no
  `last_reviewed` date printed `(STALE -- reviewed )`. It now says it was never
  reviewed, or that the date is not `YYYY-MM-DD`.

- **`reap` names every process holding the workspace** (#171). It matched a
  process only by its working directory, so a watcher started elsewhere with a
  file in the workspace open was missed, and a refusal named some holders as if
  they were all. It now matches any open file under the workspace, names each
  process once with its pid, and prints how many holders there are.

- **`spawn` never calls a workspace ready while a clone is missing** (#170).
  A clone that failed was a warning, and spawn still printed "Workspace ready",
  moved the board and ran `--claude`/`--exec` on the partial set. Now a missing
  home clone fails the spawn at once; any other missing clone ends it with
  "Workspace INCOMPLETE", the clones it lacks, a non-zero exit, no launch and no
  board move.

- **A failed GraphQL call no longer prints its whole query** (#143). The
  error for a failed `gh` call repeated every argument, so a GraphQL failure put
  the full multi-line query ahead of the one line giving the reason. A
  multi-line `query=` is now cut to its first line; every other argument is
  kept as given.

- **A repo-shorthand blocker is a reference** (#104). In a "Blocked by /
  waiting on" section, `tools#121` was dropped silently: the guard that stops
  `PR#3` from reading as a reference rejected it too. Now a prefix that matches
  a key in routing's `repos` resolves to that repo; any other prefix is still a
  word. Aliases are not consulted, and a key that maps to two repos resolves to
  nothing. `facet file` wires the edge, and `facet-graph deps check` reads the
  section the same way.

- **`facet file` applies `complexity/N` from the body** (#165). The
  `### Complexity` section stayed prose, so an issue filed with one carried no
  complexity label. The section now adds the label (when the repository defines
  it), a `--label` that disagrees is refused, and `file` prints the labels it
  applied.

- **`spawn` uses the issue's web address.** The REST issue lookup read the
  API's `url` (`https://api.github.com/repos/...`), so the spawn plan printed
  it, the manifest's `issue.url` recorded it, and the board move passed it to
  `gh project item-add`, which takes the web address. It now reads `html_url`.

- **The squash-merge landing proof asks about each clone's own repo**, read
  from its GitHub URL. It used to ask about the issue's home repo for every
  clone, so a squash-merged commit in a second repo of the same workspace could
  not be proven landed and held the reap as "unpushed".

### Changed

- **`spawn` no longer warns about a `gho_` token on every run.** A default
  `gh auth login` token is one, and it breaks nothing about a spawn.
  `facet preflight` still reports it.

- **A bare `facet spawn` runs nothing.** It prints where to work and exits.
  Routing's `spawn.rc` used to make a bare spawn launch claude in this
  terminal; it now only decides whether `spawn --claude` gets Remote Control.
  `--claude` is off by default, and `--remote` overrides routing.

### Removed

- **`facet attach` and the tmux launcher.** facet no longer opens tmux
  sessions or windows, reads the Remote Control URL back out of a pane, runs
  `.tools/issue-layout.sh`, or falls back to Windows Terminal. `FACET_AGENT` is
  no longer read; use `--exec`. `spawn --attach`, `--no-attach`, `--session`,
  `--mux` and `--no-rc` are accepted, hidden and deprecated, with no effect;
  `--rc` means `--claude --remote`. `reap` still refuses while a tmux session,
  pane or process is live in the workspace.

- **Seat identity.** `facet spawn` no longer writes `.seat` or `.seat-issue`,
  and no longer generates `.catalog.json` (which needed a separate tool, and made
  spawn exit non-zero when it was missing). `--seat` and `--seat-issue` are
  still accepted, hidden and deprecated, with no effect. `.scope` stays:
  `facet scope list/add/remove/set` work on it alone, finding the workspace by
  its `.workspace.json`. `landing:` scope entries and the complexity-tier report
  after `scope remove/set` are gone.
- **`facet date`.**

### Changed

- **Relicensed from MIT to the Apache License 2.0.**
- **`tree` and `deps` moved out of `facet` into a separate, frozen binary,
  `facet-graph`** (`go install …/cmd/facet-graph@latest`). Same commands, same
  behaviour, run as `facet-graph tree …` and `facet-graph deps …`. It keeps
  building and its tests keep running in CI, but it is not actively maintained.
  `facet comment` and `facet file` stay in `facet`.
- **The workspace core no longer consults the GitHub credential.** `new`,
  `add clone`, `add link`, `sync` and `restore` used to refuse on any
  credential `facet preflight` disliked, including the default `gho_` token
  from `gh auth login`, even for a manifest naming only local repositories.
  They now just run git; a credential problem surfaces from git at the clone
  that needs it. `--unsound-credential` is still accepted on these verbs but is
  hidden, deprecated and has no effect.
- **`facet spawn` warns about credential problems instead of refusing.** It
  still runs the checks first and prints each problem, then proceeds; a
  credential that cannot reach GitHub fails at the issue lookup, before
  anything is created.
- **The preflight's account check is opt-in.** Set `FACET_GH_ACCOUNT` to the
  login the credential must belong to; unset, any account passes. It used to
  be hardcoded to one user.

### Added

- **`facet tree orphans --repo owner/name [--json]` answers "which issues hang
  under nothing?"** Every other `tree` command reads *downward* from an issue
  you name, so none of them could: an issue with no parent is by definition not
  below any node you could pass in. The only way to ask was to list a
  repository's open issues and check each one's parent by hand — which is how
  **nine unparented issues in one repository went unnoticed** until someone
  thought to look.

  **It is a question, not a verdict.** An unparented issue is a valid issue and
  plenty are deliberately outside a hierarchy, so **finding some is exit 0**.
  **Exit 2 means it could not look** — a repository could not be read, or none
  was named — since silence about a repository nobody could list would
  otherwise read as "nothing unparented there", and the report names it rather
  than dropping it. **There is no exit 1**: this verb has no *I looked, and here
  is what is wrong* answer, because finding orphans is exit 0.

  One GraphQL query per hundred issues rather than one per issue, and it
  deliberately does not fetch labels: GitHub bills a query for the nodes it
  *could* return and connections multiply, so `labels(first: 30)` on 100 issues
  is 3,000 possible nodes against a 5,000-an-hour budget. Measured against a
  per-issue oracle over 27 open issues: identical sets, 1 query instead of 27.

- **`facet tree labels` asserts that every routed repository DEFINES the labels
  the structure declares.** `wire` records the level it enforced by applying a
  label; a repository that never defined that label cannot be given it — so the
  edge landed, the level did not, and **the command exited 0.** The tree gained
  a node whose level nothing can read, and `tree doctor` can only check a level
  it can see.

  Nothing asserted the parity, and the failure was invisible because it is a
  **warning inside a successful command**. Measured on the setup that produced
  the issue: **9 of 14 routed repositories** were missing at least one label
  they can actually be asked for, and each looked fine when checked alone.

  With no `--repo` it sweeps **every repository in the routing file**, because
  the ones that are short are the ones nobody has touched recently — a check
  aimed at the repository in front of you is the check that already missed it.
  `--create` closes the gap, copying the colour and description from a routed
  repository that already has the label.

  **The required set is read from the routing file, never a list inside facet,
  and it is PER REPOSITORY.** A label declared on a repo-scoped shape —
  `{"repo": "api", "label": "type/release"}` — is reachable in that repository
  and nowhere else, so requiring it everywhere would report a gap the structure
  itself says can never be used, and `--create` would then define a label no
  wire there could ever apply. `Structure.Labels()` remains the *recognition*
  set (is this one of ours?); `Structure.LabelsFor(repo)` is the *requirement*
  set (could a wire here ever need this?), and the two are documented against
  each other.

  Exit codes are `tree doctor`'s: `0` full parity, `1` something missing, `2`
  no repository could be read. A gap found is `1` even alongside an unreadable
  repository — there is a real finding, and the unchecked repositories are
  named in the message.

### Changed

- **`facet tree doctor` now says whether it looked.** It exited `1` for *I read
  the tree and here are its defects* and `1` for *I never read anything* — a
  malformed reference, an issue that does not exist, an HTTP error. Three
  different answers, one exit code, so no caller could tell a finding from a
  failure.

  ```
  0  looked, and the tree is clean
  1  looked, and here are the defects        (unchanged)
  2  could NOT look
  ```

  **Only the failure path moved**, so anything treating non-zero as "not clean"
  is unaffected. Every other command still exits `1` on any error.

  The alternative a caller was left with is the reason this is facet's to fix
  rather than theirs to work around: **a classifier built on another tool's
  prose is one release note away from silently answering the wrong thing.**
  One caller had to declare "exit 1 from `facet tree doctor` means
  findings", which then reads a 404 as a finding. Another tool of the author's
  already answers this way — `1` while held, `2` when unreadable.

- **`tree wire` creates a declared label the repository lacks, and FAILS when
  the level still cannot be recorded.** It used to print

  ```
  WARNING: the edge is wired but type/work was not applied to …: 'type/work' not found
  wired … under …
  ```

  and exit 0. **A command that reports success while leaving the tree
  unlabelled is the defect underneath the defect.** It now asks whether the
  label exists — structurally, by reading the repository's labels, never by
  matching gh's sentence — creates it if it does not, and retries. If the level
  still cannot be recorded the command exits non-zero, **with every line about
  what did happen printed first and the error saying in as many words that the
  edge IS wired**. That wording is the answer to the objection the old code
  recorded: that a non-zero exit here "reads as nothing happened".

- **A tree is read conditionally, so re-reading an unchanged one costs nothing.**
  The walk asked GitHub for a node's children, then asked again for each child —
  hundreds of sequential requests, **84% of the wall clock spent waiting** with
  the CPU idle. Now the reads of a level run together, and every one of them is
  conditional.

  **THE BILL, NOT THE CLOCK, TURNED OUT TO BE THE BINDING CONSTRAINT — and it
  points the opposite way to the obvious fix.** GitHub charges a GraphQL query
  for the nodes it *could* return rather than the ones it does, against a
  separate 5,000-points-an-hour budget, and possible nodes **multiply down
  nesting levels**. A single query nested four rungs deep was measured at ~1,790
  points to return 89 nodes, and a whole walk that way at **4,651 points — 93% of
  the hour, for one walk.** Faster, and unaffordable.

  **The two APIs have separate budgets and only one can be asked conditionally.**
  GraphQL has no conditional-request mechanism at all, so it bills the same
  answer in full every time, for ever. A REST request that answers **304 Not
  Modified costs zero**. So the reads moved to REST: `sub_issues` returns whole
  child objects, which is everything a walk needs about a child, and it carries
  an ETag.

  Measured on a 160-node tree. **One GraphQL point per walk remains and is not
  none** — an issue's *parent* has no REST endpoint at all, so the root's climb
  stays GraphQL. Every per-node read moved:

  | | requests | GraphQL | wall |
  | --- | --- | --- | --- |
  | before | ~160 GraphQL | ~3,360 points | 60.8s |
  | cold | 161 REST | **1 point** | 4.7s |
  | **immediately repeated, unchanged** | **0 REST** | **1 point** | 4.6s |

  `deps ready` over the same tree went from **91.9s to 6.6s**, reporting an
  identical ready set, with its dependency reads gathered together and each
  distinct blocker resolved once instead of once per edge.

  **A walk that runs out of budget does not fail, it SHORTENS.** Measured: with
  15 points left, the walk printed 49 of 160 nodes, exited zero and wrote nothing
  to stderr — and every consumer downstream then filters a short tree and reports
  confidently on it. That is why the budget is treated as a correctness property
  here rather than a courtesy.

  **The cache cannot serve stale data**, because it never decides freshness
  itself: GitHub decides by answering 304, and a 200 replaces the entry outright.
  There is no expiry to tune and no staleness window to get wrong. An entry
  carrying no ETag is unusable and is ignored rather than served.

  **The traversal is untouched.** The reading-ahead wraps the source rather than
  replacing the walk, so order, cycle handling, the depth limit and every error
  message stay where they were — and a differential test walks the same fixture
  both ways and requires the reported trees to be identical.

### Fixed

- **`facet spawn` no longer discards a `--clone`, `--add` or `--rm` value it
  does not recognise.** All three took a routing key and skipped anything that
  was not one — `--clone` by acting only on a hit, `--add` and `--rm` by
  discarding a miss — so a value the operator typed could be thrown away at
  **exit 0, with nothing in the output distinguishing *I applied your override*
  from *I threw it away***. The only reason such a spawn produced anything at
  all is that the home repo is added unconditionally.

  **Measured on the script that drove every multi-repo spawn:** it passes one
  `--clone <name>=<url>` per repository its scope names, which is never a
  bare routing key, **so every multi-repo workspace it ever created held the
  home repository alone.** The one thing that caught it was a downstream check
  comparing the scope against the clones — and only when the scope happened to
  name the missing repository.

  **`--clone`, `--add` and `--rm` now take either spelling — a bare routing key,
  or `key=url` — and refuse anything else**, naming the value, which half of it
  failed to resolve, and every known key. `key=url` is what `facet new` and
  `facet edit` have always meant by `--clone`, so one flag name now means one
  thing across the CLI. **A supplied url is checked rather than ignored**: it
  must be the one routing holds for that key, because a selection takes its
  directory, extra remotes and LFS flag from routing and a url paired with
  routing's directory would be a half-applied override — and silently dropping
  it is the defect being fixed. The refusal happens before the issue branch is
  created and before the workspace directory exists, so nothing is left behind.

  **They also resolve routing aliases now, as the inference always has.**
  `--clone backend` was dropped while an issue body saying "backend" routed to
  `api` — the same table, read by one code path and not the other. Refusing it
  would have been a refusal routing itself can answer, so the two paths now
  resolve a spelling the same way. Two spellings of one repository
  (`--clone api --clone backend`) select it once.

- **`facet tree doctor` no longer reports a read that never happened as a
  finding.** A node whose read did not answer was counted among the defects, so
  a walk that could not read an issue's ancestry printed `1 defect(s)` and
  **exited 1 — the verb whose own `--help` documents exit 2 as *could NOT look*
  and tells callers not to read it as a finding.** Measured live under a GraphQL
  exhaustion: an issue's parent has no REST endpoint at all, so the level climb
  is the one GraphQL call left in a walk and the first thing an exhausted budget
  takes away.

  The report now separates **defects** from **could not look**, and an unread
  node makes the whole run exit 2. `doctor` walks ONE tree, so an unread node
  makes the report silent about everything beneath it and the defects that *are*
  found cannot be trusted as the whole answer. (`tree labels` deliberately
  differs — its finding is complete and independent of the repository it could
  not read, so it answers 1. The difference is whether the unread part could
  have changed the reported part.)

  **The defects are still printed when the exit is 2**, under their own heading.
  `doctor` brackets every write to the tree, and an honest exit code that
  swallowed the findings would cost the bracket the thing it exists for.

  A **cycle stays a finding**, and is now typed rather than inferred from a
  message: a cycle is fully read and the record really is malformed, where an
  unreadable node is a read that did not happen. Both stopped the walk and both
  arrived in the same field.

- **A defect's `fix:` no longer removes the label it is about to add.** When a
  node carried the RIGHT level label alongside a wrong one — what a
  half-finished repair looks like — the remedy read `--remove-label type/block
  --remove-label type/work --add-label type/work`.

  **That no-op was the only signal anything was odd, and it pointed the wrong
  way.** Two such defects were doubted and hunted as phantoms for an hour; the
  label event timelines later showed both issues had genuinely carried both
  labels for about fifty seconds while a repair was mid-flight, and the run
  landed in that window. **The report was right, and its own fix line is what
  made it look invented.**

- **A defect now states the evidence it read** on a `read:` line — the labels
  actually seen, the level actually assigned, the rungs it was judged against.
  A conclusion checked against a live read minutes later answers a different
  question; `read: labels type/block, type/work` is falsifiable at the point of
  reading, and would have settled the incident above in seconds.

- **`facet tree doctor` can now see an empty block, and says which levels it
  examined.** The childless check ran on the **holder** rung and not on the
  **block** rung, so a closed block with zero children sat inside a tree that
  reported `no defects` — while the same run correctly reported three childless
  closed holders. **The check worked; it was pointed one level too high.**

  `requiresChildren` is now `true` / `"closed"` / `"always"`, and **`true` keeps
  meaning exactly what it meant**, so no existing routing file changes a byte.
  An unrecognised value is REFUSED rather than read as "not required" — a typo
  that silently disables a check is the failure this area keeps producing.

  **The two values exist because two rungs want different things.** A rung
  recording who did some work is legitimately created before the work is wired
  under it, so only a CLOSED one holding nothing is a loss. A rung whose whole
  meaning is "these things belong together" is meaningless empty at any moment,
  and **the OPEN case is the one that costs something** — it is offered by every
  planner as if it were work. Collapsing them would make the first rung noisy
  about every node created moments ago, and a check that cries wolf on the
  ordinary path is a check somebody turns off.

  **`requiresChildren` on an `optional` rung is meaningful, and the two are
  orthogonal.** Optional says the rung may be SKIPPED; this says a node that IS
  there must hold something. **That the rung could have been skipped is the
  REASON an empty node at it is a defect** — it is a level label with no work
  under it. `facet tree wire` manufactures them by correct behaviour, since the
  level is assigned by POSITION: a leaf wired straight onto a holder is recorded
  as the rung between them, and nobody chooses that.

- **`tree doctor` names the levels and checks it examined, on the clean path as
  well as the findings path.** `no defects` is a claim about **what the checker
  checks** and reads as a claim about the tree, so a clean result was
  indistinguishable from an unexamined level — which is exactly how the gap
  above stayed invisible. It also says, in as many words, when **no** level
  requires children, so that state is stated rather than inferred from silence.

### Added

- **A grouping nobody is working can be placed in the tree, without inventing a
  node for a worker who does not exist.** Two rungs' worth of shapes may now
  share one rung and permit different things below them, via `childMustBe` on an
  accepted shape. The case it was built for: a rung under the root holding
  either a live record of someone working, or a grouping filed for later — where
  the first may hold work directly and the second must have its work bundled
  first, because bundling is the whole reason it was filed. Position cannot tell
  those apart, since position is exactly what they share.

  `childMustBe` may only name a rung the children could already occupy;
  anything else is refused when the routing file loads, so a narrowing removes a
  candidate and never introduces one. A report names the candidates the node was
  **actually judged against**, recorded at walk time rather than re-derived —
  re-deriving them from the parent's rung names expectations the node was never
  judged by, the same class of mistake as deriving them from depth.

### Changed

- **A label on an accepted shape is a matcher, not only a record.** With a
  `titlePattern` beside it the two are alternatives, either sufficient. **With
  no `titlePattern`, the label is the test** — previously such a shape was read
  as "anything, recorded as this", so it admitted everything, and on a skippable
  rung that meant the rung silently absorbed the one below it. Shapes carrying
  both a repo and a title pattern are unaffected.

- **A refusal from `tree wire` now offers labelling as a remedy**, alongside
  re-parenting and retitling. Most issues carry no title convention, so for them
  the printed fix could not be performed at all — and a refusal whose only
  suggested remedy is impossible teaches the reader to force the edge instead.

- **`tree` reads and writes GitHub's sub-issue graph** — `wire`, `show`,
  `list`, `status`, `doctor`, across repositories. **The hierarchy is optional
  and stays optional:** an issue with no parent is a valid issue, `spawn` never
  asks about one, and no command here is a precondition of another. `wire`
  establishes the parent's depth by climbing to the root before judging
  anything — a child's level only means something relative to its parent's —
  and it climbs rather than descends because the child→parent direction is the
  immediately consistent one. An unreadable parent refuses rather than
  proceeding: skipping the check is how a wrong edge gets written by the tool
  meant to prevent it. It also reads the previous parent before writing, since
  an issue has exactly one parent and the write is silently a *move* otherwise.

  Every `wire` prints both tiers and states that the **child's own** governs. A
  parent's is an at-a-glance worst case for the grouping and is never
  inherited; saying so at the edge is what stops it being re-derived as an
  obvious improvement, given that an edge quietly moving merge authority would
  look exactly like filing.

- **`structure` in the routing file declares what levels a tree should have.**
  Levels are matched by position, may list alternative accepted shapes, and may
  be skippable — a real hierarchy has a rung that is sometimes not needed, and
  forcing a placeholder in to satisfy a schema is worse than allowing the gap.
  Skipping stops at the first required rung, which is what catches a node filed
  straight under the root with the rung above it missing. **Without the block,
  no shape is checked at all** — not leniently — because which shape is right is
  the adopter's contract rather than facet's. `doctor` still reports cycles,
  unreadable nodes and a closed parent with open children, which are wrong on
  any tree's own terms, and it says explicitly when shape went unchecked so
  silence about it does not read as a clean bill of health.

- **`comment list|last|post|edit`, filtered by kind.** `last --kind plan` is
  the point: where a decision is revised by posting it again, the newest one is
  what binds. A kind is a named regexp in the routing file's `commentKinds` —
  facet knows some comments have kinds, never which ones — and `--grep` needs
  no configuration at all. The match count is always reported, because a loose
  pattern does not error, it silently makes an older comment "the latest". An
  edited comment is flagged as edited.

- **`deps show|check|ready`, for the dependency graph — which is not the issue
  graph.** Blocked-by says what must land first; a parent says what a thing is
  part of. `check` compares the body's declared blockers against the wired
  edges using the same parser that files them, and treats only one direction as
  a defect: declared-and-unwired means the write failed silently at filing and
  the dependency exists as prose nobody schedules from, while wired-and-
  undeclared is ordinary ageing. `ready` reports which open issues below one
  have no open blockers left.

- **`spawn` records who a workspace belongs to, in `.seat` and `.scope`.**
  `--seat` is now required and names the seat the workspace is created for; it
  is written to `.seat` at the workspace root, one line. `.scope` lists the
  issues the workspace legitimately covers, one `owner/repo#n` per line — the
  spawned issue always, plus any `--scope owner/repo#n` given, because one
  worker regularly carries a coherent group of issues rather than exactly one,
  which neither the manifest's single issue number nor the branch name can
  express.

- **`spawn --seat-issue owner/repo#n` records the issue that describes the
  seat.** Written to `.seat-issue`, one line — the third member of the
  `.seat`/`.scope` family, same spawner-writes rule and same walk-up
  resolution. It names the seat's workload and order, its per-issue tiers, the
  orchestration notes, and the channel it escalates on: everything that is true
  of the *seat* rather than of the work, which previously had nowhere to live.
  Optional, because a workspace without one is ordinary. **Missing is not an
  error; present-but-empty is** — "no seat issue" and "the spawner meant to
  write one and did not" are both defensible readings of an empty file. Reported
  at write time and shown in the plan, so `--dry-run` confirms it before
  anything is created, and `facet scope list` reports it including when absent.

  Both files are written by the command that *creates* the workspace and never
  by whatever works in it afterwards, which is the whole property: an identity a
  thing asserts about itself is not evidence of anything. The mechanism this
  replaces was an environment variable that every session could set to any
  value. The honest ceiling, stated because it should not be oversold: files on
  disk defeat accidents — a stale export, a typo, a command pasted from
  elsewhere — and do not defeat deliberate tampering, since the agent runs as
  the same user. A per-seat credential is the step up and composes with this
  rather than replacing it.

  Both are written and then **read back**, because a write that reports success
  and does not land is this project's most repeated failure mode.

  `facet scope list` prints them and `facet scope add owner/repo#n` extends the
  scope, both resolving the workspace by walking **up** from the working
  directory: the work happens inside a repository subdirectory, and the leaf of
  that path is the repository's name rather than the workspace's.

  A seat name containing `.` is refused with the fix printed. A multiplexer
  target address uses `.` as the pane separator, so such a name addresses a pane
  of a differently-named session and every command aimed at it lands somewhere
  else. This had already been worked around by hand, by renaming a seat.

  Neither file is versioned — they are session state, not recipe — and `facet
  sync` does not touch either one on a workspace that already exists. There is a
  test whose only job is to keep it that way: a workspace that confidently
  reports the wrong owner is worse than one that reports none.

- **`facet preflight`, and a credential gate on `spawn`**: every tool and agent
  session on this machine shares one GitHub credential, and it has been
  invalidated silently before — the failure was found mid-operation, by trying
  to use it. The new command reports whether this machine holds a sound
  credential: logged in and active, the expected account, a token type that
  another `gh auth login` elsewhere cannot rotate away (`gho_` is refused even
  while it works), the scopes facet actually calls, git talking SSH at the
  *host* level, and the push key present and private. The key's *permission*
  half is Unix-only —
  `os.FileMode` cannot represent NTFS ACLs — so on Windows it reports that the
  check **did not run**, on the pass line itself, rather than letting a green
  tick imply a verification that did not happen. `spawn` runs the same checks first, before
  routing and before the issue lookup, so a bad credential is a refusal rather
  than a half-created workspace. Every failure states the incident it exists
  for. There is no skip flag.

  It reads `gh auth status` and nothing else, deliberately: gh reports a
  credential as invalid *without* a valid credential, so the check does not go
  blind during the fault it catches. No token value is ever read, printed or
  stored — only the type prefix — and nothing here calls `gh auth`
  `login`/`logout`/`refresh`.
- **`spawn` can launch a Remote Control session**: once the workspace is ready,
  `spawn` optionally runs `claude` with Remote Control in the home clone. Remote
  Control rides Anthropic's relay over outbound HTTPS, so an agent stays
  reachable even if the tailnet drops. Off unless enabled — starting it here
  takes over the terminal `spawn` was run from — so a `spawn` block in
  `.tools/routing.json` (`{"spawn": {"rc": true, "sessionNamePrefix": "..."}}`)
  sets the default and `--claude` / `--claude=false` override per invocation.
  The launch runs last and is never fatal: a missing or unauthenticated `claude`
  warns and leaves the ready workspace untouched.
- **`facet attach`, and `spawn --attach`**, open the workspace in tmux: one
  pane, the agent, rooted at the home clone. One session per issue, so
  `tmux list-sessions` is the dashboard of what is running; from inside a
  session it adds a window instead, because sessions do not nest. `--mux wt`
  selects a degraded Windows Terminal fallback, `--mux none` opens nothing, and
  `.tools/issue-layout.sh` overrides the built-in layout. `reap` and `issues`
  now hold back on a live session.
- **The pane launches claude with Remote Control by default**, and prints the
  session URL back once the pane has it — the CLI writes that URL only into its
  own pane, and it is the whole deliverable for reaching a session from
  elsewhere. `--remote=false` runs claude without Remote Control;
  `--claude=false` leaves a plain login shell; `FACET_AGENT` still overrides all
  of it. In a pane this is on by default, where the terminal-seizing launch
  above is not: a pane costs nothing to give away.

### Changed

- **BREAKING: `facet spawn` now requires `--seat`.** Every existing invocation
  without it fails, with the reason and the fix printed. Nothing is derived as a
  fallback, deliberately: a workspace's owner is a decision somebody makes, and
  a name nobody chose is a name nobody can be held to. Deriving one from the
  workspace name was considered and dropped — the obvious derivation emits a
  dotted name for any repository whose name contains a dot, which the same
  change refuses, so the fallback would have been a refusal of the tool's own
  output.

- **A pane outlives its agent.** Panes run `<agent>; exec $SHELL -il`, so
  quitting the agent drops you into a login shell in the same directory instead
  of closing the window and losing its scrollback.
- **The session name is passed as `--remote-control=<name>`**, not as a
  positional argument. The value is optional, so a positional name is ambiguous
  the moment an initial prompt follows it.

### Fixed

- **A window facet creates keeps the name facet gave it.** `automatic-rename`
  and `allow-rename` are turned off on it: an agent writes its own terminal
  title within seconds of starting, and tmux would copy that over the window
  name, after which `-t <session>:<name>` targets nothing.

### Fixed

- **Lock acquisition no longer fails on a Windows delete-pending race**: when a
  holder releases the lockfile, Windows keeps the name in a delete-pending state
  until the last handle closes, and a second acquirer creating the same name in
  that window gets `ERROR_ACCESS_DENIED` (not "already exists"). `acquire` now
  retries that Windows-only permission error with a short bounded backoff (~2s
  budget); POSIX has no such window and is unchanged. Surfaced by a flaky
  `internal/mirror` Windows CI run.
- **`ls` no longer errors at the workspaces root.** Run against a directory
  with no manifest of its own, it used to fail with `no .workspace.json in
  <dir>` even when that directory held several workspace subdirectories. It
  now falls back to listing every workspace under it with a rolled-up health
  summary, the same way `restore` already walks them.

## [0.1.1] - 2026-07-21

Hardening and correctness, from the first pass of the audit backlog. No command,
flag or manifest change.

### Fixed

- **`reap` fails safe**: every git-probe failure now blocks the reap instead of
  reading as a clean tree — an unverifiable clone, a clone dir that is not a
  repo, detached-HEAD commits, stash entries, and a failed PR lookup.
- **Mirrors are never half-adopted**: a clone lands in a sibling `.incoming` dir
  and is renamed into place only on success, so an interrupted clone can no
  longer look complete to the next `Update` and hardlink corrupt objects into a
  workspace.
- **The mirror lock is heartbeaten**: a live holder re-stamps the lock's mtime
  while its clone/fetch runs, so a peer tells a slow holder from a crashed one
  and waiters no longer abort a healthy clone at a fixed 120s cap.
- **`sync` serialises across processes** with a per-workspace lock (the
  heartbeat logic now lives in `internal/lockfile`, shared with the mirror).
- **Path traversal in `mirror.PathFor`**: the host segment is validated like the
  repo-path segments, so a URL such as `https://../etc/passwd` cannot walk the
  mirror path out of root.
- **Fence-aware heading demotion**: a code fence closes only on a fence of the
  same marker and length, so a crafted issue body can no longer desync the
  renderer and slip a heading out of code to pose as a section of the generated
  `CLAUDE.md`.
- **Cross-references match case-insensitively**: a body writing `acme/gateway`
  resolves against the routing file's `acme/Gateway` instead of silently
  dropping the cross-repo reference.
- Smaller correctness fixes: control chars stripped from the issue title in the
  rendered H1, `--slug` rejected unless lowercase `[a-z0-9-]`, deterministic
  `Hint.Reason` when prefixes share a key, a leading thematic break read as body
  rather than frontmatter, the real `ResolveWorkspace` error reported instead of
  always "not found", and link bootstrap routed through `gitx.Clone`.
- The organisation-name privacy guard **fails closed in CI** and scans every
  text file rather than an extension allowlist.

## [0.1.0] - 2026-07-17

Initial public release.

### Added

- **Workspaces**: manifest-declared (`.workspace.json`) directories that assemble
  several git repositories into one task-scoped view — each entry either a clone
  the workspace owns outright or a link into a shared checkout. Commands: `new`,
  `sync`, `restore`, `ls`, `add`, `rm`.
- **Cheap clones from local mirrors**: `sync --via-mirror` (and every `spawn`)
  clones from a bare mirror using git hardlinks, so a second workspace over the
  same repository costs its working tree and no object bytes.
- **Issue workspaces**: `spawn` reads a GitHub issue, infers the repositories it
  needs from the issue body, shows its reasoning, and on confirmation creates an
  issue-linked branch, clones each repo, and writes a `CLAUDE.md` carrying the
  issue body and the durable hazards recorded for its `area/*` labels.
- **Project boards**: `spawn` can move the issue's board item to a configured
  status, and writes the confirmed repo set back to the issue body.
- **Issue filing**: `file` creates issues that satisfy configurable title and
  label conventions, checking for duplicates first.
- **Reaping**: `issues` lists ephemeral workspaces; `reap` deletes one, refusing
  while there are unpushed commits, uncommitted changes, or an open pull request,
  and never touching the shared mirror.
- **`--version`** flag and `version` subcommand.

### Notes

- Portable by construction (OS-specific code sits behind build tags); CI runs the
  test suite on Linux, macOS, and Windows.

[0.2.0]: https://github.com/bottega-cereghino/facet/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/RiccardoCereghino/facet/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/RiccardoCereghino/facet/releases/tag/v0.1.0
