# OpenCode Token 监控插件 详细设计说明书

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

本文档基于《需求规格说明书 V2.0》、《概要设计说明书 V1.0》、《数据存储设计说明书 V1.0》和《接口设计说明书 V1.0》，对 OpenCode Token 监控插件进行**代码层级的详细设计**。涵盖模块内部结构、类/函数定义、关键算法、流程伪代码、错误处理矩阵、初始化序列等，目标是让开发人员可以直接依据本文档完成编码实现。

### 1.2 适用范围

本文档面向以下读者：

- **Go 开发者**：实现 `cmd/`, `db/`, `pricing/`, `budget/`, `export/` 包的内部逻辑
- **TypeScript 开发者**：实现 `index.ts`, `engine.ts`, `notifier.ts`, `config.ts` 的内部逻辑
- **Code Reviewer**：对照本文档检查实现是否正确
- **QA 工程师**：基于本文档推导测试用例

### 1.3 引用文档

| 文档名称 | 版本 | 说明 |
|---------|------|------|
| 需求规格说明书 | 2.0 | 功能需求 FR-01~FR-21，验收测试 TC-01~TC-08 |
| 概要设计说明书 | 1.0 | 模块划分、架构决策、TS ↔ Go 通信方式 |
| 数据存储设计说明书 | 1.0 | 表结构、索引、WAL 配置、文件布局 |
| 接口设计说明书 | 1.0 | 接口 A~F 的全部输入/输出规范 |

---

## 2. TS 适配层详细设计

### 2.1 模块文件结构

```
ts/
├── index.ts          # 插件入口，注册钩子
├── engine.ts         # Go 引擎调用封装
├── notifier.ts       # 通知系统
└── config.ts         # 配置加载与合并
```

### 2.2 index.ts —— 插件入口

#### 入口函数

```typescript
export function tokenMonitor(input: PluginInput): Hooks;
```

#### 初始化序列

```
tokenMonitor(input)
    │
    ├─ 1. 调用 initConfig(input) → config: TokenMonitorConfig
    │
    ├─ 2. 检查 Go 引擎二进制是否存在
    │      ├─ 不存在 → 输出安装提示，返回空 Hooks（插件静默失效）
    │      └─ 存在 → 继续
    │
    ├─ 3. 调用 engine.query({ budget: true, format: "json" })
    │      ├─ 成功 → 从返回结果初始化 dailyCost / monthlyCost 缓存
    │      └─ 失败 → dailyCost = 0, monthlyCost = 0
    │
    ├─ 4. 缓存 lastDate = today, lastMonth = thisMonth
    │
    └─ 5. 返回 Hooks { event(), command() }
```

#### event 钩子

```typescript
async function event(event: PluginEvent): Promise<void> {
    if (event.type === "session.idle") {
        await handleSessionIdle(event.payload);
    }
    // session.created 当前不处理，预留
}
```

#### handleSessionIdle 函数

```typescript
async function handleSessionIdle(payload: SessionIdlePayload): Promise<void> {
    // ---- 步骤 1: 字段提取与校验 ----
    const summary = payload.summary;
    if (!summary || !summary.usage) {
        console.warn(`[TokenMonitor] Missing summary or usage for session ${payload.id}`);
        return;  // 跳过，不阻塞主流程
    }

    const sessionId = payload.id;
    const modelName = summary.model || "unknown";
    const inputTokens = summary.usage.input_tokens ?? 0;
    const outputTokens = summary.usage.output_tokens ?? 0;
    const outputTokensCached = summary.usage.output_tokens_cached ?? 0;
    const timestamp = new Date().toISOString();

    // ---- 步骤 2: 检查日期变更（缓存归零） ----
    checkDateChange();

    // ---- 步骤 3: 调用 Go 引擎 ----
    const result = await engine.engineRecord({
        session_id: sessionId,
        model: modelName,
        input_tokens: inputTokens,
        output_tokens: outputTokens,
        output_tokens_cached: outputTokensCached,
        project_dir: ctx.directory,
        timestamp,
        pricing: config.pricing,  // 用户自定义价格覆盖
    });

    // ---- 步骤 4: 处理结果 ----
    if (result.status === "ok" && result.cost !== undefined) {
        // 4a. 更新内存缓存
        dailyCost += result.cost;
        monthlyCost += result.cost;

        // 4b. 构造通知
        notifier.info(modelName, inputTokens, outputTokens, outputTokensCached, result.cost);

        if (result.budget) {
            if (result.budget.daily_warning || result.budget.monthly_warning) {
                notifier.warning(result.budget);
            }
            if (result.budget.daily_exceeded || result.budget.monthly_exceeded) {
                notifier.exceeded(result.budget);
                // 桌面通知（可选）
                if (config.notifications.desktop) {
                    notifyDesktop(`Budget exceeded: Daily $${result.budget.daily_cost.toFixed(2)}`);
                }
            }
        }
    } else {
        // 4c. 错误处理
        notifier.error(result.error || "Unknown error recording token usage");
        // 写入本地错误日志
        appendErrorLog(result.error || "Unknown error");
    }
}
```

#### command 钩子

```typescript
async function command(payload: CommandPayload): Promise<string | void> {
    const input = payload.command.trim();

    if (!input.startsWith("/token-stats")) {
        return;  // 不是本插件的命令，跳过
    }

    // 剥离前缀
    const args = input.slice("/token-stats".length).trim();

    // 使用简单解析器（不依赖命令行解析库）
    const parsed = parseArgs(args);

    // ---- 路由 ----
    if (parsed.flags.has("help") || parsed.flags.has("h") || args === "") {
        return showHelp();
    }

    if (parsed.flags.has("budget") || parsed.flags.has("b")) {
        return await engine.engineQuery({ budget: true });
    }

    if (parsed.flags.has("prune-older")) {
        const days = parseInt(parsed.flags.get("prune-older") || "90", 10);
        if (isNaN(days) || days <= 0) {
            return "Error: --prune-older requires a positive integer.";
        }
        // 需要用户确认，此处返回提示由 OpenCode 展示
        const confirmed = await confirmAction(
            `This will delete records older than ${days} days. Type 'yes' to confirm: `
        );
        if (!confirmed) return "Prune cancelled.";
        return await engine.enginePrune(days);
    }

    if (parsed.flags.has("update-prices")) {
        const url = parsed.flags.get("update-prices") || undefined;
        return await engine.enginePriceUpdate(url);
    }

    if (parsed.flags.has("export") || parsed.flags.has("e")) {
        const filename = parsed.flags.get("export") || parsed.flags.get("e") || "auto";
        return await engine.engineQuery({
            today: parsed.flags.has("today") || parsed.flags.has("t"),
            week: parsed.flags.has("week") || parsed.flags.has("w"),
            month: parsed.flags.has("month"),
            all: parsed.flags.has("all") || parsed.flags.has("a"),
            model: parsed.flags.get("model") || parsed.flags.get("m"),
            export: filename,
        });
    }

    // 统计查询
    return await engine.engineQuery({
        today: parsed.flags.has("today") || parsed.flags.has("t"),
        week: parsed.flags.has("week") || parsed.flags.has("w"),
        month: parsed.flags.has("month"),
        all: parsed.flags.has("all") || parsed.flags.has("a"),
        model: parsed.flags.get("model") || parsed.flags.get("m"),
    });
}
```

#### parseArgs 辅助函数

