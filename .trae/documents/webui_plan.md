# centrifugo-proxy-web 路由管理 Web UI 实现计划

## Repository Research

### 现状

- **目标路径**：`E:\code\youyun\centrifugo-proxy-web`（全新目录，尚不存在）
- **后端 API**：centrifugo-proxy Admin HTTP API（`:9001`），6 个端点统一 `{ok, data, error}` 响应：
  - `GET /healthz` → 健康检查
  - `GET /status` → 版本 / 服务名 / NATS 状态 / handlers 列表
  - `GET /status/handlers` → handler 名称列表
  - `GET /status/routes` → 路由列表
  - `GET/POST/PUT/DELETE /api/admin/routes` → 路由 CRUD（DELETE 用 `?name=xxx`）
- **路由 JSON 结构**（与 `internal/router/engine.go` 的 `Route` 结构体一致）：
  ```jsonc
  {
    "name": "device-event",
    "enabled": true,
    "source": "publish",                 // 空 = 全部类型
    "priority": 100,                     // 高先匹配
    "match": { "type": "template", "pattern": "$device:{id}:event" },
    "target": { "subject": "device.{id}.event" },
    "continue_on_match": false            // false=first-wins, true=fan-out
  }
  ```
- **用户已有 Vue 3 + Vite + pnpm 经验**（本地 workstation 项目）

### 技术决策

