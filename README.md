# centrifugo-proxy

一个基于 Go 的独立 **Centrifugo gRPC Proxy** 服务，通过 Centrifugo 官方 gRPC Proxy 协议接收请求，按动态路由规则转发到 **NATS**（Core 或 JetStream）。

> 适用于 Centrifugo 需要将客户端消息（Publish / MapPublish / MapRemove / 双向订阅流等）路由到消息总线、微服务或外部系统的场景。

## 特性

- ✅ 完整实现 Centrifugo Proxy gRPC 协议，支持全部 11 种 Unary RPC + 2 种双向订阅流
- ✅ 可插拔 Handler Registry，内置 `default` (native) 和 `nats_publish` / `nats_map_publish` / `nats_map_remove`
- ✅ **动态路由引擎**：4 种匹配模式（exact / prefix / template / regex）+ 优先级 + fan-out + 去重
- ✅ **Admin HTTP API**：`/healthz`、`/status`、路由 CRUD（`/api/admin/routes`）
- ✅ **Prometheus Metrics**：gRPC / Handler / NATS / Router 四层指标
- ✅ **Zap 结构化日志**：生产 JSON / 开发 Console
- ✅ **NATS Core + JetStream** 双模式，可配置失败策略（reject / allow）
- ✅ **graceful shutdown**：gRPC → Admin → Metrics → NATS 依次退出
- ✅ Docker 多阶段构建（distroless/static 非 root 镜像）+ GitHub Actions CI

## 架构

```mermaid
flowchart TB
    C[Centrifugo] -->|gRPC Proxy| G[gRPC Server]
    G -->|Dispatcher| REG[Handler Registry]
    REG -->|default| D[Default Native Handler]
    REG -->|nats_publish/map/remove| N[NATSHandler]
    N -->|RouterEngine| R[Dynamic Route Rules]
    R -->|subject 模板替换| P[Publisher]
    P --> NC[NATS Core]
    P --> JS[NATS JetStream]
    G --> A[Admin HTTP :9001]
    G --> M[Metrics HTTP :9090]
    A --> R
```

## 技术栈

| 模块 | 技术 |
|---|---|
| 语言 | Go 1.27 |
| CLI | Cobra |
| 配置 | Viper (YAML) |
| RPC | gRPC + Centrifugo proxy.proto |
| NATS | nats.go v1.56 |
| 日志 | Zap v1.28 |
| 监控 | Prometheus client v1.25 |
| 测试 | testify v1.12 |
| 部署 | Docker / Docker Compose |

## 快速开始

### 环境要求

- Go 1.27+
- NATS Server（可选，默认 `nats://localhost:4222`）

### 构建

```bash
git clone <your-repo> centrifugo-proxy
cd centrifugo-proxy

go build -o centrifugo-proxy ./cmd/centrifugo-proxy
```

### 生成默认配置

```bash
./centrifugo-proxy config init --output configs/config.yaml
./centrifugo-proxy config validate --config configs/config.yaml
```

### 运行

```bash
./centrifugo-proxy serve --config configs/config.yaml
# 输出: level=info msg="starting centrifugo-proxy" version=dev grpc_address=:9000
#       level=info msg="gRPC server started" address=:9000
```

常用子命令：

```bash
./centrifugo-proxy version        # 版本信息（支持 ldflags 注入）
./centrifugo-proxy serve -c path  # 启动 gRPC server
./centrifugo-proxy config init    # 生成 YAML 模板
./centrifugo-proxy config validate --config file.yaml
```

## 配置参考

完整配置见 `configs/config.example.yaml`。核心字段：

```yaml
service:
  name: centrifugo-proxy
  graceful_shutdown_timeout: 5s

grpc:
  address: ":9000"           # gRPC Proxy 监听地址

admin:
  enabled: true               # 开启后监听 Admin HTTP
  address: ":9001"

observability:
  log_level: info             # debug | info | warn | error
  metrics_enabled: true       # 开启后监听 Prometheus 端点
  metrics_address: ":9090"

proxy:
  handlers:                    # 每个 proxy type 映射到一个已注册 handler
    publish:
      mode: native
      handler: nats_publish    # → 注册名，必须与 Registry 一致
    map_publish:
      handler: nats_map_publish
    map_remove:
      handler: nats_map_remove
    # 其他类型不写 = default handler

nats:
  enabled: true
  servers:
    - nats://localhost:4222
  publish:
    mode: core                # core | jetstream
    failure_policy: reject    # reject | allow
  routing:
    max_fanout: 10            # 单次 publish 最多 fan-out 数量
    dedupe: true
  routes:                     # ← 动态路由规则
    - name: device-event
      enabled: true
      source: publish         # 空 = 匹配所有类型
      priority: 100          # 高优先级先匹配
      match:
        type: template        # exact | prefix | template | regex
        pattern: "$device:{device_id}:event"
      target:
        subject: "device.{device_id}.event"
      continue_on_match: false  # false = first-wins; true = fan-out
```

### 4 种路由匹配模式

