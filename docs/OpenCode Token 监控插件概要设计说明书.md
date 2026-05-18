# OpenCode Token 监控插件（TS + Go 混合架构）概要设计说明书

| 文档版本 | 1.0        |
| :------- | :--------- |
| 日期     | 2026-05-17 |
| 作者     | （待填）   |
| 状态     | 概要设计   |

---

## 1. 引言

### 1.1 编写目的
本文档基于《OpenCode Token 监控插件 详细需求规格说明书 V2.0》，定义采用 **TypeScript 适配层 + Golang 核心引擎** 混合架构的插件概要设计。旨在说明系统模块划分、通信协议、数据流、部署方式等关键技术方案，指导后续详细开发。

### 1.2 范围
本设计覆盖插件的全部功能：事件捕获、Token 数据记录、成本计算、预算管理、历史统计查询、CSV 导出、远程价格更新。设计重点在 TS 与 Go 的协作方式，不重复描述需求细节。

### 1.3 设计选择理由
- **进程内限制**：OpenCode 插件必须为 JS/TS 文件，无法使用其他语言直接编写插件逻辑。
- **性能与复用**：将计算密集和 I/O 逻辑移至 Go 编译的二进制中，获得更好的性能，并可独立于 OpenCode 使用（如集成到其他工具）。
- **团队技术栈**：支持使用 Go 编写核心业务，TS 仅作为轻量适配层。

### 1.4 定义与约定
- **OC**：OpenCode 客户端。
- **TS 适配层**：在 OpenCode 进程内运行的 TypeScript 插件代码，负责事件监听、命令转发、结果展示。
- **Go 引擎**：编译为独立的可执行文件 `token-monitor-engine`，实现数据库操作、价格计算、统计查询等核心功能。
- **通信协议**：JSON 通过 stdin/stdout 交互。

---

## 2. 总体设计

### 2.1 系统架构
```
┌──────────────────────────────────────────────┐
│              OpenCode 主进程                 │
│ ┌────────────┐     ┌──────────────────────┐ │
│ │ 用户交互    │     │    Plugin Host       │ │
│ └────────────┘     └──────────┬───────────┘ │
│                               │              │
│                    ┌──────────▼───────────┐  │
│                    │ TS 适配层 (index.ts) │  │
│                    │ ┌─────────────────┐  │  │
│                    │ │  事件监听 & 分发  │  │  │
│                    │ └────────┬────────┘  │  │
│                    │ ┌────────▼────────┐  │  │
│                    │ │  命令参数构造    │  │  │
│                    │ └────────┬────────┘  │  │
│                    │ ┌────────▼────────┐  │  │
│                    │ │ 调用 Go 二进制   │  │  │
│                    │ │ (Bun Shell)     │  │  │
│                    │ └────────┬────────┘  │  │
│                    │ ┌────────▼────────┐  │  │
│                    │ │ 解析结果 & 通知  │  │  │
│                    │ └─────────────────┘  │  │
│                    └──────────────────────┘  │
│                               │              │
│                    ┌──────────▼───────────┐  │
│                    │ Go 引擎 (二进制)     │  │
│                    │ ┌───────────────┐    │  │
│                    │ │ record / query│    │  │
│                    │ │ prune / price │    │  │
│                    │ └───────┬───────┘    │  │
│                    │ ┌───────▼───────┐    │  │
│                    │ │   SQLite DB   │    │  │
│                    │ └───────────────┘    │  │
│                    └──────────────────────┘  │
└──────────────────────────────────────────────┘
```

### 2.2 运行流程概要
1. **插件加载**：OC 加载 TS 插件，插件定位 Go 二进制路径（随插件安装），验证可执行权限。
2. **事件处理**：`session.idle` 触发时，TS 组装 JSON 参数，调用 `Go engine record`，读取 stdout 中的结果 JSON，提取预算状态，并驱动通知。
3. **命令执行**：用户输入 `/token-stats` 等命令时，TS 将命令参数原样传递给 `Go engine query`，将其 stdout 直接返回给用户。
4. **插件卸载**：无特殊清理动作（Go 进程短命，无后台服务）。

