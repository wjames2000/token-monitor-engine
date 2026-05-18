# OpenCode Token 监控插件 接口设计说明书

| 文档版本 | 1.0                      |
| :------- | :----------------------- |
| 日期     | 2026-05-18               |
| 作者     | 杭州海普戴斯科技有限公司 |
| 状态     | 详细设计                 |

---

## 修订记录

| 版本 | 日期       | 修订内容         | 修订人 |
| :--- | :--------- | :--------------- | :----- |
| 1.0  | 2026-05-18 | 初始版本，首次发布 | ——     |

---

## 1. 引言

### 1.1 编写目的

本文档基于《OpenCode Token 监控插件 详细需求规格说明书 V2.0》和《OpenCode Token 监控插件（TS + Go 混合架构）概要设计说明书 V1.0》，详细定义插件的**全部接口**。涵盖 TS 适配层与 Go 引擎之间的通信协议、各子命令的输入/输出规范、插件暴露给 OpenCode 的钩子接口、用户命令接口、通知接口以及配置接口，为开发团队提供完整的接口实现与联调依据。

### 1.2 适用范围

本文档适用于以下开发与联调场景：

- **Go 引擎开发者**：实现 `cmd/record`、`cmd/query`、`cmd/prune`、`cmd/price-update` 子命令的 stdin/stdout 接口
- **TS 适配层开发者**：实现 `engine.ts` 对 Go 引擎的调用封装，以及 `index.ts` 中事件/命令钩子的注册
- **联调与 QA**：验证 TS 与 Go 之间的数据格式、错误码、边界条件的正确性

### 1.3 术语与缩略语

| 术语 | 说明 |
|------|------|
| OC | OpenCode 客户端 |
| TS 适配层 | 在 OpenCode 进程内运行的 TypeScript 插件代码 (`index.ts`等) |
| Go 引擎 | 编译为独立可执行文件 `token-monitor-engine` |
| stdin/stdout | 标准输入/输出，TS 通过 `ctx.$` 启动 Go 子进程并管道通信 |
| Hook | OpenCode Plugin SDK 提供的生命周期回调 |
| PluginInput | 插件工厂函数的入参，包含 `ctx` 和 `hooks` 注册能力 |
| `ctx.$` | OpenCode 提供的 Bun Shell 方法，用于执行 Shell 命令 |

---

## 2. 接口全景

### 2.1 接口架构图

```
┌─────────────────────────────────────────────────────────────────────┐
│                        OpenCode 主进程                               │
│                                                                     │
│  ┌───────────────────────────────────────────────────────────────┐  │
│  │                    TS 适配层 (index.ts)                       │  │
│  │                                                               │  │
│  │  ┌────────────┐  ┌───────────┐  ┌──────────┐  ┌───────────┐  │  │
│  │  │ 事件钩子   │  │ 命令钩子  │  │ 通知器   │  │ 配置模块  │  │  │
│  │  │ event()    │  │ command() │  │ notifier │  │ config.ts │  │  │
│  │  └─────┬──────┘  └─────┬─────┘  └──────────┘  └───────────┘  │  │
│  │        │               │                                       │  │
│  │        └───────┬───────┘                                       │  │
│  │                │                                               │  │
│  │        ┌───────▼───────┐                                       │  │
│  │        │  engine.ts    │  ←── 接口 A: TS → Go 调用封装         │  │
│  │        └───────┬───────┘                                       │  │
│  └────────────────┼───────────────────────────────────────────────┘  │
│                   │  stdin/stdout JSON                              │
│  ┌────────────────▼───────────────────────────────────────────────┐  │
│  │                   Go 引擎 (token-monitor-engine)               │  │
│  │                                                               │  │
│  │  ┌────────────┐ ┌───────────┐ ┌───────────┐ ┌──────────────┐  │  │
│  │  │ cmd/record │ │ cmd/query │ │ cmd/prune │ │ price-update │  │  │
│  │  └──────┬─────┘ └─────┬─────┘ └─────┬─────┘ └──────┬───────┘  │  │
│  │         │             │             │              │           │  │
│  │         └──────┬──────┴──────┬──────┴──────────────┘           │  │
│  │                │             │                                  │  │
│  │          ┌─────▼─────┐ ┌────▼─────┐                            │  │
│  │          │   db/     │ │ pricing/ │                            │  │
│  │          └───────────┘ └──────────┘                            │  │
│  └────────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  接口 B: Plugin SDK 钩子        接口 C: 用户命令 /token-stats       │
│  接口 D: 终端/桌面通知          接口 E: JSON 配置文件               │
└─────────────────────────────────────────────────────────────────────┘
```

### 2.2 接口分类总览

