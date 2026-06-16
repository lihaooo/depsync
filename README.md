# DepSync — 离线依赖同步终端

在**互联网机器**上用本机自带的 `npm` / `mvn` / `pip` / `go` 下载所需依赖，再通过 **Artifact Keeper REST API** 上传到**内网制品库**。

- 后端：**Go**（单文件二进制，`net/http` + chi + SSE 任务流，零运行时依赖，约 8MB）
- 前端：**React 18 + TypeScript + Vite + Tailwind + shadcn/ui(Radix) + Zustand**（构建产物 `//go:embed` 嵌入二进制）
- 界面：暗色「指挥中心 / 数据终端」科技风，**每种制品库独立强调色**，支持拖拽清单文件

---

## ✨ 功能特性

- **多生态支持**（数据驱动注册表，新增一种制品库 = 一条配置）：
  - **npm** → 拖入 `package-lock.json` / `pnpm-lock.yaml` / `yarn.lock` / `bun.lock`，用本机 `npm pack` 下载 tarball（正确处理 scoped 包名转义，如 `@types/babel__core`）
  - **Maven** → `mvn dependency:go-offline` 填入全新本地仓库（保留 GAV 结构，自动过滤 `maven-metadata-*.xml` / `.lastUpdated` 等非制品元数据）
  - **Python** → 拖入 `requirements.txt` / `uv.lock` / `pyproject.toml`，用 `pip download` 拉取 wheels/sdists
  - **Go** → `go mod download` 填充模块代理树（`.info/.mod/.zip`）
  - **路线图**：NuGet(C#) / APT / Docker / Cargo / Conda（UI 已就绪，引擎待补）
- **拖拽清单文件**：直接把 lockfile / requirements 拖入界面解析，无需翻目录
- **目录选择器**：快捷入口（主目录/桌面/下载/项目）+ 地址栏 + 搜索筛选 + 最近选择 + 记忆上次位置 + **当前目录下新建文件夹**
- **工具检测**：检测 `node/npm/java/mvn/python/pip/uv/go/gradle`，缺失时一键跳转官方下载页
- **REST API 上传**：Maven/Python/Go/npm-push 走 Artifact Keeper REST API（`PUT /api/v1/repositories/...`）；npm 默认 `npm publish`（注册元数据）
- **重复上传幂等**：上传完全相同的制品时自动识别为「跳过」（覆盖 HTTP 409 / E409 / `conflict` / `already exists` 等所有冲突信号），不报错
- **实时进度**：SSE 实时日志控制台 + 流光进度条 + 成功/跳过/失败计数（事件可重放，刷新/断线不丢）
- **错误引导**：任务失败时在日志框顶部显示醒目错误横幅（原因 + 排查建议），提供「重试」（整体重跑，已成功的自动跳过）和「反馈 Bug」（一键复制错误详情含日志）两个入口
- **连接测试**：填写 AK 地址与令牌，一键测试并拉取仓库列表
- **配置持久化**：AK 连接信息存 `depsync.config.json`；前端记忆最近路径（localStorage）

---

## 🚀 快速开始

### 前置条件

- [Go](https://go.dev/dl/) ≥ 1.22（构建后端）
- [Bun](https://bun.sh/) ≥ 1.1（**仅构建前端用**；后端纯 Go，运行时零依赖 Bun/Node）
- 按需安装：`npm`(Node.js)、`mvn`+`java`(Maven)、`pip`/`uv`(Python)、`go`(Go)

> **关于 `package.json`**：根目录的 `package.json` 只是一个**构建编排入口**（`bun run build` / `bun run dev` 串联前端 Vite + Go 编译），不是 Node.js 后端残留。后端入口是 `main.go`，用 `go run .` 或编译好的 `depsync.exe` 即可启动，完全不需要 Bun/Node 运行时。Bun 仅在 `frontend/` 构建阶段使用。

### 安装 / 构建 / 运行

```bash
# 1) 构建前端（首次必须，产出 frontend/dist）
bun run build:web        # = cd frontend && bun install && bun run build

# 2) 启动（后端会自动 serve 嵌入的 frontend/dist）
go run .                 # 打开 http://localhost:18080
```

> 自定义端口：`PORT=19000 go run .` 或 `go run . -port 19000`

### 前端开发模式（热更新）

```bash
# 终端 A：后端 API
go run .                 # :18080

# 终端 B：前端 Vite（/api 自动代理到 :18080）
bun run dev:web          # :5173  ← 开发时访问这个
```

### 打包成单个可执行文件

```bash
bun run build            # 构建前端 + go build -trimpath -ldflags "-s -w" → depsync.exe
```

生成的 `depsync.exe` 是**自包含的单文件**（前端已 `//go:embed` 嵌入），无需 `ak.exe`、无需 Node/Bun 运行时，复制到任何机器即可双击运行。

---

## 🧭 使用流程

1. **工具检测**（`#/tools`）：确认 `npm`/`mvn`/`pip`/`go` 就绪，缺失可下载。
2. **AK 连接**（`#/ak`）：填写地址与令牌，测试并拉取仓库列表。
3. **下载依赖**（如 `#/eco/npm`）：拖入 `package-lock.json` → 选输出目录 → **开始下载**。
4. **上传到制品库**：选暂存目录 + 目标仓库 → **开始上传**（经 AK REST API / `npm publish`）。

```
🌐 互联网   →   ⬇️ 下载(本机工具)   →   📦 暂存目录   →   ⬆️ REST API   →   🏢 内网 AK
```

---

## 🏗️ 架构

```
depsync/
├── main.go                    # Go 后端入口（加载 config、启动 server、banner）
├── embedded.go                # //go:embed frontend/dist/* → embed.FS
├── internal/                  # 后端实现
│   ├── server/                # chi 路由 + handler + SSE + 静态服务 + 结构化错误事件
│   ├── jobs/                  # 内存 job store + 事件 buffer + 订阅 fan-out（SSE 重放，panic 隔离）
│   ├── execx/                 # runBin(capture) + streamCommand(行流式) + 并发池(atomic)
│   ├── tools/                 # 工具检测（PATH + *_HOME 提示）
│   ├── fsbrowser/  fsutil/    # 目录浏览(含 Windows 盘符) + Mkdir + scanDir(POSIX 相对路径)
│   ├── akclient/              # ★ Artifact Keeper REST 客户端（共享连接池，流式+重试）
│   ├── lockfiles/             # npm/pnpm/yarn/bun lockfile 解析器（scoped 包名转义）
│   ├── npm/  maven/  python/  pip/  golang/   # 各生态下载/上传引擎
│   ├── config/  types/
├── e2e/                       # 端到端闭环测试 + 高并发压力测试
├── scripts/                   # 构建辅助脚本
├── frontend/                  # React + TS + Vite + Tailwind + shadcn/ui + Zustand
│   ├── src/
│   │   ├── config/ecosystems.ts             # ★ 数据驱动生态注册表（扩展点）
│   │   ├── store/{appStore,uiStore}.ts      # Zustand 状态
│   │   ├── lib/{api,useJob,utils}.ts        # API / SSE hook / 工具
│   │   └── components/  features/
│   └── dist/                 # 构建产物（被 //go:embed）
└── depsync.config.json       # 运行时生成（已 gitignore）
```

### 工程化要点

- **数据驱动注册表**：`frontend/src/config/ecosystems.ts` 是 UI 单一事实源。每个生态含 `accent/format/tools/status` + `download/upload` 字段描述符；`FlowCard` 据此泛型渲染表单，新增制品库无需写专属组件。
- **API 契约零改动**：Go 后端完全复刻原 Bun 后端的 20 个端点 + SSE 协议，前端无需任何修改。
- **REST API 取代 CLI**：原 `ak.exe`（`ak artifact push` / `ak repo list`）改为直接 HTTP 调用：`PUT /api/v1/repositories/{repo}/{path}`（raw bytes，`Authorization: Bearer <token>`，冲突 = 跳过）；`GET /api/v1/repositories`。无需临时 `config.toml` / `AK_*` 环境变量。
- **上传性能**：共享 `http.Transport` 连接池（TCP/TLS 连接在所有上传间复用），流式上传（不全量入内存）+ 瞬时错误自动重试（连接重置 / EOF / broken pipe），并发任务池用 lock-free `atomic` 计数器。
- **体积优化**：`go build -trimpath -ldflags "-s -w"`，单文件约 8MB（纯 Go，无 CGO 依赖）。
- **状态管理**：Zustand（`appStore` 服务端状态 + `uiStore` 持久化路径）。
- **组件库**：shadcn/ui（Radix 原语 + CVA），组件代码完全自有，深度主题化。

---

## 🔌 API 速览

| 方法 | 路径 | 说明 |
|----|------|------|
| GET | `/api/health` | `{ok, akPath, port}` |
| GET | `/api/state` | 配置 / 端口 / 快捷路径 |
| GET | `/api/tools` | 检测本机工具 |
| POST | `/api/config` | 保存配置 |
| POST | `/api/fs/browse` | 目录浏览 `{path}` |
| POST | `/api/fs/mkdir` | 新建文件夹 `{path}`（含缺失父目录，已存在则幂等） |
| POST | `/api/ak/test` | 测试 AK 连接 `{akUrl, token}` |
| POST | `/api/ak/repos` | 列出 AK 仓库 `{akUrl, token}` |
| POST | `/api/npm/scan` | 解析 lockfile `{content \| dir}` |
| POST | `/api/npm/download` | `{packages \| dir, outputDir, registry, concurrency}` |
| POST | `/api/npm/upload` | `{inputDir, akUrl, repo, token, method, concurrency}` |
| POST | `/api/maven/scan` | 定位 pom.xml `{dir}` |
| POST | `/api/maven/download` | `{pomDir, outputDir, mirror}` |
| POST | `/api/maven/upload` | `{dir, akUrl, repo, token, concurrency}` |
| POST | `/api/go/scan` | 定位 go.mod `{dir}` |
| POST | `/api/go/download` | `{projectDir, outputDir, goproxy, all}` |
| POST | `/api/go/upload` | `{dir, akUrl, repo, token, concurrency}` |
| POST | `/api/pip/scan` | 检测 Python 清单格式 `{content, filename}` |
| POST | `/api/pip/download` | `{content \| requirementsPath, outputDir, indexUrl}` |
| POST | `/api/pip/upload` | `{dir, akUrl, repo, token, concurrency}` |
| GET | `/api/jobs/:id/events` | 任务 SSE 事件流（事件可重放） |

> 错误约定：返回 JSON `{"error":"<msg>"}`；`/api/ak/test` 失败时 HTTP 200 + `{ok:false,error}`。

---

## 📝 说明与限制

- **npm 上传**：默认 `npm publish`（注册元数据，内网可 `npm install`）；可切 REST API 直推。
- **Maven 下载**：`dependency:go-offline` 要求 `pom.xml` 可解析；插件解析失败会提示。
- **pip 下载**：默认当前平台 wheel；跨平台镜像需自行补充。
- **重复上传幂等**：重复上传已存在的制品（HTTP 409 / E409 / `conflict` / `already exists`）归为「跳过」而非失败；同名包多个版本串行 publish，避免 packument 冲突。
- **安全**：令牌仅存本地，用于调用 AK REST API / `npm publish`；服务监听 `localhost`。

---

## 🧪 端到端测试（e2e）

`e2e/` 目录下有一套**真实的**集成测试 + **高并发压力测试**。前者针对运行的 Artifact Keeper 实例 + 本机包管理器跑完整的「下载 → 上传 → 内网安装」闭环；后者用本地 mock server 在高并发下压测上传管道的稳定性。测试用 `//go:build e2e` 标签隔离，不会出现在常规 `go test ./...` 中。

### 覆盖的闭环

每个测试都会：① 创建临时仓库 → ② 从公网下载真实依赖 → ③ 推送到 AK → ④ **仅**指向 AK（无 `,direct` / 公网回退）重新安装，断言成功。

| 生态 | 测试 | 下载 | 上传 | 内网安装验证 |
|------|------|------|------|-------------|
| **npm** | `TestNpm_Roundtrip` | `npm pack` 闭包（is-odd + is-number） | `npm publish` | `npm install --registry <AK>` + `npm view` |
| **Maven** | `TestMaven_Roundtrip` | `mvn dependency:go-offline`（commons-lang3 全树） | `PUT /maven/{repo}/{GAV}` | `mvn dependency:get -s <mirror→AK>` |
| **PyPI** | `TestPip_Roundtrip` | `pip download`（six wheel） | twine `POST /pypi/{repo}/` | `pip install --index-url <AK>/simple` |
| **Go** | `TestGo_Roundtrip` | `go mod download`（golang.org/x/mod） | `PUT /go/{repo}/{module}/@v/{ver}` | `GOPROXY=<AK> go mod download`（`GOSUMDB=off`） |

### 高并发压力测试

`e2e/concurrency_test.go` 用本地 mock server 压测上传管道（无需 AK，始终运行）：

| 测试 | 场景 | 验证点 |
|------|------|--------|
| `TestConcurrent_PutRawHighLoadNoPanic` | 300 制品 @ concurrency=32 + 元数据噪音 | 不 panic；900 制品全部送达；元数据不泄露 |
| `TestConcurrent_PutRawFlakyServerRetries` | 120 制品，每路径首连接强制关闭 | 瞬时错误自动重试恢复，全部成功 |
| `TestConcurrent_LiveAKManyArtifacts` | 200 制品并发推真实 AK | 需 `AK_TOKEN`，无则 skip |

### 运行方式

```bash
# 前置：运行中的 AK 实例 + 管理员令牌 + 各包管理器（npm/mvn/pip或uv/go）
set AK_URL=http://localhost:30080      # 默认即此值
set AK_TOKEN=<your-admin-token>

go test -tags=e2e ./e2e/ -v -timeout 900s
```

AK 不可达 / 令牌缺失 / 工具不在 PATH 时，对应测试会**自动跳过**（`t.Skip`），不报失败。高并发压力测试无需 AK，始终运行。

### 通过测试发现并修复的真实 bug

测试在编写过程中暴露了多个关键缺陷，全部已修复：

1. **上传路径方案错误**：原实现统一用 `PUT /api/v1/repositories/{repo}/{path}`，实测每个生态各有自己的 registry 路径（maven→`/maven/{repo}/{GAV}`、go→`/go/{repo}/@v/...`、pypi→twine `POST /pypi/{repo}/`、generic→`/api/v1/.../artifacts/{path}`）。已改为按格式分发的 `PushMaven/PushGo/PushGeneric/PushPyPI`。
2. **PyPI 上传在 Windows 把整个绝对路径当文件名**：`path.Base`（仅识别 `/`）对 `C:\...\six.whl` 返回整串，导致 AK simple index 无下载链接。已改用 `filepath.Base`。
3. **AK 仓库 format 名**：Maven 仓库的 format 是 `maven`（不是 `maven2`）。
4. **上传 panic（nil pointer）**：`putRaw` 用 `*bytes.Buffer` 作 body 无 `GetBody`，连接重置重试时读到已消费 body → `net/http` 内部 panic。已改为流式上传 + `GetBody` 重试。
5. **SSE 进度推送 panic**：上传 goroutine 向已断开的 SSE 连续写入，ResponseWriter 内部 `bufio.Writer` 为 nil → `Flush` panic 杀进程。已加 subscriber closed 标志 + `Emit` 隔离 recover。
6. **npm 同名包多版本被误跳过**：并发 publish 同一 packument 的多版本产生读-改-写竞争，后到版本被误判"已存在"。已按包名分组串行 publish。
7. **Maven 元数据误传**：`maven-metadata-*.xml` / `.lastUpdated` 等非制品文件被当制品上传，AK 校验拒绝。已加 `isArtifactFile` 过滤。
8. **pnpm scoped 包名截断**：`@types/babel__core` 被 `_` 截断成 `@types/babel`（不存在）。已改为只在 v5/v6 slash-style 剥离 peer 后缀。
9. **重复上传报错**：`E409`/`409`/`conflict` 未被识别为"已存在"，当成失败。已扩展跳过检测正则。
10. **上传连接不复用**：`putRaw` 每次新建 `http.Transport`，无连接池，批量上传慢 2.5x。已改共享 Transport。

### Artifact Keeper 各生态服务路径（实测）

| format | 下载/服务路径 | 上传方式 |
|--------|--------------|---------|
| npm | `/npm/{repo}/{pkg}` (packument) | `npm publish`（注册元数据） |
| maven | `/maven/{repo}/{groupId}/{aid}/{ver}/...` | `PUT`（保留 GAV） |
| go | `/go/{repo}/{module}/@v/{ver}.{info\|mod\|zip}` | `PUT`（.info 自动生成） |
| pypi | `/pypi/{repo}/simple/{pkg}/` (PEP 503) | twine `POST /pypi/{repo}/` |
| generic | `/api/v1/repositories/{repo}/artifacts/{path}` | `PUT` |
