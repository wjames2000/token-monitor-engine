# OpenCode Token 监控插件 详细需求规格说明书

| 文档版本 | 2.0                      |
| :------- | :----------------------- |
| 日期     | 2026-05-17               |
| 作者     | 杭州海普戴斯科技有限公司 |
| 状态     | 详细设计稿               |

---

## 1. 引言

### 1.1 目的
本文档详细定义 OpenCode Token 监控插件的全部功能和非功能需求，包括用例场景、系统流程、数据结构、接口规范、错误处理及验收标准，确保开发团队和用户对插件行为有一致理解。

### 1.2 产品范围
- **包含**：自动捕获 Token 使用、成本计算、本地持久化、实时通知、历史统计查询、预算预警、自定义价格表。
- **不包含**：云端数据同步、多用户共享、Token 使用预测、对生成内容的修改或拦截。

### 1.3 定义与缩略语
- **OC**：OpenCode 简称。
- **Plugin SDK**：OpenCode 提供的 `PluginInput`、`Hooks`、`ctx` 等接口。
- **Session**：用户与 AI 的一次完整对话，从发送提示到收到完整回复并进入空闲状态。
- **Idle 事件**：`session.idle`，表示一次对话轮次结束，系统计算了本轮消耗。

### 1.4 参考资料
- OpenCode 官方文档 - Plugin System
- Bun 文档 - SQLite & Shell API
- 各模型官方定价页（OpenAI、Anthropic、DeepSeek 等）

---

## 2. 总体描述

### 2.1 产品视角
插件作为 OpenCode 生态的独立模块，以 npm 包或本地文件形式安装。它在后台监听会话事件，不干扰主交互流。用户通过终端输出、命令查询或可选桌面通知获取信息。

### 2.2 系统架构概览
```
┌─────────────────────────────────────┐
│          OpenCode 主进程            │
│  ┌───────────┐   ┌───────────────┐ │
│  │ 用户交互  │   │  Plugin Host  │ │
│  └───────────┘   └───────┬───────┘ │
│                          │         │
│                  ┌───────▼───────┐ │
│                  │ Token Monitor │ │
│                  │    Plugin     │ │
│                  └──┬────────┬──┘ │
│          ┌─────────▼┐  ┌─────▼──┐│
│          │ SQLite DB│  │价格表  ││
│          └──────────┘  │(内存)  ││
│                        └────────┘│
└─────────────────────────────────────┘
```

### 2.3 用户特征与用例图
**主要角色**：开发者（个人使用者）

**用例列表**：
- UC-01：查看最后一次会话的 Token 消耗
- UC-02：查询当日/周/月/所有时间的使用汇总
- UC-03：按模型筛选使用记录
- UC-04：导出使用数据为 CSV
- UC-05：设置并接收预算预警
- UC-06：自定义模型价格表
- UC-07：更新内置价格表（远程同步）

---

## 3. 功能需求（细化）

### 3.1 事件监听与数据捕获

**FR-01-详细**：
- 插件启动时，必须在 `event` 钩子中注册对 `session.created` 和 `session.idle` 的监听。
- 不依赖其他钩子即可完成所有核心功能。

**FR-02-数据提取规则**：
- `session.idle` 事件 payload 结构假定为：
  ```ts
  {
    id: string,
    summary: {
      model: string,
      usage: {
        input_tokens: number,
        output_tokens: number,
        output_tokens_cached?: number  // 可选，命中缓存的输出 Token 数
      }
    }
  }
  ```
- 若 `summary` 或 `usage` 为 `null/undefined`，则记录一条警告日志并跳过该次记录。
- 若 `model` 字段缺失，则使用 `"unknown"` 作为模型名。
- 若 `usage.output_tokens_cached` 缺失，则默认为 0（即全部输出 Token 均按未命中缓存价格计费）。

**FR-03-补充字段**：
- 同时记录会话 ID、时间戳（UTC 毫秒，存储为 ISO 字符串）、工作目录（通过 `ctx.directory` 获取），用于关联项目。