| 编号 | 接口名称 | 角色 A | 角色 B | 通信方式 | 详细章节 |
|------|---------|--------|--------|---------|---------|
| **A** | TS ↔ Go 引擎协议 | TS 适配层 | Go 引擎 | stdin/stdout JSON | 第 3 节 |
| **B** | Plugin SDK 钩子 | OpenCode | TS 适配层 | SDK 回调接口 | 第 4 节 |
| **C** | 用户命令接口 | 用户 | TS 适配层 | OpenCode command hook | 第 5 节 |
| **D** | 通知接口 | TS 适配层 | 用户终端 | stdout/stderr 输出 | 第 6 节 |
| **E** | 配置接口 | 用户 | TS 适配层 + Go 引擎 | opencode.json | 第 7 节 |
| **F** | 远程价格更新接口 | Go 引擎 | HTTP 远端 | HTTPS GET | 第 8 节 |

---

## 3. TS ↔ Go 引擎通信协议（接口 A）

### 3.1 通信方式

- **传输层**：JSON over stdin/stdout
- **启动方式**：TS 通过 `ctx.$` 每次调用启动独立 Go 进程
- **输入**：Go 进程从 **stdin** 读取一行 JSON（以 `\n` 结尾）
- **输出**：Go 进程将结果以一行 JSON 写入 **stdout**，错误信息写入 **stderr**
- **退出码**：0 成功，非 0 致命错误
- **协议版本**：输入/输出 JSON 中可选 `protocol_version` 字段（当前版本为 1），便于未来扩展

### 3.2 协议格式约定

```
TS 调用:  ctx.$`token-monitor-engine record`
                     │
                     ▼
            stdin[1 行 JSON] ────→ Go 引擎
                                    │
            stdout[1 行 JSON] ←──── Go 引擎
            stderr[错误信息]  ←──── Go 引擎 (仅异常时)
```

**通用错误输出格式**（所有子命令共用）：

```json
{
  "status": "error",
  "error": "failed to insert record: database is locked"
}
```

**通用成功输出格式**（各子命令自定义）：

```json
{
  "status": "ok"
  // 子命令特定的业务字段
}
```

### 3.3 record 子命令

**用途**：接收一条 Token 使用记录，写入 SQLite，计算成本，返回预算状态。

**命令行签名**：

```bash
token-monitor-engine record
```

（参数通过 stdin JSON 传递，非命令行参数）

**输入格式**（stdin JSON）：

```json
{
  "protocol_version": 1,
  "session_id": "sess_abc123",
  "model": "gpt-4o",
  "input_tokens": 1200,
  "output_tokens": 800,
  "output_tokens_cached": 200,
  "project_dir": "/home/user/project",
  "timestamp": "2026-05-17T08:30:00.000Z",
  "pricing": {
    "gpt-4o": {
      "input": 4.0,
      "output": 12.0,
      "output_cached": 6.0
    }
  }
}
```

**输入字段说明**：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `protocol_version` | integer | 否 | 协议版本号，当前为 1 |
| `session_id` | string | 是 | 会话 ID，来自 `event.payload.id` |
| `model` | string | 是 | 模型名称，缺失时填 `"unknown"` |
| `input_tokens` | integer | 是 | 输入 Token 数 |
| `output_tokens` | integer | 是 | 输出 Token 总数（含缓存命中部分） |
| `output_tokens_cached` | integer | 否 | 命中缓存的输出 Token 数，默认为 0 |
| `project_dir` | string | 否 | 工作目录路径，通过 `ctx.directory` 获取 |
| `timestamp` | string | 是 | UTC ISO 8601 时间戳 |
| `pricing` | object | 否 | 用户自定义价格覆盖，每项格式为 `{input, output, output_cached?}` |

**成功输出**（stdout JSON）：

```json
{
  "status": "ok",
  "record_id": 42,
  "cost": 0.0148,
  "budget": {
    "daily_cost": 0.85,
    "daily_limit": 1.00,
    "daily_warning": false,
    "daily_exceeded": false,
    "monthly_cost": 12.30,
    "monthly_limit": 20.00,
    "monthly_warning": false,
    "monthly_exceeded": false
  }
}
```

**成功输出字段说明**：

| 字段 | 类型 | 说明 |
|------|------|------|
| `status` | string | 固定为 `"ok"` |
| `record_id` | integer | 新插入记录的自增 ID |
| `cost` | number | 本次会话的计算成本（美元）= 输入成本 + 输出未命中缓存成本 + 输出命中缓存成本；未定价模型为 0.0 |
| `budget.daily_cost` | number | 当日累计成本 |
| `budget.daily_limit` | number | 日预算限额 |
| `budget.daily_warning` | boolean | 当日成本是否达到限额的 80% |
| `budget.daily_exceeded` | boolean | 当日成本是否超过限额 |
| `budget.monthly_cost` | number | 当月累计成本 |
| `budget.monthly_limit` | number | 月预算限额 |
| `budget.monthly_warning` | boolean | 当月成本是否达到限额的 80% |
| `budget.monthly_exceeded` | boolean | 当月成本是否超过限额 |