```typescript
interface ParsedArgs {
    flags: Map<string, string | boolean>;
    positional: string[];
}

function parseArgs(input: string): ParsedArgs {
    const flags = new Map<string, string | boolean>();
    const positional: string[] = [];
    const tokens = input.split(/\s+/);

    for (let i = 0; i < tokens.length; i++) {
        const token = tokens[i];

        if (token.startsWith("--")) {
            // --key=value 或 --key value
            const eqIdx = token.indexOf("=");
            if (eqIdx !== -1) {
                flags.set(token.slice(2, eqIdx), token.slice(eqIdx + 1));
            } else {
                const key = token.slice(2);
                // 下一个 token 如果不是 flag，视为值
                if (i + 1 < tokens.length && !tokens[i + 1].startsWith("-")) {
                    flags.set(key, tokens[++i]);
                } else {
                    flags.set(key, true);
                }
            }
        } else if (token.startsWith("-") && token.length === 2) {
            // 短选项: -t, -m, -a
            const key = token.slice(1);
            if (i + 1 < tokens.length && !tokens[i + 1].startsWith("-")) {
                flags.set(key, tokens[++i]);
            } else {
                flags.set(key, true);
            }
        } else {
            positional.push(token);
        }
    }

    return { flags, positional };
}
```

#### checkDateChange 函数

```typescript
function checkDateChange(): void {
    const now = new Date();
    const todayStr = now.toISOString().slice(0, 10);       // "2026-05-18"
    const monthStr = now.toISOString().slice(0, 7);        // "2026-05"

    if (todayStr !== lastDate) {
        dailyCost = 0;
        lastDate = todayStr;
    }

    if (monthStr !== lastMonth) {
        monthlyCost = 0;
        lastMonth = monthStr;
        // 月份变更时从 DB 重新计算当月累计（因为可能跨天未更新）
        engine.engineQuery({ budget: true, format: "json" })
            .then(result => { /* 更新 monthlyCost */ })
            .catch(() => {});
    }
}
```

### 2.3 engine.ts —— Go 引擎调用封装

#### 类型定义

```typescript
// ---- 输入类型 ----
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

interface QueryOptions {
    today?: boolean;
    week?: boolean;
    month?: boolean;
    all?: boolean;
    budget?: boolean;
    model?: string;
    export?: string;          // "auto" | 文件路径
    format?: "text" | "json"; // 默认 "text"
}

// ---- 输出类型 ----
interface RecordOutput {
    status: "ok" | "error";
    record_id?: number;
    cost?: number;
    budget?: BudgetStatus;
    error?: string;
}

interface BudgetStatus {
    daily_cost: number;
    daily_limit: number;
    daily_warning: boolean;
    daily_exceeded: boolean;
    monthly_cost: number;
    monthly_limit: number;
    monthly_warning: boolean;
    monthly_exceeded: boolean;
}

interface QueryOutput {
    status: "ok" | "error";
    text: string;              // 格式化文本输出
    data?: any;                // format=json 时的结构化数据
    error?: string;
}
```

#### 核心方法

```typescript
/**
 * 调用 Go 引擎的 record 子命令
 * @param input - 记录输入
 * @returns 记录结果（含成本与预算状态）
 */
async function engineRecord(input: RecordInput): Promise<RecordOutput> {
    const jsonInput = JSON.stringify(input);

    // 通过 ctx.$ 启动 Go 子进程
    // 实际调用: echo '<json>' | token-monitor-engine record
    const { stdout, stderr, exitCode } = await ctx.$
        .`echo ${jsonInput} | token-monitor-engine record`
        .quiet();  // 抑制默认输出

    if (exitCode !== 0) {
        return {
            status: "error",
            error: stderr || `Process exited with code ${exitCode}`,
        };
    }

    try {
        return JSON.parse(stdout) as RecordOutput;
    } catch (e) {
        return {
            status: "error",
            error: `Failed to parse engine output: ${e}`,
        };
    }
}

/**
 * 调用 Go 引擎的 query 子命令
 * @param options - 查询选项
 * @returns 格式化输出文本
 */
async function engineQuery(options: QueryOptions): Promise<string> {
    const args = buildQueryArgs(options);
    const command = `token-monitor-engine query ${args}`;

    const { stdout, stderr, exitCode } = await ctx.$
        .`${command}`
        .quiet();

    if (exitCode !== 0) {
        return `Error: ${stderr || `Process exited with code ${exitCode}`}`;
    }

    return stdout.trim();
}

/**
 * 构建 query 子命令参数
 */
function buildQueryArgs(options: QueryOptions): string {
    const parts: string[] = [];
    if (options.today)    parts.push("--today");
    if (options.week)     parts.push("--week");
    if (options.month)    parts.push("--month");
    if (options.all)      parts.push("--all");
    if (options.budget)   parts.push("--budget");
    if (options.model)    parts.push(`--model ${options.model}`);
    if (options.export)   parts.push(`--export ${options.export}`);
    if (options.format)   parts.push(`--format ${options.format}`);
    return parts.join(" ");
}

/**
 * 调用 Go 引擎的 prune 子命令
 * @param days - 保留天数，删除更早的记录
 */
async function enginePrune(days: number): Promise<string> {
    const { stdout, stderr, exitCode } = await ctx.$
        .`token-monitor-engine prune ${days}`
        .quiet();

    if (exitCode !== 0) {
        return `Error: ${stderr || `Process exited with code ${exitCode}`}`;
    }
    return stdout.trim();
}

/**
 * 调用 Go 引擎的 price-update 子命令
 * @param url - 远程价格 URL（可选）
 */
async function enginePriceUpdate(url?: string): Promise<string> {
    const cmd = url
        ? `token-monitor-engine price-update '${url}'`
        : `token-monitor-engine price-update`;

    const { stdout, stderr, exitCode } = await ctx.$
        .`${cmd}`
        .quiet();

    if (exitCode !== 0) {
        return `Error: ${stderr || `Process exited with code ${exitCode}`}`;
    }
    return stdout.trim();
}
```

### 2.4 notifier.ts —— 通知系统

#### 通知级别枚举

```typescript
enum NoticeLevel {
    INFO    = "info",
    WARNING = "warning",
    EXCEEDED = "exceeded",
    ERROR   = "error",
}
```

#### 核心函数

```typescript
class Notifier {
    private enabled: boolean;
    private level: NoticeLevel;

    constructor(config: TokenMonitorConfig) {
        this.enabled = config.notifications?.enabled ?? true;
        this.level = config.notifications?.level ?? "info";
    }

    /**
     * 输出 INFO 通知
     */
    info(model: string, input: number, output: number, outputCached: number, cost: number): void {
        if (!this.enabled || !this.shouldOutput(NoticeLevel.INFO)) return;

        const cachedPart = outputCached > 0
            ? ` (缓存: ${formatNumber(outputCached)})`
            : "";

        const msg = [
            `🔹 [TokenMonitor]`,
            `Model: ${model}`,
            `| Input: ${formatNumber(input)} tokens`,
            `| Output: ${formatNumber(output)}${cachedPart} tokens`,
            `| Cost: $${cost.toFixed(6)}`,
        ].join(" ");

        console.log(msg);
    }

    /**
     * 输出 WARNING 通知
     */
    warning(budget: BudgetStatus): void {
        if (!this.enabled || !this.shouldOutput(NoticeLevel.WARNING)) return;

        const warnings: string[] = [];
        if (budget.daily_warning) {
            warnings.push(
                `Daily budget at ${Math.round(budget.daily_cost / budget.daily_limit * 100)}%` +
                ` ($${budget.daily_cost.toFixed(2)}/$${budget.daily_limit.toFixed(2)})`
            );
        }
        if (budget.monthly_warning) {
            warnings.push(
                `Monthly budget at ${Math.round(budget.monthly_cost / budget.monthly_limit * 100)}%` +
                ` ($${budget.monthly_cost.toFixed(2)}/$${budget.monthly_limit.toFixed(2)})`
            );
        }

        for (const w of warnings) {
            console.log(`⚠️ [TokenMonitor] ${w}`);
        }
    }

    /**
     * 输出 EXCEEDED 通知
     */
    exceeded(budget: BudgetStatus): void {
        if (!this.enabled || !this.shouldOutput(NoticeLevel.EXCEEDED)) return;

        if (budget.daily_exceeded) {
            console.log(
                `❌ [TokenMonitor] Daily budget exceeded!` +
                ` ($${budget.daily_cost.toFixed(2)}/$${budget.daily_limit.toFixed(2)})`
            );
        }
        if (budget.monthly_exceeded) {
            console.log(
                `❌ [TokenMonitor] Monthly budget exceeded!` +
                ` ($${budget.monthly_cost.toFixed(2)}/$${budget.monthly_limit.toFixed(2)})`
            );
        }
    }

    /**
     * 输出 ERROR 通知（写入 stderr）
     */
    error(message: string): void {
        if (!this.enabled || !this.shouldOutput(NoticeLevel.ERROR)) return;
        console.error(`❌ [TokenMonitor] ${message}`);
    }

    private shouldOutput(level: NoticeLevel): boolean {
        const levels = [NoticeLevel.INFO, NoticeLevel.WARNING, NoticeLevel.EXCEEDED, NoticeLevel.ERROR];
        const minIndex = levels.indexOf(this.level);
        const currentIndex = levels.indexOf(level);
        return currentIndex >= minIndex;
    }
}

/**
 * 格式化数字（千分位）
 */
function formatNumber(n: number): string {
    return n.toLocaleString("en-US");
}
```

