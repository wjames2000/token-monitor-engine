# OpenCode Token 监控插件 数据存储设计说明书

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

本文档基于《OpenCode Token 监控插件 详细需求规格说明书 V2.0》和《OpenCode Token 监控插件（TS + Go 混合架构）概要设计说明书 V1.0》，详细定义插件的**数据存储方案**。涵盖数据库选型、表结构设计、索引策略、价格配置持久化、错误日志存储、数据生命周期管理及内存状态设计，为开发团队提供完整的数据层实现指导。

### 1.2 适用范围

本文档适用于参与 OpenCode Token 监控插件开发与维护的全部工程人员，包括 Go 引擎开发者、TypeScript 适配层开发者以及 QA 测试人员。

### 1.3 术语与缩略语

| 术语           | 说明                                                         |
| -------------- | ------------------------------------------------------------ |
| OC             | OpenCode 客户端                                              |
| TS 适配层      | 在 OpenCode 进程内运行的 TypeScript 插件代码                 |
| Go 引擎        | 编译为独立可执行文件 `token-monitor-engine`，实现数据存储与计算核心 |
| SQLite          | 嵌入式关系型数据库引擎，Go 引擎通过 `modernc.org/sqlite`（纯 Go 实现）访问 |
| WAL 模式       | SQLite Write-Ahead Logging 模式，提高并发读写性能            |
| pricing.json   | 用户自定义模型价格的本地 JSON 持久化文件                     |
| error.log      | 插件运行时错误日志文件                                       |

---

## 2. 整体数据架构

### 2.1 数据存储全景

```
┌──────────────────────────────────────────────────────────────────┐
│                     Go 引擎 (token-monitor-engine)               │
│                                                                  │
│  ┌─────────────────────────┐    ┌────────────────────────────┐  │
│  │      SQLite 数据库       │    │   价格配置文件              │  │
│  │  token_usage.db          │    │   pricing.json            │  │
│  │  ┌───────────────────┐   │    │   (用户自定义覆盖)         │  │
│  │  │ token_usage 表     │   │    └────────────────────────────┘  │
│  │  │ + 索引 (idx_*)     │   │                                   │
│  │  │ + WAL 模式         │   │    ┌────────────────────────────┐  │
│  │  └───────────────────┘   │    │   错误日志文件               │  │
│  │                         │    │   error.log                 │  │
│  └─────────────────────────┘    └────────────────────────────┘  │
│                                                                  │
│  ┌────────────────────────────────────────────────────────────┐  │
│  │                     内存数据结构                             │  │
│  │  • 内置价格表: DEFAULT_PRICES (Map<string, PriceEntry>)     │  │
│  │  • 用户价格覆盖: 由 TS 通过 record 命令传入                  │  │
│  └────────────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────────────┘

TS 适配层 (无持久状态，仅通过 Go 引擎读写数据)
  ┌─────────────────────────────────────────┐
  │  • 无直接数据库连接                      │
  │  • 所有数据读写通过 Go 引擎的 stdin/stdout │
  │  • 配置读取: opencode.json → config.ts   │
  └─────────────────────────────────────────┘
```

### 2.2 数据存储路径结构

所有持久化文件统一存放于以下目录：

```
~/.config/opencode/plugins-data/token-monitor/
├── token_usage.db          # SQLite 数据库文件 (权限 600)
├── token_usage.db-wal      # WAL 日志文件 (SQLite 自动管理)
├── token_usage.db-shm      # WAL 共享内存文件 (SQLite 自动管理)
├── pricing.json            # 用户自定义价格表 (可选，第一次保存时创建)
└── error.log               # 错误日志 (可选，第一次出错时创建)
```

### 2.3 数据库选型依据

| 因素 | 选择 | 理由 |
|------|------|------|
| 数据库类型 | SQLite (embedded) | 单用户本地插件，无需网络服务，零运维成本 |
| Go 驱动 | `modernc.org/sqlite` | 纯 Go 实现，无需 CGO，跨平台交叉编译无障碍 |
| 日志模式 | WAL (Write-Ahead Logging) | 允许读操作与写操作并发执行，提高性能 |
| 文件权限 | 600 (owner 读写) | 数据库含成本数据，限制其他用户访问 |

---

## 3. 数据库表设计

### 3.1 token_usage 表

#### 表定义