**错误输出**（stdout JSON 或非 0 退出码）：

```json
{
  "status": "error",
  "error": "failed to insert record: database is locked"
}
```

**输入校验规则**：

```
1. session_id 为空 → 返回 error: "session_id is required"
2. model 为空 → 返回 error: "model is required"
3. input_tokens / output_tokens 为负数 → 返回 error: "token count must be non-negative"
4. output_tokens_cached > output_tokens → 返回 error: "cached output tokens must not exceed total output tokens"
5. timestamp 格式无效 → 返回 error: "invalid timestamp format"
6. pricing 字段含非法 value → 记录警告日志，忽略该条覆盖
```

**成本计算规则**（当 `output_tokens_cached` 存在时）：

```
output_uncached = output_tokens - output_tokens_cached
output_cost = output_uncached / 1000 × price.output
            + output_tokens_cached / 1000 × price.output_cached

// output_cached 价格若未设置，则等同 output 价格
if price.output_cached == 0: output_cached_price = price.output
else: output_cached_price = price.output_cached
```

### 3.4 query 子命令

**用途**：执行统计查询，支持多种查询模式和输出格式。

**命令行签名**：

```bash
token-monitor-engine query [flags]
```

**参数通过命令行标志传递**（非 stdin JSON）：

| 标志 | 类型 | 说明 | 示例 |
|------|------|------|------|
| `--today` | boolean | 当日统计 | `query --today` |
| `--week` | boolean | 近 7 天每日趋势 | `query --week` |
| `--month` | boolean | 当月统计 | `query --month` |
| `--model` | string | 按模型名筛选 | `query --model gpt-4o` |
| `--all` | boolean | 历史总计 | `query --all` |
| `--budget` | boolean | 显示预算状态 | `query --budget` |
| `--export` | string | 导出为 CSV，接文件路径或 `auto` | `query --export auto` |
| `--format` | string | 输出格式：`text`(默认) / `json` | `query --today --format json` |
| `--help` | boolean | 显示帮助信息 | `query --help` |

**标志互斥规则**：

```
query ──┬── 统计类: --today / --week / --month / --all (四选一，可组合 --model)
        ├── 预算类: --budget (独立，不与统计类组合)
        ├── 导出类: --export (可与统计类组合，默认 --all 范围)
        └── 格式类: --format text|json (与统计/预算类组合)
```

**文本输出格式**（`--format text`，默认）：

```text
# query --today
Today (2026-05-17)
Model: gpt-4o
Input Tokens: 12,345
Output Tokens: 5,678
Cost: $0.2345

# query --week
Token Usage Last 7 Days
Mon ████████▌ 8,500
Tue ██████████████ 14,200
Wed ██████▌ 6,800
Thu ██████████ 10,100
Fri ████████▌ 8,900
Sat ██▌ 2,300
Sun █▌ 1,200

# query --all
All time: 1,234,567 tokens | $12.34

# query --budget
Daily: $0.85 / $1.00 (85%) ⚠️
Monthly: $12.30 / $20.00 (62%)

# query --export auto
Exported to /home/user/token_usage_2026-05-17_083000.csv
```

**JSON 输出格式**（`--format json`）：

```json
// query --today --format json
{
  "status": "ok",
  "query": "today",
  "date": "2026-05-17",
  "model": null,
  "records": [
    {
      "date": "2026-05-17",
      "model": "gpt-4o",
      "input_tokens": 12345,
      "output_tokens": 5678,
      "cost": 0.2345
    }
  ],
  "total_cost": 0.2345
}
```

```json
// query --budget --format json
{
  "status": "ok",
  "query": "budget",
  "daily": {
    "cost": 0.85,
    "limit": 1.00,
    "ratio": 0.85,
    "warning": true,
    "exceeded": false
  },
  "monthly": {
    "cost": 12.30,
    "limit": 20.00,
    "ratio": 0.615,
    "warning": false,
    "exceeded": false
  }
}
```

### 3.5 prune 子命令

**用途**：删除超过指定天数的旧记录。

**命令行签名**：

```bash
token-monitor-engine prune <days>
```

**参数**：

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `days` | integer | 是 | 保留最近 N 天的数据，删除更早的记录 |

**示例**：

```bash
token-monitor-engine prune 90
```

**输出格式**（stdout 文本）：