#### 桌面通知函数

```typescript
async function notifyDesktop(message: string): Promise<void> {
    try {
        if (process.platform === "darwin") {
            const escaped = message.replace(/"/g, '\\"');
            await ctx.$
                .`osascript -e 'display notification "${escaped}" with title "OpenCode Token Monitor"'`
                .quiet();
        } else if (process.platform === "linux") {
            await ctx.$
                .`notify-send "OpenCode Token Monitor" "${message}"`
                .quiet();
        }
        // Windows: 当前版本不支持桌面通知
    } catch {
        // 静默退化——不抛异常，不输出
    }
}
```

### 2.5 config.ts —— 配置管理

#### 默认配置常量

```typescript
const DEFAULT_CONFIG: TokenMonitorConfig = {
    notifications: {
        enabled: true,
        desktop: false,
        level: "info",
    },
    budget: {
        daily_limit: 1.00,
        monthly_limit: 20.00,
    },
    pricing: {},
    data: {
        prune_days: 90,
    },
    updates: {
        price_url: "https://raw.githubusercontent.com/community/token-monitor-prices/main/prices.json",
    },
};
```

#### 类型定义

```typescript
interface TokenMonitorConfig {
    notifications: {
        enabled: boolean;
        desktop: boolean;
        level: "info" | "warning" | "error";
    };
    budget: {
        daily_limit: number;
        monthly_limit: number;
    };
    pricing: Record<string, { input: number; output: number } | null>;
    data: {
        prune_days: number;
    };
    updates: {
        price_url: string;
    };
}
```

#### 配置加载函数

```typescript
/**
 * 从 opencode.json 加载配置，与默认配置合并
 * @param input - PluginInput（包含 opencodeConfig）
 * @returns 合并后的配置
 */
function initConfig(input: PluginInput): TokenMonitorConfig {
    const userConfig = input.opencodeConfig?.pluginsConfig?.tokenMonitor ?? {};

    // 深度合并，用户配置覆盖默认值
    const config: TokenMonitorConfig = deepMerge(DEFAULT_CONFIG, userConfig);

    // 验证与修复
    if (config.budget.daily_limit <= 0) {
        console.warn("[TokenMonitor] Invalid daily_limit, using default $1.00");
        config.budget.daily_limit = DEFAULT_CONFIG.budget.daily_limit;
    }
    if (config.budget.monthly_limit <= 0) {
        console.warn("[TokenMonitor] Invalid monthly_limit, using default $20.00");
        config.budget.monthly_limit = DEFAULT_CONFIG.budget.monthly_limit;
    }
    if (config.data.prune_days <= 0) {
        console.warn("[TokenMonitor] Invalid prune_days, using default 90");
        config.data.prune_days = DEFAULT_CONFIG.data.prune_days;
    }

    return config;
}

/**
 * 简单深度合并（浅层 clone + 覆盖）
 * 只处理两层嵌套，符合当前配置结构
 */
function deepMerge<T extends Record<string, any>>(base: T, override: Partial<T>): T {
    const result = { ...base };

    for (const key of Object.keys(override)) {
        const baseVal = base[key];
        const overrideVal = override[key];

        if (
            typeof baseVal === "object" && baseVal !== null &&
            typeof overrideVal === "object" && overrideVal !== null &&
            !Array.isArray(baseVal) && !Array.isArray(overrideVal)
        ) {
            result[key] = { ...baseVal, ...overrideVal };
        } else if (overrideVal !== undefined) {
            result[key] = overrideVal;
        }
    }

    return result;
}
```

---

## 3. Go 引擎详细设计

### 3.1 模块文件结构

```
cmd/
├── main.go                  # 入口：子命令路由
├── record/
│   └── record.go            # record 子命令实现
├── query/
│   └── query.go             # query 子命令实现
├── prune/
│   └── prune.go             # prune 子命令实现
└── price/
    └── price.go             # price-update 子命令实现

internal/
├── db/
│   ├── db.go                # 数据库初始化、连接管理
│   ├── migrate.go           # Schema 迁移
│   └── dao.go               # CRUD 方法
├── pricing/
│   ├── default.go           # 内置价格表
│   ├── match.go             # 模型名匹配算法
│   └── merge.go             # 价格合并逻辑
├── budget/
│   └── budget.go            # 预算计算
├── export/
│   └── csv.go               # CSV 导出
└── engine/
    └── types.go             # 共享类型定义

go.mod
go.sum
```

### 3.2 入口 main.go

```go
package main

import (
    "flag"
    "fmt"
    "os"
)

const Version = "1.0.0"
const ProtocolVersion = 1

func main() {
    if len(os.Args) < 2 {
        printUsage()
        os.Exit(1)
    }

    switch os.Args[1] {
    case "record":
        cmdRecord()
    case "query":
        cmdQuery()
    case "prune":
        cmdPrune()
    case "price-update":
        cmdPriceUpdate()
    case "--version", "-v":
        fmt.Printf("token-monitor-engine v%s (protocol v%d)\n", Version, ProtocolVersion)
    default:
        fmt.Fprintf(os.Stderr, "Unknown command: %s\n", os.Args[1])
        printUsage()
        os.Exit(1)
    }
}

func printUsage() {
    fmt.Fprint(os.Stderr, `Usage:
  token-monitor-engine record              Record token usage (reads JSON from stdin)
  token-monitor-engine query [flags]       Query usage statistics
  token-monitor-engine prune <days>        Delete records older than N days
  token-monitor-engine price-update [url]  Update price table from remote URL
  token-monitor-engine --version           Show version info
`)
}
```

### 3.3 cmd/record —— 记录子命令

