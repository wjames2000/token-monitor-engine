# OpenCode Token 监控插件 部署说明书

| 文档版本 | 1.0                      |
| :------- | :----------------------- |
| 日期     | 2026-05-18               |
| 作者     | 杭州海普戴斯科技有限公司 |
| 状态     | 发布就绪                 |

---

## 修订记录

| 版本 | 日期       | 修订内容         | 修订人 |
| :--- | :--------- | :--------------- | :----- |
| 1.0  | 2026-05-18 | 初始版本，首次发布 | ——     |

---

## 1. 概述

### 1.1 组件说明

OpenCode Token 监控插件由两个组件组成：

| 组件 | 语言 | 交付物 | 职责 |
|------|------|--------|------|
| Go 引擎 | Go 1.22+ | 独立二进制文件 `token-monitor-engine` | Token 记录、成本计算、SQLite 持久化、统计查询 |
| TS 适配层 | TypeScript | npm 包 `opencode-token-monitor` | 事件监听、命令路由、通知展示、Go 引擎调度 |

### 1.2 数据流

```
用户操作 → OpenCode → session.idle 事件
                           ↓
                    TS 适配层 (index.ts)
                           ↓  stdin/stdout JSON
                    Go 引擎 (token-monitor-engine)
                           ↓
                    SQLite 数据库 (token_usage.db)
                           ↓
                    TS 适配层 → 终端通知
```

### 1.3 数据目录

所有持久化文件统一存放于：

```
~/.config/opencode/plugins-data/token-monitor/
├── token_usage.db              # SQLite 数据库 (权限 600)
├── token_usage.db-wal          # WAL 日志 (SQLite 自动管理)
├── token_usage.db-shm          # 共享内存 (SQLite 自动管理)
├── pricing.json                # 用户自定义价格表 (权限 600)
└── error.log                   # 错误日志 (权限 600)
```

---

## 2. 环境要求

### 2.1 开发环境

| 工具 | 版本要求 | 用途 |
|------|---------|------|
| Go | >= 1.22.0 | 编译 Go 引擎 |
| Node.js | >= 18.x | 编译 TypeScript 适配层 |
| npm | >= 9.x | 包管理 |
| OpenCode | >= 1.0.0 | 插件宿主环境 |
| Make | 任意版本 | 构建自动化 |

### 2.2 运行时环境

| 平台 | 架构 | 支持 |
|------|------|------|
| macOS | amd64 (Intel) | ✅ 预编译二进制 |
| macOS | arm64 (Apple Silicon) | ✅ 预编译二进制 |
| Linux | amd64 | ✅ 预编译二进制 |
| Linux | arm64 | ✅ 预编译二进制 |
| Windows | amd64 | ✅ 预编译二进制 (exe) |

### 2.3 运行时依赖

| 依赖 | 说明 |
|------|------|
| OpenCode | 插件宿主，提供 Plugin SDK 接口 |
| none (Go 引擎) | 静态编译，无外部运行时依赖 |
| none (桌面通知) | macOS 内置 `osascript`，Linux 需 `libnotify` (可选) |

---

## 3. 构建

### 3.1 快速开始

```bash
# 1. 克隆仓库
git clone <repo-url>
cd opencode-token-monitor

# 2. 安装 Go 依赖
go mod tidy

# 3. 编译
make build             # 编译当前平台 Go 引擎 + TS 适配层
```

### 3.2 构建目标详解

```bash
make build              # 编译当前平台 Go 引擎 + TS 适配层
make build-go           # 仅编译 Go 引擎（当前平台）
make build-ts           # 仅编译 TypeScript 适配层
make build-go-all       # 交叉编译 Go 引擎到全部 5 个目标平台
```

### 3.3 交叉编译输出

```bash
make build-go-all
```

输出目录结构：

```
bin/
├── linux-x64/token-monitor-engine
├── linux-arm64/token-monitor-engine
├── darwin-x64/token-monitor-engine
├── darwin-arm64/token-monitor-engine
└── win-x64/token-monitor-engine.exe
```

