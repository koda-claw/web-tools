# web-tools

[English](README.md)

![web-tools hero](assets/images/web-tools-hero.png)

面向 AI Agent 的本地优先网页搜索和网页读取 CLI。

默认零成本，本地优先路径不需要 API key。

[Releases](https://github.com/koda-claw/web-tools/releases)

## 功能概览

- **web-search**：默认通过 DuckDuckGo Lite 搜索；可选本地 SearXNG；也支持已配置的 MCP provider。
- **web-reader**：从 URL 提取正文，或把本地文件（PDF、DOCX、PPTX、XLSX）转换为 Markdown；也支持已配置的 MCP reader provider。

## Agent 快速开始

如果另一个 Agent 只有这个仓库地址，按这个顺序执行：

1. 安装 `web-tools` CLI binary，或从源码构建。
2. 运行 `web-tools setup` 安装 Agent skill，并检查本地可用性。
3. 运行 `web-tools doctor --json`，只修复 hard error；缺少可选依赖通常只是 warning。
4. 用 `web-tools web-search "<query>" --json` 获取候选来源。
5. 用 `web-tools web-reader "<url>" --json` 读取选中的页面。
6. 检查 `quality` metadata；只有内容稀疏或页面依赖 JS 渲染时，才用 `--browser` 重试。

CLI 会输出明确的搜索、读取、质量和错误信号。Skill 负责指导 Agent 做来源选择、浏览器 fallback、部分失败处理和来源 URL 保留。

如果本地已经有 CLI，但不确定是否为最新版，Agent 应先执行：

```bash
web-tools upgrade --check --json
web-tools upgrade
```

![Agent research workflow](assets/images/agent-research-workflow.png)

## 安装

### 下载 binary

从 [GitHub Releases](https://github.com/koda-claw/web-tools/releases) 下载：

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

### 从源码安装

需要 Go 1.23+。

```bash
git clone https://github.com/koda-claw/web-tools.git
cd web-tools

# 只安装 CLI
sh scripts/install.sh

# 安装 CLI，同时安装 Agent skill
SKILL_DIR="$HOME/.codex/skills" sh scripts/install.sh
```

确保安装目录在 `PATH` 中，然后验证：

```bash
web-tools --version
web-tools doctor --json
```

如果你只下载了 CLI binary，也可以直接用 CLI 初始化 Agent skill：

```bash
web-tools setup
```

## 升级

使用内置升级命令同时更新 CLI 和 Agent skill：

```bash
web-tools upgrade
web-tools upgrade --check --json
```

`upgrade` 会解析目标 release，下载当前平台对应的单文件 binary，校验
`checksums.txt`，替换指定 CLI 路径，并安装同版本的 `web-tools` skill。它不会修改
`config.json`、env file 或 cache 目录。

常用变体：

```bash
web-tools upgrade --version v1.6.0
web-tools upgrade --bin-dir "$HOME/.local/bin"
web-tools upgrade --only-skill
```

## 快速使用

### 1. 搜索默认可用

`web-search` 默认使用 DuckDuckGo Lite，不需要 Docker 或 API key。
同时内置 Bing、Baidu 和 Sogou 显式 provider，适合用户或流程明确指定时使用。
Bing/Baidu/Sogou 会使用接近浏览器的请求头、按 provider 控制请求间隔，并只对临时
502/503/504 故障做一次保守重试；验证码或限流页面会返回结构化错误，不会激进重试。

SearXNG 是可选后端，适合需要更高吞吐或更多来源时使用：

```bash
cd docker && docker compose up -d
```

验证：

```bash
curl -s http://localhost:8888/search?q=test&format=json | head -c 200
```

### 2. 安装可选 reader 依赖

```bash
# 文件转换：PDF、DOCX、PPTX、XLSX
pip install markitdown

# JS 渲染页面的浏览器 fallback
npm i -g agent-browser
```

### 3. 常用命令

```bash
# 搜索
web-tools web-search "latest AI news"
web-tools web-search "AI latest developments" --locale en-US --limit 3
web-tools web-search "golang readability" --include-domain github.com --exclude-domain reddit.com
web-tools web-search "golang readability" --provider duckduckgo --json
web-tools web-search "golang readability" --provider bing --json
web-tools web-search "人工智能 最新进展" --provider baidu --json
web-tools web-search "人工智能 最新进展" --provider sogou --json
web-tools web-search "golang readability" --no-cache --json

# 读取 URL
web-tools web-reader https://example.com/article
web-tools web-reader https://example.com/article --provider builtin-reader

# 转换文件
web-tools web-reader ./report.pdf

# 纯文本或 HTML 输出
web-tools web-reader https://example.com/article --format text
web-tools web-reader https://example.com/article --format html

# 检查本地环境
web-tools doctor
web-tools doctor --json

# 从 CLI 安装或更新 Agent skill
web-tools setup

# 只检查 setup 状态，不改文件
web-tools setup --check
web-tools setup --check --json

# 启动本地 GUI 控制台，适合人类配置和排障
web-tools gui --no-open
```

## 测试

```bash
make check
```

等价的直接命令：

```bash
go test ./...
go vet ./...
./scripts/smoke.sh
./scripts/upgrade_smoke.sh
./scripts/metrics_smoke.sh
```

`make test` 包含离线 CLI 集成测试。测试会构建临时 `web-tools` binary，并用本地 HTTP fixture 验证 Agent 的 search-then-read 工作流，不依赖真实搜索引擎或真实浏览器。

常用本地目标：

```bash
make gui
make setup-check
make install-local
```

## Doctor

用 `web-tools doctor` 检查本地配置和可选依赖。缺少 SearXNG、MarkItDown 或 agent-browser 等可选工具时会报告 warning；配置无效或缓存目录不可写会报告 error。

## 本地 GUI

`web-tools gui` 会启动一个只监听本机的管理控制台，用于人类配置和排障：

```bash
web-tools gui
web-tools gui --no-open --port 0
```

GUI 默认绑定 `127.0.0.1`。它可以检查 setup 状态、配置 BigModel provider、写入 `~/.config/web-tools/.env`、运行基础 search/reader smoke test、导出非敏感诊断 JSON，并生成给 Agent 使用的 handoff 命令。搜索 smoke test 可以选择内置 `auto`、`duckduckgo`、`searxng`、`bing`、`baidu`、`sogou` provider，也可以选择已配置的 `bigmodel` 等 provider。

GUI 不展示、不返回 secret 明文；`config.json` 只保存 `ZHIPU_APIKEY` 这样的环境变量名，不保存 token 值。

GUI 默认跟随浏览器语言：中文浏览器显示中文，其他语言默认显示英文；页面右上角也可以手动切换语言。

GUI 也包含本地指标看板，支持 `1h`、`24h`、`7d`、`30d`、`all` 时间范围筛选，展示命令、provider、reader quality 和最近耗时，并提供 reset 操作。图表在浏览器可加载时使用 ECharts；加载失败时会回退到内置本地渲染，避免离线空白。

Agent 和脚本默认仍然应该使用非交互 CLI：

```bash
web-tools setup --check --json
web-tools setup --provider bigmodel --auth-env ZHIPU_APIKEY --set-env ZHIPU_APIKEY=...
web-tools upgrade --check --json
web-tools skill install --force
```

## 配置

配置文件可选，默认位置为 `~/.config/web-tools/config.json`，当前目录也可放 `./web-tools.json`。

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

CLI 参数会覆盖配置默认值。`--format=html` 只在提取结果里真的有 HTML 时可用；纯文本和本地转换文件不会被包装成假的 HTML，而是返回结构化 input error。

`web-reader --json` 包含 `quality` 对象，包括提取评分、词数、最低词数阈值、是否建议 fallback 和原因。配置了 `auto` 链路时，正文稀疏或出现可回退错误会尝试下一个 provider。若后续没有拿到更好的正文，保留此前最佳的可用正文，并标记 `metadata.fallback_status: "degraded"`。取消和不可回退的错误仍直接返回。URL 读取链共用一次超时预算，只有显式传入 `--timeout` 才覆盖配置。

`web-search` 会保留短生命周期的进程内结果缓存，减少 GUI 或库调用场景里的重复后端请求。使用 `--no-cache` 可以绕过缓存。缓存不会持久化到磁盘，metrics 也不会记录 query。

DuckDuckGo Lite 的限流或反爬响应会返回结构化 engine error，并在 auto 模式 fallback 到下一个 provider 前做短重试。Bing/Baidu/Sogou 显式 provider 也会控制请求间隔，并只对临时网关/服务故障重试一次；验证码、403、429 会直接返回结构化错误。搜索触发限流时，按实际上游源站进入短期进程内冷却。auto/custom chain 会临时跳过同源 provider，其他源站仍可使用；冷却到期后可再次请求。warning 只写 stderr，JSON stdout 保持机器可读。

### Provider 配置

`--provider` 是新集成的推荐入口。`--engine` 继续保留，用于兼容 `auto`、`duckduckgo`、`searxng`。
内置 search providers 包括 `searxng`、`duckduckgo`、`bing`、`baidu`、`sogou`。
Bing、Baidu 和 Sogou 是显式 provider；默认 auto 链路保持不变。

默认无 key 路径仍然本地优先：

```text
search auto: searxng -> duckduckgo
reader auto: builtin-reader
```

### DeepSeek Search API

`--provider deepseek` 使用 `DEEPSEEK_API_KEY` 直连 [DeepSeek 官方搜索与抓取 API](https://api-docs.deepseek.com/zh-cn/guides/search/)。`web-search` 调用 `/v1/tools/search` 搜索；`web-reader` 通过 `POST /v1/tools/fetch` 提交 JSON 请求体（如 `{"url":"https://example.com/"}`），获取 Markdown 正文。CLI 可用默认 Markdown 输出，或通过 `--json` 获取结构化结果。直连调用成功且返回搜索结果或正文时按请求计费。

```bash
WEB_TOOLS_ENV="$PWD/.env" web-tools web-search "DeepSeek API 文档" --provider deepseek --limit 5 --json
WEB_TOOLS_ENV="$PWD/.env" web-tools web-reader "https://example.com/" --provider deepseek --json
```

#### 通过 New API 网关

在兼容的 New API DeepSeek 渠道启用所需能力：搜索用 `deepseek-search`，读取用 `deepseek-fetch`。确保渠道对调用令牌所属分组可用；如启用了令牌模型白名单，还需放行相应名称。DeepSeek 官方 Key 留在网关渠道里，客户端使用 New API 签发的令牌 `NEWAPI_API_KEY`。

把下面的条目合并进项目级 `./web-tools.json` 或用户级 `~/.config/web-tools/config.json` 的 `providers` 对象，不要覆盖已有配置。把 `newapi.example.com` 换成可信网关地址。CLI 不会自动读取 `NEWAPI_BASE_URL`，因此 `search.url` 和 `reader.url` 都要填写完整 HTTPS 地址，不要重复拼接 `/v1`。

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

已有的仅搜索配置仍然可用。要启用 Fetch，在 `capabilities` 中增加 `reader` 并设置 `reader.url`；网关已启用 `deepseek-search` 不代表已启用 `deepseek-fetch`。

令牌只放环境变量或 env 文件，不写入 JSON。若已设置进程环境变量，或保存在 `~/.config/web-tools/.env`，可以省略 `WEB_TOOLS_ENV`；项目根目录的 `.env` 需要显式指定。网关返回 `401` 时先查令牌，`403` 时查权限；若 `503` 提示 `deepseek-search` 或 `deepseek-fetch` 没有可用渠道，检查渠道和分组。

搜索仅支持 `--category general`，`--limit` 为 1～50，查询最多 128 个 Unicode 字符，包含由 `--locale` 和 `--time-range` 生成的操作符。时间过滤按 UTC 日期计算，不精确到小时。Fetch 只读取公开 HTTP(S) URL 并返回 Markdown，不支持 `--browser`、`--session`、`--user-agent`、`--extract full` 或 `--format html`。要读取本地文件或复用浏览器登录会话，请使用 `builtin-reader`。两种方式都不加入默认搜索或读取链路，请按需显式选用；网关计费以该实例的配置为准。

### BigModel/Zhipu MCP

BigModel/Zhipu MCP provider 可以通过 CLI 配置，不需要手写 JSON：

```bash
web-tools setup --provider bigmodel --auth-env ZHIPU_APIKEY
web-tools setup --provider bigmodel --auth-env ZHIPU_APIKEY --set-env ZHIPU_APIKEY=...
web-tools doctor --json
web-tools web-search "Go readability library" --provider bigmodel --json
web-tools web-reader "https://github.com/go-shiori/go-readability" --provider bigmodel --json
```

`--set-env` 会把 token 写到 `~/.config/web-tools/.env`，文件权限为 `0600`。
CLI 会自动加载这个用户级 env file；如果当前 shell 已经设置了同名环境变量，则 shell 值优先。
临时使用时，也可以只在当前 shell 中 `export ZHIPU_APIKEY=...`。

如果希望 `--provider auto` 的搜索 fallback 也尝试 BigModel：

```bash
web-tools setup \
  --provider bigmodel \
  --auth-env ZHIPU_APIKEY \
  --enable-search-auto
```

如果希望 `web-reader --provider auto` 的读取 fallback 也尝试 BigModel：

```bash
web-tools setup \
  --provider bigmodel \
  --auth-env ZHIPU_APIKEY \
  --enable-reader-auto
```

Reader provider fallback 用于内容稀疏、JS-heavy 页面和部分反爬 HTTP 失败的恢复，不绕过登录、验证码、付费墙或授权要求；遇到这类限制时应保留 URL 并如实说明。

`web-tools setup` 会安装或更新 Agent skill，在需要时写 provider 配置，可选写入 env file，并运行 `doctor`。
如果只想改配置，也可以使用更聚焦的配置命令：

```bash
web-tools config provider add bigmodel --preset bigmodel --auth-env ZHIPU_APIKEY
```

这些命令默认写入 `~/.config/web-tools/config.json`，只保存环境变量名，不保存 token 值。
token 应放在当前 shell 环境变量或 `~/.config/web-tools/.env` 中，不会写入 `config.json`。等价 JSON：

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

Secret 只从环境变量读取。`doctor --json` 会报告认证是否已配置，但不会打印 token 值。

## 本地指标

`web-tools` 会记录本地、非敏感的聚合指标，用于 CLI 和 GUI 健康检查：

```bash
web-tools metrics
web-tools metrics --json
web-tools metrics --range 24h --json
web-tools metrics reset --json
```

指标只保存在本地。不会记录 search query、URL、页面 title、正文、本地文件路径、HTTP header、token、env value 或详细错误字符串。它只记录命令状态、耗时、provider id、结果数量、reader quality、fallback 建议和 error category 等安全聚合字段。

默认存储路径：

- Linux：`$XDG_STATE_HOME/web-tools/metrics.json` 或 `~/.local/state/web-tools/metrics.json`
- macOS：`~/Library/Application Support/web-tools/metrics.json`
- Windows：`%LOCALAPPDATA%\web-tools\metrics.json`

可覆盖或禁用：

```bash
WEB_TOOLS_METRICS_FILE=/tmp/web-tools-metrics.json web-tools metrics --json
WEB_TOOLS_NO_METRICS=1 web-tools web-search "query"
```

`metrics` 命令不会记录自身，所以查看本地健康状态不会污染统计。

![Provider-ready architecture](assets/images/provider-architecture-visual.png)

## 安装为 Agent Skill

兼容 [vercel-labs/skills](https://github.com/vercel-labs/skills) CLI：

```bash
npx skills add koda-claw/web-tools
```

也可以通过已安装的 `web-tools` CLI 安装：

```bash
web-tools skill install --dir "$HOME/.codex/skills"
```

源码 checkout 下也可以手动复制：

```bash
# Codex 本地 skill 目录
mkdir -p "$HOME/.codex/skills"
cp -R skills/web-tools "$HOME/.codex/skills/"

# 通用 Agent skill 目录
mkdir -p "$HOME/.agents/skills"
cp -R skills/web-tools "$HOME/.agents/skills/"
```

安装后，可以让 Agent 使用 `web-tools` 搜索网页、提取正文或将文件转为 Markdown。要使用已配置的网关，可以说「用 `deepseek-newapi` 搜索」或「用 `deepseek-newapi` 读取这个公开网页」。[`web-tools` Skill](skills/web-tools/SKILL.md) 说明了如何选择 provider，默认搜索和读取链路不变。若已安装 Skill，可在源码目录运行 `web-tools skill install --source ./skills/web-tools/SKILL.md --force` 刷新；原来装到自定义目录时，带上对应的 `--dir`。CLI 也需使用包含 DeepSeek adapter 的构建。

## Provider 开发

新增搜索或读取后端时，先看 [`docs/provider-plugin-development-guide.md`](docs/provider-plugin-development-guide.md)。

当前 provider 模型是配置优先：能通过 `providers.<id>` 和已有 adapter 接入时，不要新增代码；只有协议或响应映射无法复用时，才新增 adapter。

## 架构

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
    Registry --> DeepSeek["DeepSeek 搜索和抓取\n官方直连或 New API 网关"]
    MCP --> BigModel["BigModel/Zhipu MCP"]
    Builtins --> Output["stable JSON output"]
    DeepSeek --> Output
    MCP --> Output
```

```text
web-tools
├── cmd/web-reader/     # web-reader CLI 入口
├── cmd/web-search/     # web-search CLI 入口
├── internal/
│   ├── config/         # 配置加载：文件 + env + defaults
│   ├── errors/         # 面向 Agent 的结构化错误
│   ├── metrics/        # 本地聚合指标存储与时间筛选
│   ├── provider/       # Provider registry 和 MCP adapter
│   ├── reader/         # HTTP fetch、readability、cache、converter、browser fallback
│   └── search/         # SearXNG client、结果解析、输出格式
├── docker/             # SearXNG docker-compose.yml + settings
└── skills/             # Agent skill 文档
```

## License

MIT
