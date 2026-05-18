# OpenCode Token 监控插件 社区发布指南

| 文档版本 | 1.0        |
| :------- | :--------- |
| 日期     | 2026-05-18 |
| 作者     | 杭州海普戴斯科技有限公司 |
| 状态     | 发布指导   |

---

## 1. OpenCode 插件生态概览

OpenCode 支持三种安装插件的方式：

| 方式 | 用户操作 | 适用场景 |
|------|---------|---------|
| **npm 包** | 在 `opencode.json` 添加包名 | 正式发布，自动安装，推荐 |
| **本地文件** | 复制 `.ts`/`.js` 到 `plugins/` 目录 | 开发测试，私有插件 |
| **社区市场** | `opencode.cafe` 浏览安装 | 社区分发 |

当前 OpoenCode 插件处于快速发展期，有多个社区市场涌现：

- **[opencode.cafe](https://opencode.cafe)** — 社区驱动的市场平台，支持提交、审核、讨论
- **[GitHub 市场](https://github.com/anomalyco/opencode/pull/7413)** — OpenCode 官方正在开发的 GitHub-based agent marketplace
- **npm registry** — 最直接的发布渠道，用户通过 `opencode.json` 安装

---

## 2. 发布前检查清单

### 2.1 代码准备

| 检查项 | 当前状态 | 操作 |
|--------|---------|------|
| 插件入口函数已导出 | ✅ `index.ts` 导出 `tokenMonitor()` | 无需操作 |
| `package.json` 含 `opencode` 字段 | ✅ 已配置 `plugins.tokenMonitor` | 无需操作 |
| TypeScript 可编译 | ⚠️ 未验证 | 运行 `npm run build` |
| Go 引擎单元测试通过 | ✅ 39 个测试全部通过 | 无需操作 |
| 冒烟测试通过 | ✅ 29 个断言全部通过 | 无需操作 |
| README 完整 | ✅ 含安装/配置/使用说明 | 无需操作 |
| 许可证 | ✅ MIT | 无需操作 |

### 2.2 需要调整的发布配置

当前 `package.json` 的 `opencode` 字段使用 `plugins` (复数) 对象格式，但 OpenCode 官方文档使用的是 `plugin` (单数) 数组格式：

**当前** (`package.json`)：
```json
{
  "opencode": {
    "plugins": {
      "tokenMonitor": {
        "entry": "./ts/index.js",
        "factory": "tokenMonitor"
      }
    }
  }
}
```

**OpenCode 官方格式**（用户 `opencode.json` 中）：
```json
{
  "plugin": ["opencode-token-monitor"]
}
```

npm 插件不需要在 `package.json` 中声明 `opencode` 字段——OpenCode 通过 npm 包名自动发现。但我们需要确保：

1. `package.json` 的 `main` 指向正确
2. 编译后的 JS 文件可被 OpenCode 加载

---

## 3. 发布步骤

### 3.1 步骤一：调整构建输出

OpenCode 推荐插件入口在 `dist/index.js`。修改 `tsconfig.json` 将输出指向 `dist/`：

```bash
# 1. 更新 tsconfig.json 输出目录
```

修改 `tsconfig.json`：

```json
{
  "compilerOptions": {
    "outDir": "dist",
    "rootDir": "ts",
    "declaration": true,
    "sourceMap": true
  },
  "include": ["ts/**/*.ts"]
}
```

更新 `package.json`：

```json
{
  "main": "dist/index.js",
  "files": [
    "dist/",
    "bin/",
    "scripts/",
    "README.md",
    "LICENSE"
  ]
}
```

### 3.2 步骤二：更新 Makefile

在 `Makefile` 中添加发布相关目标：

```bash
# 清理 + 构建 + 发布
make publish
```

### 3.3 步骤三：完善包信息

更新 `package.json` 添加发布所需字段：

```json
{
  "name": "opencode-token-monitor",
  "version": "1.0.0",
  "description": "Track AI token usage and costs in OpenCode — real-time notifications, budget alerts, usage statistics, CSV export",
  "author": "杭州海普戴斯科技有限公司",
  "license": "MIT",
  "keywords": [
    "opencode",
    "plugin",
    "token",
    "monitor",
    "cost",
    "ai",
    "usage",
    "budget",
    "opencode-plugin"
  ],
  "repository": {
    "type": "git",
    "url": "https://github.com/YOUR_ORG/opencode-token-monitor"
  },
  "engines": {
    "opencode": ">=1.0.0"
  }
}
```

### 3.4 步骤四：本地完整测试

```bash
# 1. 清理旧构建
make clean

# 2. 重新构建全部
make build-all

# 3. 运行所有测试
make test

# 4. 冒烟测试
make test-smoke

# 5. 预览 npm 包内容
npm pack --dry-run
```

检查 `npm pack --dry-run` 输出，确保只包含必要文件：

```
npm notice === Tarball Contents ===
npm notice dist/index.js
npm notice dist/index.d.ts
npm notice dist/engine.js
npm notice dist/notifier.js
npm notice dist/config.js
npm notice bin/linux-x64/token-monitor-engine
npm notice bin/linux-arm64/token-monitor-engine
npm notice bin/darwin-x64/token-monitor-engine
npm notice bin/darwin-arm64/token-monitor-engine
npm notice bin/win-x64/token-monitor-engine.exe
npm notice scripts/postinstall.js
npm notice README.md
npm notice LICENSE
npm notice package.json
```

### 3.5 步骤五：发布到 npm

```bash
# 1. 创建 npm 账号（如果没有）
npm adduser

# 2. 登录
npm login

# 3. 发布
npm publish

# 对于 scope 包（如 @company/opencode-token-monitor）：
npm publish --access public
```

### 3.6 步骤六：验证发布

```bash
# 方式一：查看 npm 页面
open https://www.npmjs.com/package/opencode-token-monitor

# 方式二：搜索
npm search opencode-token-monitor

# 方式三：安装测试
mkdir -p /tmp/test-plugin && cd /tmp/test-plugin
echo '{"plugin": ["opencode-token-monitor"]}' > opencode.json
opencode  # 查看启动日志是否包含插件加载信息
```

---

## 4. 用户安装方式

### 4.1 方式一：npm 包（推荐）

发布后，用户只需在 `opencode.json` 的 `plugin` 数组中添加包名：

```json
{
  "$schema": "https://opencode.ai/config.json",
  "plugin": ["opencode-token-monitor"]
}
```

OpenCode 启动时自动执行：
1. 检测到 `plugin` 数组中的 `opencode-token-monitor`
2. 运行 `bun install opencode-token-monitor`
3. 缓存到 `~/.cache/opencode/node_modules/`
4. 加载插件

### 4.2 方式二：scope 包

如果包名被占用，使用 scope 包：

```json
{
  "plugin": ["@your-org/opencode-token-monitor"]
}
```

发布 scope 包：

```bash
npm publish --access public
```

### 4.3 方式三：本地安装（开发/私有）

```bash
# 克隆并构建
git clone <repo-url>
cd opencode-token-monitor
make build-all

# 在 opencode.json 中指向本地路径
{
  "plugin": ["./path/to/opencode-token-monitor"]
}
```

---

## 5. 发布到社区市场

### 5.1 opencode.cafe

[opencode.cafe](https://opencode.cafe) 是一个社区驱动的 OpenCode 插件市场：

1. 访问 [opencode.cafe/submit](https://opencode.cafe/submit)
2. 填写插件信息：
   - 名称：opencode-token-monitor
   - npm 包地址：https://www.npmjs.com/package/opencode-token-monitor
   - 描述：Track AI token usage and costs in OpenCode
   - 分类：Utilities / Monitoring
   - 标签：token, monitor, cost, budget
3. 等待社区审核（审核周期通常为 1-3 天）

### 5.2 GitHub Marketplace（即将推出）

OpenCode 官方正在开发 GitHub-based 插件市场（[PR #7413](https://github.com/anomalyco/opencode/pull/7413)）：

- 使用 GitHub 仓库作为 registry
- 支持公共/私有仓库
- 在 OpenCode TUI 中直接浏览和安装

提前准备：

```bash
# 1. 创建公开仓库
# 2. 在仓库根目录添加 registry.json
```

### 5.3 官方生态页面

OpenCode 官方文档维护一个 [生态页面](https://opencode.ai/docs/plugins/)，列出社区插件：

- 可以在 OpenCode 的 GitHub Discussion 中提交插件
- 参与 [Issue #3087](https://github.com/sst/opencode/issues/3087) 插件仓库讨论

---

## 6. 版本管理

### 6.1 版本号规范

遵循 [SemVer](https://semver.org/)：

```
1.0.0 → 1.0.1 → 1.1.0 → 2.0.0
^        ^        ^        ^
初始     Bug 修复  新功能   不兼容变更
```

### 6.2 版本发布流程

```bash
# 1. 更新版本号
npm version patch   # 1.0.0 → 1.0.1 (Bug 修复)
npm version minor   # 1.0.0 → 1.1.0 (新功能)
npm version major   # 1.1.0 → 2.0.0 (不兼容变更)

# 2. 重新构建
make clean && make build-all

# 3. 运行完整测试
make test && make test-smoke

# 4. 发布
npm publish

# 5. 打 Git tag
git tag v1.0.1
git push origin v1.0.1
```

### 6.3 版本兼容性说明

| 组件 | 版本策略 |
|------|---------|
| Go 引擎 | 与 npm 包版本绑定，一起发布 |
| TS 适配层 | 与 npm 包版本绑定 |
| 数据库 Schema | 向前兼容，无数据迁移需求 |
| 通信协议 | `protocol_version` 字段，增量演进 |
| 价格文件 | `pricing.json` 的 `version` 字段 |

---

## 7. 自动化发布（CI/CD）

### 7.1 GitHub Actions 配置

创建 `.github/workflows/publish.yml`：

```yaml
name: Publish to npm

on:
  release:
    types: [created]

jobs:
  test-and-publish:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: '1.22'

      - uses: actions/setup-node@v4
        with:
          node-version: '18'
          registry-url: 'https://registry.npmjs.org'

      - name: Build Go engine (all platforms)
        run: make build-go-all

      - name: Install TS dependencies
        run: npm ci

      - name: Build TS adapter
        run: npm run build

      - name: Run Go tests
        run: make test-go

      - name: Publish to npm
        run: npm publish
        env:
          NODE_AUTH_TOKEN: ${{ secrets.NPM_TOKEN }}
```

### 7.2 配置 GitHub Secrets

在 GitHub 仓库设置中添加：

| Secret | 值 |
|--------|-----|
| `NPM_TOKEN` | npm 自动化访问令牌 |

生成 npm token：

```bash
npm token create
# 选择 "Automation" 类型
```

---

## 8. 运营与推广

### 8.1 发布后检查清单

- [ ] npm 包页面可访问
- [ ] 用新环境安装测试通过
- [ ] opencode.cafe 提交审核中
- [ ] GitHub 仓库 README 更新
- [ ] 开源许可证添加

### 8.2 推广渠道

| 渠道 | 方式 |
|------|------|
| OpenCode Discord | 在插件频道分享 |
| GitHub Discussion | 在 OpenCode 仓库 Discussion 发帖 |
| Twitter/X | 发布推文并 @OpenCodeAI |
| 技术博客 | 写一篇「如何构建 OpenCode 插件」的文章 |

### 8.3 用户反馈收集

在 README 中添加 Issue 模板和反馈渠道：

```markdown
## 反馈

- Bug 报告：https://github.com/YOUR_ORG/opencode-token-monitor/issues
- 功能建议：GitHub Discussions
- 安全问题：直接联系作者
```

---

## 9. 问题排查

### 9.1 发布问题

| 问题 | 原因 | 解决 |
|------|------|------|
| `npm publish` 报 403 | 包名已被占用 | 使用 scope 包 `@your-org/opencode-token-monitor` |
| `npm publish` 报 402 | 未验证邮箱 | `npm email ls` 查看，`npm email add` 验证 |
| 包内容不完整 | `files` 字段遗漏 | 检查 `npm pack --dry-run` 输出 |
| 用户安装后插件不加载 | entry 路径不正确 | 确认 `dist/index.js` 存在，导出 `tokenMonitor` 函数 |

### 9.2 用户安装问题

| 问题 | 原因 | 解决 |
|------|------|------|
| OpenCode 启动时报错 | 依赖未安装 | 检查 `~/.cache/opencode/node_modules/` |
| 插件无输出 | 未正确配置 plugin 数组 | 确认 `opencode.json` 包含 `"opencode-token-monitor"` |
| Go 引擎找不到 | postinstall 未执行 | 运行 `node scripts/postinstall.js` |

---

## 10. 参考资源

| 资源 | 链接 |
|------|------|
| OpenCode 插件文档 | [https://opencode.ai/docs/plugins/](https://opencode.ai/docs/plugins/) |
| Plugin SDK API | [https://mintlify.com/anomalyco/opencode/sdk/plugin-api](https://mintlify.com/anomalyco/opencode/sdk/plugin-api) |
| npm 发布指南 | [https://docs.npmjs.com/packages-and-modules/](https://docs.npmjs.com/packages-and-modules/) |
| opencode.cafe 市场 | [https://opencode.cafe](https://opencode.cafe) |
| 插件分发指南 (英文) | [https://www.subaud.io/distributing-opencode-plugins-via-npm/](https://www.subaud.io/distributing-opencode-plugins-via-npm/) |
| 发布示例 (opencode-browser) | [https://github.com/michaljach/opencode-browser/blob/main/PUBLISHING.md](https://github.com/michaljach/opencode-browser/blob/main/PUBLISHING.md) |
| SemVer 规范 | [https://semver.org/](https://semver.org/) |
