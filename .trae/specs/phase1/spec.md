# centrifugo-proxy Phase 1 - Product Requirements Document

## Overview

- **Summary**: 创建一个 Golang gRPC Proxy 服务，通过 Centrifugo 官方 gRPC Proxy 协议接收 Centrifugo 的请求。Phase 1 实现项目骨架、协议接入、CLI、配置管理和基础 gRPC Server。
- **Purpose**: 建立 centrifugo-proxy 服务的最小可运行状态，能够启动 gRPC Proxy Server 并响应 Centrifugo 的 gRPC 调用。Phase 1 为后续 Handler 系统、NATS 接入和动态路由奠定基础。
- **Target Users**: 后端开发者，系统运维人员。

## Goals

- 创建 Go 项目骨架，确定模块路径和依赖版本
- 引入 Centrifugo fork 的 proxy.proto 及生成产物
- 实现 Cobra CLI：version, serve, config init, config validate
- 实现 Viper 配置加载（YAML）
- 实现 gRPC Proxy Server，能够接收并响应所有 13 个 RPC
- 实现服务生命周期管理（启动、优雅关闭）
- 提供示例配置文件

## Non-Goals

- 不实现 Handler Registry、Dispatcher、HTTP Handler
- 不实现 NATS 接入、Publish/NATS 转发
- 不实现动态路由引擎
- 不实现 Admin HTTP API
- 不实现 Prometheus 监控和完整 Zap 日志
- 不实现 Docker 部署
- 不实现 SubscribeBidirectional/SubscribeUnidirectional 的完整流式处理（Phase 1 仅建立协议适配框架，返回 Unimplemented）

## Background & Context

### Centrifugo fork 调研结论

**Proto 文件来源**: `https://github.com/youyunyouyu/centrifugo/tree/dev/internal/proxyproto/proxy.proto`
- Centrifugo commit: dev 分支最新
- Package: `centrifugal.centrifugo.proxy`
- go_package: `"./;proxyproto"`（相对路径，生成包名 proxyproto）
- 完整消息定义见调研附录 A

**Service**: `CentrifugoProxy` — 13 个 RPC

| RPC | 类型 | Phase 1 处理 |
|-----|------|-------------|
| Connect | Unary | 返回默认 ConnectResult（user=""） |
| Refresh | Unary | 返回默认 RefreshResult（expired=false） |
| Subscribe | Unary | 返回默认 SubscribeResult |
| Publish | Unary | 返回默认 PublishResult（允许发布） |
| RPC | Unary | 返回空 RPCResult |
| SubRefresh | Unary | 返回默认 SubRefreshResult |
| SubscribeUnidirectional | Server Stream | 返回 Unimplemented |
| SubscribeBidirectional | Bidi Stream | 返回 Unimplemented |
| NotifyCacheEmpty | Unary | 返回空 NotifyCacheEmptyResult |
| NotifyChannelState | Unary | 返回空 NotifyChannelStateResult |
| MapPublish | Unary | 返回默认 MapPublishResult |
| MapRemove | Unary | 返回默认 MapRemoveResult |
| SharedPollRefresh | Unary | 返回空 SharedPollRefreshResult |

**关键发现**:
- proto 文件 788 行，32892 bytes
- 生成产物 3 个文件：proxy.pb.go (147KB), proxy_grpc.pb.go (31KB), raw.go (540B)
- Centrifugo fork 用了 **自定义后处理**：`gomodifytype` 把所有 `[]byte` 替换为自定义 `Raw` 类型，`gomodifytags` 移除部分 User 字段的 `omitempty`
- 不能自行重新生成 proto 代码，必须使用 Centrifugo fork 已生成的产物

### Proto 代码生成方案

**决策**: 直接复制 Centrifugo fork 已生成的文件，不重新运行 protoc。

**理由**:
1. Centrifugo fork 的生成流程包含 `gomodifytype`（`[]byte` → `Raw`）和 `gomodifytags`（JSON tag 修改）两个自定义后处理步骤
2. 本地未安装 protoc（需要另外安装）
3. 直接复制确保与 Centrifugo fork 100% 兼容
4. Proto 文件保持在项目中，后续如需重新生成可安装工具链

**复制文件清单**:
- `proxy.proto` — 放入 `api/proto/` 版本管理
- `proxy.pb.go` — 放入 `internal/proxyproto/`
- `proxy_grpc.pb.go` — 放入 `internal/proxyproto/`
- `raw.go` — 放入 `internal/proxyproto/`
- 不复制 `convert.go`/`encode.go`/`decode.go`（这些依赖 `centrifuge` 包和 HTTP 处理，Phase 1 不需要）

### Go 版本与依赖