```sql
CREATE TABLE IF NOT EXISTS token_usage (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id          TEXT    NOT NULL,
    model_name          TEXT    NOT NULL,
    input_tokens        INTEGER NOT NULL DEFAULT 0,
    output_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens_cached INTEGER NOT NULL DEFAULT 0,
    cost                REAL    NOT NULL DEFAULT 0.0,
    project_dir         TEXT,
    timestamp           TEXT    NOT NULL,
    created_at          TEXT    DEFAULT (datetime('now'))
);
```

#### 字段说明

| 字段名 | 类型 | 约束 | 说明 |
|--------|------|------|------|
| `id` | INTEGER | PRIMARY KEY, AUTOINCREMENT | 自增主键，唯一标识一条记录 |
| `session_id` | TEXT | NOT NULL | 会话 ID，对应 OpenCode 的 `session.id` 值 |
| `model_name` | TEXT | NOT NULL | 模型名称，如 `gpt-4o`、`claude-3.5-sonnet`；未知模型存 `unknown` |
| `input_tokens` | INTEGER | NOT NULL, DEFAULT 0 | 本轮输入 Token 数 |
| `output_tokens` | INTEGER | NOT NULL, DEFAULT 0 | 本轮输出 Token 总数（含缓存命中部分） |
| `output_tokens_cached` | INTEGER | NOT NULL, DEFAULT 0 | 命中缓存的输出 Token 数，用于按缓存价格计费 |
| `cost` | REAL | NOT NULL, DEFAULT 0.0 | 计算后的费用（单位：美元）；含输入 + 输出（缓存未命中）+ 输出（缓存命中） |
| `project_dir` | TEXT | NULLABLE | 工作目录路径，通过 `ctx.directory` 获取，用于按项目关联统计 |
| `timestamp` | TEXT | NOT NULL | 事件发生时间，UTC ISO 8601 格式，如 `2026-05-17T08:30:00.000Z` |
| `created_at` | TEXT | DEFAULT `datetime('now')` | 记录创建时间，SQLite 本地时间，用于数据清理等管理操作 |

#### 索引定义

```sql
-- 按会话 ID 快速查询（冗余预留，当前场景使用较少）
CREATE INDEX IF NOT EXISTS idx_session ON token_usage(session_id);

-- 按模型名筛选与聚合
CREATE INDEX IF NOT EXISTS idx_model ON token_usage(model_name);

-- 按时间范围查询（核心查询索引）
-- 用于 --today、--week、--all、--budget、--prune-older 等命令
CREATE INDEX IF NOT EXISTS idx_timestamp ON token_usage(timestamp);
```

#### 索引策略分析

| 索引 | 适用场景 | 类型 |
|------|----------|------|
| `idx_timestamp` | `--today`（日期过滤）、`--week`（周聚合）、`--prune-older`（范围删除）、`--budget`（日/月累计） | **高频核心索引** |
| `idx_model` | `--model <name>` 筛选、按模型分组统计 | **中频查询索引** |
| `idx_session` | 按会话追溯调试、唯一性检查 | **低频维护索引** |

#### 复合查询说明

`--budget` 命令（日/月累计成本）的典型 SQL：

```sql
-- 当日累计
SELECT COALESCE(SUM(cost), 0.0)
FROM token_usage
WHERE date(timestamp) = date('now');

-- 当月累计
SELECT COALESCE(SUM(cost), 0.0)
FROM token_usage
WHERE strftime('%Y-%m', timestamp) = strftime('%Y-%m', 'now');
```

上述查询利用 `idx_timestamp` 索引进行范围扫描，预期 10 万条记录下响应时间 < 50 ms。

### 3.2 表数据样例

| id | session_id | model_name | input_tokens | output_tokens | output_tokens_cached | cost | project_dir | timestamp | created_at |
|----|-----------|------------|-------------|--------------|---------------------|------|------------|-----------|-----------|
| 1 | `sess_abc123` | gpt-4o | 1200 | 800 | 200 | 0.0171 | /home/user/project | 2026-05-17T08:30:00.000Z | 2026-05-17 16:30:00 |
| 2 | `sess_def456` | deepseek-chat | 3000 | 1500 | 0 | 0.00126 | /home/user/project | 2026-05-17T09:15:00.000Z | 2026-05-17 17:15:00 |
| 3 | `sess_ghi789` | unknown | 500 | 200 | 0 | 0.0 | NULL | 2026-05-18T10:00:00.000Z | 2026-05-18 18:00:00 |

