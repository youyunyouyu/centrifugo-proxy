# centrifugo-proxy 启动流程

> 预览方式：右键本文件 → **Open with Preview Enhanced**（需安装 Markdown Preview Enhanced 扩展）

---

## 主链路

- [main()](../cmd/centrifugo-proxy/main.go#L6) — 程序入口，委托给 command 包
  - [Execute()](../internal/command/root.go#L34) — 创建 Cobra root command 并 Execute
    - [NewRootCommand()](../internal/command/root.go#L15) — 注册 `version` / `config` / `serve` 三个子命令
      - [newServeCommand()](../internal/command/serve.go#L16) — `serve` 子命令 RunE 回调：启动核心链路
        - [config.Load()](../internal/config/loader.go#L24) — YAML 配置加载 + Viper defaults + Validate
        - [observability.NewLogger()](../internal/observability/logger.go#L13) — zap 生产级 JSON logger
        - [server.NewGRPCServer()](../internal/server/grpc.go#L59) — **gRPC Server 构造**：handler 注册 + service 绑定 + 可选 NATS
        - [srv.Start()](../internal/server/grpc.go#L172) — **真正监听端口**：NATS Connect → Admin HTTP → Metrics → gRPC Serve(goroutine)
        - signal.Notify → GracefulShutdown

---

## 关键节点
### gRPC 请求处理流程
- [unaryInterceptor()](../internal/server/grpc.go#L304) — grpc请求拦截
  - [_CentrifugoProxy_Connect_Handler()](../internal/proxyproto/proxy_grpc.pb.go#L369) — grpc方法处理，如connect
    - [Connect()](../internal/server/service.go#L45) — 服务层处理
      - [Dispatch()](../internal/handler/dispatcher.go#L54) — 调度器根据配置，找出对应的handler
        - [Handle()](../internal/handler/native/default.go#L27) — 调用对应的handler处理请求

## 阶段展开

### 阶段 1：Cobra 命令解析 {#phase-cobra}

- [main()](../cmd/centrifugo-proxy/main.go#L6) — 入口一行 `command.Execute()`
- [Execute()](../internal/command/root.go#L34) — 创建 root command → `cmd.Execute()`；error 时 stderr + Exit(1)
- [NewRootCommand()](../internal/command/root.go#L15) — 注册三个子命令：
  - `newVersionCommand()` — 版本信息输出
  - `newConfigCommand()` — 配置生成 / 校验
  - `newServeCommand()` — **核心启动命令**

### 阶段 2：配置加载 {#phase-config}

- [config.Load()](../internal/config/loader.go#L24) — Viper 读取 YAML
  - path 显式则 SetConfigFile；否则自动搜 `./config.yaml` / `./configs/config.yaml`
  - [setDefaults()](../internal/config/loader.go#L100) — 注入默认值（gRPC `:9000`, Admin `:9001`, Metrics `:9090`）
  - [DefaultConfig()](../internal/config/config.go#L174) — 构造空值结构体
  - [cfg.Validate()](../internal/config/config.go#L219) — 校验 gRPC Address / Service Name / Handler Mode / Endpoint

### 阶段 3：Logger 初始化 {#phase-logger}

- [NewLogger()](../internal/observability/logger.go#L13) — zap 生产配置：
  - `parseLevel()` 解析 `info`/`debug`/`warn`/`error`
  - 输出 JSON 到 stdout，ISO8601 时间，毫秒级 Duration
- `defer logger.Sync()` — 退出前 flush

### 阶段 4：GRPCServer 构造 {#phase-construct}

[NewGRPCServer()](../internal/server/grpc.go#L59) 是核心装配函数，内部按序完成：

1. **Metrics 初始化**（可选）— `cfg.Observability.MetricsEnabled` 时 [observability.NewMetrics()](../internal/observability/metrics.go)
2. **gRPC ServerOptions** — `insecure.NewCredentials()` + [unaryInterceptor()](../internal/server/grpc.go#L304)（metrics + timing + debug log）+ MaxRecvMsgSize / MaxSendMsgSize
3. **Handler Registry** — [NewRegistry()](../internal/handler/interface.go#L54) 创建内存注册表
   - 注册 `"default"` → [native.NewDefaultHandler()](../internal/handler/native/default.go#L20)（纯 accept 响应）
4. **NATS 初始化**（仅 `cfg.NATS.Enabled=true` 时）
   - [nats.NewConnection()](../internal/nats/connection.go) — 连接工厂
   - [nats.NewPublisher()](../internal/nats/publisher.go) — 发布工厂
   - [router.NewEngine()](../internal/router/engine.go) — 构建路由规则引擎（如 `cfg.NATS.Routes` 非空）
   - 注册 NATS handlers: `"nats_publish"` / `"nats_map_publish"` / `"nats_map_remove"`，均调用 `.WithRouter(engine)`
5. **Dispatcher 构造** — [NewDispatcher()](../internal/handler/dispatcher.go#L35) 绑定 `cfg + registry + logger`
6. **gRPC Service 注册** — ⚡ **核心 Handler 绑定点**
   - [NewProxyService()](../internal/server/service.go#L27) 创建 Service 实例（持有 dispatcher）
   - `proxyproto.RegisterCentrifugoProxyServer(grpcSrv, svc)` — **绑定 13 个 RPC handler**
7. **Admin HTTP Server**（始终创建，Start 时按需启动）
   - [admin.NewServer()](../internal/admin/server.go#L42) — 注入 Deps{Config, Registry, Router, Version, BuildTime}

### 阶段 5：启动监听 {#phase-start}

[(*GRPCServer).Start()](../internal/server/grpc.go#L172) 按序启动组件：

```
s.natsEnabled? ──Yes──▶ natsConn.Connect()      // L174 同步阻塞
      │ No
      ▼
cfg.Admin.Enabled ──Yes──▶ admin.Start()         // L183 非致命，启动失败仅 warn
      │ No
      ▼
cfg.Observability.MetricsEnabled ──Yes──▶ startMetricsServer() // L190 Prometheus + /healthz
      │ No
      ▼
net.Listen("tcp", cfg.GRPC.Address)  // L196 绑定监听端口
      │
      ▼
goroutine: s.grpc.Serve(ln)          // L202 真正开始接收连接
```

- 所有 HTTP 服务器（Admin / Metrics）均在 `goroutine` 中运行，不阻塞主线程
- gRPC Serve 同样在 goroutine 中，让主线程进入 shutdown 信号等待

### 阶段 6：gRPC Handler 位置 {#phase-grpc-handlers}

> ⚠️ **核心入口**：`NewProxyService()` 在 `server/service.go`，所有 13 个 RPC 方法实现均在此文件。

#### Unary RPC 方法（均走 `dispatcher.Dispatch()`）

| RPC 方法 | handler 位置 | 函数定义行 |
|---|---|---|
| `Connect` | [service.go Connect()](../internal/server/service.go#L32) | L32 |
| `Refresh` | [service.go Refresh()](../internal/server/service.go#L41) | L41 |
| `Subscribe` | [service.go Subscribe()](../internal/server/service.go#L50) | L50 |
| `Publish` | [service.go Publish()](../internal/server/service.go#L59) | L59 |
| `RPC` | [service.go RPC()](../internal/server/service.go#L68) | L68 |
| `SubRefresh` | [service.go SubRefresh()](../internal/server/service.go#L77) | L77 |
| `MapPublish` | [service.go MapPublish()](../internal/server/service.go#L86) | L86 |
| `MapRemove` | [service.go MapRemove()](../internal/server/service.go#L95) | L95 |
| `NotifyCacheEmpty` | [service.go NotifyCacheEmpty()](../internal/server/service.go#L104) | L104 |
| `NotifyChannelState` | [service.go NotifyChannelState()](../internal/server/service.go#L113) | L113 |
| `SharedPollRefresh` | [service.go SharedPollRefresh()](../internal/server/service.go#L122) | L122 |

#### Streaming RPC 方法

| RPC 方法 | handler 位置 | 函数定义行 | 说明 |
|---|---|---|---|
| `SubscribeBidirectional` | [service.go SubscribeBidirectional()](../internal/server/service.go#L137) | L137 | 双向流，首消息 SubscribeRequest 建会话，后续 Publication 复用上下文 |
| `SubscribeUnidirectional` | [service.go SubscribeUnidirectional()](../internal/server/service.go#L217) | L217 | 服务端单向流，仅首 SubscribeRequest + SubscribeResponse |

#### Handler 内部调用链（Unary）

```
ProxyService.Publish(ctx, req)           // service.go#L59
    ↓
proxy.ConvertPublish(req)                  // proxy/convert.go#L56  proto → ProxyRequest
    ↓
dispatcher.Dispatch(ctx, proxyRequest)    // dispatcher.go#L54  查 config.GetHandler + registry.Get
    ↓
handler.Handle(ctx, req)                   // interface.go#L19  interface
    ├─→ DefaultHandler.Handle()           // native/default.go#L27  默认 accept
    ├─→ PublishHandler.Handle()           // native_nats/nats.go#L93  转发 NATS
    ├─→ MapPublishHandler.Handle()        // native_nats/nats.go#L112
    └─→ MapRemoveHandler.Handle()          // native_nats/nats.go#L131
    ↓
proxy.Publish(proxyResponse)               // proxy/convert_response.go  ProxyResponse → proto Response
```

#### Handler Registry 注册时机

[NewGRPCServer()](../internal/server/grpc.go#L59) 内按序注册：

- `registry.Register("default", ...)` — L87 — 始终注册
- `registry.Register("nats_publish", ...)` — L128 — NATS enabled 时
- `registry.Register("nats_map_publish", ...)` — L132 — NATS enabled 时
- `registry.Register("nats_map_remove", ...)` — L136 — NATS enabled 时

---

## 关闭链路 {#shutdown}

[(*GRPCServer).GracefulShutdown()](../internal/server/grpc.go#L238) 反向依赖序关闭：

```
SIGINT / SIGTERM 信号到达
    ↓
grpc.GracefulStop() ──timeout──▶ grpc.Stop()   // L249 / L257  超时默认 5s
    ↓
admin.GracefulShutdown()                         // L261  HTTP server Shutdown
    ↓
metricsHTTP.Shutdown()                           // L269  Metrics HTTP Shutdown
    ↓
natsConn.Close()                                 // L275  NATS 连接关闭 + metrics 置 0
```

所有组件关闭均 **非致命**：失败仅 Warn 日志，不阻断后续关闭。

---

## 辅助表格

### Handler 类型注册总览 {#handlers}

| 注册名 | 包 | Handler 实现 | 注册条件 |
|---|---|---|---|
| `default` | `internal/handler/native` | DefaultHandler.Handle() — 全 accept | 始终 |
| `nats_publish` | `internal/handler/native_nats` | PublishHandler.Handle() — NATS 转发 | `cfg.nats.enabled=true` |
| `nats_map_publish` | `internal/handler/native_nats` | MapPublishHandler.Handle() — NATS 转发 | `cfg.nats.enabled=true` |
| `nats_map_remove` | `internal/handler/native_nats` | MapRemoveHandler.Handle() — NATS 转发 | `cfg.nats.enabled=true` |

### Handler Mode 配置决策 {#handler-mode}

| Mode | 配置值 | 行为 |
|---|---|---|
| `native` | `config.HandlerModeNative` | Registry 中取 `entry.Handler` 名称直接调用 |
| `http` | `config.HandlerModeHTTP` | Registry 中取 HTTP transport handler（需自行注册） |
| 未配置 | — | 自动 fallback 到 `"default"` handler |

### 端口 / 监听地址 {#ports}

| 服务 | 配置项 | 默认值 | 启动条件 |
|---|---|---|---|
| gRPC | `grpc.address` | `:9000` | 始终 |
| Admin HTTP | `admin.address` | `:9001` | `admin.enabled=true` |
| Metrics HTTP | `observability.metrics_address` | `:9090` | `observability.metrics_enabled=true` |
| NATS | `nats.servers` | `nats://localhost:4222` | `nats.enabled=true` |

---

## 关键跳转索引 {#quick-index}

| 目的 | 点击（直接跳行） |
|---|---|
| **gRPC 入口 Handler（所有 RPC）** | [service.go NewProxyService()](../internal/server/service.go#L27) |
| **新增一个自定义 gRPC RPC handler** | [service.go 对应方法 L32–L228](../internal/server/service.go#L32) |
| **Handler 注册 / 新增内置 handler** | [grpc.go NewGRPCServer() L59 内 L86 / L128 附近](../internal/server/grpc.go#L86) |
| **Handler 接口定义** | [interface.go Handler + Registry + Dispatcher](../internal/handler/interface.go#L15) |
| **默认 Handler 实现** | [native/default.go Handle()](../internal/handler/native/default.go#L27) |
| **NATS Handler 实现** | [native_nats/nats.go PublishHandler.Handle()](../internal/handler/native_nats/nats.go#L93) |
| **请求路由（按 ProxyType → Handler）** | [dispatcher.go Dispatch()](../internal/handler/dispatcher.go#L54) |
| **Proto ↔ ProxyRequest 转换** | [proxy/convert.go ConvertPublish() 等](../internal/proxy/convert.go#L56) |
| **配置加载** | [config/loader.go Load()](../internal/config/loader.go#L24) |
| **配置结构 / 默认值** | [config/config.go Config struct L66](../internal/config/config.go#L66) |
| **gRPC Server 构造（装配主入口）** | [server/grpc.go NewGRPCServer()](../internal/server/grpc.go#L59) |
| **gRPC 启动监听** | [server/grpc.go Start()](../internal/server/grpc.go#L172) |
| **gRPC 拦截器（metrics + timing）** | [server/grpc.go unaryInterceptor()](../internal/server/grpc.go#L304) |
| **优雅关闭** | [server/grpc.go GracefulShutdown()](../internal/server/grpc.go#L238) |
| **Admin HTTP Server** | [admin/server.go NewServer() + Start()](../internal/admin/server.go#L42) |
| **Router 路由引擎（NATS subject 解析）** | [router/engine.go](../internal/router/engine.go) |
| **Proto Service 定义** | [proxy.proto service CentrifugoProxy L16](../api/proto/proxy.proto#L16) |
| **Cobra serve 命令** | [command/serve.go newServeCommand()](../internal/command/serve.go#L16) |
| **程序入口** | [cmd/centrifugo-proxy/main.go main()](../cmd/centrifugo-proxy/main.go#L6) |