```go
package main

import (
    "bufio"
    "encoding/json"
    "fmt"
    "os"
    
    "token-monitor-engine/internal/db"
    "token-monitor-engine/internal/pricing"
    "token-monitor-engine/internal/budget"
)

type RecordInput struct {
    ProtocolVersion    int                                `json:"protocol_version,omitempty"`
    SessionID          string                             `json:"session_id"`
    Model              string                             `json:"model"`
    InputTokens        int64                              `json:"input_tokens"`
    OutputTokens       int64                              `json:"output_tokens"`
    OutputTokensCached int64                              `json:"output_tokens_cached,omitempty"`
    ProjectDir         string                             `json:"project_dir,omitempty"`
    Timestamp          string                             `json:"timestamp"`
    Pricing            map[string]pricing.PriceEntry      `json:"pricing,omitempty"`
}

type RecordOutput struct {
    Status   string         `json:"status"`
    RecordID int64          `json:"record_id,omitempty"`
    Cost     float64        `json:"cost,omitempty"`
    Budget   *budget.Status `json:"budget,omitempty"`
    Error    string         `json:"error,omitempty"`
}

func cmdRecord() {
    // 1. 读取 stdin JSON
    scanner := bufio.NewScanner(os.Stdin)
    if !scanner.Scan() {
        writeError("stdin read failed: " + scanner.Err().Error())
        return
    }

    var input RecordInput
    if err := json.Unmarshal([]byte(scanner.Text()), &input); err != nil {
        writeError("invalid JSON: " + err.Error())
        return
    }

    // 2. 输入校验
    if input.SessionID == "" {
        writeError("session_id is required")
        return
    }
    if input.Model == "" {
        input.Model = "unknown"
    }
    if input.InputTokens < 0 || input.OutputTokens < 0 {
        writeError("token count must be non-negative")
        return
    }

    // 3. 打开数据库 (WAL 模式，自动创建)
    database, err := db.Open()
    if err != nil {
        writeError("failed to open database: " + err.Error())
        return
    }
    defer database.Close()

    // 4. 价格匹配 & 成本计算
    matcher := pricing.NewMatcher()
    matcher.MergeRuntime(input.Pricing) // 应用运行时价格覆盖
    cost := matcher.CalculateCost(input.Model, input.InputTokens, input.OutputTokens, input.OutputTokensCached)

    // 5. 插入记录
    recordID, err := database.InsertUsage(db.UsageRecord{
        SessionID:          input.SessionID,
        ModelName:          input.Model,
        InputTokens:        input.InputTokens,
        OutputTokens:       input.OutputTokens,
        OutputTokensCached: input.OutputTokensCached,
        Cost:               cost,
        ProjectDir:         input.ProjectDir,
        Timestamp:          input.Timestamp,
    })
    if err != nil {
        // 重试一次
        recordID, err = database.InsertUsage(db.UsageRecord{
            SessionID:          input.SessionID,
            ModelName:          input.Model,
            InputTokens:        input.InputTokens,
            OutputTokens:       input.OutputTokens,
            OutputTokensCached: input.OutputTokensCached,
            Cost:               cost,
            ProjectDir:         input.ProjectDir,
            Timestamp:          input.Timestamp,
        })
        if err != nil {
            writeError("failed to insert record: " + err.Error())
            return
        }
    }

    // 6. 查询预算状态
    budgetCalc := budget.NewCalculator(database)
    status, err := budgetCalc.GetStatus()
    if err != nil {
        writeError("failed to query budget: " + err.Error())
        return
    }

    // 7. 输出结果
    output := RecordOutput{
        Status:   "ok",
        RecordID: recordID,
        Cost:     cost,
        Budget:   status,
    }
    writeJSON(output)
}

func writeJSON(v interface{}) {
    data, _ := json.Marshal(v)
    fmt.Println(string(data))
}

func writeError(msg string) {
    output := RecordOutput{Status: "error", Error: msg}
    writeJSON(output)
}
```

### 3.4 cmd/query —— 查询子命令

```go
package main

import (
    "flag"
    "fmt"
    "os"
    "time"
    
    "token-monitor-engine/internal/budget"
    "token-monitor-engine/internal/db"
    "token-monitor-engine/internal/export"
)

func cmdQuery() {
    fs := flag.NewFlagSet("query", flag.ExitOnError)

    today := fs.Bool("today", false, "Today's usage")
    week := fs.Bool("week", false, "Last 7 days trend")
    month := fs.Bool("month", false, "This month summary")
    all := fs.Bool("all", false, "All-time total")
    budgetFlag := fs.Bool("budget", false, "Budget status")
    model := fs.String("model", "", "Filter by model name")
    exportFlag := fs.String("export", "", "Export to CSV (auto or filepath)")
    formatFlag := fs.String("format", "text", "Output format: text|json")

    fs.Parse(os.Args[2:])

    database, err := db.Open()
    if err != nil {
        fmt.Fprintf(os.Stderr, "Error: %v\n", err)
        os.Exit(1)
    }
    defer database.Close()

    // 确定作用域
    var records []db.UsageRecord
    var queryType string

    switch {
    case *today:
        records, err = database.QueryByDate(time.Now().Format("2006-01-02"))
        queryType = "today"
    case *week:
        records, err = database.QueryLastDays(7)
        queryType = "week"
    case *month:
        records, err = database.QueryByMonth(time.Now().Format("2006-01"))
        queryType = "month"
    case *budgetFlag:
        outputBudget(database, *formatFlag)
        return
    default:
        records, err = database.QueryAll()
        queryType = "all"
    }

    if err != nil {
        fmt.Fprintf(os.Stderr, "Query error: %v\n", err)
        os.Exit(1)
    }

    // 按模型筛选
    if *model != "" {
        records = filterByModel(records, *model)
    }

    // 导出或输出
    if *exportFlag != "" {
        filename := *exportFlag
        if filename == "auto" {
            filename = fmt.Sprintf("token_usage_%s.csv", time.Now().Format("2006-01-02_150405"))
        }
        count, err := export.ToCSV(records, filename)
        if err != nil {
            fmt.Fprintf(os.Stderr, "Export error: %v\n", err)
            os.Exit(1)
        }
        fmt.Printf("Exported %d records to %s\n", count, filename)
        return
    }

    // 格式化输出
    switch *formatFlag {
    case "json":
        outputJSON(records, queryType)
    default:
        outputText(records, queryType)
    }
}
```

### 3.5 cmd/prune —— 清理子命令

```go
package main

import (
    "fmt"
    "os"
    "strconv"

    "token-monitor-engine/internal/db"
)

func cmdPrune() {
    if len(os.Args) < 3 {
        fmt.Fprintln(os.Stderr, "Usage: token-monitor-engine prune <days>")
        os.Exit(1)
    }

    days, err := strconv.Atoi(os.Args[2])
    if err != nil || days <= 0 {
        fmt.Fprintln(os.Stderr, "Error: days must be a positive integer")
        os.Exit(1)
    }

    database, err := db.Open()
    if err != nil {
        fmt.Fprintf(os.Stderr, "Error: %v\n", err)
        os.Exit(1)
    }
    defer database.Close()

    count, err := database.DeleteOlderThan(days)
    if err != nil {
        fmt.Fprintf(os.Stderr, "Error: %v\n", err)
        os.Exit(1)
    }

    if count > 0 {
        fmt.Printf("Pruned %d records older than %d days.\n", count, days)
    } else {
        fmt.Printf("No records older than %d days found.\n", days)
    }
}
```

### 3.6 cmd/price —— 价格更新子命令

