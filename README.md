# DepSync — 离线依赖同步终端

在**互联网机器**上用本机自带的 `npm` / `mvn` / `pip` 下载所需依赖，再通过 **`ak.exe`** 上传到**内网 Artifact Keeper** 制品库。

- 后端：**Bun**（`Bun.serve` + SSE 任务流，零运行时依赖）
- 前端：**React 18 + TypeScript + Vite + Tailwind + shadcn/ui(Radix) + Zustand**
- 界面：暗色「指挥中心 / 数据终端」科技风，**每种制品库独立强调色**，支持拖拽清单文件

---

## ✨ 功能特性

- **多生态支持**（数据驱动注册表，新增一种制品库 = 一条配置）：
  - **npm** → 拖入 `package-lock.json`，用本机 `npm pack` 下载 tarball
  - **Maven** → `mvn dependency:go-offline` 填入全新本地仓库（保留 GAV 结构）
  - **Python** → 拖入 `requirements.txt`，用 `pip download` 拉取 wheels/sdists
  - **路线图**：Go / NuGet(C#) / APT / Docker / Cargo / Conda（UI 已就绪，引擎待补）
- **拖拽清单文件**：直接把 `package-lock.json` / `requirements.txt` 拖入界面，浏览器读取内容后解析，无需翻目录
- **目录选择器**：快捷入口（主目录/桌面/下载/项目）+ 地址栏 + 搜索筛选 + 最近选择 + 记忆上次位置
- **工具检测**：检测 `node/npm/java/mvn/python/pip/gradle/ak`，缺失时一键跳转官方下载页
- **ak.exe 上传**：Maven/Python 走 `ak artifact push`；npm 默认 `npm publish`（注册元数据），可切 `ak push`
- **实时进度**：SSE 实时日志控制台 + 流光进度条 + 成功/跳过/失败计数
- **连接测试**：填写 AK 地址与令牌，一键测试并拉取仓库列表
- **配置持久化**：AK 连接信息存 `depsync.config.json`；前端记忆最近路径（localStorage）

---

## 🚀 快速开始

### 前置条件

- [Bun](https://bun.sh/) ≥ 1.1
- 按需安装：`npm`(Node.js)、`mvn`+`java`(Maven)、`pip`(Python)
- `ak.exe` 已捆绑在 `ak/`（也可放 PATH 或用 `DEPSYNC_AK_PATH` 指定）

### 安装 / 构建 / 运行

```bash
# 1) 构建前端（首次必须，产出 frontend/dist）
bun run build:web        # = cd frontend && bun install && bun run build

# 2) 启动（后端会自动 serve frontend/dist）
bun run dev              # 打开 http://localhost:18080
```

> 自定义端口：`PORT=19000 bun run dev`

### 前端开发模式（热更新）

```bash
# 终端 A：后端 API
bun run dev              # :18080

# 终端 B：前端 Vite（/api 自动代理到 :18080）
bun run dev:web          # :5173  ← 开发时访问这个
```

### 打包成单个可执行文件

```bash
bun run build            # 构建前端 + bun build --compile → depsync.exe
```

生成的 `depsync.exe` 需与 `ak/`（含 `ak.exe`）放同一目录运行（前端已编译进 dist，随 exe 同发）。

---

## 🧭 使用流程

1. **工具检测**（`#/tools`）：确认 `npm`/`mvn`/`pip`/`ak` 就绪，缺失可下载。
2. **AK 连接**（`#/ak`）：填写地址与令牌，测试并拉取仓库列表。
3. **下载依赖**（如 `#/eco/npm`）：拖入 `package-lock.json` → 选输出目录 → **开始下载**。
4. **上传到制品库**：选暂存目录 + 目标仓库 → **开始上传**（经 `ak.exe` / `npm publish`）。

```
🌐 互联网   →   ⬇️ 下载(本机工具)   →   📦 暂存目录   →   ⬆️ ak.exe   →   🏢 内网 AK
```

---

## 🏗️ 架构

```
depsync/
├── src/                      # Bun 后端（API + SSE + 静态服务）
│   ├── server.ts             # Bun.serve 入口，serve frontend/dist
│   ├── tools.ts  akbin.ts  jobs.ts  config.ts  fsbrowser.ts
│   ├── npm.ts  maven.ts  pip.ts     # 下载/上传引擎
│   ├── utils.ts  types.ts
├── frontend/                 # React + TS + Vite + Tailwind + shadcn/ui + Zustand
│   ├── src/
│   │   ├── App.tsx  main.tsx  index.css     # 应用 + 科技风主题
│   │   ├── config/ecosystems.ts             # ★ 数据驱动生态注册表（扩展点）
│   │   ├── store/{appStore,uiStore}.ts      # Zustand 状态
│   │   ├── lib/{api,useJob,utils}.ts        # API / SSE hook / 工具
│   │   ├── components/ui/*                  # shadcn 原语（Radix）
│   │   ├── components/shared/*              # DropZone / DirectoryPicker / PathField / RepoField / ProgressConsole
│   │   ├── components/layout/*              # AppShell / Sidebar / Topbar
│   │   └── features/{overview,ecosystem,tools,ak}/*
│   ├── tailwind.config.ts  vite.config.ts  components.json
│   └── dist/                 # 构建产物（被后端 serve）
├── ak/ak.exe                 # 捆绑 Artifact Keeper CLI
└── depsync.config.json       # 运行时生成
```

### 工程化要点

- **数据驱动注册表**：`frontend/src/config/ecosystems.ts` 是 UI 单一事实源。每个生态含 `accent/format/tools/status` + `download/upload` 字段描述符；`FlowCard` 据此泛型渲染表单，新增制品库无需写专属组件。`live` 项直接可用，`soon` 项展示路线图。
- **类型安全**：全局 TypeScript，`bun run typecheck` 通过。
- **状态管理**：Zustand（`appStore` 服务端状态 + `uiStore` 持久化路径）。
- **组件库**：shadcn/ui（Radix 原语 + CVA），组件代码完全自有，深度主题化（非默认外观）。
- **路径别名**：`@/` → `src/`。
- **ak.exe 集成**：临时 `config.toml` + 环境变量 `AK_CONFIG_DIR/AK_TOKEN/AK_NO_INPUT/AK_FORMAT` 免交互；冲突（409/403）归为「跳过」。

---

## 🔌 API 速览

| 方法 | 路径 | 说明 |
|----|------|------|
| GET | `/api/state` | 配置 / 端口 / ak 路径 / 快捷路径 |
| GET | `/api/tools` | 检测本机工具 |
| POST | `/api/fs/browse` | 目录浏览 `{path}` |
| POST | `/api/config` | 保存配置 |
| POST | `/api/ak/test` | 测试 AK 连接 `{akUrl, token}` |
| POST | `/api/npm/scan` | 解析 lockfile `{content \| dir}` |
| POST | `/api/npm/download` | `{packages \| dir, outputDir, registry, concurrency}` |
| POST | `/api/npm/upload` | `{inputDir, akUrl, repo, token, method, concurrency}` |
| POST | `/api/maven/download` | `{pomDir, outputDir}` |
| POST | `/api/maven/upload` | `{dir, akUrl, repo, token, concurrency}` |
| POST | `/api/pip/download` | `{requirementsContent \| requirementsPath, outputDir, indexUrl}` |
| POST | `/api/pip/upload` | `{dir, akUrl, repo, token, concurrency}` |
| GET | `/api/jobs/:id/events` | 任务 SSE 事件流 |

---

## 📝 说明与限制

- **npm 上传**：默认 `npm publish`（注册元数据，内网可 `npm install`）；可切 `ak artifact push`。
- **Maven 下载**：`dependency:go-offline` 要求 `pom.xml` 可解析；插件解析失败会提示。
- **pip 下载**：默认当前平台 wheel；跨平台镜像需自行补充。
- **安全**：令牌仅存本地，用于调用 `ak.exe` / `npm publish`；服务监听 `localhost`。
