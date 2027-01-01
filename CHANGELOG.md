# Changelog

## [0.5.0](https://github.com/adrijshikhar/actr/compare/v0.4.1...v0.5.0) (2027-01-01)


### Features

* **docs:** document runner/web service commands and global.web config ([#37](https://github.com/adrijshikhar/actr/issues/37)) ([80300eb](https://github.com/adrijshikhar/actr/commit/80300eb1d7ab703139048428b16d03b9b08c341a))

## [0.4.1](https://github.com/adrijshikhar/actr/compare/v0.4.0...v0.4.1) (2027-01-01)


### Bug Fixes

* **driver:** route Termux execve via linker64 and validate shebang interpreters ([#34](https://github.com/adrijshikhar/actr/issues/34)) ([1155385](https://github.com/adrijshikhar/actr/commit/1155385e7ea4a1103712273db08dbec9be0b4595))

## [0.4.0](https://github.com/adrijshikhar/actr/compare/v0.3.3...v0.4.0) (2027-01-01)


### Features

* **release:** add android/arm64 Termux release and install.sh support ([#32](https://github.com/adrijshikhar/actr/issues/32)) ([7376216](https://github.com/adrijshikhar/actr/commit/737621692fcd78e05e38d610f3985a3d3cab86f0))
* **telemetry,web:** host vitals, SQLite telemetry history, pprof, remote web auth, and release-please fix ([#28](https://github.com/adrijshikhar/actr/issues/28)) ([b66ec9a](https://github.com/adrijshikhar/actr/commit/b66ec9ac4f5dc05403016e3a166b77e9f5acc932))


### Bug Fixes

* resolve full-repo OpenQodex audit findings (security, reliability, scalability, abstraction) ([#30](https://github.com/adrijshikhar/actr/issues/30)) ([88d5244](https://github.com/adrijshikhar/actr/commit/88d5244a9268fcf7a55b2586753f5e4f557c4d7a))
* **web:** isolate TestServer_Service fallback from live OS service ([#31](https://github.com/adrijshikhar/actr/issues/31)) ([fb21c52](https://github.com/adrijshikhar/actr/commit/fb21c5288b90f6a15342e8a4a37758b7b95bbf09))

## [0.3.1](https://github.com/adrijshikhar/actr/compare/v0.3.0...v0.3.1) (2026-12-01)


### Bug Fixes

* **daemon:** macos background sleep resilience, session recovery, and non-interactive env ([#22](https://github.com/adrijshikhar/actr/issues/22)) ([2262405](https://github.com/adrijshikhar/actr/commit/22624050b370524ff478cfa8e1a158e58daf8de9))

## [0.3.0](https://github.com/adrijshikhar/actr/compare/v0.2.0...v0.3.0) (2026-11-26)


### Features

* **cli:** Native Shell Autocompletion & Completion Installer ([#11](https://github.com/adrijshikhar/actr/issues/11)) ([01b5826](https://github.com/adrijshikhar/actr/commit/01b58261203fa3044debc2cc22bc4646217993c2))
* **demo:** update demo runner to multi-repo supervisor and slot contracts ([#8](https://github.com/adrijshikhar/actr/issues/8)) ([8fdc02e](https://github.com/adrijshikhar/actr/commit/8fdc02ed60edc54c6537b73657e6f6d9f5c9505e))
* embedded web dashboard, real-time log streaming, and telemetry charts (Milestone 7) ([#13](https://github.com/adrijshikhar/actr/issues/13)) ([c44df7e](https://github.com/adrijshikhar/actr/commit/c44df7eec6a7fc804095656b5193789310d55dd9))
* **otel:** enrich telemetry with k8s metrics, w3c trace propagation, and bottom system vitals ([#9](https://github.com/adrijshikhar/actr/issues/9)) ([6ea5764](https://github.com/adrijshikhar/actr/commit/6ea5764f7a8a25ceb7fb0d3416fd6cd2a21ea878))
* **vault:** Runner Secret Vault & Pluggable Providers (Milestone 6) ([#10](https://github.com/adrijshikhar/actr/issues/10)) ([abe2bba](https://github.com/adrijshikhar/actr/commit/abe2bba2274d8ce41164a1d3b2038d30a2612b86))


### Bug Fixes

* **ci:** trust tap before audit and explicitly authenticate push in Homebrew workflow ([#12](https://github.com/adrijshikhar/actr/issues/12)) ([acaf77f](https://github.com/adrijshikhar/actr/commit/acaf77ff047f52594ebbdd2a011bd86450513e80))
* **core:** bug bounty hardening across pubsub, keychain, sqlite, and execution engine ([#15](https://github.com/adrijshikhar/actr/issues/15)) ([a86632d](https://github.com/adrijshikhar/actr/commit/a86632dcd299adebe1c75ae8ee4114b213748bbb))
* **core:** execution, concurrency, and security hardening (PR 1) ([#16](https://github.com/adrijshikhar/actr/issues/16)) ([95a2efb](https://github.com/adrijshikhar/actr/commit/95a2efb3380ff8ce4246e4343301d5eff5688bc4))
* **core:** protocol, supervisor, vault, and storage hardening (PR 2) ([#17](https://github.com/adrijshikhar/actr/issues/17)) ([ef7c5c4](https://github.com/adrijshikhar/actr/commit/ef7c5c4b3be07711bf47af65c018fb7128e537c0))
* **core:** web dashboard, cli locks, service escaping, tui stream cleanup, and strict lint (PR 3) ([#19](https://github.com/adrijshikhar/actr/issues/19)) ([3c51bad](https://github.com/adrijshikhar/actr/commit/3c51bada28a64c6f7601e4a8a5c5b251749bd46f))
* **runner:** support step conditions, artifact vss endpoints, and job env inheritance ([#6](https://github.com/adrijshikhar/actr/issues/6)) ([b0225fd](https://github.com/adrijshikhar/actr/commit/b0225fdd40f97c4e3855beb1255e814e72a756f2))
* **tui:** stabilize sidebar height and improve click responsiveness ([#7](https://github.com/adrijshikhar/actr/issues/7)) ([a4c4b8a](https://github.com/adrijshikhar/actr/commit/a4c4b8a4dc020825c61c59bf346ea6dd7cdfa260))
* **web:** live logs, metrics, and daemon status on web dashboard ([#14](https://github.com/adrijshikhar/actr/issues/14)) ([a5e7b3c](https://github.com/adrijshikhar/actr/commit/a5e7b3cacd9490e14dfcb2caca46cb6bcf63c5fc))