```
Pruned 150 records older than 90 days.
```

若没有删除任何记录：

```
No records older than 90 days found.
```

**错误输出**：

```
Error: invalid days value: must be a positive integer
```

### 3.6 price-update 子命令

**用途**：从远程 URL 拉取最新价格表，合并到本地配置。

**命令行签名**：

```bash
token-monitor-engine price-update [url]
```

**参数**：

| 参数 | 类型 | 必填 | 默认值 | 说明 |
|------|------|------|--------|------|
| `url` | string | 否 | 社区维护的默认价格 JSON URL | 远程价格数据源 |

**执行流程**：

```
1. GET <url> (HTTPS 要求，非 HTTPS 打印警告)
2. 解析远程 JSON (格式同 pricing.json)
3. 合并规则:
   a. 远程价格覆盖内置价格
   b. 用户自定义价格 (pricing.json) 不被远程覆盖
   c. 合并结果写回 pricing.json
4. 输出统计信息
```

**输出格式**：

```
Updated 3 prices, 1 user override preserved.
```

详细 JSON 输出（通过 `--format json` 可获取）：

```json
{
  "status": "ok",
  "updated_count": 3,
  "preserved_overrides": 1,
  "source_url": "https://example.com/prices.json"
}
```

---

## 4. Plugin SDK 钩子接口（接口 B）

### 4.1 插件入口

TS 适配层通过 `index.ts` 导出工厂函数，类型签名如下：

```typescript
// 插件入口函数
export function tokenMonitor(input: PluginInput): Hooks;
```

**参数**：

| 参数 | 类型 | 说明 |
|------|------|------|
| `input` | `PluginInput` | OpenCode 插件框架传入，包含 `ctx` 等上下文 |
| `input.ctx` | `PluginContext` | OpenCode 运行时上下文，提供 `$`、`directory` 等能力 |
| `input.ctx.$` | `ShellFunction` | Bun Shell 函数，用于执行 Shell 命令 |
| `input.ctx.directory` | `string` | 当前工作目录 |
| `input.opencodeConfig` | `object` | `opencode.json` 完整内容 |

**返回值**：

```typescript
interface Hooks {
  event?: (event: PluginEvent) => Promise<void>;
  command?: (command: CommandPayload) => Promise<string | void>;
}
```

### 4.2 事件钩子 (event)

**注册时机**：插件工厂函数返回的 `Hooks` 对象中包含 `event` 方法即可注册。

**接口签名**：

```typescript
event: async (event: PluginEvent) => void;
```

**事件类型定义**：

```typescript
type PluginEvent =
  | { type: "session.created"; payload: SessionCreatedPayload }
  | { type: "session.idle"; payload: SessionIdlePayload };
```

**`session.created` 事件**：

```typescript
interface SessionCreatedPayload {
  id: string;
  // 其他可选字段由 OC 运行时定义
}
```

TS 层在该事件中执行：无强制逻辑（预留用于未来启动相关初始化）。

**`session.idle` 事件**（核心）：

```typescript
interface SessionIdlePayload {
  id: string;
  summary?: {
    model?: string;
    usage?: {
      input_tokens?: number;
      output_tokens?: number;
    };
  };
  tokenUsage?: {
    input: number;
    output: number;
  };
}
```

**处理逻辑伪代码**：

```
on session.idle(event):
    payload = event.payload
    // 字段校验
    if payload.summary == null or payload.summary.usage == null:
        logWarning("Missing summary or usage data")
        return

    // 提取字段
    session_id = payload.id
    model = payload.summary.model ?? "unknown"
    input_tokens = payload.summary.usage.input_tokens ?? 0
    output_tokens = payload.summary.usage.output_tokens ?? 0
    timestamp = new Date().toISOString()

    // 调用 Go 引擎
    result = engine.record({
        session_id, model, input_tokens, output_tokens,
        project_dir: ctx.directory,
        timestamp
    })

    // 驱动通知
    if result.status == "ok":
        notifier.info(model, input_tokens, output_tokens, result.cost)
        if result.budget.daily_warning or result.budget.monthly_warning:
            notifier.warning(result.budget)
        if result.budget.daily_exceeded or result.budget.monthly_exceeded:
            notifier.exceeded(result.budget)
    else:
        notifier.error(result.error)
```

### 4.3 命令钩子 (command)

**注册时机**：插件工厂函数返回的 `Hooks` 对象中包含 `command` 方法即可注册。

**接口签名**：

```typescript
command: async (payload: CommandPayload) => string | void;
```

**命令载荷**：

```typescript
interface CommandPayload {
  command: string;         // 完整命令文本，如 "/token-stats --today"
  args: string[];          // 解析后的参数列表
  // 可选字段
  ctx?: PluginContext;
}
```