- 本地 Go: `go1.27.3`
- Centrifugo fork: `go 1.27.0` ✅ 兼容
- gRPC 版本: `google.golang.org/grpc v1.85.0`（Centrifugo fork 使用）
- protobuf 版本: `google.golang.org/protobuf v1.36.12`
- protoc-gen-go-grpc v1.6.0 要求 gRPC-Go v1.64.0+ ✅

### gRPC Server Interface 摘要

```go
type CentrifugoProxyServer interface {
    Connect(context.Context, *ConnectRequest) (*ConnectResponse, error)
    Refresh(context.Context, *RefreshRequest) (*RefreshResponse, error)
    Subscribe(context.Context, *SubscribeRequest) (*SubscribeResponse, error)
    Publish(context.Context, *PublishRequest) (*PublishResponse, error)
    RPC(context.Context, *RPCRequest) (*RPCResponse, error)
    SubRefresh(context.Context, *SubRefreshRequest) (*SubRefreshResponse, error)
    SubscribeUnidirectional(*SubscribeRequest, grpc.ServerStreamingServer[StreamSubscribeResponse]) error
    SubscribeBidirectional(grpc.BidiStreamingServer[StreamSubscribeRequest, StreamSubscribeResponse]) error
    NotifyCacheEmpty(context.Context, *NotifyCacheEmptyRequest) (*NotifyCacheEmptyResponse, error)
    NotifyChannelState(context.Context, *NotifyChannelStateRequest) (*NotifyChannelStateResponse, error)
    MapPublish(context.Context, *MapPublishRequest) (*MapPublishResponse, error)
    MapRemove(context.Context, *MapRemoveRequest) (*MapRemoveResponse, error)
    SharedPollRefresh(context.Context, *SharedPollRefreshRequest) (*SharedPollRefreshResponse, error)
    mustEmbedUnimplementedCentrifugoProxyServer()
}
```

### Proto 关键消息结构

**PublishRequest**:
```
client, transport, protocol, encoding, user, channel, data, b64data, meta, labels
```

**PublishResponse**: 三元组 { result, error, disconnect }
- `result = PublishResult{}` → 允许发布
- `error = Error{code, message, temporary}` → 拒绝
- `disconnect = Disconnect{code, reason}` → 断开连接

**通用错误模式**:
- `Error.code`: 400-1999，业务错误码
- `Disconnect.code`: 4000-4499 告诉客户端重连，4500-4999 不重连

## Functional Requirements

- **FR-1**: 项目骨架 - 创建 Go module，使用 Go 1.27，引入 Cobra、Viper、gRPC、testify 依赖
- **FR-2**: Proto 接入 - 引入 Centrifugo fork 的 proxy.proto 和生成产物（proxy.pb.go, proxy_grpc.pb.go, raw.go）
- **FR-3**: CLI - 实现 `centrifugo-proxy version`, `centrifugo-proxy serve --config <path>`, `centrifugo-proxy config init`, `centrifugo-proxy config validate --config <path>`
- **FR-4**: 配置加载 - 支持 YAML 配置文件，包含 gRPC 地址、Admin 地址、Handler 配置占位
- **FR-5**: gRPC Server - 监听配置的端口，实现 CentrifugoProxyServer 接口，嵌入 UnimplementedCentrifugoProxyServer
- **FR-6**: 默认响应 - 所有 Unary RPC 返回"接受"默认响应；流式 RPC 返回 Unimplemented
- **FR-7**: 生命周期 - serve 命令启动 gRPC Server，处理 SIGINT/SIGTERM 优雅关闭（grace period 5s）
- **FR-8**: 配置校验 - config validate 检查配置格式，config init 生成示例配置
- **FR-9**: 示例配置 - 提供 configs/config.example.yaml

## Non-Functional Requirements

- **NFR-1**: 代码编译通过（go build ./...）
- **NFR-2**: 单测通过（go test ./...）
- **NFR-3**: go vet 无警告
- **NFR-4**: 服务可以启动并监听配置的 gRPC 端口
- **NFR-5**: gRPC Server 能够响应 Centrifugo 的 gRPC 调用并返回合法 protobuf 响应
- **NFR-6**: 优雅关闭在收到信号后 5 秒内完成

## Constraints

- **Technical**:
  - 不能重新定义 proto 文件，必须使用 Centrifugo fork 的原始协议
  - 不能自行运行 protoc 生成代码（无工具链），必须复制 fork 的生成产物
  - Go 版本锁定 1.27（本地 1.27.3）
  - gRPC 版本需与 fork 兼容（建议 v1.85.0）
  - proxy_grpc.pb.go 要求 gRPC-Go v1.64.0+
- **Dependencies**:
  - Centrifugo fork dev 分支的 proxy.pb.go / proxy_grpc.pb.go / raw.go
  - Cobra v1.10.2, Viper v1.21.0（Centrifugo fork 使用的版本）
  - testify v1.12.1

## Assumptions