### 3.4 验证构建

```bash
# 运行单元测试 (39 个测试)
make test

# 运行冒烟测试
make build-go && make test-smoke

# 运行 vet 静态检查
make lint
```

---

## 4. 安装

### 4.1 方式一：通过 npm 安装（推荐）

```bash
# 从 npm registry 安装（发布后）
npm install opencode-token-monitor

# postinstall 脚本会自动检测平台并复制正确的二进制
```

### 4.2 方式二：本地构建安装

```bash
# 1. 构建全部组件
make build-all

# 2. 将包链接到 OpenCode 插件目录
# 具体路径取决于 OpenCode 的插件配置
# 例如: ~/.config/opencode/plugins/opencode-token-monitor/
```

### 4.3 方式三：手动安装

```bash
# 1. 编译 Go 引擎
make build-go

# 2. 将二进制放到 PATH 中
cp token-monitor-engine /usr/local/bin/

# 3. 将 TS 适配层放到 OpenCode 插件目录
cp -r ts/ package.json tsconfig.json /path/to/opencode/plugins/token-monitor/
```

### 4.4 postinstall 脚本说明

安装时 `scripts/postinstall.js` 自动执行：

1. 检测 `process.platform` 和 `process.arch`
2. 在 `bin/<platform>-<arch>/` 目录下查找对应二进制
3. 复制到包根目录并设置 755 权限
4. 如果找不到预编译二进制，提示手动运行 `make build-go`

---

## 5. 配置

### 5.1 配置结构

在 `opencode.json` 的 `pluginsConfig.tokenMonitor` 节点下配置：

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
      "pricing": {
        "gpt-4o": { "input": 5.0, "output": 15.0, "output_cached": 7.5 }
      },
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

### 5.2 配置项说明

| 配置路径 | 类型 | 默认值 | 说明 |
|---------|------|--------|------|
| `notifications.enabled` | boolean | `true` | 是否启用终端通知 |
| `notifications.desktop` | boolean | `false` | 是否启用桌面通知 (macOS/Linux) |
| `notifications.level` | string | `"info"` | 最低通知级别: `info` / `warning` / `error` |
| `budget.daily_limit` | number | `1.00` | 每日预算上限（美元） |
| `budget.monthly_limit` | number | `20.00` | 每月预算上限（美元） |
| `pricing` | object | `{}` | 自定义模型价格，key=模型名，value=`{input, output, output_cached?}` |
| `data.prune_days` | integer | `90` | 数据保留天数 |
| `updates.price_url` | string | 社区默认 URL | 远程价格更新地址 |

### 5.3 配置合并优先级

```
内置默认值 (DEFAULT_CONFIG)
    ↓  ← 用户未定义的字段使用默认值
opencode.json — pluginsConfig.tokenMonitor
    ↓  ← 同名模型覆盖内置价格
运行时传入 pricing 字段
    ↓  ← 单次 record 调用级别覆盖
最终生效配置
```

### 5.4 零配置启动

首次安装后无需任何配置即可运行。插件会：

1. 自动创建数据目录 `~/.config/opencode/plugins-data/token-monitor/`
2. 初始化 SQLite 数据库（WAL 模式）
3. 使用内置价格表（4 个模型）
4. 使用默认预算限额（日 $1.00 / 月 $20.00）

---

## 6. 使用

### 6.1 日常使用

每次 AI 对话结束后，终端自动显示：

```
[TokenMonitor] Model: gpt-4o | Input: 1,200 tokens | Output: 800 (200 cached) tokens | Cost: $0.016500
```

当预算接近限额时，追加预警：

```
[TokenMonitor] Daily budget at 85% ($0.85/$1.00)
```

### 6.2 查询命令

| 命令 | 说明 |
|------|------|
| `/token-stats --today` | 当日使用汇总 |
| `/token-stats --week` | 近 7 天趋势（ASCII 柱状图） |
| `/token-stats --month` | 当月汇总 |
| `/token-stats --all` | 历史总计 |
| `/token-stats --model gpt-4o` | 按模型筛选（可组合其他选项） |
| `/token-stats --budget` | 预算状态 |
| `/token-stats --export csv` | 导出为 CSV |
| `/token-stats --prune-older 90 --confirm` | 清理 90 天前的数据（需确认） |
| `/token-stats --update-prices` | 从远程更新价格表 |
| `/token-stats --help` | 帮助信息 |

