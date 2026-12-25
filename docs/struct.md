## 目录
centrifugo-proxy/
├── cmd/centrifugo-proxy/main.go              ← 7 行极简入口
├── internal/
│   ├── command/                               ← CLI 层（Cobra）
│   │   ├── root.go, serve.go, version.go, config.go
│   │   └── command_test.go                    (6 tests)
│   ├── config/                                ← 配置层（Viper）
│   │   ├── config.go, loader.go
│   │   └── config_test.go                     (8 tests)
│   ├── server/                                ← gRPC Server 层
│   │   ├── grpc.go, service.go
│   │   └── grpc_test.go                       (4 tests, 含端到端)
│   ├── proxyproto/                            ← Centrifugo fork 生成产物
│   │   ├── proxy.pb.go, proxy_grpc.pb.go, raw.go
│   └── observability/logger.go                ← slog JSON 日志
├── api/proto/                                 ← Proto 版本管理
│   ├── proxy.proto + README.md
├── configs/config.example.yaml
├── go.mod / go.sum
└── .trae/specs/phase1/                        ← Spec Mode 产物
    ├── spec.md, tasks.md, review.md

## 架构    

┌──────────────────────────────────────────────────────────────────┐
│ gRPC Server (CentrifugoProxyServer)                              │
│  service.go: 11 个 RPC 方法                                      │
└────────────────────┬─────────────────────────────────────────────┘
                     │
  Proto Request      │  Proto Response
       ▼             │       ▲
┌──────────────────┐ │ ┌────────────────────────┐
│  internal/proxy  │ │ │  Convert*.go          │
│  convert.go      │─┴───────────────────────►│
│                  │   convert_response.go     │
└────────┬─────────┘   (11 个转换器)          │
         │                                    │
         ▼                                    │
┌───────────────────────────────────────────┐│
│  ProxyRequest / ProxyResponse (model)     ││
│  ├─ ProxyType 枚举 (13 种 RPC)             ││
│  ├─ Action: accept / error / disconnect    ││
│  ├─ ErrorDetail / DisconnectDetail         ││
│  └─ RawRequest (保留原始 proto 结构)        ││
└───────────────────┬───────────────────────┘│
                    │                         │
                    ▼                         │
┌───────────────────────────────────────────┐│
│  Dispatcher (handler)                     ││
│  根据 Config.Proxy.Handlers[type]         ││
│  决定调哪个 Handler                          ││
│  ├─ 有配置 → Registry.Get(entry.Handler)  ││
│  └─ 无配置 → "default" fallback            ││
└───────────────────┬───────────────────────┘│
                    │                         │
        ┌───────────┼───────────┐            │
        ▼           ▼           ▼            │
┌──────────┐ ┌──────────┐ ┌──────────┐      │
│ Registry │ │  Native  │ │   HTTP   │      │
│ (map)    │ │ Handler  │ │  Handler │      │
│          │ │ (默认)   │ │ (占位)   │      │
│ default  │ │ AcceptOK │ │ 待 NATS  │      │
│ my-cust  │ │          │ │ 后完善   │      │
└──────────┘ └──────────┘ └──────────┘      │
                                              │
                    ◄────────────────────────┘


## nats 架构
┌─────────────────────────────────────────────────────────────┐
│                    gRPC Server                              │
│                                                             │
│  publish  ──► Dispatcher ──► nats_publish handler           │
│  map_publish ──► Dispatcher ──► nats_map_publish handler    │
│  map_remove ──► Dispatcher ──► nats_map_remove handler      │
│                                                             │
│           (failure_policy: reject/allow)                    │
└─────────────────────────┬───────────────────────────────────┘
                          │
                  nats.Publisher
                  (接口抽象)
                          │
         ┌────────────────┴────────────────┐
         ▼                                  ▼
┌────────────────────┐             ┌────────────────────┐
│ CoreNATSPublisher  │             │ JetStreamPublisher │
│ (mode: core)       │             │ (mode: jetstream)  │
└──────────┬─────────┘             └──────────┬─────────┘
           │                                   │
           ▼                                   ▼
┌─────────────────────────────────────────────────────────────┐
│                     nats.Connection                         │
│  连接管理 · 自动重连 · Drain 关闭 · JetStream Context        │
│  servers: [nats://localhost:4222]                           │
└─────────────────────────────────────────────────────────────┘                    


## 路由引擎架构
 Centrifugo Channel: "$device:394:event"
                    │
                    ▼
 ┌─────────────────────────────────────────────────┐
 │            router.Engine.Subjects()              │
 │                                                  │
 │  ┌─ route: device-event ──────────────────┐    │
 │  │ priority: 100, enabled: true            │    │
 │  │ source: publish                         │    │
 │  │ match: template "$device:{device_id}:event"  │    │
 │  │ → extracted: {device_id: "394"}         │    │
 │  │ target subject: "device.{device_id}.event"│   │
 │  │ → "device.394.event"  ✅ MATCH          │    │
 │  └─ continue_on_match: true ────────────────┘    │
 │                      │                           │
 │  ┌─ route: device-all ──────────────────────┐   │
 │  │ priority: 10, enabled: true              │   │
 │  │ match: prefix "$device:"                 │   │
 │  │ → "centrifugo.device.$device:394:event"  │   │
 │  └─ continue_on_match: false ── stop here ──┘   │
 │                      │                           │
 │  ┌─ MaxFanout=10 ── Dedupe=true                 │
 │  └─ Subject 安全校验（无通配符、无空层级）          │
 └──────────────────────┬──────────────────────────┘
                        │
                        ▼
          subjects: ["device.394.event",
                     "centrifugo.device.$device:394:event"]
                        │
                        ▼
          native_nats handler → nats.Publisher → NATS Server

## 集成架构

NewGRPCServer
  ├─ 创建 router.Engine（从 config.nats.routes）
  ├─ 注册 native_nats handlers（Publish/MapPublish/MapRemove，注入 Router）
  ├─ 创建 admin.Server（注入 Config + Registry + Router + Version + BuildTime）
  │   └─ 即使 admin.enabled=false 也创建，Start() 时才决定是否监听
  │
Start()
  ├─ NATS Connect（懒连接）
  ├─ Admin Start（条件启动，失败不致命 → warn 继续）
  └─ gRPC Serve
  │
GracefulShutdown()
  ├─ gRPC GracefulStop → 等 timeout 或强制 Stop
  ├─ Admin Shutdown（5s timeout）
  └─ NATS Close          