### 2.3 技术栈
- **TS 适配层**：TypeScript, Bun Shell (`ctx.$`)，依赖 OpenCode Plugin SDK。
- **Go 引擎**：Go 1.22+, 使用标准库 `flag` 或 `cobra` 解析子命令，`modernc.org/sqlite`（纯 Go 的 SQLite 实现，避免 CGO），`encoding/json` 处理 I/O。

---

## 3. 模块划分与职责

### 3.1 TS 适配层模块

| 模块文件      | 职责                                                         |
| ------------- | ------------------------------------------------------------ |
| `index.ts`    | 插件入口，导出工厂函数；初始化 Go 引擎路径检查；注册事件、命令钩子。 |
| `engine.ts`   | 封装调用 Go 二进制的方法：`engineRecord(args)`, `engineQuery(args)`, `enginePrune(args)`, `enginePriceUpdate(url)`；负责 JSON 序列化、Shell 调用、错误处理。 |
| `notifier.ts` | 根据 Go 返回的预算状态，生成终端 INFO / WARNING / ERROR 输出，可选桌面通知。 |
| `config.ts`   | 读取 `opencode.json` 中 `pluginsConfig.tokenMonitor` 配置，合并默认值，并提供给其他模块。 |

**说明**：TS 层不再直接操作数据库、不进行价格匹配，所有业务数据通过 Go 引擎返回。

### 3.2 Go 引擎模块

引擎作为单一可执行文件，内部按子命令分包。

| 子命令（package）  | 职责                                                         |
| ------------------ | ------------------------------------------------------------ |
| `cmd/record`       | 接收一条 token 使用记录，写入 SQLite，重新计算当日/当月累计预算，返回预算状态。 |
| `cmd/query`        | 处理 `--today`, `--week`, `--model`, `--all`, `--export`, `--budget` 等参数，执行数据库查询，格式化输出（文本或 JSON）。 |
| `cmd/prune`        | 删除超过指定天数的旧记录。                                   |
| `cmd/price-update` | 从远程 URL 拉取价格 JSON，合并到本地价格配置（用户覆盖仍优先），返回变更数量。 |
| `db/`              | SQLite 数据库初始化、连接管理、DAO 方法（插入、查询、聚合、删除）。 |
| `pricing/`         | 内置价格表、模型名匹配（精确 → 前缀）、成本计算；用户自定义价格合并逻辑；价格表持久化到本地 JSON 文件。 |
| `budget/`          | 提供计算当日/当月累计成本的函数（基于 DB 查询），不维护内存状态（无状态调用）。 |
| `export/`          | 根据查询结果生成 CSV 文件内容。                              |

### 3.3 模块间交互关系
```
TS 适配层
  └─ index.ts ──> engine.ts ──> (stdin/stdout) ──> Go 引擎
                 └─> notifier.ts
                 └─> config.ts

Go 引擎
  cmd/record ──> db/ + pricing/ + budget/
  cmd/query  ──> db/ + budget/ + export/
  cmd/prune  ──> db/
  cmd/price-update ──> pricing/
```

---

## 4. 通信协议与接口设计

### 4.1 TS ↔ Go 通信方式
采用 **JSON over stdin/stdout**，Go 进程从 stdin 读取一行 JSON，处理后将结果以一行 JSON 写入 stdout，错误信息写入 stderr。TS 通过 `ctx.$` 执行命令时，使用 `.quiet()` 抑制默认输出，手动解析 stdout。

### 4.2 各子命令的输入/输出定义