### 3.2 成本计算引擎

**FR-06-详细价格表格式**：
内置价格存储为 TypeScript 常量，每个价格条目包含 `input`（输入价格）、`output`（未命中缓存的输出价格）、`output_cached`（命中缓存的输出价格，可选，未设置时等同 `output`）：
```ts
const DEFAULT_PRICES = new Map<string, { input: number, output: number, output_cached?: number }>([
  ["gpt-4o", { input: 5.0, output: 15.0, output_cached: 7.5 }],
  ["gpt-4o-mini", { input: 0.15, output: 0.6, output_cached: 0.3 }],
  ["claude-3.5-sonnet", { input: 3.0, output: 15.0 }],
  ["deepseek-chat", { input: 0.14, output: 0.28 }]
]);
```
价格单位：美元 / 每 1K Token。

**FR-06a-输出缓存价格计算**：
- `record` 输入中同时包含 `output_tokens`（总输出）和 `output_tokens_cached`（命中缓存的输出 Token 数）。
- 未命中缓存的输出 Token 数 = `output_tokens - output_tokens_cached`。
- 成本计算公式：
  ```
  输出成本 = (output_tokens - output_tokens_cached) / 1000 × output_price
          + output_tokens_cached / 1000 × output_cached_price
  ```
- `output_cached_price` 在价格条目中可选，若未设置则等同 `output_price`（即不区分缓存）。

**FR-07-模糊匹配策略**：
- 首先精确匹配模型名。
- 若失败，则进行前缀匹配（去除日期后缀），例如 `gpt-4o-2024-08-06` 匹配到 `gpt-4o`。
- 仍失败，则记录为未定价，成本设为 0。

**FR-08-成本缓存**：
- 每日和每月的累计成本在内存中维护，避免每次查询都扫描数据库。插件启动时从数据库计算缓存值，并在每次 `session.idle` 记录后递增更新。

### 3.3 数据持久化

**FR-09-详细表结构**：
```sql
CREATE TABLE token_usage (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id TEXT NOT NULL,
    model_name TEXT NOT NULL,
    input_tokens INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    output_tokens_cached INTEGER NOT NULL DEFAULT 0,
    cost REAL NOT NULL DEFAULT 0.0,
    project_dir TEXT,
    timestamp TEXT NOT NULL,
    created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX idx_session ON token_usage(session_id);
CREATE INDEX idx_model ON token_usage(model_name);
CREATE INDEX idx_timestamp ON token_usage(timestamp);
```

**FR-10-数据库连接管理**：
- 使用单例模式，插件生命周期内仅打开一次连接。
- 启用 WAL 模式提高并发性能。
- 插件卸载时正常关闭数据库。

**FR-11-数据清理**：
- 提供手动清理命令 `/token-stats --prune-older <days>`，删除指定天数前的记录（默认 90 天）。需用户确认。

### 3.4 实时通知

**FR-12-通知级别**：
- **INFO**（普通）：每次会话结束时输出，格式为：
  ```
  🔹 [TokenMonitor] 模型: gpt-4o | 输入: 1,234 tokens | 输出: 567 (缓存: 200) tokens | 费用: $0.014691
  ```
- **WARNING**（预算预警）：当日/月成本超过阈值的 80%，输出前缀改为 `⚠️`，并附加提示。
- **ERROR**：数据库写入失败等内部错误，用 `❌` 前缀输出到 stderr。

**FR-13-桌面通知**（可选开启）：
- Linux: `notify-send "OpenCode Token Monitor" "消耗..."`
- macOS: `osascript -e 'display notification "..." with title "OpenCode"'`
- 命令执行失败时退化到终端输出，不抛出异常。

### 3.5 统计命令

**命令入口**：`/token-stats [选项]`

**选项详细定义**：

