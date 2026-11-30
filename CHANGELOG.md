# Changelog

## v1.11.0 - 2026-11-30

### Added

- GUI Settings lists local provider readiness and supports saving official DeepSeek credentials and HTTPS New API Search and Fetch endpoints without changing default provider chains. Project-level provider overrides are not overwritten.

### Changed

- The local GUI opens with the Search and Reader workbench. Provider settings, credentials and the Agent Guide live under Settings; setup checks, metrics and diagnostics live under Status.
- The language and theme controls share a consistent native select style and retain keyboard navigation.

### Fixed

- GUI Search and Reader now list providers from the active configuration, grouped by capability. Options that lack credentials or endpoint configuration are disabled.
- Status panels fill the content width without changing the responsive layout of individual checks.
- Settings writes require same-origin JSON, with an additional loopback host check when the GUI listens locally.
- CLI help distinguishes the default no-key chains from optional providers and includes official DeepSeek and configured New API examples.

## v1.10.0 - 2026-11-30

### Added

- Optional DeepSeek Search API support via `--provider deepseek`, plus configuration and Agent Skill guidance for reusing the same adapter through a New API gateway as `deepseek-newapi`. The default search chain is unchanged.
- DeepSeek Fetch support in `web-reader` for public HTTP(S) URLs, using the same provider IDs. New API requires the `deepseek-fetch` channel capability and an explicit `reader.url` in its client configuration. The default reader chain is unchanged.

### Fixed

- Reader auto chains retain the best usable body when fallback cannot improve it and report `metadata.fallback_status: "degraded"`. An explicit CLI `--timeout` now overrides configuration only when supplied, and URL reads share one timeout across provider attempts.
- GUI Search and Reader propagate request cancellation to supported upstreams and stop fallback after the deadline.
- Search cache entries are bounded and scoped to the active endpoint and credentials. Search cooldowns are isolated by upstream origin, and DeepSeek Search rejects unusable result URLs.

## v1.9.0 - 2026-06-26

### Added

- Built-in explicit `web-search` providers for Bing, Baidu, and Sogou via `--provider bing`, `--provider baidu`, and `--provider sogou`.
- Parser and registry coverage for Bing/Baidu/Sogou while keeping the default no-key auto chain unchanged.
- Bing/Baidu provider evaluation plan documenting live smoke gates, China network validation, and default-chain release criteria.
- Polite request pacing and one conservative temporary-failure retry for Bing/Baidu/Sogou explicit providers.
- Short in-process search provider cooldown after rate-limit/blocked responses, with automatic probe after cooldown expiry.
- Reader auto provider-chain fallback from `builtin-reader` to configured MCP reader providers, including GUI smoke coverage.

### Changed

- Agent skill no longer recommends the experimental Python multi-source fallback path; search fallback guidance stays on the official `web-tools` CLI/provider surface.

## v1.8.0 - 2026-06-26

### Added

- In-process `web-search` result cache with `--no-cache` bypass.
- DuckDuckGo Lite rate-limit detection with typed fallback semantics.

### Improved

- DuckDuckGo Lite rate-limit and anti-bot responses now retry briefly before returning an engine error or allowing auto/provider fallback.
- Search resilience iteration plan for #2/#3, including why Brave/Mojeek are out of scope and Startpage remains a gated follow-up.

## v1.7.0 - 2026-06-16

Feature work for local metrics and GUI observability.

### Added

- `web-tools metrics`, `web-tools metrics --json`, range filtering, and `web-tools metrics reset`.
- Local-only aggregate metrics store with `WEB_TOOLS_METRICS_FILE` override and `WEB_TOOLS_NO_METRICS=1` disable switch.
- Metrics collection for `web-search`, `web-reader`, `setup`, `doctor`, `upgrade`, GUI search test, and GUI reader test.
- GUI `/api/metrics`, `/api/metrics/reset`, diagnostics metrics summary, time range selector, reset confirmation, and charts.
- Metrics smoke coverage through `scripts/metrics_smoke.sh` and `make metrics-smoke`.

### Security

- Metrics exclude search queries, URLs, titles, content, file paths, headers, tokens, env values, and detailed error strings.
- Recent events are capped and contain only safe fields.

## v1.6.0 - 2026-06-16

Feature release for self-upgrade and Agent installation closure.

### Added

- `web-tools gui` local-only management console for setup status, provider/env management, smoke tests, diagnostics export, and Agent handoff commands.
- GUI language detection with Chinese UI for `zh*` browser languages and English fallback for all other languages.
- `web-tools setup --check --json` readiness report with non-sensitive repair suggestions for CLI and GUI consumers.
- `web-tools setup` for one-command Agent setup, optional provider configuration, skill install, and doctor checks.
- User env file auto-loading from `~/.config/web-tools/.env`, with `WEB_TOOLS_ENV` override support.
- `web-tools setup --set-env KEY=value` with `--env-file` and `--force-env` for non-interactive env file setup.
- `doctor` env file diagnostics without exposing secret values.
- `web-tools upgrade` for release-based CLI upgrades plus same-version Agent skill installation.
- Release `checksums.txt` generation for upgrade SHA256 verification.
- Upgrade smoke coverage through `scripts/upgrade_smoke.sh`.