### 6.3 命令使用示例

```bash
# 查看今日使用
/token-stats --today
# 输出:
# Today (2026-05-18)
# Input Tokens: 12,345
# Output Tokens: 5,678
# Cost: $0.2345

# 查看本周趋势
/token-stats --week
# 输出:
# Token Usage Last 7 Days
# 2026-05-12 ████████████████ 14,200
# ...

# 查看预算状态
/token-stats --budget
# 输出:
# Daily: $0.85 / $1.00 (85%)
# Monthly: $12.30 / $20.00 (62%)

# 清理旧数据（需确认）
/token-stats --prune-older 90
# 输出:
# Warning: This will delete all records older than 90 days.
# Type '/token-stats --prune-older 90 --confirm' to proceed.

# 确认后执行
/token-stats --prune-older 90 --confirm
# 输出:
# Pruned 150 records older than 90 days.
```

---

## 7. 验证

### 7.1 自检清单

安装完成后，执行以下验证：

```bash
# 1. 验证引擎版本
./token-monitor-engine --version
# 预期输出: token-monitor-engine v1.0.0 (protocol v1)

# 2. 验证 record 功能
echo '{"session_id":"test","model":"gpt-4o","input_tokens":100,"output_tokens":50,"output_tokens_cached":10,"timestamp":"2026-05-18T00:00:00Z"}' \
  | ./token-monitor-engine record
# 预期输出: {"status":"ok","record_id":1,"cost":0.000625,...}

# 3. 验证查询功能
./token-monitor-engine query --today
# 预期输出: Today (...) Input Tokens: ... Output Tokens: ... Cost: ...

# 4. 验证预算查询
./token-monitor-engine query --budget
# 预期输出: Daily: $... / $... (...) Monthly: $... / $... (...)

# 5. 验证导出
./token-monitor-engine query --all --export csv auto
# 预期输出: Exported N records to token_usage_....csv
```

### 7.2 测试套件

```bash
# 单元测试 (39 个)
go test ./... -count=1 -v

# 冒烟测试 (29 个断言)
./scripts/smoke-test.sh
```

### 7.3 预期测试结果

```
=== Go Unit Tests ===
ok  internal/budget    0.063s    (4 tests)
ok  internal/db        0.109s    (16 tests)
ok  internal/export    0.063s    (4 tests)
ok  internal/pricing   0.040s    (15 tests)

=== Smoke Tests ===
29 assertions — All passed
```

---

## 8. 目录结构参考

```
opencode-token-monitor/
├── cmd/main.go                    Go 引擎入口
├── internal/
│   ├── budget/budget.go          预算计算
│   ├── db/                       数据库层
│   │   ├── db.go                 连接管理 + 损坏恢复
│   │   ├── dao.go                CRUD 操作
│   │   └── migrate.go            Schema 定义
│   ├── export/csv.go             CSV 导出
│   └── pricing/                  定价引擎
│       ├── default.go            内置价格表
│       ├── match.go              匹配 + 成本计算
│       └── merge.go              远程合并
├── ts/                           TypeScript 适配层
│   ├── config.ts                 配置管理
│   ├── engine.ts                 Go 引擎调用封装
│   ├── index.ts                  插件入口
│   ├── notifier.ts               通知系统
│   ├── config.test.ts            配置单元测试
│   ├── index.test.ts             参数解析测试
│   └── notifier.test.ts          通知单元测试
├── scripts/
│   ├── postinstall.js            npm 安装脚本
│   └── smoke-test.sh             冒烟测试
├── Makefile                      构建系统
├── package.json                  npm 包定义
└── go.mod                        Go module 定义
```

---

## 9. 故障排查

### 9.1 常见问题