**命令路由逻辑**：

```
on command(payload):
    if not payload.command.startsWith("/token-stats"):
        return  // 不处理，继续传递给其他插件

    // 剥离前缀 "/token-stats"，得到 "query --today ..."
    args = payload.command.replace("/token-stats", "").trim()

    // 解析子命令
    switch true:
        case args matches "--today" | "-t":
            return engine.query("--today")
        case args matches "--week" | "-w":
            return engine.query("--week")
        case args matches "--model <name>" | "-m <name>":
            return engine.query("--model", name)
        case args matches "--all" | "-a":
            return engine.query("--all")
        case args matches "--export" | "-e":
            return engine.query("--export", filename)
        case args matches "--budget" | "-b":
            return engine.query("--budget")
        case args matches "--prune-older <days>":
            return confirmThen(engine.prune(days))
        case args matches "--update-prices [url]":
            return engine.priceUpdate(url)
        case args matches "--help" | "-h" | "":
            return showHelp()
        default:
            return "Unknown option. Use /token-stats --help for usage."
```

---

## 5. 用户命令接口（接口 C）

### 5.1 命令入口

```
/token-stats [选项]
```

### 5.2 选项定义

| 选项 | 缩写 | 长格式示例 | 说明 |
|------|------|-----------|------|
| `--today` | `-t` | `/token-stats --today` | 当日总输入/输出 Token，总费用 |
| `--week` | `-w` | `/token-stats --week` | 近 7 天每日趋势（ASCII 柱状图） |
| `--month` | 无 | `/token-stats --month` | 当月统计 |
| `--model <name>` | `-m` | `/token-stats --model gpt-4o` | 筛选指定模型（可与其他选项组合） |
| `--all` | `-a` | `/token-stats --all` | 历史总计 |
| `--export csv [file]` | `-e` | `/token-stats --export csv ./output.csv` | 导出为 CSV，默认文件名 `token_usage_<timestamp>.csv` |
| `--prune-older <days>` | 无 | `/token-stats --prune-older 90` | 删除 N 天前的旧数据（需用户确认） |
| `--budget` | `-b` | `/token-stats --budget` | 显示当前预算状态 |
| `--update-prices [url]` | 无 | `/token-stats --update-prices` | 从远程更新价格表 |
| `--help` | `-h` | `/token-stats --help` | 显示帮助信息 |

### 5.3 选项组合规则

```
组合语法: /token-stats [scope] [modifier] [output]

scope (四选一或无):
  --today | -t       当日
  --week | -w        近 7 天
  --month            当月
  --all | -a         全部历史
  (无)               默认同 --all

modifier (可选):
  --model <name> | -m <name>    按模型筛选

output (可选):
  --export csv [file] | -e [file]

独立命令:
  --budget | -b
  --prune-older <days>
  --update-prices [url]
  --help | -h
```

**有效组合示例**：

| 命令 | 含义 |
|------|------|
| `/token-stats --today` | 当日统计 |
| `/token-stats --week --model gpt-4o` | 近 7 天 gpt-4o 的使用趋势 |
| `/token-stats --all --export csv` | 导出全部数据为 CSV |
| `/token-stats --today --export csv ./daily.csv` | 导出当日数据到指定文件 |
| `/token-stats --budget` | 查看预算状态 |

### 5.4 帮助信息

```
/token-stats --help 输出：
━━━ Token Monitor ━━━
Usage: /token-stats [options]

Statistics:
  -t, --today              Today's usage summary
  -w, --week               Last 7 days trend
      --month              This month summary
  -a, --all                All-time total
  -m, --model <name>       Filter by model name

Actions:
  -b, --budget             Show budget status
  -e, --export csv [file]  Export to CSV
      --prune-older <days> Delete records older than N days
      --update-prices [url]Update price table from remote

Other:
  -h, --help               Show this help message
```

### 5.5 用户确认流程（`--prune-older`）

```
用户输入: /token-stats --prune-older 90
        │
        ▼
TS 解析命令，不立即执行
        │
        ▼
TS 输出确认提示:
  "This will delete all records older than 90 days.
   Type 'yes' to confirm: "
        │
        ▼
用户输入 "yes"
        │
        ▼
TS 调用 Go engine prune 90
        │
        ▼
输出: "Pruned 150 records older than 90 days."
```

---

## 6. 通知接口（接口 D）

### 6.1 通知级别

| 级别 | 前缀 | 触发条件 | 输出目标 |
|------|------|---------|---------|
| INFO | `🔹` | 每次 `session.idle` 正常记录 | stdout |
| WARNING | `⚠️` | 日/月成本达到限额的 80% | stdout |
| EXCEEDED | `❌` | 日/月成本超过限额 100% | stdout |
| ERROR | `❌` | 数据库写入失败等内部错误 | stderr |