### Security

- GUI and setup diagnostics expose `auth_env` and configured booleans only; token values are never returned.
- GUI binds to `127.0.0.1` by default.
- `web-tools upgrade` verifies SHA256 checksums by default and preserves the existing binary on checksum or version mismatch.

## v1.4.1 - 2026-06-15

Patch release for Agent setup ergonomics and documentation.

### Added

- `web-tools config provider add/list` for CLI-managed provider configuration.
- `web-tools skill install` so a downloaded CLI binary can initialize or update the Agent skill.
- Chinese README at `README.zh-CN.md`.
- README visual assets generated with the image-generator skill.

### Improved

- Agent skill guidance now prefers CLI-managed provider setup over hand-written JSON.

## v1.4.0 - 2026-06-14

Feature release for provider/plugin architecture and MCP-backed search/read providers.

### Added

- Provider/plugin configuration with built-in `searxng`, `duckduckgo`, and `builtin-reader` providers.
- `web-search --provider` with compatibility for existing `--engine` workflows.
- `web-reader --provider` with `builtin-reader` default behavior preserved.
- MCP provider adapter for Streamable HTTP responses, including SSE event parsing and double-encoded `content[0].text` JSON payloads.
- Optional BigModel/Zhipu MCP provider support through `ZHIPU_APIKEY`.
- `doctor --json` provider summaries with auth configured status and no secret value leakage.
- Provider architecture docs, Mermaid flow diagrams, and a provider plugin development guide.

### Verified

- `go test ./...`
- `go vet ./...`
- `./scripts/smoke.sh`
- `git diff --check`
- Live smoke with `ZHIPU_APIKEY`: BigModel Search MCP via `--provider bigmodel`.
- Live smoke with `ZHIPU_APIKEY`: BigModel Reader MCP via `--provider bigmodel`.

## v1.3.2 - 2026-06-14

Patch release from real-world Agent workflow testing.

### Fixed

- `web-search --engine auto` now falls back to the next engine when the current engine has raw results but all of them are removed by domain filters such as `--include-domain` or `--exclude-domain`.
- This fixes a real Agent research case where local SearXNG returned results that did not match `--include-domain github.com`, causing auto mode to stop with zero results instead of trying DuckDuckGo.

### Improved

- Source install now embeds `git describe` into `web-tools --version`, making local checkout installs easier for agents to verify.
- CLI examples were polished to keep README and command help consistent.

### Real Workflow Verification

- Installed CLI and skill with `SKILL_DIR="$HOME/.codex/skills" sh scripts/install.sh`.
- Verified `web-tools doctor --json`.
- Verified `web-tools web-search "Go readability library" --include-domain github.com --limit 3 --json`.
- Verified `web-tools web-reader "https://github.com/go-shiori/go-readability" --json --no-cache`.

## v1.3.1 - 2026-06-14

Patch release focused on release confidence and Agent handoff quality.

### Added

- Offline CLI integration tests that build a temporary `web-tools` binary and run it against local HTTP fixtures.
- Coverage for the Agent search-then-read workflow using `web-search --json` followed by `web-reader --json`.
- Integration coverage for config-driven SearXNG search, domain include/exclude filters, URL dedupe, reader `quality` metadata, and sparse-content warnings.
- README test instructions documenting `go vet ./...`, `go test ./...`, and `./scripts/smoke.sh`.

### Verification

- `go vet ./...`
- `go test ./...`
- `./scripts/smoke.sh`
- GitHub Actions CI passed.

## v1.3.0 - 2026-06-14

Feature release for Agent research workflows.

### Added

- `web-tools doctor` for local diagnostics of config, cache directory, MarkItDown, agent-browser, and optional SearXNG.
- Search domain filters: `--include-domain` and `--exclude-domain`.
- Reader `quality` metadata in JSON output and Markdown comments.
- `skills/web-tools/SKILL.md` Agent research workflow and policy.
- `scripts/install.sh` for installing the CLI and optionally copying the Agent skill via `SKILL_DIR`.
- `docs/research-workflow-design.md` describing the design-first research workflow.

### Changed

- `web-search --engine auto` now tries the next engine when a prior engine returns no results.
- Search results are normalized and deduplicated by URL.
- HTTP 4xx/5xx responses do not trigger browser fallback.
- Sparse reader extraction warnings are written to stderr so stdout remains machine-consumable.

### Not Included

- No `web-research` command yet.
- No CDP or browser backend replacement.
- No CLI-level summarization or citation generation.