| 问题 | 可能原因 | 解决 |
|------|---------|------|
| `token-monitor-engine: command not found` | Go 引擎二进制不在 PATH | 运行 `make build-go` 或添加 `./` 前缀 |
| `record` 返回 `status: error` | 输入 JSON 格式错误 | 检查 JSON 是否合法，必填字段是否完整 |
| `query --today` 无结果 | 当日无记录 | 先进行一次 AI 对话触发 `session.idle` |
| `query --budget` 不显示预警 | 未超阈值 | 阈值逻辑: 80% 触发 warning, 100% 触发 exceeded |
| 桌面通知不工作 | macOS 无需配置；Linux 缺 `libnotify` | Linux 运行 `sudo apt install notify-send` |
| 数据库损坏 | 文件系统错误或意外断电 | 插件自动检测并恢复（备份为 `.corrupt.<timestamp>`） |

### 9.2 错误日志

错误日志位置：

```bash
cat ~/.config/opencode/plugins-data/token-monitor/error.log
```

日志格式：

```
[2026-05-18T10:00:00.000Z] [ERROR] 数据库写入失败 —— failed to insert record: database is locked (retry: 1)
```

常见日志消息：

| 消息 | 含义 |
|------|------|
| `数据库写入失败` | SQLite 写入异常，已重试 1 次 |
| `数据库文件损坏 —— ... 已备份为 ...` | 数据库损坏，已自动备份并重建 |

### 9.3 调试模式

```bash
# 查看 Go 引擎版本
./token-monitor-engine --version

# 直接调用 record 查看详细错误
echo '{"session_id":"debug","model":"test","input_tokens":10,"output_tokens":5,"timestamp":"..."}' \
  | ./token-monitor-engine record 2>&1

# 查看数据库内容（需 sqlite3 CLI）
sqlite3 ~/.config/opencode/plugins-data/token-monitor/token_usage.db \
  "SELECT * FROM token_usage ORDER BY id DESC LIMIT 5;"
```

---

## 10. 卸载

### 10.1 npm 安装的卸载

```bash
npm uninstall opencode-token-monitor
```

### 10.2 数据清理（可选）

```bash
# 删除全部数据
rm -rf ~/.config/opencode/plugins-data/token-monitor/
```

### 10.3 手动安装的清理

```bash
# 删除二进制
rm /usr/local/bin/token-monitor-engine

# 删除插件文件
rm -rf /path/to/opencode/plugins/token-monitor/
```

---

## 11. 升级

### 11.1 npm 包升级

```bash
npm update opencode-token-monitor
```

### 11.2 本地升级

```bash
# 拉取最新代码
git pull

# 重新构建
make clean && make build-all

# 重新运行测试
make test && make test-smoke
```

### 11.3 升级注意事项

- Go 引擎版本与 TS 适配层版本绑定，一起发布
- 数据库 Schema 向前兼容，无需数据迁移
- `pricing.json` 在升级后保留，不会被覆盖
- 升级后建议运行一次冒烟测试验证

---

## 12. 安全注意事项

| 项目 | 说明 |
|------|------|
| 数据库权限 | `token_usage.db` 权限设置为 600（仅所有者读写） |
| 价格文件权限 | `pricing.json` 权限设置为 600 |
| 远程更新 | 默认使用 HTTPS，HTTP 链接打印警告 |
| 配置范围 | 插件仅读取 `opencode.json` 中 `pluginsConfig.tokenMonitor` 块 |
| 错误日志 | `error.log` 权限设置为 600，可能包含路径等非敏感信息 |

---

## 附录 A：快速安装命令速查

```bash
# 开发环境完整安装
git clone <repo-url>
cd opencode-token-monitor
go mod tidy
make build
make test
make test-smoke

# 生产环境安装（npm）
npm install opencode-token-monitor

# 验证
./token-monitor-engine --version
echo '{"session_id":"ping","model":"gpt-4o","input_tokens":1,"output_tokens":1,"timestamp":"2026-05-18T00:00:00Z"}' \
  | ./token-monitor-engine record
```