---

## 4. 数据库连接管理

### 4.1 连接生命周期

Go 引擎采用**完全无状态**设计，每次子命令执行独立启动进程：

```
┌──────────────┐     ┌──────────────┐     ┌──────────────┐
│ record 命令  │     │ query 命令   │     │ prune 命令   │
│ 新进程       │     │ 新进程       │     │ 新进程       │
│ ┌──────────┐ │     │ ┌──────────┐ │     │ ┌──────────┐ │
│ │ 打开 DB  │ │     │ │ 打开 DB  │ │     │ │ 打开 DB  │ │
│ │ 执行写入  │ │     │ │ 执行查询  │ │     │ │ 执行删除  │ │
│ │ 关闭 DB  │ │     │ │ 关闭 DB  │ │     │ │ 关闭 DB  │ │
│ └──────────┘ │     │ └──────────┘ │     │ └──────────┘ │
└──────────────┘     └──────────────┘     └──────────────┘
```

### 4.2 连接配置

```go
// Go 引擎数据库初始化伪代码
func openDB(dbPath string) (*sql.DB, error) {
    db, err := sql.Open("sqlite", dbPath)

    // 启用 WAL 模式，提升并发读写性能
    db.Exec("PRAGMA journal_mode=WAL")

    // 启用外键约束（预留，当前表无外键依赖）
    db.Exec("PRAGMA foreign_keys=ON")

    // 设置连接池（单命令进程中实际无需池化，但保障安全）
    db.SetMaxOpenConns(1)
    db.SetMaxIdleConns(1)

    return db, nil
}
```

### 4.3 WAL 模式说明

启用 WAL 模式后，SQLite 的行为如下：

- **读操作**：读事务不阻塞写事务，多个读操作可并发执行
- **写操作**：写事务追加到 WAL 文件末尾，不直接修改原数据库文件
- **检查点**：SQLite 在适当时机自动执行检查点（Checkpoint），将 WAL 内容合并回主文件
- **崩溃恢复**：WAL 模式在崩溃后自动恢复，保证数据完整性

预期效果：在每次 `session.idle` 触发一个 Go 进程进行写操作时，不会阻塞其他可能的并发查询。

### 4.4 错误处理与重试

数据库写入操作的错误处理流程：

```
尝试写入 ─→ 成功 ─→ 返回正常结果
        │
        └─→ 失败 (如 locked/timeout)
               │
               └─→ 等待 100ms 后重试 1 次
                      │
                      ├─→ 成功 ─→ 返回正常结果
                      │
                      └─→ 再次失败 ─→ 返回 error 状态
                                       TS 层写入错误日志
```

---

## 5. 价格配置存储

### 5.1 价格数据架构

价格数据分为三个层次，优先级从高到低：

```
┌──────────────────────────────────────┐
│  ① 用户运行时覆盖 (内存，优先级最高)  │
│  来源: TS 调用 record 时传入           │
│  作用域: 单次 record 调用              │
├──────────────────────────────────────┤
│  ② 用户自定义价格 (持久化)            │
│  来源: pricing.json 文件               │
│  作用域: 每次引擎启动时加载             │
├──────────────────────────────────────┤
│  ③ 内置价格表 (代码硬编码，优先级最低)  │
│  来源: Go 源码 pricing/default.go      │
│  作用域: 始终可用，作为兜底             │
└──────────────────────────────────────┘
```

### 5.2 内置价格表

内置价格表在 Go 引擎源码中硬编码，随版本发布：

```go
// pricing/default.go
type PriceEntry struct {
    Input         float64 `json:"input"`                   // 每 1K input tokens 价格 (美元)
    Output        float64 `json:"output"`                  // 每 1K output tokens 价格 (美元) — 未命中缓存
    OutputCached  float64 `json:"output_cached,omitempty"` // 每 1K cached output tokens 价格 (美元)，可选
}

var DefaultPrices = map[string]PriceEntry{
    "gpt-4o":            {Input: 5.0, Output: 15.0, OutputCached: 7.5},
    "gpt-4o-mini":       {Input: 0.15, Output: 0.6, OutputCached: 0.3},
    "claude-3.5-sonnet": {Input: 3.0, Output: 15.0},
    "deepseek-chat":     {Input: 0.14, Output: 0.28},
}
```

### 5.3 用户自定义价格文件