```go
package main

import (
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "os"
    "path/filepath"
    "time"

    "token-monitor-engine/internal/pricing"
)

const defaultPriceURL = "https://raw.githubusercontent.com/community/token-monitor-prices/main/prices.json"

type RemotePriceFile struct {
    Version   int                           `json:"version"`
    UpdatedAt string                        `json:"updated_at,omitempty"`
    Prices    map[string]pricing.PriceEntry  `json:"prices"`
}

func cmdPriceUpdate() {
    url := defaultPriceURL
    if len(os.Args) >= 3 && os.Args[2] != "" {
        url = os.Args[2]
    }

    // 1. HTTP GET
    client := &http.Client{Timeout: 10 * time.Second}
    resp, err := client.Get(url)
    if err != nil {
        fmt.Fprintf(os.Stderr, "Failed to fetch remote prices: %v\n", err)
        os.Exit(1)
    }
    defer resp.Body.Close()

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        fmt.Fprintf(os.Stderr, "Failed to read response: %v\n", err)
        os.Exit(1)
    }

    var remote RemotePriceFile
    if err := json.Unmarshal(body, &remote); err != nil {
        fmt.Fprintf(os.Stderr, "Invalid JSON from remote: %v\n", err)
        os.Exit(1)
    }

    // 2. 读取本地用户自定义价格
    userPrices := loadUserPrices()

    // 3. 合并
    matcher := pricing.NewMatcher()
    updatedCount := matcher.MergeRemote(remote.Prices, userPrices)

    // 4. 写回本地文件
    mergedPrices := matcher.GetAllPrices()
    saveUserPrices(mergedPrices)

    // 5. 输出结果
    fmt.Printf("Updated %d prices", updatedCount)
    if len(userPrices) > 0 {
        preserved := countOverrides(userPrices, mergedPrices)
        fmt.Printf(", %d user override%s preserved.\n", preserved, plural(preserved))
    } else {
        fmt.Println(".")
    }
}

// loadUserPrices 读取本地 pricing.json
func loadUserPrices() map[string]pricing.PriceEntry {
    path := filepath.Join(dataDir(), "pricing.json")
    data, err := os.ReadFile(path)
    if err != nil {
        return nil
    }

    var file pricing.UserPriceFile
    if err := json.Unmarshal(data, &file); err != nil {
        return nil
    }
    return file.Prices
}

// saveUserPrices 保存合并后的定价到 pricing.json
func saveUserPrices(prices map[string]pricing.PriceEntry) {
    path := filepath.Join(dataDir(), "pricing.json")
    file := pricing.UserPriceFile{
        Version:   1,
        UpdatedAt: time.Now().UTC().Format(time.RFC3339),
        Prices:    prices,
    }

    data, _ := json.MarshalIndent(file, "", "  ")
    os.WriteFile(path, data, 0600)
}

func dataDir() string {
    dir := filepath.Join(os.Getenv("HOME"), ".config/opencode/plugins-data/token-monitor")
    os.MkdirAll(dir, 0700)
    return dir
}

func countOverrides(user, merged map[string]pricing.PriceEntry) int {
    count := 0
    for k, v := range user {
        if mv, ok := merged[k]; ok && mv == v {
            count++
        }
    }
    return count
}

func plural(n int) string {
    if n > 1 { return "s" }
    return ""
}
```

### 3.7 internal/db/ —— 数据库层

#### db.go —— 连接管理

```go
package db

import (
    "database/sql"
    "fmt"
    "os"
    "path/filepath"

    _ "modernc.org/sqlite"
)

type Database struct {
    *sql.DB
}

func Open() (*Database, error) {
    dbPath := getDBPath()

    // 确保目录存在
    dir := filepath.Dir(dbPath)
    if err := os.MkdirAll(dir, 0700); err != nil {
        return nil, fmt.Errorf("create db dir: %w", err)
    }

    db, err := sql.Open("sqlite", dbPath)
    if err != nil {
        return nil, fmt.Errorf("open db: %w", err)
    }

    // 设置 SQLite PRAGMA
    pragmas := []string{
        "PRAGMA journal_mode=WAL",
        "PRAGMA synchronous=NORMAL",
        "PRAGMA cache_size=-8000",      // 8 MB cache
        "PRAGMA temp_store=MEMORY",
        "PRAGMA busy_timeout=3000",     // 3s busy wait
        "PRAGMA foreign_keys=ON",
    }

    for _, p := range pragmas {
        if _, err := db.Exec(p); err != nil {
            db.Close()
            return nil, fmt.Errorf("pragma %s: %w", p, err)
        }
    }

    // 创建表（如不存在）
    if err := migrate(db); err != nil {
        db.Close()
        return nil, fmt.Errorf("migrate: %w", err)
    }

    // 文件权限 600
    os.Chmod(dbPath, 0600)

    return &Database{db}, nil
}

func getDBPath() string {
    home, _ := os.UserHomeDir()
    return filepath.Join(home, ".config/opencode/plugins-data/token-monitor/token_usage.db")
}

func (d *Database) Close() error {
    return d.DB.Close()
}
```

#### migrate.go —— Schema 迁移

```go
package db

import "database/sql"

func migrate(db *sql.DB) error {
    // 当前版本仅为 schema v1
    schema := `
    CREATE TABLE IF NOT EXISTS token_usage (
        id            INTEGER PRIMARY KEY AUTOINCREMENT,
        session_id    TEXT    NOT NULL,
        model_name    TEXT    NOT NULL,
        input_tokens  INTEGER NOT NULL DEFAULT 0,
        output_tokens INTEGER NOT NULL DEFAULT 0,
        cost          REAL    NOT NULL DEFAULT 0.0,
        project_dir   TEXT,
        timestamp     TEXT    NOT NULL,
        created_at    TEXT    DEFAULT (datetime('now'))
    );

    CREATE INDEX IF NOT EXISTS idx_session   ON token_usage(session_id);
    CREATE INDEX IF NOT EXISTS idx_model     ON token_usage(model_name);
    CREATE INDEX IF NOT EXISTS idx_timestamp ON token_usage(timestamp);
    `

    _, err := db.Exec(schema)
    return err
}
```

#### dao.go —— CRUD 方法

```go
package db

import "database/sql"

type UsageRecord struct {
    ID                 int64
    SessionID          string
    ModelName          string
    InputTokens        int64
    OutputTokens       int64
    OutputTokensCached int64
    Cost               float64
    ProjectDir         sql.NullString
    Timestamp          string
    CreatedAt          string
}

// InsertUsage 插入一条使用记录，返回自增 ID
func (d *Database) InsertUsage(r UsageRecord) (int64, error) {
    result, err := d.DB.Exec(`
        INSERT INTO token_usage (session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
        r.SessionID, r.ModelName, r.InputTokens, r.OutputTokens, r.OutputTokensCached, r.Cost, r.ProjectDir, r.Timestamp,
    )
    if err != nil {
        return 0, err
    }
    return result.LastInsertId()
}

// QueryByDate 查询指定日期的记录（日期格式: 2006-01-02）
func (d *Database) QueryByDate(date string) ([]UsageRecord, error) {
    rows, err := d.DB.Query(`
        SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
        FROM token_usage
        WHERE date(timestamp) = date(?)
        ORDER BY timestamp`, date)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    return scanRecords(rows)
}

// QueryLastDays 查询最近 N 天的记录
func (d *Database) QueryLastDays(n int) ([]UsageRecord, error) {
    rows, err := d.DB.Query(`
        SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
        FROM token_usage
        WHERE timestamp >= datetime('now', ?)
        ORDER BY timestamp`, fmt.Sprintf("-%d days", n))
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    return scanRecords(rows)
}

// QueryByMonth 查询指定月份（格式: 2006-01）
func (d *Database) QueryByMonth(month string) ([]UsageRecord, error) {
    rows, err := d.DB.Query(`
        SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
        FROM token_usage
        WHERE strftime('%Y-%m', timestamp) = ?
        ORDER BY timestamp`, month)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    return scanRecords(rows)
}

// QueryAll 查询全部记录
func (d *Database) QueryAll() ([]UsageRecord, error) {
    rows, err := d.DB.Query(`
        SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
        FROM token_usage
        ORDER BY timestamp`)
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    return scanRecords(rows)
}

// SumCostByDate 按日期求和成本
func (d *Database) SumCostByDate(date string) (float64, error) {
    var total sql.NullFloat64
    err := d.DB.QueryRow(`
        SELECT COALESCE(SUM(cost), 0.0)
        FROM token_usage
        WHERE date(timestamp) = date(?)`, date).Scan(&total)
    return total.Float64, err
}

// SumCostByMonth 按月求和成本
func (d *Database) SumCostByMonth(month string) (float64, error) {
    var total sql.NullFloat64
    err := d.DB.QueryRow(`
        SELECT COALESCE(SUM(cost), 0.0)
        FROM token_usage
        WHERE strftime('%Y-%m', timestamp) = ?`, month).Scan(&total)
    return total.Float64, err
}