| 选项 | 选择 | 理由 |
|---|---|---|
| 框架 | **Vue 3 + Vite + TypeScript** | 用户熟悉 + 生态成熟 + 轻量 SPA |
| 包管理 | **pnpm** | 已有本地经验 |
| UI 组件库 | **naive-ui** | 轻量、Tree-shakeable、TypeScript 原生、无 CSS-in-JS 运行时开销 |
| HTTP | **原生 fetch + 薄封装** | 避免 axios 依赖；统一错误处理 + 超时 + `{ok:false}` 错误识别 |
| 构建产物 | **纯静态 dist/** | 可独立部署（Nginx/Caddy）或嵌入 Go 二进制（`embed.FS`） |
| API 配置 | **顶部输入框 + localStorage** | 支持多环境切换（dev/staging/prod 各有不同 Admin 地址） |
| 图标 | **Lucide Vue** | 树摇 + 风格统一 |

### 路由 match 类型

| type | pattern 示例 | 说明 |
|---|---|---|
| `exact` | `chat:general` | 精确匹配 |
| `prefix` | `chat:` | 前缀匹配 |
| `template` | `$device:{id}:event` | 大括号提取变量 |
| `regex` | `^\$dev:(?P<id>\d+):` | Go regex 命名捕获组 |

---

## Files and Modules

新建独立项目 `E:\code\youyun\centrifugo-proxy-web\`，结构如下：

```
centrifugo-proxy-web/
├── index.html
├── package.json
├── pnpm-lock.yaml
├── tsconfig.json
├── vite.config.ts
├── .gitignore
├── README.md
├── public/
│   └── favicon.svg
└── src/
    ├── main.ts                      # Vue 应用入口
    ├── App.vue                      # 根组件（布局 + 路由视图）
    ├── router.ts                    # vue-router 配置
    ├── api/
    │   ├── client.ts                # HTTP fetch 封装（超时、baseURL、{ok:false} 处理）
    │   ├── admin.ts                 # Admin API 类型定义 + 函数（healthz/status/routes CRUD）
    │   └── types.ts                 # Route / Match / Target / ApiResponse 等 TS 类型
    ├── stores/
    │   └── admin.ts                 # Pinia：baseURL、status 缓存、handlers、routes
    ├── views/
    │   ├── Dashboard.vue            # 首页：版本、handlers 数、routes 数、health 状态
    │   ├── RoutesList.vue           # 路由表格：enable 开关、priority 列、编辑/删除按钮
    │   ├── RouteForm.vue            # 新增/编辑路由表单（同页按 name prop 切换）
    │   └── NotFound.vue             # 404
    ├── components/
    │   ├── AdminUrlInput.vue        # 顶部 API 地址输入 + localStorage 持久化
    │   ├── RouteTable.vue           # RoutesList 的表格子组件
    │   ├── RouteFormFields.vue      # RouteForm 的字段子组件（name/enabled/source/...）
    │   ├── MatchConfig.vue          # match.type 切换后的 pattern 编辑器（4 种模式）
    │   └── ConfirmDialog.vue        # 删除二次确认
    ├── composables/
    │   └── useAdmin.ts              # 初始化时拉 status + 全局暴露
    ├── style.css                    # 全局样式（CSS 变量 + naive-ui 主题）
    └── vite-env.d.ts
```

依赖（package.json）：

```jsonc
"dependencies": {
  "vue": "^3.5",
  "vue-router": "^4.5",
  "pinia": "^2.3",
  "naive-ui": "^2.40",
  "lucide-vue-next": "^0.400"
},
"devDependencies": {
  "vite": "^5.4",
  "@vitejs/plugin-vue": "^5.1",
  "typescript": "^5.6",
  "vue-tsc": "^2.1"
}
```

---

## Implementation Steps

依赖顺序严格按以下 8 步执行，每步完成才能进下一步。

### Step 1. 项目初始化 + 工具链

1. `pnpm create vite@latest centrifugo-proxy-web --template vue-ts`（在 `E:\code\youyun\` 下）
2. 改 `package.json` 加依赖，跑 `pnpm install`
3. 配置 `vite.config.ts`（端口 `:5173`、dev proxy `/api → http://localhost:9001` 方便开发）
4. 配置 `tsconfig.json`（strict、路径别名 `@/* → ./src/*`）
5. 加 `.gitignore`、`public/favicon.svg`

### Step 2. API 类型 + HTTP 客户端

1. `src/api/types.ts`：定义 `Route`、`Match`、`Target`、`ApiResponse<T>`（完整映射后端结构体）
2. `src/api/client.ts`：封装 fetch，统一 `baseURL`（localStorage `"admin_base_url"`，默认 `http://localhost:9001`）、10s 超时、`Content-Type: application/json`、错误处理（`ok=false` → throw；network error → throw）、拦截器钩子
3. `src/api/admin.ts`：实现 6 个函数 `getHealthz / getStatus / getHandlers / listRoutes / createRoute / updateRoute / deleteRoute(name)`

### Step 3. Store + Router + Entry

1. `src/stores/admin.ts`（Pinia）：状态 `baseURL / status / handlers / routes / loading / error`，action `fetchAll / refreshStatus / setBaseURL`
2. `src/router.ts`：3 条路由 `/ → Dashboard`、`/routes → RoutesList`、`/routes/new → RouteForm(mode=new)`、`/routes/:name/edit → RouteForm(mode=edit)`
3. `src/main.ts`：挂载 naive-ui 的 `NConfigProvider` + `NMessageProvider` + `NDialogProvider`，安装 Vue + Pinia + Router
4. `src/App.vue`：Naive UI `NLayout`（顶部栏 `NLayoutHeader` + 内容区 `NLayoutContent`），顶部左侧 logo + 中间路由链接 + 右侧 `AdminUrlInput` 组件

### Step 4. Dashboard 首页

1. 顶部健康状态徽章（绿/红，`/healthz` 状态每 15s 自动刷新）
2. 四格 stat card：**版本号** / **NATS 状态** / **注册 Handlers 数** / **路由规则数**（从 `/status` + `/status/routes` 合并）
3. handlers 列表（从 `/status/handlers`）
4. 底部入口链接跳 `/routes`

### Step 5. 路由列表页

1. 表格（Naive `NDataTable`）：列 `name`、`enabled`（`NSwitch` 行内 toggle → PUT 自身）、`source`、`priority`、`match.type`、`match.pattern`（截断 + tooltip）、`target.subject`（截断 + tooltip）、`continue_on_match`、操作列（编辑按钮 + 删除按钮）
2. 顶部工具栏：「新增路由」按钮 → `/routes/new`；基础刷新按钮
3. 空状态引导 + 加载骨架屏
4. 删除按钮 → `NPopconfirm`（确认框）→ 调 `DELETE /api/admin/routes?name=xxx`

### Step 6. 表单组件 + MatchConfig 子组件

路由 JSON 结构直接来自后端 `router.Route`，表单字段一一映射：
- `name`（text）、`enabled`（switch，默认 true）、`source`（text，placeholder "留空 = 全部类型"）
- `priority`（number，int，默认 0）
- `match.type`（select：exact / prefix / template / regex）→ 切换 `MatchConfig` 组件
- `match.pattern`（text，根据 type 变 placeholder 和校验规则）
- `target.subject`（text）
- `continue_on_match`（switch，默认 false）

**MatchConfig 子组件**：根据 `match.type` 切换 4 种编辑器，各自加 inline 示例和校验：
- exact: `chat:general`
- prefix: `chat:`
- template: `$device:{device_id}:event` （提示"大括号包裹 = 变量提取"）
- regex: `^\$dev:(?P<id>\d+):` （提示"Go regex 命名捕获组"，提交前可选「在本地预验证」按钮：`new RegExp(pattern)`）

表单底部：保存（POST/PUT 根据 mode）、取消、删除（edit 模式）、重置。提交前本地校验：name 非空、target.subject 非空、regex 模式下正则必须能被 `new RegExp` 解析。

### Step 7. 辅助组件 + composable

1. `AdminUrlInput.vue`：输入框 + localStorage `"admin_base_url"` key（key 固定、值持久化），默认 `http://localhost:9001`，输入变化触发 store `setBaseURL` + `fetchAll`
2. `ConfirmDialog.vue`：封装 Naive `NPopconfirm`
3. `composables/useAdmin.ts`：返回 `store, refresh, loading, error`，各 view 统一调用入口
4. `NotFound.vue`：简单 404 页面

### Step 8. 样式 + README + 构建验证

1. `src/style.css`：CSS 变量（`--primary` 等）+ naive-ui 覆盖（小、干净）
2. 写 `README.md`（快速开始 / dev / build / 目录结构 / API 说明）
3. `pnpm dev` 启动，浏览器手动点击 Dashboard + RoutesList + RouteForm 基本流程
4. `pnpm build`，确认 `dist/` 产物静态可用
5. 可选：在 centrifugo-proxy 后端跑 `curl http://localhost:9001/api/admin/routes` 检查 API 实际可用，然后让浏览器对接

---

## Dependencies and Considerations

1. **Naive UI vs Element Plus**：选 naive-ui 因为它是 2026 年依然活跃维护、Tree-shake 彻底、无运行时 CSS-in-JS 的老牌中文组件库。Element Plus 体积略大（~500KB），naive-ui 按需引入后约 150-200KB。
2. **前端 ↔ 后端 CORS**：当前 Admin Server 没配 CORS。开发时 vite dev proxy 绕过（`/api → http://localhost:9001`）；生产部署时要么同源（Go embed）、要么 centrifugo-proxy 后续加 CORS 头。Plan 中**暂时不改后端**，在 README 里标注这点。
3. **Proxy 配置**：vite.config.ts 的 dev proxy 把 `/api` 前缀替换掉，所以前端用 `/api/admin/routes` 实际上变成后端的 `/api/admin/routes`——URL 恰好一致，无需 rewrite path。
4. **Windows pnpm 兼容性**：`pnpm create vite` 在 Windows 上要注意 PowerShell 环境，用 `.cmd` 可执行文件（`pnpm.cmd`）。
5. **baseURL 持久化**：localStorage 键名 `"cp_admin_base_url"`，默认值 `http://localhost:9001`，开发多环境切换时用户手动改。

---

## Validation

| # | 检查 | 方式 |
|---|------|------|
| 1 | `pnpm dev` 启动无错误 | Shell 输出 `ready in XXX ms` |
| 2 | Dashboard 能拉状态 | 浏览器打开 `/`，显示版本 / handlers / routes 数 |
| 3 | 路由列表能拉 + 表格渲染 | `/routes` 打开有数据行（或空状态） |
| 4 | 新增路由提交成功 | `/routes/new` 填表单 → 保存 → 跳回列表 → 看到新行 |
| 5 | 编辑路由 → priority 改 100 → 保存 | 表格里 edit → 改数字 → 保存 → 列表反映 |
| 6 | 删除路由确认弹窗 → 成功 | 删除按钮 → 确认 → 列表消失 |
| 7 | invalid regex 被本地拦住 | regex 表单输入 `[unclosed` → 保存按钮禁用 + 错误提示 |
| 8 | Admin URL 切换 | 顶部改 `http://other:9001` → localStorage 持久化 → 刷新仍生效 |
| 9 | build 成功 + dist 纯静态 | `pnpm build` → `ls dist/` 有 `index.html` + `assets/`，无 node_modules |

---

## Risks

| 风险 | 处理 |
|------|------|
| **centrifugo-proxy 后端 CORS 未开启**：浏览器直接 fetch `http://other:9001/api/admin/routes` 会被跨域拦截 | 开发用 vite dev proxy 绕过；生产要么同源（Go embed 静态文件），要么后续给 Admin Server 加 `Access-Control-Allow-Origin` |
| **路由 CRUD 并发写入**：admin.Server 是单进程内存，多实例时不同步 | 已在 Phase 5 设计文档中标注——Redis 路由同步留到后续迭代 |
| **后端路由名重复时 POST 返回 409 Conflict** | 前端 create 时捕获 409，弹 `NMessage.error("路由名已存在")` + 表单 name 字段标红 |
| **后端返回 `router not initialized (503)`** | Dashboard/RoutesList 统一捕获，状态 badge 变红 + 提示 "请启用 nats.enabled=true 并配置 routes" |
| **Windows PowerShell 跑 pnpm**：`pnpm` 命令可能找不到 | 用 `& "D:\path\to\pnpm.cmd"` 或者确认 `pnpm -v` 可用；失败时提示用户先装 Node.js LTS |