**文件路径**：`~/.config/opencode/plugins-data/token-monitor/pricing.json`

**文件格式**：

```json
{
  "version": 1,
  "updated_at": "2026-05-17T12:00:00.000Z",
  "prices": {
    "gpt-4o": {
      "input": 4.0,
      "output": 12.0,
      "output_cached": 6.0
    },
    "local-model": {
      "input": 0.01,
      "output": 0.02
    }
  }
}
```

**文件说明**：

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `version` | integer | 是 | 文件格式版本号，当前为 1 |
| `updated_at` | string | 否 | 最后更新时间，ISO 8601 格式 |
| `prices` | object | 是 | 模型名为 key，价格为 value 的映射 |

**特殊值**：若某模型的值为 `null`，表示**移除**该模型的定价（即使是内置价格也不使用）。例如：

```json
{
  "prices": {
    "gpt-4o": null
  }
}
```

### 5.4 价格匹配策略

```
用户输入 model_name
        │
        ▼
精确匹配: DEFAULT_PRICES / pricing.json / 运行时覆盖
        │
        ├─ 匹配成功 → 使用该价格计算成本
        │
        └─ 匹配失败
                │
                ▼
        前缀匹配: 去除日期等后缀后再次匹配
        例如: "gpt-4o-2024-08-06" → "gpt-4o"
                │
                ├─ 匹配成功 → 使用该价格
                │
                └─ 匹配失败 → 标记为未定价，cost = 0.0
```

前缀匹配规则：

1. 对模型名执行正则去除 `-\d{4}-\d{2}-\d{2}$` 日期后缀
2. 对去除后的结果再次执行精确匹配
3. 若仍失败，标记为未定价，cost 设为 0，写入警告日志

### 5.5 远程价格更新

通过 `/token-stats --update-prices [url]` 命令触发远程更新：

```
用户执行 price-update 命令
        │
        ▼
Go 引擎从 URL 拉取远程价格 JSON
        │
        ▼
合并规则:
  1. 远程价格覆盖内置价格
  2. 用户自定义价格 (pricing.json) 优先级最高，不被远程覆盖
  3. 合并后将结果写回 pricing.json
        │
        ▼
输出: "Updated 3 prices, 1 user override preserved."
```

远程价格 JSON 格式与 `pricing.json` 格式相同，`version` 和 `updated_at` 可选。

---

## 6. 错误日志存储

### 6.1 日志文件路径

`~/.config/opencode/plugins-data/token-monitor/error.log`

### 6.2 日志格式

每条错误日志记录格式如下：

```
[2026-05-17T08:30:00.000Z] [ERROR] 数据库写入失败 —— failed to insert record: database is locked (retry: 1)
```

格式结构：

| 部分 | 说明 |
|------|------|
| `[ISO 时间戳]` | UTC 时间，精度到毫秒 |
| `[ERROR]` | 日志级别，当前仅定义 ERROR 级别 |
| `错误描述` | 简明错误消息 |
| `——` | 分隔符，后接详细信息 |
| `详细信息` | 引擎返回的具体错误、上下文参数等 |

### 6.3 触发场景

以下场景触发错误日志写入：

| 场景 | 日志内容 |
|------|---------|
| 数据库写入失败（重试后） | `数据库写入失败 —— failed to insert record: <原因> (retry: <次数>)` |
| 数据库文件损坏 | `数据库文件损坏 —— <备份路径> 已备份，已创建新数据库` |
| 二进制文件缺失 | `Go 引擎二进制缺失 —— 预期路径: <path>` |
| Go 进程非 0 退出 | `Go 引擎异常退出 —— exit code: <code>, stderr: <详情>` |
| 配置文件解析失败 | `配置文件解析失败 —— <文件路径>: <解析错误>` |

### 6.4 日志管理

- **追加写入**：每次错误追加到 `error.log` 文件末尾
- **自动轮转**：当前版本不实现自动轮转，用户在手动调试时清理
- **文件权限**：600（仅所有者读写）

---

## 7. 数据生命周期管理

### 7.1 数据创建

数据通过 `session.idle` 事件触发写入，时序如下：

```
OC 触发 session.idle
        │
        ▼
TS 构造 JSON → 调用 Go engine record
        │
        ▼
Go 引擎:
  1. 解析 JSON，校验字段完整性
  2. 价格匹配 → 计算 cost
  3. 执行 INSERT INTO token_usage
  4. 查询当日/当月累计成本 (SQL 聚合)
  5. 输出结果 JSON 到 stdout
```

