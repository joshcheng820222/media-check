# media-check

零依赖、单文件静态编译的 Go 命令行工具，用于在 SSH 终端中快速检测出口 IP 信息、全球流媒体解锁状态与主流 AI 服务可用性。

## 特性亮点

- **零外部运行时依赖**：纯 Go 标准库实现，`CGO_ENABLED=0` 静态编译，无需 `jq`、`python` 或复杂 Shell 依赖。
- **并发检测**：每个地址族内并发探测，带独立超时与有界响应读取，通常 1–2 秒完成全部检测。
- **CDN / WAF 精准识别**：解析 JSON 前先对响应状态码、Header 与 HTML 特征分类，干净识别 CloudFront 403（如 DAZN）、Cloudflare Challenge / 403、WAF 拦截与非 JSON 响应，绝不输出原始 JSON 解析报错。
- **双栈友好**：支持 `-4` / `-6` 强制地址族；默认自动检测 IPv4，并在探测到可用 IPv6 出口时自动运行 IPv6 检测，无 IPv6 时静默跳过。
- **终端与脚本双模式**：支持彩色对齐终端输出（非 TTY 或 `NO_COLOR` 自动关闭颜色）与结构化 `--json` 输出。

## 快速运行（免安装）

```sh
# 仅检测 IPv4（默认检测 global + ai）
curl -fsSL https://raw.githubusercontent.com/joshcheng820222/media-check/main/run.sh | sh -s -- -4

# 默认自动双栈检测
curl -fsSL https://raw.githubusercontent.com/joshcheng820222/media-check/main/run.sh | sh

# 输出 JSON 或检测全部地区分组
curl -fsSL https://raw.githubusercontent.com/joshcheng820222/media-check/main/run.sh | sh -s -- -4 --json
curl -fsSL https://raw.githubusercontent.com/joshcheng820222/media-check/main/run.sh | sh -s -- -4 -r all
```

`run.sh` 会自动识别系统架构（`linux`/`darwin`、`amd64`/`arm64`），从最新 GitHub Release 下载二进制到临时目录，校验 `SHA256SUMS.txt` 后执行，退出时自动清理。

## 本地安装

从 [Releases](https://github.com/joshcheng820222/media-check/releases) 直接下载对应平台的静态二进制（以 `linux/amd64` 为例）：

```sh
curl -fsSL https://github.com/joshcheng820222/media-check/releases/latest/download/media-check-linux-amd64 \
  -o /usr/local/bin/media-check
chmod +x /usr/local/bin/media-check
media-check --version
```

## 常用参数

| 参数 | 说明 |
| --- | --- |
| `-4` | 仅检测 IPv4 |
| `-6` | 仅检测 IPv6 |
| `-r`, `--region` | 指定检测分组，逗号分隔（默认 `global,ai`，支持 `all`） |
| `--list` | 列出所有可用分组及检测项 |
| `--json` | 输出结构化 JSON |
| `--no-color` | 关闭彩色输出（管道/重定向或设置 `NO_COLOR` 时自动关闭） |
| `--timeout` | 单项请求超时时间（默认 `10s`） |
| `--version` | 显示版本信息 |

## 检测项一览

- **出口网络信息**：Exit IP、国家/地区、ASN、ISP、路由前缀（Cloudflare Trace + RIPEstat，含安全回退）
- **`global`（默认）**：Netflix（Full / Originals Only / Blocked + 区域）、Disney+、YouTube Premium、Amazon Prime Video、TikTok、DAZN、Spotify
- **`ai`（默认）**：OpenAI ChatGPT、Anthropic Claude、Google Gemini、Microsoft Copilot、Perplexity AI、xAI Grok
- **可选地区分组**：
  - `hk`：Bilibili HK/MO/TW、myTV SUPER
  - `tw`：Bilibili TW
  - `jp`：Abema TV
  - `sg`：meWATCH
  - `us`：Hulu

## 本地开发与测试

```sh
go vet ./...
go test -race -v ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o media-check ./cmd/media-check
./media-check -4
```
