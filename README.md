# web-tools

[中文文档](README.zh-CN.md)

![web-tools hero](assets/images/web-tools-hero.png)

Local-first web search and reading CLI for AI agents.

Zero cost by default. No API keys required for the local-first path.

[Releases](https://github.com/koda-claw/web-tools/releases)

## What it does

- **web-search**: Search the web via DuckDuckGo Lite by default, optional local SearXNG, or configured MCP providers
- **web-reader**: Extract readable content from URLs or convert local files (PDF, DOCX, PPTX, XLSX) to Markdown, with optional MCP providers

## Agent Quick Start

If another agent only has this repository URL, have it follow this order:

1. Install the `web-tools` CLI binary or build it from source.
2. Run `web-tools setup` to install the Agent skill and inspect local readiness.
3. Run `web-tools doctor --json` and fix only hard errors. Missing optional dependencies are warnings.
4. Use `web-tools web-search "<query>" --json` to find candidate sources.
5. Use `web-tools web-reader "<url>" --json` to read selected pages.
6. Inspect `quality` metadata and retry with `--browser` only for sparse or JS-rendered pages.

The CLI provides explicit search, read, quality, and error signals. The skill
guides the agent on source selection, browser fallback, partial failures, and
preserving source URLs.

If the CLI is already installed but may be stale, agents should first run:

```bash
web-tools upgrade --check --json
web-tools upgrade
```

![Agent research workflow](assets/images/agent-research-workflow.png)

## Install

### Download binary

Download from [GitHub Releases](https://github.com/koda-claw/web-tools/releases):

```bash
# macOS ARM64
curl -sL https://github.com/koda-claw/web-tools/releases/latest/download/web-tools-darwin-arm64 -o /usr/local/bin/web-tools && chmod +x /usr/local/bin/web-tools

# macOS x64
curl -sL https://github.com/koda-claw/web-tools/releases/latest/download/web-tools-darwin-amd64 -o /usr/local/bin/web-tools && chmod +x /usr/local/bin/web-tools

# Linux x64
curl -sL https://github.com/koda-claw/web-tools/releases/latest/download/web-tools-linux-amd64 -o /usr/local/bin/web-tools && chmod +x /usr/local/bin/web-tools

# Windows x64
curl -sL https://github.com/koda-claw/web-tools/releases/latest/download/web-tools-windows-amd64.exe -o /usr/local/bin/web-tools.exe

# Windows ARM64
curl -sL https://github.com/koda-claw/web-tools/releases/latest/download/web-tools-windows-arm64.exe -o /usr/local/bin/web-tools.exe
```

### Install from source checkout

Requires Go 1.23+.

```bash
git clone https://github.com/koda-claw/web-tools.git
cd web-tools

# Install CLI only.
sh scripts/install.sh

# Or install CLI plus the Agent skill.
SKILL_DIR="$HOME/.codex/skills" sh scripts/install.sh
```

Make sure the install directory is on `PATH`, then verify:

```bash
web-tools --version
web-tools doctor --json
```

If you installed only the CLI binary, initialize the Agent skill from the CLI:

```bash
web-tools setup
```

## Upgrade

Use the built-in upgrade command to update the CLI and Agent skill together:

```bash
web-tools upgrade
web-tools upgrade --check --json
```

`upgrade` resolves the target release, downloads the matching single-file binary
for the current platform, verifies `checksums.txt`, replaces the configured CLI
path, and installs the matching `web-tools` skill. It does not modify
`config.json`, env files, or cache directories.

Useful variants:

```bash
web-tools upgrade --version v1.6.0
web-tools upgrade --bin-dir "$HOME/.local/bin"
web-tools upgrade --only-skill
```

## Quick start

### 1. Search works out of the box

`web-search` uses DuckDuckGo Lite by default and does not require Docker or API keys.
It also includes explicit built-in Bing, Baidu, and Sogou providers for workflows that
select them directly. Bing/Baidu/Sogou use browser-like request headers, per-provider
request spacing, and one conservative retry for temporary 502/503/504 failures;
captcha or rate-limit pages are returned as structured errors instead of being
retried aggressively.

SearXNG is optional for higher throughput and more sources:

```bash
cd docker && docker compose up -d
```

Verify: `curl -s http://localhost:8888/search?q=test&format=json | head -c 200`

### 2. Install optional reader dependencies

```bash
# For file conversion (PDF, DOCX, PPTX, XLSX)
pip install markitdown

# For browser fallback (JS-rendered pages)
npm i -g agent-browser
```

### 3. Use

```bash
# Search
web-tools web-search "latest AI news"
web-tools web-search "AI latest developments" --locale en-US --limit 3
web-tools web-search "golang readability" --include-domain github.com --exclude-domain reddit.com
web-tools web-search "golang readability" --provider duckduckgo --json
web-tools web-search "golang readability" --provider bing --json
web-tools web-search "人工智能 最新进展" --provider baidu --json
web-tools web-search "人工智能 最新进展" --provider sogou --json
web-tools web-search "golang readability" --no-cache --json

# Read a URL
web-tools web-reader https://example.com/article
web-tools web-reader https://example.com/article --provider builtin-reader

# Convert a file
web-tools web-reader ./report.pdf

# Text-only or extracted HTML output
web-tools web-reader https://example.com/article --format text
web-tools web-reader https://example.com/article --format html

# Check local setup
web-tools doctor
web-tools doctor --json

# Install/update the Agent skill from the CLI
web-tools setup

# Inspect setup readiness without changing files
web-tools setup --check
web-tools setup --check --json

# Start the local GUI console for human setup
web-tools gui --no-open
```

## Test

```bash
make check
```

Equivalent direct commands:

```bash
go test ./...
go vet ./...
./scripts/smoke.sh
./scripts/upgrade_smoke.sh
./scripts/metrics_smoke.sh
```

`make test` includes offline CLI integration tests. They build a temporary
`web-tools` binary, run it against local HTTP fixtures, and verify the
search-then-read Agent workflow without calling live search engines or a real
browser.

Useful local targets:

```bash
make gui
make setup-check
make install-local
```

## Doctor

Use `web-tools doctor` to check local configuration and optional dependencies. Missing optional tools such as SearXNG, MarkItDown, or agent-browser are reported as warnings; invalid config or an unwritable cache directory is reported as an error.

## Local GUI

`web-tools gui` starts a local-only management console for human setup and diagnostics:

```bash
web-tools gui
web-tools gui --no-open --port 0
```

The GUI binds to `127.0.0.1` by default. It can inspect setup readiness, configure the BigModel provider, write `~/.config/web-tools/.env`, run basic search/reader smoke tests, export non-sensitive diagnostics, and generate Agent handoff commands. Search smoke tests can select the built-in `auto`, `duckduckgo`, `searxng`, `bing`, `baidu`, and `sogou` providers, plus configured providers such as `bigmodel`. It never displays or returns secret values; `config.json` stores only environment variable names such as `ZHIPU_APIKEY`.

The GUI follows the browser language by default: Chinese browsers get Chinese UI, all other languages default to English. A language selector is available in the header.

The GUI also includes a local metrics dashboard with time ranges (`1h`, `24h`,
`7d`, `30d`, `all`), command/provider summaries, reader quality, recent
duration charts, and a reset action. Charts use ECharts when the browser can
load it and fall back to built-in local rendering when it cannot.

For agents and scripts, prefer the non-interactive CLI:

```bash
web-tools setup --check --json
web-tools setup --provider bigmodel --auth-env ZHIPU_APIKEY --set-env ZHIPU_APIKEY=...
web-tools upgrade --check --json
web-tools skill install --force
```

## Configuration

Config file (optional): `~/.config/web-tools/config.json` or `./web-tools.json`

```json
{
  "reader": {
    "cache_dir": "~/.cache/web-tools",
    "cache_ttl": 300,
    "default_timeout": 15,
    "browser_fallback": true,
    "markitdown_path": "markitdown",
    "agent_browser_path": "agent-browser",
    "default_provider": "auto",
    "default_provider_chain": ["builtin-reader"]
  },
  "search": {
    "searxng_url": "http://localhost:8888",
    "default_limit": 5,
    "default_locale": "auto",
    "default_engine": "auto",
    "default_provider": "auto",
    "default_provider_chain": ["searxng", "duckduckgo"]
  }
}
```

CLI flags override config defaults when provided. `--format=html` is only available when extraction produced HTML; plain text and converted local files return a structured input error instead of generated wrapper HTML.

`web-reader --json` includes a `quality` object with extraction score, word count, minimum word threshold, fallback recommendation, and reasons. In a configured `auto` chain, sparse or failed extraction can trigger the next provider. If the chain cannot improve on a non-empty result, it preserves the best usable body with `metadata.fallback_status: "degraded"`; cancellation and non-fallback errors still fail. All URL reader attempts share one timeout. An explicit `--timeout` overrides the configured default.

`web-search` keeps a short in-process result cache to avoid duplicate backend requests in GUI and library-style usage. Use `--no-cache` to bypass it. The cache is not persisted to disk and does not store queries in metrics.

DuckDuckGo Lite rate-limit or anti-bot responses are surfaced as structured engine errors and retried briefly before auto mode falls back to the next configured provider. Bing/Baidu/Sogou explicit providers also pace requests and retry only temporary gateway/service failures once; captcha, 403, and 429 responses are returned as structured errors. When a search is rate-limited, its upstream origin enters a short in-process cooldown. Auto/custom chains skip providers sharing that origin until the cooldown expires; other origins remain available. Warnings stay on stderr so JSON stdout remains machine-consumable.

### Provider configuration

`--provider` is the preferred selector for new integrations. `--engine` remains supported for compatibility with `auto`, `duckduckgo`, and `searxng`.
Built-in search providers are `searxng`, `duckduckgo`, `bing`, `baidu`, and `sogou`.
Bing, Baidu, and Sogou are explicit providers; the default auto chain remains unchanged.

The default no-key path stays local-first:

```text
search auto: searxng -> duckduckgo
reader auto: builtin-reader
```

### DeepSeek Search API

`--provider deepseek` uses the official DeepSeek [Search and Fetch APIs](https://api-docs.deepseek.com/guides/search/) with `DEEPSEEK_API_KEY`. `web-search` calls `/v1/tools/search`; `web-reader` sends `POST /v1/tools/fetch` with a JSON body such as `{"url":"https://example.com/"}` and receives Markdown content. Use the default Markdown output or `--json` for structured CLI output. Direct calls are charged when they succeed and return search results or page content.

```bash
WEB_TOOLS_ENV="$PWD/.env" web-tools web-search "DeepSeek API docs" --provider deepseek --limit 5 --json
WEB_TOOLS_ENV="$PWD/.env" web-tools web-reader "https://example.com/" --provider deepseek --json
```

#### Through a New API gateway

Enable `deepseek-search` for search and `deepseek-fetch` for reading on a supported New API DeepSeek channel. Make the channel available to the caller's group and allow the corresponding names in any token model allowlist. Keep the official DeepSeek key on the gateway; use a New API-issued token as `NEWAPI_API_KEY` on the client.

Merge this entry into the existing `providers` object in `./web-tools.json` (project only) or `~/.config/web-tools/config.json` (user-wide). Replace `newapi.example.com` with your trusted gateway. `NEWAPI_BASE_URL` is not read automatically: `search.url` and `reader.url` must be the full HTTPS endpoints without a duplicated `/v1` prefix.

```json
{
  "providers": {
    "deepseek-newapi": {
      "type": "deepseek",
      "auth_env": "NEWAPI_API_KEY",
      "enabled_if_env": "NEWAPI_API_KEY",
      "capabilities": ["search", "reader"],
      "search": { "url": "https://newapi.example.com/v1/tools/search" },
      "reader": { "url": "https://newapi.example.com/v1/tools/fetch" }
    }
  }
}
```

```bash
WEB_TOOLS_ENV="$PWD/.env" web-tools web-search "Go net/http package" --provider deepseek-newapi --limit 3 --json
WEB_TOOLS_ENV="$PWD/.env" web-tools web-reader "https://example.com/" --provider deepseek-newapi --json
```

Existing search-only gateway configurations keep working. To enable Fetch, add `reader` to `capabilities` and set `reader.url`; enabling `deepseek-search` in New API does not enable `deepseek-fetch`.

Store keys only in the environment or an env file. If they are in `~/.config/web-tools/.env` or already exported, omit `WEB_TOOLS_ENV`; a project-local `.env` requires it. For gateway errors, check the token on `401`, token access on `403`, and the channel and group assignment on a `503` reporting no available `deepseek-search` or `deepseek-fetch` channel.

Search supports `--category general` only and limits of 1 to 50. The query must fit within 128 Unicode characters, including operators added by `--locale` and `--time-range`. The date filter uses UTC calendar dates, not hour-level precision. Fetch reads public HTTP(S) URLs as Markdown. It rejects `--browser`, `--session`, `--user-agent`, `--extract full`, and `--format html`; use `builtin-reader` for local files or browser login sessions. Neither provider joins either default auto chain. Select them explicitly; gateway pricing may differ from direct pricing.

### BigModel/Zhipu MCP

Optional MCP providers can be enabled through config. For BigModel/Zhipu:

```bash
web-tools setup --provider bigmodel --auth-env ZHIPU_APIKEY
web-tools setup --provider bigmodel --auth-env ZHIPU_APIKEY --set-env ZHIPU_APIKEY=...
web-tools doctor --json
web-tools web-search "Go readability library" --provider bigmodel --json
web-tools web-reader "https://github.com/go-shiori/go-readability" --provider bigmodel --json
```

`--set-env` writes the token to `~/.config/web-tools/.env` with `0600`
permissions. The CLI loads this user env file automatically; existing shell
environment variables still take precedence. For one-off use, exporting
`ZHIPU_APIKEY` in the current shell also works.

To include BigModel in `--provider auto` search fallback:

```bash
web-tools setup \
  --provider bigmodel \
  --auth-env ZHIPU_APIKEY \
  --enable-search-auto
```

To include BigModel in `web-reader --provider auto` fallback:

```bash
web-tools setup \
  --provider bigmodel \
  --auth-env ZHIPU_APIKEY \
  --enable-reader-auto
```

Reader provider fallback is a recovery path for sparse extraction, JS-heavy pages, and some anti-bot HTTP failures. It does not bypass login, captcha, paywalls, or authorization requirements; preserve the URL and report those limits honestly.

`web-tools setup` installs or updates the Agent skill, writes provider config
when requested, optionally writes an env file, and runs `doctor`. The config
command is also available for focused changes:

```bash
web-tools config provider add bigmodel --preset bigmodel --auth-env ZHIPU_APIKEY
```

These commands write `~/.config/web-tools/config.json` by default and store only
the environment variable name, not the token value. Tokens belong in the current
shell environment or `~/.config/web-tools/.env`; they are never written to
`config.json`. Equivalent JSON:

```json
{
  "providers": {
    "bigmodel": {
      "type": "mcp",
      "auth_env": "ZHIPU_APIKEY",
      "enabled_if_env": "ZHIPU_APIKEY",
      "timeout": 30,
      "capabilities": ["search", "reader"],
      "search": {
        "url": "https://open.bigmodel.cn/api/mcp/web_search_prime/mcp",
        "tool": "web_search_prime"
      },
      "reader": {
        "url": "https://open.bigmodel.cn/api/mcp/web_reader/mcp",
        "tool": "webReader"
      }
    }
  },
  "search": {
    "default_provider_chain": ["searxng", "bigmodel", "duckduckgo"]
  }
}
```

Secrets are read only from environment variables. `doctor --json` reports whether auth is configured, but never prints the token value.

## Local Metrics

`web-tools` records local, non-sensitive aggregate metrics for CLI and GUI
health checks:

```bash
web-tools metrics
web-tools metrics --json
web-tools metrics --range 24h --json
web-tools metrics reset --json
```

Metrics are local only. They do not record search queries, URLs, page titles,
page content, file paths, headers, tokens, env values, or detailed error
strings. They record safe aggregates such as command status, duration,
provider id, result count, reader quality bucket, fallback recommendation, and
error category.

Default storage path:

- Linux: `$XDG_STATE_HOME/web-tools/metrics.json` or `~/.local/state/web-tools/metrics.json`
- macOS: `~/Library/Application Support/web-tools/metrics.json`
- Windows: `%LOCALAPPDATA%\web-tools\metrics.json`

Overrides:

```bash
WEB_TOOLS_METRICS_FILE=/tmp/web-tools-metrics.json web-tools metrics --json
WEB_TOOLS_NO_METRICS=1 web-tools web-search "query"
```

The `metrics` command does not record itself, so inspecting local health does
not pollute the counters.

![Provider-ready architecture](assets/images/provider-architecture-visual.png)

## Install as Agent Skill

Compatible with [vercel-labs/skills](https://github.com/vercel-labs/skills) CLI:

```bash
npx skills add koda-claw/web-tools
```

This installs the SKILL.md to your agent's skills directory, enabling AI agents to use web-tools automatically.

Manual skill installation is also supported. Copy the repository skill folder:

```bash
# From an installed CLI binary
web-tools skill install --dir "$HOME/.codex/skills"

# Codex-style local skill directory
mkdir -p "$HOME/.codex/skills"
cp -R skills/web-tools "$HOME/.codex/skills/"

# Generic agent skill directory
mkdir -p "$HOME/.agents/skills"
cp -R skills/web-tools "$HOME/.agents/skills/"
```

After installing the skill, ask the agent to use `web-tools` for web search,
webpage reading, article extraction, or file-to-Markdown conversion. To use a
configured New API gateway, ask the agent to search or read a public page with `deepseek-newapi`.
The [`web-tools` skill](skills/web-tools/SKILL.md) documents provider selection
without changing either default chain. To refresh an installed copy from
this checkout, run `web-tools skill install --source ./skills/web-tools/SKILL.md --force`
with `--dir` if you originally installed into a custom directory. Use a CLI build
that includes the DeepSeek adapter.

## Provider Development

To add a new search or reader backend, start with
[`docs/provider-plugin-development-guide.md`](docs/provider-plugin-development-guide.md).
The provider model is configuration-first: use `providers.<id>` with an existing
adapter when possible, and add adapter code only when the protocol or response
mapping cannot be reused.

## Architecture

```mermaid
flowchart TB
    Agent["Agent / Skill"] --> CLI["web-tools CLI"]
    CLI --> Search["web-search"]
    CLI --> Reader["web-reader"]
    CLI --> Doctor["doctor"]
    CLI --> Metrics["metrics"]
    Config["Config\nproviders + defaults"] --> Registry["Provider Registry"]
    Store["Local metrics store\nno query / URL / content"] --> Metrics
    Search --> Store
    Reader --> Store
    Doctor --> Store
    Search --> Registry
    Reader --> Registry
    Doctor --> Registry
    Registry --> Builtins["builtin providers\nsearxng / duckduckgo / builtin-reader"]
    Registry --> MCP["MCP adapter\nStreamable HTTP + SSE + JSON-RPC"]
    Registry --> DeepSeek["DeepSeek Search and Fetch\ndirect API or New API gateway"]
    MCP --> BigModel["BigModel/Zhipu MCP"]
    Builtins --> Output["stable JSON output"]
    DeepSeek --> Output
    MCP --> Output
```

```
web-tools
├── cmd/web-reader/     # web-reader CLI entry point
├── cmd/web-search/     # web-search CLI entry point
├── internal/
│   ├── config/         # Configuration loading (file + env + defaults)
│   ├── errors/         # Structured error handling for agent consumption
│   ├── metrics/        # Local aggregate metrics store and filtering
│   ├── provider/       # Provider registry and MCP adapters
│   ├── reader/         # HTTP fetch, readability extraction, cache, converter, browser fallback
│   └── search/         # SearXNG client, result parsing, output formatting
├── docker/             # SearXNG docker-compose.yml + settings
└── skills/             # Agent skill documentation (SKILL.md)
```

## License

MIT