#### 4.2.1 `record` 命令
- **输入**（stdin JSON）：
```json
{
  "session_id": "sess_abc123",
  "model": "gpt-4o",
  "input_tokens": 1200,
  "output_tokens": 800,
  "output_tokens_cached": 200,
  "project_dir": "/home/user/project",
  "timestamp": "2026-05-17T08:30:00.000Z"
}
```
- **成功输出**（stdout JSON）：
```json
{
  "status": "ok",
  "cost": 0.0165,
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
- **错误输出**（stdout JSON 或非零退出码）：
```json
{
  "status": "error",
  "error": "failed to insert record: database is locked"
}
```
TS 层根据 `status` 字段决定后续动作。

#### 4.2.2 `query` 命令
- **调用方式**：`token-monitor-engine query [--today|--week|--model gpt-4o|--all|--export [file]|--budget]`（参数通过命令行传递，非 stdin）。
- **输出**：stdout 直接为格式化后的文本或 CSV 内容，TS 层原样展示。
- **标准输出格式**：默认使用人类可读文本，如：
```
Today (2026-05-17)
Model: gpt-4o
Input Tokens: 12,345
Output Tokens: 5,678
Cost: $0.2345
```
若 TS 需要结构化数据用于通知等，可增加 `--format json` 参数返回 JSON。

#### 4.2.3 `prune` 命令
- **输入**：`token-monitor-engine prune <days>`
- **输出**：`Pruned 150 records older than 90 days.`

#### 4.2.4 `price-update` 命令
- **输入**：`token-monitor-engine price-update [url]`
- **输出**：`Updated 3 prices, 1 user override preserved.`

### 4.3 错误处理约定
- Go 进程退出码 0：成功。
- 退出码非 0：致命错误（如数据库损坏），stderr 包含错误详情。
- TS 层捕获非 0 退出码，调用 `notifier.error()` 输出，并记录到本地错误日志。

---

## 5. 数据结构设计

### 5.1 数据库表结构（仅 Go 引擎访问）
同原纯 TS 设计，`token_usage` 表结构不变，由 Go 引擎的 `db` 包管理。TS 层不直接连接数据库。

### 5.2 价格配置文件（Go 引擎管理）
- 内置价格表：在 Go 代码中硬编码 `pricing/default.go`。
- 用户自定义价格：存储为本地 JSON 文件 `~/.config/opencode/plugins-data/token-monitor/pricing.json`，由 Go 引擎读取和合并。TS 层可通过配置模块在 OC 配置文件中指定覆盖，然后传递给 Go 引擎（通过命令行参数或环境变量，但在当前设计中，由 Go 引擎直接读取 OC 配置文件，TS 层只负责传递 OC 根目录路径）。

**简化方案**：用户自定义价格仍写在 `opencode.json` 的 `pluginsConfig.tokenMonitor.pricing` 中，TS 层在调用 `record` 命令时，将用户价格作为额外字段传入 JSON（每次调用都带）。或者在 Go 引擎启动时由 TS 传入配置，但每次 record 携带更简单且无状态。

**采用方案**：`record` 命令的输入 JSON 中增加可选字段 `"pricing": {...}`，表示本次调用时的用户覆盖价格。Go 引擎先使用内置价格，再应用传入的覆盖价格。

### 5.3 内存状态
- TS 层：无持久内存状态（无状态适配器）。
- Go 引擎：每次子命令独立运行，无内存状态（完全无状态设计），预算状态通过实时查询 DB 计算。

---

## 6. 关键流程设计

### 6.1 `session.idle` 事件处理流程
```
OC 触发 session.idle 事件
       │
       ▼
TS: 提取 payload 各字段
       │
       ▼
TS: 构造 record JSON 参数
       │
       ▼
TS: 调用 ctx.$`token-monitor-engine record ${json}`
       │
       ▼
Go: 解析 JSON，校验字段
       ├─ 无效 → 返回 {"status":"error",...} → TS 错误通知
       └─ 有效
          ▼
Go: 价格匹配 & 成本计算
          ▼
Go: 插入 token_usage 表
          ▼
Go: 查询当日/当月累计成本 (SQL聚合)
          ▼
Go: 计算预算状态（与 limit 比较）
          ▼
Go: 输出 JSON 到 stdout
       │
       ▼
TS: 读取 stdout，解析 JSON
       │
       ▼