- 本地 Go 1.27.3 与 Centrifugo fork 的 go 1.27.0 兼容
- 生成的 proto 代码包名 `proxyproto` 可以被项目直接导入
- Centrifugo fork 的 proxy.proto 不依赖其他外部 proto 文件
- 示例配置中的 handler 配置占位可以为空或默认值
- Phase 1 的 gRPC Server 不需要 HTTP Handler 辅助代码（encode.go/decode.go）

## Acceptance Criteria

### AC-1: 项目骨架可编译
- **Type**: `rule`
- **Given**: 已创建 Go module 和所有源文件
- **When**: 执行 `go build ./...`
- **Then**: 编译成功，无错误输出
- **Pass Condition**: exit code 0
- **Evidence**: 命令执行结果

### AC-2: gRPC Server 能够监听
- **Type**: `rule`
- **Given**: 配置文件中 gRPC 监听地址为 localhost:9000
- **When**: 执行 `centrifugo-proxy serve --config configs/config.example.yaml`
- **Then**: 服务启动并监听 9000 端口，日志输出启动成功
- **Pass Condition**: `netstat -ano | findstr 9000` 显示 LISTENING
- **Evidence**: 端口监听状态 + 日志输出

### AC-3: gRPC Server 响应 Connect 请求
- **Type**: `rule`
- **Given**: gRPC Server 已启动
- **When**: 发送 CentrifugoProxy.Connect gRPC 请求
- **Then**: 返回合法的 ConnectResponse（result 为空表示接受连接）
- **Pass Condition**: 返回 protobuf 响应，无错误
- **Evidence**: gRPC 调用结果

### AC-4: gRPC Server 响应 Publish 请求
- **Type**: `rule`
- **Given**: gRPC Server 已启动
- **When**: 发送 CentrifugoProxy.Publish gRPC 请求
- **Then**: 返回合法的 PublishResponse（result 为空表示允许发布）
- **Pass Condition**: 返回 protobuf 响应，无错误
- **Evidence**: gRPC 调用结果

### AC-5: CLI 命令可用
- **Type**: `rule`
- **Given**: centrifugo-proxy 已编译
- **When**: 执行各 CLI 子命令
- **Then**:
  - `centrifugo-proxy version` 输出版本信息
  - `centrifugo-proxy serve --help` 显示帮助
  - `centrifugo-proxy config init` 生成示例配置
  - `centrifugo-proxy config validate --config configs/config.example.yaml` 输出校验通过
- **Pass Condition**: 各命令正常执行，返回码 0
- **Evidence**: CLI 命令执行结果

### AC-6: 单元测试通过
- **Type**: `rule`
- **Given**: 已实现的代码
- **When**: 执行 `go test ./... -v`
- **Then**: 所有测试通过
- **Pass Condition**: 无 FAIL 或 panic
- **Evidence**: 测试输出

### AC-7: 优雅关闭
- **Type**: `rule`
- **Given**: gRPC Server 正在运行
- **When**: 发送 SIGINT 或 SIGTERM
- **Then**: 服务在 5 秒内停止并退出
- **Pass Condition**: 进程在 grace period 内退出
- **Evidence**: 进程退出日志

### AC-8: 代码质量
- **Type**: `rule`
- **Given**: 已实现的代码
- **When**: 执行 `go vet ./...`
- **Then**: 无警告
- **Pass Condition**: exit code 0
- **Evidence**: vet 输出

### AC-9: 目录结构清晰
- **Type**: `rubric`
- **Dimension**: 模块划分的清晰度和可扩展性
- **Scale**: 1-5
- **Anchors**: 
  - 1 = 所有代码堆在 main.go，无分层
  - 3 = 基本分层，但跨模块依赖明显
  - 5 = 职责边界清晰，模块间通过接口解耦，便于 Phase 2-7 扩展
- **Pass Threshold**: >= 4
- **Evidence**: 目录结构、import 关系

### AC-10: Proto 协议完整性
- **Type**: `rule`
- **Given**: proxy.pb.go 和 proxy_grpc.pb.go 已复制
- **When**: 用 go doc 检查 CentrifugoProxyServer 接口
- **Then**: 包含全部 13 个 RPC（含 2 个流式 RPC）
- **Pass Condition**: 接口完整
- **Evidence**: `go doc` 输出

## Open Questions

- [x] Centrifugo fork 的 go_package 如何处理？→ 直接复制生成产物，包名 proxyproto，目录 internal/proxyproto/
- [x] 是否需要安装 protoc 工具链？→ Phase 1 不需要，后续如需自定义 proto 再安装
- [x] convert.go/encode.go/decode.go 是否复制？→ 不复制，Phase 1 不需要 HTTP 处理
- [ ] 项目 Go module 名称？→ 待确定（暂定 `github.com/youyunyouyu/centrifugo-proxy`）
- [ ] Proto 文件版本如何追踪？→ 记录 Centrifugo dev 分支 commit hash 或 fork URL