| 选项                   | 缩写 | 说明                                             | 示例输出                                 |
| ---------------------- | ---- | ------------------------------------------------ | ---------------------------------------- |
| `--today`              | `-t` | 当日总输入/输出Token，总费用                     | `Today: 12,345 in / 5,678 out | $0.2345` |
| `--week`               | `-w` | 近7天每日趋势（ASCII柱状图）                     | 见下方示例                               |
| `--model <name>`       | `-m` | 筛选指定模型                                     | `gpt-4o: ...`                            |
| `--all`                | `-a` | 历史总计                                         | `All time: 1,234,567 tokens | $12.34`    |
| `--export csv [file]`  | `-e` | 导出为CSV，默认文件名 `token_usage_<时间戳>.csv` |                                          |
| `--prune-older <days>` | 无   | 删除旧数据                                       | `Pruned 150 records older than 90 days.` |
| `--budget`             | `-b` | 显示当前预算状态                                 | `Daily: $0.45/1.00 (45%)`                |

**输出示例（`--week`）**：
```
Token Usage Last 7 Days
Mon ████████▌ 8,500
Tue ██████████████ 14,200
Wed ██████▌ 6,800
Thu ██████████ 10,100
Fri ████████▌ 8,900
Sat ██▌ 2,300
Sun █▌ 1,200
```

### 3.6 预算预警

**FR-19-详细**：
- 在内存中维护两个计数器：`dailyCost`、`monthlyCost`。
- 每次记录后更新计数器，并检查是否超过配置的 `dailyLimit` 和 `monthlyLimit`。
- 达到80%时，终端输出 `⚠️ 已达到每日预算的80% ($0.80/$1.00)`。
- 达到100%时，输出 `❌ 已超过每日预算！($1.20/$1.00)`，并可选择性地将后续模型调用的提示语气加重（仅在通知层面，不拦截请求）。
- 每日零点或插件重新加载时，若日期变更，`dailyCost` 归零并从数据库重新计算。
- 月份变更时，`monthlyCost` 归零并重新计算。

### 3.7 价格配置

**FR-20-配置合并逻辑**：
- 用户配置在 `opencode.json` 的 `pluginsConfig.tokenMonitor.pricing` 中。
- 插件启动时，先读取内置价格表，再合并用户自定义，用户定义的同名模型覆盖内置。
- 若用户设置了 `"gpt-4o": null`，则表示移除该模型定价，后续匹配将视为未定价。

**FR-21-远程价格更新**：
- 命令 `/token-stats --update-prices [url]` 从指定 URL（默认指向社区维护的 JSON）拉取价格。
- JSON 格式与 `pricing` 配置相同。
- 合并策略：远程价格覆盖内置，但用户自定义价格依然最高优先级。
- 更新成功后提示并显示变更数量。

---

## 4. 非功能需求（细化）

### 4.1 性能
- **NFR-01**：事件处理包括 JSON 解析、价格匹配、内存计数更新，必须在 10ms 内完成；数据库插入采用异步批量写入或后台写入，不阻塞事件循环。
- **NFR-02**：统计查询（SQL）使用索引，10万条记录内返回时间 < 500ms。
- **NFR-03**：插件包体积 < 2MB（不含 sqlite3 原生模块，依赖 Bun 内置）。

### 4.2 可靠性
- **NFR-04**：所有 I/O 操作（数据库、文件、Shell 命令）必须有 try-catch，并提供错误回调。
- **NFR-05**：数据库插入失败时，重试一次，若仍失败则写入错误日志文件 `~/.config/opencode/plugins-data/token-monitor/error.log`，避免数据丢失。
- **NFR-06**：插件初始化时，若数据库文件损坏，自动备份旧文件并创建新库。

### 4.3 可用性
- **NFR-07**：首次安装后无需任何配置即可运行，内置合理默认值。
- **NFR-08**：命令帮助信息内置于 OpenCode 的 `/help` 中，或通过 `/token-stats --help` 输出。
- **NFR-09**：通知信息语言为英文，但支持通过配置项切换为其他语言（第一版仅英文）。