### 7.2 数据查询

所有数据查询均通过 `query` 子命令执行：

| 查询类型 | Go 引擎命令 | SQL 模式 | 预期响应时间 |
|---------|------------|----------|------------|
| 当日统计 | `query --today` | `WHERE date(timestamp) = date('now')` | < 50ms |
| 近 7 天趋势 | `query --week` | `WHERE timestamp >= datetime('now', '-7 days')` 按日分组 | < 100ms |
| 模型筛选 | `query --model <name>` | `WHERE model_name = <name>` | < 50ms |
| 历史总计 | `query --all` | 全表聚合（无 WHERE） | < 100ms |
| 预算状态 | `query --budget` | 两条聚合 SQL（日 + 月） | < 50ms |
| CSV 导出 | `query --export [file]` | 全表范围查询 | 随数据量线性 |

### 7.3 数据清理

通过 `prune` 子命令执行：

```bash
# 手动清理 90 天前的数据（默认值）
token-monitor-engine prune 90

# 输出: "Pruned 150 records older than 90 days."
```

清理流程：

```
用户执行 /token-stats --prune-older 90
        │
        ▼
TS 层请求用户确认
        │
        ├─ 拒绝 → 取消操作
        │
        └─ 确认
                │
                ▼
Go 引擎执行:
  DELETE FROM token_usage
  WHERE date(timestamp) < date('now', '-90 days')
        │
        ▼
输出清除记录数
```

### 7.4 数据库损坏恢复

插件初始化时检测数据库文件完整性：

```
检查 token_usage.db 是否存在
        │
        ├─ 不存在 → 创建新数据库，初始化表结构
        │
        └─ 存在
                │
                ▼
        尝试打开数据库并执行 PRAGMA integrity_check
                │
                ├─ 通过 → 正常使用
                │
                └─ 失败
                        │
                        ▼
                1. 备份损坏文件: token_usage.db → token_usage.db.corrupt.<timestamp>
                2. 创建新数据库
                3. 写入错误日志
                4. 返回错误给 TS 层（插件继续运行，使用新库）
```

### 7.5 数据导出

通过 `query --export csv [file]` 导出：

```bash
# 导出到默认文件
token-monitor-engine query --export csv

# 导出到指定文件
token-monitor-engine query --export csv /path/to/output.csv
```

CSV 格式：

```csv
session_id,model_name,input_tokens,output_tokens,output_tokens_cached,cost,project_dir,timestamp
sess_abc123,gpt-4o,1200,800,200,0.0171,/home/user/project,2026-05-17T08:30:00.000Z
sess_def456,deepseek-chat,3000,1500,0,0.00126,/home/user/project,2026-05-17T09:15:00.000Z
```

---

## 8. 内存状态设计

### 8.1 TS 适配层内存状态

| 数据 | 说明 | 生命周期 |
|------|------|---------|
| `dailyCost` | 当日累计成本（数字） | 插件进程生命周期，归零条件：UTC 日期变更或插件重载 |
| `monthlyCost` | 当月累计成本（数字） | 插件进程生命周期，归零条件：月份变更或插件重载 |
| `config` | 用户配置（合并默认值） | 插件启动时加载，运行期间不变 |

**初始化流程**：

```
插件启动
    │
    ├─ 读取 opencode.json 中 pluginsConfig.tokenMonitor 配置
    ├─ 与默认配置合并
    ├─ 调用 Go engine query --budget --format json
    ├─ 获取 dailyCost 和 monthlyCost 初始值
    └─ 存入内存
```

**更新流程**：

```
每次 session.idle 记录成功后
    │
    ├─ dailyCost += record.cost
    ├─ monthlyCost += record.cost
    ├─ 检查阈值 (dailyCost / monthlyCost > 80% / 100%)
    └─ 触发对应级别的通知
```

**日期变更检测**：

```
每次 session.idle 事件处理时
    │
    ├─ 获取当前 UTC 日期
    ├─ 与内存中缓存的 lastDate 比较
    │
    ├─ 日期不同:
    │   ├─ dailyCost = 0 (日累计归零)
    │   ├─ lastDate = 当前日期
    │   └─ 从 DB 重新计算 monthlyCost
    │
    └─ 月份不同:
        ├─ monthlyCost = 0 (月累计归零)
        └─ lastMonth = 当前月份
```