TS: 根据 budget.warning / exceeded 调用通知
       │
       ▼
     结束
```

### 6.2 用户命令执行流程（如 `/token-stats --today`）
```
OC 触发 command 钩子，传入 "/token-stats --today"
       │
       ▼
TS: 剥离命令前缀，得到 "query --today"
       │
       ▼
TS: 调用 ctx.$`token-monitor-engine query --today`
       │
       ▼
Go: 解析参数，执行 SQL 聚合查询
       │
       ▼
Go: 格式化输出文本
       │
       ▼
Go: 写入 stdout
       │
       ▼
TS: 读取 stdout，作为命令结果返回给 OC 显示
       │
       ▼
     结束
```

### 6.3 预算阈值检查流程（Go 引擎内部）
```
record 命令流程中，插入记录后：
  1. 获取当前 UTC 日期 today_str
  2. SELECT SUM(cost) FROM token_usage WHERE date(timestamp) = today_str → dailyCost
  3. SELECT SUM(cost) FROM token_usage WHERE strftime('%Y-%m', timestamp) = strftime('%Y-%m', today_str) → monthlyCost
  4. dailyRatio = dailyCost / dailyLimit
     monthlyRatio = monthlyCost / monthlyLimit
  5. 设置 warning/exceeded 标志
  6. 返回给 TS
```

---

## 7. 部署与分发设计

### 7.1 npm 包结构
```
opencode-token-monitor/
├── package.json
├── README.md
├── ts/                        # TypeScript 适配层源码
│   ├── index.ts
│   ├── engine.ts
│   ├── notifier.ts
│   └── config.ts
├── bin/                       # 预编译的 Go 二进制
│   ├── linux-x64/token-monitor-engine
│   ├── linux-arm64/token-monitor-engine
│   ├── darwin-x64/token-monitor-engine
│   ├── darwin-arm64/token-monitor-engine
│   └── win-x64/token-monitor-engine.exe
└── scripts/
    └── postinstall.js         # 自动检测平台，复制/链接正确二进制
```

### 7.2 版本管理
- npm 包版本与 Go 引擎版本绑定，一起发布。
- 用户可手动替换 `bin/` 下的二进制以使用自定义编译的引擎。

### 7.3 权限与安全
- `postinstall` 脚本自动为二进制添加执行权限（非 Windows）。
- 数据库文件由 Go 引擎在首次运行时创建于 `~/.config/opencode/plugins-data/token-monitor/`，权限 600。

---

## 8. 非功能需求设计

### 8.1 性能
- 每次 `session.idle` 会启动一个新的 Go 进程（进程创建 + SQLite 查询），单次耗时预计 < 100ms，不影响用户交互。
- Go 查询使用索引，10 万条记录内聚合查询 < 50ms。
- TS 层逻辑极简，事件处理 < 5ms。

### 8.2 容错
- Go 进程崩溃或返回非 0 退出码：TS 捕获，输出错误信息，不阻塞 OC。
- 数据库写入失败：Go 内部重试 1 次，仍失败返回 error，TS 记录错误日志。
- 二进制文件缺失：TS 在加载时检查，若不存在则打印安装提示并禁止插件工作（不导致 OC 崩溃）。

### 8.3 可维护性
- TS 和 Go 代码库独立，可分别进行单元测试。
- Go 引擎提供 `--version` 命令输出版本号，便于问题追踪。
- 通信协议版本化：输入/输出 JSON 中可选 `"protocol_version": 1` 字段，未来平滑升级。

---

## 9. 未来扩展

- **Go 常驻服务模式**：若性能或功能需要（如实时预算监控），可将 Go 引擎改造为后台 HTTP 服务，TS 通过 `fetch` 调用，避免每次启动进程。
- **多数据库后端**：Go 引擎可扩展支持 PostgreSQL 等，满足团队需求。
- **TUI 面板**：若 OpenCode 开放 TUI 钩子，TS 层可进一步调用 Go 引擎的 `query --json` 获取实时数据展示。