// DeleteOlderThan 删除 N 天前的记录，返回删除条数
func (d *Database) DeleteOlderThan(days int) (int64, error) {
    result, err := d.DB.Exec(`
        DELETE FROM token_usage
        WHERE date(timestamp) < date('now', ?)`, fmt.Sprintf("-%d days", days))
    if err != nil {
        return 0, err
    }
    return result.RowsAffected()
}

// CheckIntegrity 执行 integrity_check
func (d *Database) CheckIntegrity() error {
    var result string
    err := d.DB.QueryRow("PRAGMA integrity_check").Scan(&result)
    if err != nil {
        return err
    }
    if result != "ok" {
        return fmt.Errorf("integrity check failed: %s", result)
    }
    return nil
}

func scanRecords(rows *sql.Rows) ([]UsageRecord, error) {
    var records []UsageRecord
    for rows.Next() {
        var r UsageRecord
        if err := rows.Scan(
            &r.ID, &r.SessionID, &r.ModelName,
            &r.InputTokens, &r.OutputTokens, &r.OutputTokensCached, &r.Cost,
            &r.ProjectDir, &r.Timestamp, &r.CreatedAt,
        ); err != nil {
            return nil, err
        }
        records = append(records, r)
    }
    return records, rows.Err()
}
```

### 3.8 internal/pricing/ —— 定价引擎

#### default.go —— 内置价格表

```go
package pricing

// PriceEntry 表示一个模型的定价（每 1K tokens 的美元价格）
type PriceEntry struct {
    Input        float64 `json:"input"`                   // 输入 Token 价格
    Output       float64 `json:"output"`                  // 输出 Token 价格（未命中缓存）
    OutputCached float64 `json:"output_cached,omitempty"` // 输出 Token 价格（命中缓存），可选
}

// DefaultPrices 内置价格表
var DefaultPrices = map[string]PriceEntry{
    "gpt-4o":            {Input: 5.0, Output: 15.0, OutputCached: 7.5},
    "gpt-4o-mini":       {Input: 0.15, Output: 0.6, OutputCached: 0.3},
    "claude-3.5-sonnet": {Input: 3.0, Output: 15.0},
    "deepseek-chat":     {Input: 0.14, Output: 0.28},
}

// UserPriceFile 用户价格文件结构
type UserPriceFile struct {
    Version   int                    `json:"version"`
    UpdatedAt string                 `json:"updated_at,omitempty"`
    Prices    map[string]PriceEntry  `json:"prices"`
}
```

#### match.go —— 模型名匹配与成本计算

```go
package pricing

import (
    "regexp"
    "strings"
)

var dateSuffixRE = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)

// Matcher 处理模型名到价格的匹配
type Matcher struct {
    builtin  map[string]PriceEntry
    runtime  map[string]PriceEntry
}

func NewMatcher() *Matcher {
    // 深拷贝内置价格
    builtin := make(map[string]PriceEntry, len(DefaultPrices))
    for k, v := range DefaultPrices {
        builtin[k] = v
    }
    return &Matcher{
        builtin: builtin,
        runtime: make(map[string]PriceEntry),
    }
}

// MergeRuntime 合并运行时价格覆盖（来自 TS 层）
func (m *Matcher) MergeRuntime(prices map[string]PriceEntry) {
    if prices == nil {
        return
    }
    for k, v := range prices {
        m.runtime[k] = v
    }
}

// MatchPrice 匹配模型名对应的价格
// 返回 (priceEntry, found)
func (m *Matcher) MatchPrice(modelName string) (PriceEntry, bool) {
    // 1. 运行时覆盖（优先级最高）
    if p, ok := m.runtime[modelName]; ok {
        return p, true
    }

    // 2. 精确匹配内置
    if p, ok := m.builtin[modelName]; ok {
        return p, true
    }

    // 3. 前缀匹配：去除日期后缀
    stripped := dateSuffixRE.ReplaceAllString(modelName, "")
    if stripped != modelName {
        if p, ok := m.runtime[stripped]; ok {
            return p, true
        }
        if p, ok := m.builtin[stripped]; ok {
            return p, true
        }
    }

    return PriceEntry{}, false
}

// CalculateCost 计算某次会话的成本
// outputTokensCached 为命中缓存的输出 Token 数，输出成本拆分为缓存命中 + 未命中两部分计费
// 未定价模型返回 0.0
func (m *Matcher) CalculateCost(modelName string, inputTokens, outputTokens, outputTokensCached int64) float64 {
    price, found := m.MatchPrice(modelName)
    if !found {
        return 0.0
    }

    inputCost := float64(inputTokens) / 1000.0 * price.Input

    uncachedTokens := outputTokens - outputTokensCached
    if uncachedTokens < 0 {
        uncachedTokens = 0 // 防御：缓存数 > 总数时按全部缓存计
    }
    outputUncachedCost := float64(uncachedTokens) / 1000.0 * price.Output

    // output_cached 价格可选，未设置时等同 output 价格
    outputCachedPrice := price.Output
    if price.OutputCached > 0 {
        outputCachedPrice = price.OutputCached
    }
    outputCachedCost := float64(outputTokensCached) / 1000.0 * outputCachedPrice

    return inputCost + outputUncachedCost + outputCachedCost
}

// IsPriced 检查模型是否有定价
func (m *Matcher) IsPriced(modelName string) bool {
    _, found := m.MatchPrice(modelName)
    return found
}
```

#### merge.go —— 价格合并逻辑

```go
package pricing

// MergeRemote 合并远程价格，返回更新的条目数
// userPrices 为用户自定义价格（最高优先级）
func (m *Matcher) MergeRemote(remote, userPrices map[string]PriceEntry) int {
    updatedCount := 0

    for model, price := range remote {
        // 跳过用户自定义的覆盖
        if _, isUserOverride := userPrices[model]; isUserOverride {
            continue
        }

        // 更新或新增
        if existing, exists := m.builtin[model]; !exists || existing != price {
            m.builtin[model] = price
            updatedCount++
        }
    }

    // 重新应用用户自定义（确保不被远程覆盖）
    for model, price := range userPrices {
        if existing, ok := m.builtin[model]; !ok || existing != price {
            m.builtin[model] = price
            // 注意：用户覆盖不计入 updatedCount
        }
    }

    return updatedCount
}

// GetAllPrices 返回所有价格（内置 + 用户覆盖）
func (m *Matcher) GetAllPrices() map[string]PriceEntry {
    result := make(map[string]PriceEntry, len(m.builtin)+len(m.runtime))
    for k, v := range m.builtin {
        result[k] = v
    }
    for k, v := range m.runtime {
        result[k] = v
    }
    return result
}
```

### 3.9 internal/budget/ —— 预算计算

```go
package budget

import (
    "time"

    "token-monitor-engine/internal/db"
)

type Status struct {
    DailyCost        float64 `json:"daily_cost"`
    DailyLimit       float64 `json:"daily_limit"`
    DailyWarning     bool    `json:"daily_warning"`
    DailyExceeded    bool    `json:"daily_exceeded"`
    MonthlyCost      float64 `json:"monthly_cost"`
    MonthlyLimit     float64 `json:"monthly_limit"`
    MonthlyWarning   bool    `json:"monthly_warning"`
    MonthlyExceeded  bool    `json:"monthly_exceeded"`
}

type Calculator struct {
    database    *db.Database
    dailyLimit  float64
    monthlyLimit float64
}

// NewCalculator 创建预算计算器
// 默认限额: daily=$1.00, monthly=$20.00
func NewCalculator(database *db.Database) *Calculator {
    return &Calculator{
        database:     database,
        dailyLimit:   1.00,
        monthlyLimit: 20.00,
    }
}

// WithLimits 设置自定义限额
func (c *Calculator) WithLimits(daily, monthly float64) *Calculator {
    if daily > 0 {
        c.dailyLimit = daily
    }
    if monthly > 0 {
        c.monthlyLimit = monthly
    }
    return c
}

