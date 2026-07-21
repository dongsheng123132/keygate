# KeyGate — LLM API 分发 & 计费网关

**中文** | [English](#english)

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.21+-blue.svg)](https://golang.org)
[![SQLite](https://img.shields.io/badge/DB-SQLite-lightgrey.svg)](https://sqlite.org)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20docker-informational.svg)](#)

<p align="center">
  <img src="docs/keygate-demo.png" alt="KeyGate 真实运行 — AI 用 curl 创建带额度的 API key、列出（脱敏）、查统计，无需 Web UI" width="680">
</p>

极简 LLM API Key 分发与计费工具，专为 **AI 助手（Claude Code 等）管理**设计。无需 MySQL / Redis，单二进制部署，REST API 优先，20MB 内存。

> 厌倦了 new-api / one-api 繁重的 Web UI 运维？KeyGate 让 AI 通过 curl 管理一切。

- **单二进制 + SQLite**，无需 MySQL / Redis
- **~20MB 内存**，轻松跑在 2GB 小机器上
- **REST API 优先**，Claude Code / AI 可直接通过 curl 管理一切
- 支持 DeepSeek、Qwen，易于扩展更多模型

```
客户         →  登录页 / 充值码充值 / 查余额
Claude Code  →  curl /admin/...  创建key / 生成充值码 / 查统计
API调用方    →  POST /v1/chat/completions  （OpenAI 兼容格式）
```

---

## 快速部署

```bash
git clone https://github.com/dongsheng123132/keygate
cd keygate
cp .env.example .env
# 编辑 .env，填入 ADMIN_KEY 和各模型 API Key
docker compose up -d
```

访问 `http://your-server:3001` 即可看到客户登录页。

---

## 环境变量

| 变量 | 必填 | 说明 |
|------|------|------|
| `ADMIN_KEY` | ✅ | 管理员密钥，自定义字符串，仅你知道 |
| `DEEPSEEK_API_KEY` | 按需 | DeepSeek 官方 API Key |
| `QWEN_API_KEY` | 按需 | 通义千问 API Key |
| `DB_PATH` | | SQLite 文件路径，默认 `keygate.db` |
| `ADDR` | | 监听地址，默认 `:3001` |
| `GIN_MODE` | | 设为 `release` 关闭调试日志 |

---

## 支持模型

| 模型 | 提供商 | Input ($/1M) | Output ($/1M) |
|------|--------|-------------|--------------|
| `deepseek-chat` | DeepSeek | $0.27 | $1.10 |
| `deepseek-reasoner` | DeepSeek | $0.55 | $2.19 |
| `qwen-turbo` | 阿里云 | $0.05 | $0.20 |
| `qwen-plus` | 阿里云 | $0.40 | $1.20 |
| `qwen-max` | 阿里云 | $1.60 | $6.40 |
| `qwen-long` | 阿里云 | $0.05 | $0.20 |

---

## AI 管理速查（Claude Code 专用）

设置一次，终身使用：

```bash
export KG_URL=https://your-domain.com
export KG_ADMIN=your-secret-admin-key
```

### 创建用户 Key

```bash
curl -s -X POST $KG_URL/admin/keys \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"name":"张三","balance":10.0,"rpm":60}'
```

返回示例：
```json
{"ID":1,"Key":"kg-xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx","Name":"张三","Balance":10,"Used":0,"RPM":60,"Enabled":true}
```

### 列出所有 Key

```bash
curl -s $KG_URL/admin/keys \
  -H "Authorization: Bearer $KG_ADMIN" | jq .
```

### 充值 / 修改余额

```bash
# 将 id=1 的 key 余额改为 20
curl -s -X PUT $KG_URL/admin/keys/1 \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"name":"张三","balance":20.0,"rpm":60,"enabled":true}'
```

### 禁用 Key

```bash
curl -s -X PUT $KG_URL/admin/keys/1 \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"name":"张三","balance":0,"rpm":0,"enabled":false}'
```

### 删除 Key

```bash
curl -s -X DELETE $KG_URL/admin/keys/1 \
  -H "Authorization: Bearer $KG_ADMIN"
```

### 生成充值码

```bash
# 生成 10 张，每张价值 $5
curl -s -X POST $KG_URL/admin/codes \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"amount":10,"value":5.0}'
```

返回示例：
```json
{"codes":["KG-ABCD1234EFGH5678","KG-..."],"value":5}
```

### 查看充值码列表

```bash
curl -s $KG_URL/admin/codes \
  -H "Authorization: Bearer $KG_ADMIN" | jq .
```

### 查看统计

```bash
curl -s $KG_URL/admin/stats \
  -H "Authorization: Bearer $KG_ADMIN" | jq .
```

返回示例：
```json
{
  "total_keys": 5,
  "total_codes": 20,
  "unused_codes": 14,
  "total_cost_usd": 3.42,
  "total_balance_usd": 46.58,
  "today_requests": 128,
  "today_cost_usd": 0.18
}
```

---

## 客户端使用

客户访问你部署的地址，输入 API Key 登录，可：
- 查看当前余额和累计消耗
- 输入充值码充值
- 复制 API Key 和调用示例

**API 调用（OpenAI 兼容格式）：**

```bash
curl https://your-domain.com/v1/chat/completions \
  -H "Authorization: Bearer kg-xxxxxxxx" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "deepseek-chat",
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

---

## 项目结构

```
keygate/
├── main.go                      # 路由入口
├── internal/
│   ├── db/db.go                 # SQLite：keys / codes / logs
│   ├── handler/handler.go       # 所有 HTTP handler
│   ├── middleware/auth.go       # Key 认证 / Admin 认证
│   └── proxy/proxy.go          # 转发上游，计算费用
├── web/
│   ├── index.html               # 客户登录页
│   ├── dashboard.html           # 余额 / 用量 / Key 展示
│   └── recharge.html            # 充值码输入
├── Dockerfile
├── docker-compose.yml
└── .env.example
```

---

## License

MIT

---

<a name="english"></a>

# KeyGate — LLM API Distribution & Billing Gateway

[中文](#keygate--llm-api-分发--计费网关) | **English**

[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.21+-blue.svg)](https://golang.org)
[![SQLite](https://img.shields.io/badge/DB-SQLite-lightgrey.svg)](https://sqlite.org)
[![Platform](https://img.shields.io/badge/platform-linux%20%7C%20docker-informational.svg)](#)

A minimal LLM API key distribution and billing tool designed to be managed by **AI agents (Claude Code, etc.)**. No MySQL or Redis, single binary, REST API first, 20MB memory.

> Tired of heavy web-UI ops in new-api / one-api? KeyGate lets your AI manage everything via curl.

- **Single binary + SQLite** — no MySQL or Redis required
- **~20MB memory** — runs comfortably on a 2GB VPS
- **REST API first** — Claude Code or any AI agent can manage everything via curl
- Supports DeepSeek and Qwen out of the box, easy to extend

```
Customers    →  Login / redeem top-up codes / check balance
Claude Code  →  curl /admin/...  create keys / generate codes / view stats
API callers  →  POST /v1/chat/completions  (OpenAI-compatible)
```

---

## Quick Start

```bash
git clone https://github.com/dongsheng123132/keygate
cd keygate
cp .env.example .env
# Edit .env: set ADMIN_KEY and provider API keys
docker compose up -d
```

Visit `http://your-server:3001` to see the customer login page.

---

## Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `ADMIN_KEY` | ✅ | Admin secret key — only you should know this |
| `DEEPSEEK_API_KEY` | as needed | DeepSeek official API key |
| `QWEN_API_KEY` | as needed | Alibaba Qwen API key |
| `DB_PATH` | | SQLite file path, default `keygate.db` |
| `ADDR` | | Listen address, default `:3001` |
| `GIN_MODE` | | Set to `release` to suppress debug logs |

---

## Supported Models

| Model | Provider | Input ($/1M) | Output ($/1M) |
|-------|----------|-------------|--------------|
| `deepseek-chat` | DeepSeek | $0.27 | $1.10 |
| `deepseek-reasoner` | DeepSeek | $0.55 | $2.19 |
| `qwen-turbo` | Alibaba | $0.05 | $0.20 |
| `qwen-plus` | Alibaba | $0.40 | $1.20 |
| `qwen-max` | Alibaba | $1.60 | $6.40 |
| `qwen-long` | Alibaba | $0.05 | $0.20 |

---

## AI Management Cheatsheet

Set once, use everywhere:

```bash
export KG_URL=https://your-domain.com
export KG_ADMIN=your-secret-admin-key
```

### Create a user key

```bash
curl -s -X POST $KG_URL/admin/keys \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","balance":10.0,"rpm":60}'
```

### List all keys

```bash
curl -s $KG_URL/admin/keys \
  -H "Authorization: Bearer $KG_ADMIN" | jq .
```

### Update balance / disable key

```bash
curl -s -X PUT $KG_URL/admin/keys/1 \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"name":"Alice","balance":20.0,"rpm":60,"enabled":true}'
```

### Delete key

```bash
curl -s -X DELETE $KG_URL/admin/keys/1 \
  -H "Authorization: Bearer $KG_ADMIN"
```

### Generate top-up codes (10 codes × $5 each)

```bash
curl -s -X POST $KG_URL/admin/codes \
  -H "Authorization: Bearer $KG_ADMIN" \
  -H "Content-Type: application/json" \
  -d '{"amount":10,"value":5.0}'
```

### View stats

```bash
curl -s $KG_URL/admin/stats \
  -H "Authorization: Bearer $KG_ADMIN" | jq .
```

---

## Customer Flow

Customers visit your deployment URL, log in with their API key, and can:
- View remaining balance and total usage
- Redeem top-up codes
- Copy their API key and usage examples

**API call (OpenAI-compatible format):**

```bash
curl https://your-domain.com/v1/chat/completions \
  -H "Authorization: Bearer kg-xxxxxxxx" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "deepseek-chat",
    "messages": [{"role": "user", "content": "Hello"}]
  }'
```

---

## License

MIT