### 8.2 Go 引擎内存状态

Go 引擎采用**完全无状态**设计：

| 数据 | 存储位置 | 生命周期 |
|------|---------|---------|
| 内置价格表 | `pricing/default.go` 硬编码 | 编译期确定，不变 |
| 用户自定义价格 | `pricing.json` 文件 | 每次引擎启动时加载 |
| 运行时价格覆盖 | record 命令 stdin JSON **payload** | 单次调用作用域 |
| 预算状态 | DB 实时聚合查询 | 每次调用实时计算 |

**设计理由**：

- 进程级隔离保障正确性：每次子命令启动独立进程，无需考虑状态同步
- 简化故障恢复：进程崩溃无状态丢失
- 自然支持未来常驻服务模式：状态逻辑天然可迁移到内存中维护

---

## 9. 文件布局总览

```
~/.config/opencode/plugins-data/token-monitor/
│
├── token_usage.db              # SQLite 数据库 (主文件)
│   └── 表: token_usage
│       ├── id                 (INTEGER PK)
│       ├── session_id         (TEXT, INDEX)
│       ├── model_name         (TEXT, INDEX)
│       ├── input_tokens       (INTEGER)
│       ├── output_tokens      (INTEGER)
│       ├── output_tokens_cached (INTEGER)
│       ├── cost               (REAL)
│       ├── project_dir        (TEXT, NULLABLE)
│       ├── timestamp          (TEXT, INDEX)
│       └── created_at         (TEXT)
│
├── token_usage.db-wal          # SQLite WAL 日志 (自动管理)
├── token_usage.db-shm          # SQLite WAL 共享内存 (自动管理)
│
├── pricing.json                # 用户自定义价格表 (可选)
│   └── 格式: { "version": 1, "updated_at": "...", "prices": { ... } }
│
└── error.log                   # 错误日志 (可选)
    └── 格式: [ISO时间戳] [ERROR] 描述 —— 详细信息
```

---

## 10. 安全设计

### 10.1 文件权限

| 文件 | 权限 | 说明 |
|------|------|------|
| `token_usage.db` | 600 (rw-------) | 敏感成本数据，仅所有者读写 |
| `token_usage.db-wal` | 600 | SQLite 自动继承主文件权限 |
| `token_usage.db-shm` | 600 | SQLite 自动继承主文件权限 |
| `pricing.json` | 600 | 可包含自定义定价，仅所有者读写 |
| `error.log` | 600 | 可能泄漏路径等信息 |

权限由 Go 引擎在首次创建文件时设置，Unix 系统下通过 `os.OpenFile` 配合 `os.FileMode(0600)` 实现。

### 10.2 数据隔离

- 插件不读取 `opencode.json` 中除 `pluginsConfig.tokenMonitor` 之外的任何配置块
- 数据库文件仅 Go 引擎访问，TS 层不直接连接数据库
- 价格文件仅存储定价数据，不包含 API Key 等敏感凭证

### 10.3 远程更新安全

- 远程价格更新默认使用 HTTPS 协议
- 更新为**手动触发**，不自动拉取，防止意外覆盖
- 用户自定义价格始终拥有最高优先级，远程更新不会覆盖用户手动设置的定价

---

## 11. 性能设计

### 11.1 查询性能目标

| 数据量 | 单条写入 (record) | 聚合查询 (query) | 数据清理 (prune) |
|--------|------------------|-----------------|-----------------|
| 1,000 条 | < 30 ms | < 10 ms | < 50 ms |
| 10,000 条 | < 50 ms | < 30 ms | < 100 ms |
| 100,000 条 | < 100 ms | < 50 ms | < 500 ms |

### 11.2 性能保障措施

- **索引覆盖**：`idx_timestamp` 覆盖所有时间范围查询，避免全表扫描
- **WAL 模式**：读写操作不互相阻塞
- **纯 Go SQLite**：`modernc.org/sqlite` 无 CGO 调用开销
- **聚合优化**：预算查询使用 `COALESCE(SUM(cost), 0.0)` 确保无 NULL 返回，避免应用层额外处理

### 11.3 SQLite 优化参数