// GetStatus 获取当前预算状态
func (c *Calculator) GetStatus() (*Status, error) {
    today := time.Now().UTC().Format("2006-01-02")
    month := time.Now().UTC().Format("2006-01")

    dailyCost, err := c.database.SumCostByDate(today)
    if err != nil {
        return nil, err
    }

    monthlyCost, err := c.database.SumCostByMonth(month)
    if err != nil {
        return nil, err
    }

    return &Status{
        DailyCost:       dailyCost,
        DailyLimit:      c.dailyLimit,
        DailyWarning:    dailyCost >= c.dailyLimit*0.8 && dailyCost < c.dailyLimit,
        DailyExceeded:   dailyCost >= c.dailyLimit,
        MonthlyCost:     monthlyCost,
        MonthlyLimit:    c.monthlyLimit,
        MonthlyWarning:  monthlyCost >= c.monthlyLimit*0.8 && monthlyCost < c.monthlyLimit,
        MonthlyExceeded: monthlyCost >= c.monthlyLimit,
    }, nil
}
```

### 3.10 internal/export/ —— CSV 导出

```go
package export

import (
    "encoding/csv"
    "fmt"
    "os"
    "strings"

    "token-monitor-engine/internal/db"
)

// ToCSV 将记录导出为 CSV 文件，返回导出条数
func ToCSV(records []db.UsageRecord, filepath string) (int, error) {
    f, err := os.Create(filepath)
    if err != nil {
        return 0, fmt.Errorf("create file: %w", err)
    }
    defer f.Close()

    // 写入 UTF-8 BOM（兼容 Excel 中文）
    f.Write([]byte{0xEF, 0xBB, 0xBF})

    writer := csv.NewWriter(f)
    defer writer.Flush()

    // 写入表头
    header := []string{"session_id", "model_name", "input_tokens", "output_tokens", "output_tokens_cached", "cost", "project_dir", "timestamp"}
    if err := writer.Write(header); err != nil {
        return 0, err
    }

    // 写入数据行
    for _, r := range records {
        row := []string{
            r.SessionID,
            r.ModelName,
            fmt.Sprintf("%d", r.InputTokens),
            fmt.Sprintf("%d", r.OutputTokens),
            fmt.Sprintf("%d", r.OutputTokensCached),
            fmt.Sprintf("%.6f", r.Cost),
            r.ProjectDir.String,
            r.Timestamp,
        }
        // 处理 project_dir 中的逗号 (索引从 5 变为 6)
        if strings.ContainsAny(row[6], ",\"\n") {
            row[6] = fmt.Sprintf("\"%s\"", strings.ReplaceAll(row[6], "\"", "\"\""))
        }
        if err := writer.Write(row); err != nil {
            return 0, err
        }
    }

    return len(records), nil
}
```

### 3.11 internal/engine/types.go —— 共享类型

```go
package engine

// 本文件作为 Go 引擎共享类型的统一出口
// 其他包的类型定义散布在各子包中，此处仅做索引说明

// 主要类型分布:
// - db.UsageRecord     → internal/db/dao.go
// - db.Database        → internal/db/db.go
// - pricing.PriceEntry → internal/pricing/default.go
// - pricing.Matcher    → internal/pricing/match.go
// - budget.Status      → internal/budget/budget.go
```

---

## 4. 关键算法详细设计

### 4.1 价格匹配算法

```
输入: modelName string
输出: (PriceEntry, bool)

算法:
  1. 在 runtimePrices 中查找 modelName
     ├─ 找到 → 返回 (entry, true)
     └─ 未找到 → 进入第 2 步

  2. 在 builtinPrices 中查找 modelName
     ├─ 找到 → 返回 (entry, true)
     └─ 未找到 → 进入第 3 步

  3. 使用正则 `-\d{4}-\d{2}-\d{2}$` 去除日期后缀
     └─ 若去除后与原始不同:
        ├─ 在 runtimePrices 中查找去除后的名称 → (entry, true)
        └─ 在 builtinPrices 中查找去除后的名称 → (entry, true)

  4. 均未匹配 → 返回 (0, false)
```

**时间复杂度**：O(1)（哈希表查找）

**边界情况**：

| 输入 | 预期行为 |
|------|---------|
| `gpt-4o` | 精确匹配 → 返回 $0.005 / $0.015 |
| `gpt-4o-2024-08-06` | 前缀匹配 → 匹配到 `gpt-4o` |
| `gpt-4o-vision-preview` | 不匹配日期后缀模式，且不精确匹配 → 返回 0 |
| `deepseek-chat` | 精确匹配 → 返回 $0.00014 / $0.00028 |
| `unknown-model-xyz` | 无匹配 → 返回 0 |

### 4.2 成本计算算法

```
输入: modelName, inputTokens, outputTokens, outputTokensCached
输出: cost (float64)

算法:
  1. 调用价格匹配算法 → (price, found)
  2. if not found: return 0.0
  3. inputCost = inputTokens / 1000 * price.input
  4. uncachedTokens = max(outputTokens - outputTokensCached, 0)
  5. outputUncachedCost = uncachedTokens / 1000 * price.output
  6. outputCachedPrice = price.output_cached > 0 ? price.output_cached : price.output
  7. outputCachedCost = outputTokensCached / 1000 * outputCachedPrice
  8. return inputCost + outputUncachedCost + outputCachedCost
```

**示例**（gpt-4o, output_cached 为 output 的一半）：

```
model: gpt-4o, input: 1200, output: 800, cached: 200
price = { input: 0.005, output: 0.015, output_cached: 0.0075 }

inputCost          = 1200 / 1000 * 0.005   = 0.0060
uncachedTokens     = 800 - 200             = 600
outputUncachedCost = 600  / 1000 * 0.015   = 0.0090
outputCachedCost   = 200  / 1000 * 0.0075  = 0.0015
total              = 0.0060 + 0.0090 + 0.0015 = 0.0165
```

**示例**（模型未设置 output_cached，退化为统一价格）：

```
model: deepseek-chat, input: 3000, output: 1500, cached: 500
price = { input: 0.00014, output: 0.00028 }  // 无 output_cached

uncachedTokens    = 1500 - 500 = 1000
outputUncachedCost = 1000 / 1000 * 0.00028 = 0.00028
outputCachedCost   = 500  / 1000 * 0.00028 = 0.00014  // 等同 output 价格
total cost         = 输入 + 0.00028 + 0.00014 = ...
```

### 4.3 预算状态计算算法

```
输入: dailyCost, dailyLimit, monthlyCost, monthlyLimit
输出: Status (含 warning/exceeded 标志)

算法:
  dailyWarning   = dailyCost >= dailyLimit * 0.8  AND  dailyCost < dailyLimit
  dailyExceeded  = dailyCost >= dailyLimit
  monthlyWarning = monthlyCost >= monthlyLimit * 0.8  AND  monthlyCost < monthlyLimit
  monthlyExceeded = monthlyCost >= monthlyLimit
```

**阈值逻辑**：

```
成本 %
  │
100% ───────── exceeded 标志为 true
  │
 80% ───────── warning 标志为 true（同时 exceeded 为 false）
  │
  0%
```

### 4.4 日期变更检测算法

```
位置: TS 适配层内存缓存

初始化:
  dailyCost = 0
  monthlyCost = 0
  lastDate = today_utc
  lastMonth = this_month_utc

每次 session.idle 处理开始时:
  todayStr   = now.toISOString().slice(0, 10)
  monthStr   = now.toISOString().slice(0, 7)

  if todayStr != lastDate:
    dailyCost = 0
    lastDate = todayStr

  if monthStr != lastMonth:
    monthlyCost = 0
    lastMonth = monthStr
    异步从 DB 重新计算 monthlyCost