| type | pattern | channel | 提取变量 | 用途 |
|---|---|---|---|---|
| `exact` | `chat:general` | `chat:general` | — | 精确匹配 |
| `prefix` | `chat:` | `chat:general` / `chat:random`... | — | 前缀匹配 |
| `template` | `$device:{id}:event` | `$device:394:event` | `{id}`→`394` | 模板参数 |
| `regex` | `^\$dev:(?P<id>\d+):` | `$dev:394:xxx` | `id`→`394` | 灵活正则 |

**subject 安全校验**：拒绝 `.` 开头/结尾、连续 `..`、空白字符、NATS 通配符 `*`/`>`。

## Admin HTTP API

启用 `admin.enabled: true` 后暴露以下端点：

| Method | Path | 说明 |
|---|---|---|
| GET | `/healthz` | 健康检查 |
| GET | `/status` | 版本 / gRPC 地址 / NATS 状态 / handler 列表 |
| GET | `/status/handlers` | 已注册 handler 列表 |
| GET | `/status/routes` | 当前路由规则 |
| GET | `/api/admin/routes` | 路由列表 |
| POST | `/api/admin/routes` | 新增路由（body = Route JSON） |
| PUT | `/api/admin/routes` | 更新路由（body = Route JSON） |
| DELETE | `/api/admin/routes?name=xxx` | 删除路由 |

示例：

```bash
# 新增路由
curl -X POST http://localhost:9001/api/admin/routes \
  -H 'Content-Type: application/json' \
  -d '{
    "name": "chat-redirect",
    "enabled": true,
    "source": "publish",
    "priority": 50,
    "match": {"type": "prefix", "pattern": "chat:"},
    "target": {"subject": "chat.{channel}"}
  }'
```

## Prometheus Metrics

启用 `observability.metrics_enabled: true` 后暴露 `GET /metrics`，覆盖四层：

```
# gRPC 层
centrifugo_proxy_requests_total{proxy_type,result}
centrifugo_proxy_request_duration_seconds{proxy_type}

# Handler 层
centrifugo_proxy_handler_requests_total{proxy_type,handler,result}
centrifugo_proxy_handler_duration_seconds{proxy_type,handler}

# NATS 层
centrifugo_proxy_nats_publish_total{mode,result}
centrifugo_proxy_nats_publish_errors_total{mode}
centrifugo_proxy_nats_publish_duration_seconds{mode}
centrifugo_proxy_nats_connected

# Router 层
centrifugo_proxy_route_matched_total{route,source}
centrifugo_proxy_route_unmatched_total{source}
centrifugo_proxy_route_publish_targets_total
centrifugo_proxy_route_publish_partial_failures_total
```

## Docker

### 构建镜像

```bash
docker build -t centrifugo-proxy:latest .
```

### Docker Compose（本地开发）

```bash
docker compose up -d       # 启动 NATS + centrifugo-proxy
docker compose logs -f proxy

curl -s http://localhost:9001/healthz    # Admin
curl -s http://localhost:9090/metrics   # Prometheus
```

暴露端口：

| 端口 | 服务 |
|---|---|
| 9000 | gRPC Proxy |
| 9001 | Admin HTTP |
| 9090 | Prometheus Metrics |
| 4222 | NATS |
| 8222 | NATS Monitor |

## 项目结构

```
centrifugo-proxy/
├── cmd/centrifugo-proxy/      # CLI 入口（Cobra）
├── configs/                   # 示例配置
│   └── config.example.yaml
├── internal/
│   ├── admin/                 # Admin HTTP Server
│   ├── config/                # Config + Viper loader
│   ├── command/               # CLI 子命令
│   ├── handler/               # Handler Registry + Dispatcher + DispatcherOption
│   │   ├── native/            # Default native handler
│   │   └── native_nats/       # NATS Publish / MapPublish / MapRemove handlers
│   ├── model/                 # ProxyRequest / ProxyResponse 内部模型
│   ├── nats/                  # Connection + Publisher 接口（Core / JetStream 实现）
│   ├── observable/            # Zap Logger + Prometheus Metrics
│   ├── proxy/                 # Proto ↔ Internal 双向转换（11 种 RPC）
│   ├── proxyproto/            # Centrifugo fork 生成的 proxy.pb.go
│   ├── router/                # 动态路由引擎（exact / prefix / template / regex）
│   └── server/                # gRPC Server 生命周期 + Service 实现
├── Dockerfile
├── docker-compose.yml
├── .github/workflows/ci.yml   # lint / test / race / vuln / build / docker
└── go.mod
```

## 开发 & 测试

```bash
# 全量构建
go build ./...

# vet
go vet ./...

# 单元测试（当前 68 tests 全绿）
go test ./... -count=1

# 竞争检测
go test -race -count=1 ./...

# 漏洞扫描
go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./...
```

## Handler 扩展点

内置 handler：

| 注册名 | 类型 | 说明 |
|---|---|---|
| `default` | native | 所有类型的 fallback，直接 Accept |
| `nats_publish` | native_nats | Publish → 路由引擎 → NATS Publish |
| `nats_map_publish` | native_nats | MapPublish → 路由引擎 → NATS Publish |
| `nats_map_remove` | native_nats | MapRemove → 路由引擎 → NATS Publish |

自定义 handler：实现 `handler.Handler` 接口，在 `NewGRPCServer` 或 Admin 运行时 `registry.Register()` 注册。

## License

本项目仅供内部使用。