```sql
PRAGMA journal_mode=WAL;        -- WAL 模式
PRAGMA synchronous=NORMAL;      -- 平衡性能与安全（WAL 下 NORMAL 已安全）
PRAGMA cache_size=-8000;        -- 8 MB 缓存
PRAGMA temp_store=MEMORY;       -- 临时表存放在内存
PRAGMA busy_timeout=3000;       -- 忙等待 3 秒
```

---

## 12. 版本兼容性

### 12.1 数据库 schema 迁移策略

当前版本为初始发布（schema v1），未来如有 schema 变更：

- **向前兼容**：新版本 Go 引擎读取旧版本数据库时，自动检测 schema 版本并执行迁移
- **迁移方式**：采用增量 SQL 脚本，每个版本对应一个迁移步骤
- **回滚**：不提供自动回滚，建议用户在升级前备份数据库文件

### 12.2 价格文件版本兼容性

`pricing.json` 中的 `version` 字段用于标识文件格式版本：

- version 1：当前设计，格式见第 5.3 节
- 未来版本升级时，Go 引擎检查 `version` 并执行相应解析逻辑
- 版本不匹配时，记录警告日志并尝试兼容解析，不拒绝启动

### 12.3 错误日志格式兼容性

错误日志为纯文本追加写入，格式变更时通过添加新前缀区分，不破坏已有日志的可读性。

---

## 附录 A：数据库初始化 DDL

```sql
-- 数据库初始化完整脚本
-- 由 Go 引擎 db 包在首次运行时执行

PRAGMA journal_mode=WAL;
PRAGMA foreign_keys=ON;
PRAGMA synchronous=NORMAL;
PRAGMA cache_size=-8000;
PRAGMA temp_store=MEMORY;
PRAGMA busy_timeout=3000;

CREATE TABLE IF NOT EXISTS token_usage (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id          TEXT    NOT NULL,
    model_name          TEXT    NOT NULL,
    input_tokens        INTEGER NOT NULL DEFAULT 0,
    output_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens_cached INTEGER NOT NULL DEFAULT 0,
    cost                REAL    NOT NULL DEFAULT 0.0,
    project_dir         TEXT,
    timestamp           TEXT    NOT NULL,
    created_at          TEXT    DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_session   ON token_usage(session_id);
CREATE INDEX IF NOT EXISTS idx_model     ON token_usage(model_name);
CREATE INDEX IF NOT EXISTS idx_timestamp ON token_usage(timestamp);
```

## 附录 B：核心查询 SQL 参考

```sql
-- 当日统计
SELECT COALESCE(SUM(input_tokens), 0)  AS total_input,
       COALESCE(SUM(output_tokens), 0) AS total_output,
       COALESCE(SUM(cost), 0.0)        AS total_cost
FROM token_usage
WHERE date(timestamp) = date('now');

-- 近 7 天按日汇总
SELECT date(timestamp) AS day,
       SUM(input_tokens + output_tokens) AS total_tokens,
       SUM(cost) AS total_cost
FROM token_usage
WHERE timestamp >= datetime('now', '-7 days')
GROUP BY date(timestamp)
ORDER BY day;

-- 按模型统计
SELECT model_name,
       COUNT(*)                    AS session_count,
       SUM(input_tokens)           AS total_input,
       SUM(output_tokens)          AS total_output,
       SUM(cost)                   AS total_cost
FROM token_usage
GROUP BY model_name
ORDER BY total_cost DESC;

-- 清理旧数据
DELETE FROM token_usage
WHERE date(timestamp) < date('now', '-<days> days');

-- 数据库完整性检查
PRAGMA integrity_check;
```

## 附录 C：与概要设计的差异说明

| 序号 | 概要设计描述 | 本设计细化 | 说明 |
|------|-------------|-----------|------|
| 1 | 表结构同原纯 TS 设计，无具体索引描述 | 明确定义 3 个索引及索引策略分析 | 补充索引设计理由 |
| 2 | 使用 WAL 模式 | 增加完整 WAL 参数配置（synchronous、cache_size 等） | 明确优化参数 |
| 3 | 预算状态实时查询 DB | 增加 TS 层内存缓存设计（dailyCost / monthlyCost） | 聚合内存与 DB 两种设计 |
| 4 | 错误日志简要提及 | 定义完整日志格式、触发场景和管理策略 | 补充错误日志规范 |
| 5 | 数据库损坏备份提及 | 增加完整恢复流程图 | 细化容错策略 |
| 6 | 无文件权限说明 | 定义所有文件的权限（600） | 补充安全设计 |