```

---

## 5. 配置合并算法

```
输入: 用户配置 userConfig (来自 opencode.json)
     默认配置 DEFAULT_CONFIG (硬编码)
输出: 合并后的配置 config

算法:
  1. result = 深拷贝 DEFAULT_CONFIG
  2. 对于 userConfig 中的每个顶层字段 key:
     a. 若 result[key] 是对象且 userConfig[key] 也是对象:
        result[key] = { ...result[key], ...userConfig[key] }
     b. 否则:
        if userConfig[key] !== undefined:
          result[key] = userConfig[key]

  3. 配置验证:
     a. daily_limit <= 0  → 使用默认值
     b. monthly_limit <= 0 → 使用默认值
     c. prune_days <= 0    → 使用默认值

  4. 返回 result
```

---

## 6. 错误处理矩阵

### 6.1 TS 适配层错误处理

| 错误场景 | 检测时机 | 处理方式 | 用户可见 |
|---------|---------|---------|---------|
| Go 二进制缺失 | 插件加载 | 输出安装提示，返回空 Hooks | 终端提示 |
| session.idle payload 缺少 summary | 事件处理 | 记录警告日志，跳过 | 无 |
| session.idle payload 缺少 model | 事件处理 | 使用 `"unknown"` 继续 | 无 |
| Go 进程返回非 0 退出码 | engine.ts | 调用 notifier.error()，记录 error.log | ERROR 通知 |
| Go 进程 stdout 解析失败 | engine.ts | 调用 notifier.error()，记录 error.log | ERROR 通知 |
| 桌面通知执行失败 | notifier.ts | 静默捕获，不退化为终端输出 | 无 |
| 配置文件解析失败 | config.ts | 打印警告，使用默认值 | 终端警告 |

### 6.2 Go 引擎错误处理

| 错误场景 | 检测时机 | 处理方式 | 退出码 |
|---------|---------|---------|--------|
| record stdin 为空 | cmdRecord | 返回 `{"status":"error","error":"stdin read failed"}` | 0 |
| record 输入 JSON 格式错误 | cmdRecord | 返回 `{"status":"error","error":"invalid JSON: ..."}` | 0 |
| record 必填字段缺失 | cmdRecord | 返回 `{"status":"error","error":"session_id is required"}` | 0 |
| 数据库打开失败 | db.Open | 非 0 退出码，stderr 写入明细 | 1 |
| 数据库写入失败 | dao.InsertUsage | 重试 1 次，仍失败返回 error | 0 |
| 数据库损坏 | 启动时 integrity_check | 备份 → 重建 → 写入 error.log | 0 |
| query 参数冲突 | cmdQuery | stderr 提示，退出 | 1 |
| prune days 参数无效 | cmdPrune | stderr 提示，退出 | 1 |
| price-update HTTP 请求失败 | cmdPrice | stderr 提示，退出 | 5 |
| price-update 响应 JSON 无效 | cmdPrice | stderr 提示，退出 | 1 |
| CSV 文件创建失败 | export.ToCSV | 返回 error，由调用者处理 | —— |

---

## 7. 数据库损坏恢复流程

```
插件启动 / Go 引擎调用时
    │
    ├─ db.Open()
    │   ├─ 创建/打开数据库文件
    │   └─ 执行 CREATE TABLE IF NOT EXISTS
    │
    ├─ 数据库操作过程中出现 I/O 错误
    │
    └─ db.CheckIntegrity() 返回非 "ok"
    │
    ▼
损坏恢复流程:
  1. 备份损坏文件:
     cp token_usage.db token_usage.db.corrupt.<timestamp>

  2. 删除损坏文件:
     rm token_usage.db token_usage.db-wal token_usage.db-shm

  3. 创建新数据库:
     重新调用 db.Open() → 自动执行 CREATE TABLE

  4. 记录错误日志:
     "[<timestamp>] [ERROR] 数据库文件损坏 ——
      token_usage.db 已备份为 token_usage.db.corrupt.<timestamp>，已创建新数据库"

  5. 返回错误:
     record 命令: 返回 {"status":"error","error":"database corrupted, rebuilt"}
     query 命令: 非 0 退出码
```

---

## 8. 测试策略

### 8.1 单元测试覆盖

**TS 适配层**：

| 测试目标 | 测试内容 |
|---------|---------|
| parseArgs | 各种参数组合的解析正确性 |
| checkDateChange | 日期变更时 dailyCost/monthlyCost 归零 |
| Notifier | 各通知级别的输出控制 |
| initConfig | 默认配置合并、无效值修复 |
| deepMerge | 深度合并正确性 |

**Go 引擎**：

| 测试目标 | 测试内容 |
|---------|---------|
| pricing.MatchPrice | 精确匹配、前缀匹配、无匹配 |
| pricing.CalculateCost | 各种 Token 数组合的成本计算 |
| pricing.MergeRemote | 远程合并、用户覆盖优先级 |
| budget.GetStatus | 各种阈值下的 warning/exceeded 标志 |
| dao CRUD | 插入、查询、删除、聚合查询 |
| export.ToCSV | 生成 CSV 格式正确性 |

### 8.2 集成测试

| 测试场景 | 方法 | 验证点 |
|---------|------|--------|
| record → query | 插入一条记录，查询当日统计 | 数据一致 |
| record → budget | 插入多条记录，查看预算状态 | 阈值计算正确 |
| prune → query | 删除旧数据后查询 | 数据已清除 |
| price-update → record | 更新价格后插入 | 使用新价格计算 |

### 8.3 测试替身（Mock）策略

```
Go 引擎测试:
  - db 层 → 使用 :memory: SQLite 数据库（测试快速，隔离）
  - pricing 层 → 纯函数，无外部依赖
  - price-update → mock HTTP server

TS 适配层测试:
  - engine.ts → mock ctx.$ 调用，返回预设 stdout
  - notifier.ts → mock console.log / console.error
  - config.ts → mock PluginInput
```

---

## 附录 A：Go 引擎关键依赖

```
modernc.org/sqlite  v1.29.0  纯 Go SQLite 驱动
encoding/json                标准库 JSON
flag / strconv               标准库 命令行解析
net/http                     标准库 HTTP 请求
database/sql                 标准库 数据库接口
os / path/filepath           标准库 文件操作
regexp                       标准库 正则表达式
```

## 附录 B：TypeScript 适配层关键依赖

| 依赖 | 来源 | 用途 |
|------|------|------|
| PluginInput, Hooks, PluginEvent | OpenCode Plugin SDK | 插件框架接口 |
| ctx.$ | Bun Shell (context) | 执行 Shell 命令 |
| ctx.directory | PluginContext | 获取工作目录 |

## 附录 C：模块依赖关系图

```
index.ts
  ├── engine.ts
  │     └── Go 引擎 (子进程)
  │           ├── cmd/record
  │           │     ├── db/ (SQLite)
  │           │     ├── pricing/ (价格匹配)
  │           │     └── budget/ (预算计算)
  │           ├── cmd/query
  │           │     ├── db/
  │           │     ├── budget/
  │           │     └── export/
  │           ├── cmd/prune
  │           │     └── db/
  │           └── cmd/price
  │                 └── pricing/ (+ HTTP)
  ├── notifier.ts
  └── config.ts
```

## 附录 D：性能约束对照

| 操作 | 约束 | 10 万条预计 | 验证方法 |
|------|------|-----------|---------|
| record（单次） | < 100ms | < 50ms | Go benchmark |
| query --today | < 500ms | < 10ms | SQLite EXPLAIN |
| query --week | < 500ms | < 20ms | SQLite EXPLAIN |
| query --all | < 500ms | < 100ms | 实测 |
| prune 90 days | < 1000ms | < 500ms | 实测 |
| price-update | < 5000ms | < 3000ms | 含网络延迟 |