### 4.4 可维护性
- **NFR-10**：代码划分为以下模块：`events`、`database`、`pricing`、`notifications`、`commands`，每个模块暴露清晰的接口。
- **NFR-11**：配备单元测试（至少覆盖价格匹配、成本计算、命令解析）。

### 4.5 安全性
- **NFR-12**：数据库文件权限设置为 600（仅所有者读写）。
- **NFR-13**：配置文件中的自定义价格表可包含 API Key 等敏感信息，但插件不读取除 `tokenMonitor` 之外的配置块。
- **NFR-14**：远程价格更新使用 HTTPS，且默认不自动更新，需用户手动触发。

---

## 5. 接口与数据流

### 5.1 插件入口函数
```ts
export function tokenMonitor(input: PluginInput): Hooks {
  const db = initDatabase();
  const config = loadConfig(input);
  const notifier = new Notifier(config);
  const priceMatcher = new PriceMatcher(config);
  const budget = new BudgetManager(db, config);

  return {
    event: async (event) => {
      if (event.type === "session.created") {
        // 可选的初始化逻辑
      }
      if (event.type === "session.idle") {
        await handleIdle(event.payload, db, priceMatcher, budget, notifier);
      }
    },
    // 未来可扩展 command 钩子
  };
}
```

### 5.2 `session.idle` 处理流程 (UML 活动图伪代码)
```
开始
 └─ 提取 payload
    └─ 校验 summary 是否存在
       ├─ 不存在 -> 日志警告 -> 结束
       └─ 存在 -> 提取 model, usage
          └─ 通过价格匹配器计算 cost
             └─ 记录到 SQLite
                └─ 更新预算计数器
                   └─ 发送通知 (根据预算级别)
                      └─ 结束
```

### 5.3 错误日志格式
每条错误日志包含：`[ISO时间戳] [ERROR] 错误描述 - 详细信息`

---

## 6. 测试用例（验收标准细化）

| 用例ID | 场景描述             | 前置条件                                                   | 预期结果                                                       |
| ------ | -------------------- | ---------------------------------------------------------- | -------------------------------------------------------------- |
| TC-01  | 一次正常对话结束     | 插件激活，发起一次调用                                     | 终端输出 Info 通知含缓存信息，数据库新增一条记录，成本计算正确 |
| TC-01a | 输出 Token 部分命中缓存 | 使用支持 `output_cached` 价格的模型，payload 含 `output_tokens_cached` | 输出成本 = 未命中部分 × output 价格 + 命中部分 × output_cached 价格 |
| TC-02  | 模型不在价格表中     | 使用未定价模型                                             | 终端输出通知，成本=0，日志打印警告，记录存在                     |
| TC-03  | 当日预算达到80%      | 已累积$0.8，限额$1.0                                       | 终端输出 Warning 通知，包含百分比                              |
| TC-04  | 查询当日统计         | 已有 3 条记录                                              | `/token-stats --today` 输出正确汇总                            |
| TC-05  | 导出 CSV             | 数据存在                                                   | 生成 CSV 文件，内容与数据库一致，含 `output_tokens_cached` 列  |
| TC-06  | 数据库写入失败       | 人为设置目录只读                                           | 终端输出 Error，插件不崩溃，后续操作正常                       |
| TC-07  | 自定义价格覆盖       | 配置中设置 `"gpt-4o": {input:1, output:1, output_cached:0.5}` | 使用自定义价格计算（含 output_cached）                           |
| TC-08  | 远程价格更新         | 提供测试 URL                                               | 内置价格被远程覆盖，但用户自定义仍保留                         |

---

## 7. 未来扩展（预留接口）
- 支持将数据推送到外部服务（如 InfluxDB、Prometheus）
- TUI 侧边栏面板实时显示
- 预算超标后自动切换至更便宜的模型（需 OC 核心支持）
- 多项目/工作区独立统计