### 6.2 通知格式

**INFO 通知**：

```
🔹 [TokenMonitor] Model: gpt-4o | Input: 1,234 tokens | Output: 567 tokens | Cost: $0.014691
```

**WARNING 通知**：

```
⚠️ [TokenMonitor] Daily budget at 85% ($0.85/$1.00)
⚠️ [TokenMonitor] Monthly budget at 80% ($16.00/$20.00)
```

**EXCEEDED 通知**：

```
❌ [TokenMonitor] Daily budget exceeded! ($1.20/$1.00)
```

**ERROR 通知**（stderr）：

```
❌ [TokenMonitor] Failed to record token usage: database is locked
```

**复合信息 —INFO + WARNING 同时输出**：

```
🔹 [TokenMonitor] Model: gpt-4o | Input: 1,234 tokens | Output: 567 tokens | Cost: $0.014691
⚠️ [TokenMonitor] Daily budget at 85% ($0.85/$1.00)
```

### 6.3 桌面通知接口（可选）

根据操作系统调用平台原生通知：

```typescript
interface DesktopNotifier {
  notify(title: string, message: string): Promise<void>;
}
```

**平台实现**：

```typescript
async function notifyDesktop(message: string): Promise<void> {
  try {
    if (process.platform === "darwin") {
      // macOS
      await ctx.$`osascript -e 'display notification "${message}" with title "OpenCode Token Monitor"'`.quiet();
    } else if (process.platform === "linux") {
      // Linux (需安装 libnotify)
      await ctx.$`notify-send "OpenCode Token Monitor" "${message}"`.quiet();
    }
    // Windows: 当前版本不支持桌面通知
  } catch {
    // 静默退化到终端通知
  }
}
```

### 6.4 通知频率控制

| 场景 | 规则 |
|------|------|
| 常规 INFO | 每次 `session.idle` 均输出 |
| WARNING | 每次 `session.idle` 成本达到阈值时输出 |
| EXCEEDED | 每次 `session.idle` 成本超过限额时输出 |
| ERROR | 每次出错时输出（不重复抑制） |
| 桌面通知 | 仅 WARNING 和 EXCEEDED 级别触发，默认关闭 |

---

## 7. 配置接口（接口 E）

### 7.1 配置文件位置

`opencode.json` 中的 `pluginsConfig.tokenMonitor` 节点。

### 7.2 配置结构

```typescript
interface TokenMonitorConfig {
  // 通知控制
  notifications?: {
    enabled?: boolean;        // 默认 true
    desktop?: boolean;        // 桌面通知，默认 false
    level?: "info" | "warning" | "error";  // 最低通知级别，默认 "info"
  };

  // 预算限制
  budget?: {
    daily_limit?: number;     // 美元，默认 1.00
    monthly_limit?: number;   // 美元，默认 20.00
  };

  // 自定义价格
  pricing?: {
    [modelName: string]: {
      input: number;          // 每 1K input tokens 价格（美元）
      output: number;         // 每 1K output tokens 价格（美元）— 未命中缓存
      output_cached?: number; // 每 1K cached output tokens 价格（美元），可选
    } | null;                 // null 表示移除该模型定价
  };

  // 数据管理
  data?: {
    prune_days?: number;      // 默认保留天数，默认 90
    db_path?: string;         // 自定义数据库路径，默认使用标准路径
  };

  // 远程更新
  updates?: {
    price_url?: string;       // 默认价格更新 URL
  };
}
```

### 7.3 配置合并逻辑

```
启动时
  │
  ├─ 1. 读取 opencode.json
  │     └─ pluginsConfig.tokenMonitor
  │
  ├─ 2. 与内置默认配置合并
  │     └─ 用户未定义的字段使用默认值
  │
  ├─ 3. 配置生效
  │     ├─ 通知设置 → notifier.ts
  │     ├─ 预算限制 → engine.ts (传给 Go 引擎)
  │     ├─ 自定义价格 → engine.ts (通过 record 的 pricing 字段传入)
  │     └─ 数据管理 → engine.ts (传给 prune/query 命令)
  │
  └─ 4. 配置校验
        ├─ daily_limit / monthly_limit 必须 > 0
        ├─ prune_days 必须 > 0
        └─ 无效配置 → 打印警告，使用默认值
```

### 7.4 默认配置

```json
{
  "pluginsConfig": {
    "tokenMonitor": {
      "notifications": {
        "enabled": true,
        "desktop": false,
        "level": "info"
      },
      "budget": {
        "daily_limit": 1.00,
        "monthly_limit": 20.00
      },
      "pricing": {},
      "data": {
        "prune_days": 90
      },
      "updates": {
        "price_url": "https://raw.githubusercontent.com/community/token-monitor-prices/main/prices.json"
      }
    }
  }
}
```

### 7.5 完整配置示例

```json
{
  "pluginsConfig": {
    "tokenMonitor": {
      "notifications": {
        "enabled": true,
        "desktop": true,
        "level": "warning"
      },
      "budget": {
        "daily_limit": 5.00,
        "monthly_limit": 100.00
      },
      "pricing": {
        "gpt-4o": {
          "input": 4.0,
          "output": 12.0
        },
        "my-private-model": {
          "input": 0.5,
          "output": 1.0
        },
        "gpt-4o-mini": null
      },
      "data": {
        "prune_days": 30
      },
      "updates": {
        "price_url": "https://my-company.com/prices.json"
      }
    }
  }
}
```

---

## 8. 远程价格更新接口（接口 F）

### 8.1 请求

Go 引擎向指定 URL 发起 HTTPS GET 请求。

**默认 URL**（社区维护）：

```
https://raw.githubusercontent.com/community/token-monitor-prices/main/prices.json
```

### 8.2 响应格式

```json
{
  "version": 1,
  "updated_at": "2026-05-17T12:00:00.000Z",
  "prices": {
    "gpt-4o": {
      "input": 5.0,
      "output": 15.0
    },
    "gpt-4o-mini": {
      "input": 0.15,
      "output": 0.6
    },
    "new-model-xyz": {
      "input": 2.0,
      "output": 8.0,
      "output_cached": 4.0
    }
  }
}
```

### 8.3 合并规则

```
远程价格 JSON
    │
    ▼
遍历 remote.prices 的每个条目:
    │
    ├─ 模型在 pricing.json (用户自定义) 中存在?
    │   ├─ 是 → 跳过 (用户自定义优先)
    │   └─ 否 → 继续
    │
    ├─ 模型在内置价格表中存在?
    │   ├─ 是 → 更新为远程价格
    │   └─ 否 → 新增该模型
    │
    ▼
将合并结果写回 pricing.json
```

### 8.4 安全约束

| 约束 | 说明 |
|------|------|
| 传输协议 | 默认要求 HTTPS；HTTP 链接打印警告但仍执行 |
| 触发方式 | 仅手动触发，不自动拉取 |
| 超时 | HTTP 请求超时 10 秒 |
| 内容校验 | 解析失败视为无效响应，不修改本地配置 |

---

## 9. CSV 导出接口

### 9.1 导出格式

CSV 文件使用 UTF-8 编码，包含 BOM 头（兼容 Excel 中文显示），逗号分隔。

```
session_id,model_name,input_tokens,output_tokens,output_tokens_cached,cost,project_dir,timestamp
sess_abc123,gpt-4o,1200,800,200,0.0171,/home/user/project,2026-05-17T08:30:00.000Z
sess_def456,deepseek-chat,3000,1500,0,0.00126,/home/user/project,2026-05-17T09:15:00.000Z
sess_ghi789,unknown,500,200,0,0.0,,2026-05-18T10:00:00.000Z
```

### 9.2 列定义

| 列名 | 类型 | 说明 |
|------|------|------|
| `session_id` | string | 会话 ID |
| `model_name` | string | 模型名称 |
| `input_tokens` | integer | 输入 Token 数 |
| `output_tokens` | integer | 输出 Token 总数（含缓存命中部分） |
| `output_tokens_cached` | integer | 命中缓存的输出 Token 数 |
| `cost` | number | 费用（美元），保留 6 位小数 |
| `project_dir` | string | 工作目录路径（可为空） |
| `timestamp` | string | UTC ISO 8601 时间戳 |

### 9.3 默认文件名规则

```
token_usage_<YYYY-MM-DD>_<HHmmss>.csv
```

示例：`token_usage_2026-05-17_083000.csv`

---

## 10. 版本兼容性接口

### 10.1 协议版本协商

Go 引擎支持 `--version` 命令输出版本信息：

```bash
token-monitor-engine --version
```

输出格式：

```
token-monitor-engine v1.0.0 (protocol v1)
```

### 10.2 协议演进策略

| 变更类型 | 兼容性 | 策略 |
|---------|--------|------|
| 新增字段 | 向后兼容 | 旧版本忽略未知字段 |
| 新增子命令 | 向后兼容 | 旧版本返回 "unknown command" |
| 现有字段含义变更 | **不兼容** | 递增 `protocol_version` |
| 删除字段 | **不兼容** | 递增 `protocol_version` |

---

## 11. 接口调用时序图

### 11.1 事件处理时序

```
OpenCode              TS 适配层                Go 引擎
   │                      │                      │
   │ session.idle         │                      │
   │─────────────────────>│                      │
   │                      │                      │
   │                      │── stdin JSON ───────>│
   │                      │  {session_id,        │
   │                      │   model, tokens,     │
   │                      │   timestamp, pricing} │
   │                      │                      │
   │                      │                      │── 价格匹配
   │                      │                      │── 成本计算
   │                      │                      │── 写入 DB
   │                      │                      │── 预算查询
   │                      │                      │
   │                      │<── stdout JSON ──────│
   │                      │  {status, cost,      │
   │                      │   budget}            │
   │                      │                      │
   │                      │── 解析结果            │
   │                      │── 构造通知            │
   │  INFO/WARNING/ERROR  │                      │
   │<─────────────────────│                      │
   │                      │                      │
```

### 11.2 命令查询时序

```
用户终端              TS 适配层                Go 引擎
   │                      │                      │
   │ /token-stats --today │                      │
   │─────────────────────>│                      │
   │                      │                      │
   │                      │ query --today        │
   │                      │─────────────────────>│
   │                      │                      │── SQL 聚合查询
   │                      │                      │── 格式化输出
   │                      │                      │
   │                      │<── stdout 文本 ──────│
   │                      │                      │
   │  Today: 12,345...    │                      │
   │<─────────────────────│                      │
   │                      │                      │
```

---

## 附录 A：engine.ts 接口封装参考

```typescript
// engine.ts — TS 层对 Go 引擎的调用封装

interface RecordInput {
  session_id: string;
  model: string;
  input_tokens: number;
  output_tokens: number;
  output_tokens_cached?: number;
  project_dir?: string;
  timestamp: string;
  pricing?: Record<string, { input: number; output: number; output_cached?: number } | null>;
}

interface RecordOutput {
  status: "ok" | "error";
  record_id?: number;
  cost?: number;
  budget?: {
    daily_cost: number;
    daily_limit: number;
    daily_warning: boolean;
    daily_exceeded: boolean;
    monthly_cost: number;
    monthly_limit: number;
    monthly_warning: boolean;
    monthly_exceeded: boolean;
  };
  error?: string;
}

interface QueryOptions {
  today?: boolean;
  week?: boolean;
  month?: boolean;
  all?: boolean;
  budget?: boolean;
  model?: string;
  export?: string;      // "auto" | filepath
  format?: "text" | "json";
}

// 核心方法签名
export async function engineRecord(input: RecordInput): Promise<RecordOutput>;
export async function engineQuery(options: QueryOptions): Promise<string>;
export async function enginePrune(days: number): Promise<string>;
export async function enginePriceUpdate(url?: string): Promise<string>;
```

## 附录 B：错误码汇总

| 场景 | 退出码 | stdout status | 说明 |
|------|--------|--------------|------|
| 处理成功 | 0 | `"ok"` | 正常完成 |
| 参数错误 | 1 | `"error"` | 缺少必填参数或格式有误 |
| 数据库错误 | 2 | `"error"` | 写入/查询失败，含重试后仍失败 |
| 数据库损坏 | 3 | `"error"` | integrity_check 失败，已备份并重建 |
| 文件 I/O 错误 | 4 | `"error"` | 配置文件或导出文件读写失败 |
| 网络错误 | 5 | `"error"` | 远程价格更新 HTTP 请求失败 |
| 未知错误 | 255 | `"error"` | 未预期的运行时错误 |

## 附录 C：接口清单速查表

| 接口编号 | 接口名称 | 方向 | 协议 | 关键文件 |
|---------|---------|------|------|---------|
| A-1 | record 子命令 | TS → Go | stdin JSON | `engine.ts` → `cmd/record/` |
| A-2 | query 子命令 | TS → Go | CLI flags + stdout | `engine.ts` → `cmd/query/` |
| A-3 | prune 子命令 | TS → Go | CLI args + stdout | `engine.ts` → `cmd/prune/` |
| A-4 | price-update 子命令 | TS → Go | CLI args + stdout | `engine.ts` → `cmd/price-update/` |
| B-1 | event 钩子 | OC → TS | SDK 回调 | `index.ts` |
| B-2 | command 钩子 | OC → TS | SDK 回调 | `index.ts` |
| C | /token-stats 命令 | 用户 → TS | terminal input | `index.ts` |
| D | 通知输出 | TS → 用户 | stdout/stderr | `notifier.ts` |
| E | 配置文件 | 用户 → TS + Go | JSON file | `config.ts` |
| F | 远程价格更新 | Go → HTTP | HTTPS GET | `cmd/price-update/` |
