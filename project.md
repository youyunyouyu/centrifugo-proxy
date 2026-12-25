# centrifugo-proxy 项目开发需求文档

## 1. 项目概述

### 1.1 项目名称

`centrifugo-proxy`

### 1.2 项目目标

使用 Golang 开发一个独立的 Centrifugo Proxy 服务，通过 Centrifugo 官方 gRPC Proxy 协议与 Centrifugo 通信。

项目主要承担以下职责：

1. 接收 Centrifugo 发起的 gRPC Proxy 请求。
2. 根据配置将不同 Proxy 接口分配给 HTTP Handler 或 Go Native Handler。
3. 提供可扩展的 Handler 注册机制，便于后续增加业务处理模块。
4. 将指定的 Centrifugo 消息按照动态路由规则转发到 NATS。
5. 支持 NATS Core 和 JetStream 两种发布模式。
6. 提供 HTTP Admin API，动态管理 NATS 路由规则。
7. 支持配置文件热加载、Prometheus 监控、结构化日志。
8. 支持 Docker 部署和后续水平扩展。

### 1.3 技术栈

| 模块 | 技术 |
|---|---|
| 开发语言 | Go |
| CLI | Cobra |
| 配置管理 | Viper |
| RPC 服务 | gRPC |
| 协议定义 | Centrifugo 官方 proxy.proto |
| HTTP 管理接口 | Gin |
| NATS 客户端 | github.com/nats-io/nats.go |
| 日志 | Zap |
| 监控 | Prometheus |
| 配置热加载 | fsnotify / Viper |
| 并发配置更新 | atomic.Pointer |
| 单元测试 | testify |
| Mock | go.uber.org/mock |
| 部署 | Docker / Docker Compose |

建议使用项目环境实际可用的稳定 Go 版本，不要为了使用尚未正式发布的版本而引入不必要的工具链依赖。

---

## 2. 整体架构

### 2.1 架构图

```mermaid
flowchart TB
    C[Centrifugo]
    G[gRPC Proxy Server]
    R[Proxy Handler Dispatcher]
    REG[Handler Registry]

    H1[HTTP Handler]
    H2[Native Go Handler]

    P[Publish Handler]
    M[MapPublish Handler]
    N[NATS Router]
    NR[Dynamic Route Rules]

    NC[NATS Core]
    JS[NATS JetStream]

    A[Admin HTTP API]
    CFG[Config Manager]
    PROM[Prometheus Metrics]

    C --> G
    G --> R
    R --> REG
    REG --> H1
    REG --> H2
    H2 --> P
    H2 --> M
    P --> N
    M --> N
    NR --> N
    N --> NC
    N --> JS

    A --> CFG
    CFG --> NR
    G --> PROM
    N --> PROM
```

### 2.2 核心设计原则

- gRPC 协议适配层与业务处理层分离。
- 不同 Proxy 接口可以独立选择 HTTP 或 Native 模式。
- 所有 Handler 通过统一接口注册和调用。
- NATS 路由独立于具体 Handler，可供多个消息入口复用。
- NATS Subject 不允许在业务代码中硬编码。
- 路由规则支持动态更新，不需要重启服务。
- 配置更新采用原子快照，不能影响正在处理的请求。
- 不允许业务 Handler 直接依赖底层 NATS 连接实现。
- 第一阶段优先完成标准消息发布转发，不要求一次性实现所有 Proxy 事件的业务逻辑。

---

## 3. Centrifugo gRPC Proxy 协议

### 3.1 协议来源

必须以项目当前使用的 Centrifugo fork 为准：

https://github.com/youyunyouyu/centrifugo/blob/dev/internal/proxyproto/proxy.proto

官方文档：

- https://centrifugal.dev/docs/server/proxy
- https://centrifugal.dev/docs/server/proxy_streams

### 3.2 重要要求

不要自行重新定义一套 Proxy Proto。

必须使用 Centrifugo 官方协议文件，保持与当前 fork 的兼容性。

开发前先检查：

1. Centrifugo `dev` 分支的 `proxy.proto`。
2. Proto 中定义的全部 Service、RPC、Request 和 Response。
3. 当前 fork 使用的 gRPC 包名和 Go package。
4. Centrifugo 编译时实际注册的 gRPC Service。

将协议文件纳入项目版本管理，明确记录来源和对应的 Centrifugo commit。

### 3.3 Proxy 接口分类

第一阶段需要建立完整的接口适配框架：

| 接口 | 主要用途 | 第一阶段处理 |
|---|---|---|
| Connect | 客户端连接认证 | 支持配置分配 Handler |
| Refresh | 连接刷新 | 支持配置分配 Handler |
| Subscribe | 订阅权限控制 | 支持配置分配 Handler |
| Publish | 普通客户端发布消息 | Native + NATS |
| RPC | 客户端 RPC 请求 | 支持配置分配 Handler |
| SubRefresh | 订阅刷新 | 支持配置分配 Handler |
| SubscribeUnidirectional | 单向订阅流 | 建立协议适配能力 |
| SubscribeBidirectional | 双向订阅流 | 建立协议适配能力 |
| MapPublish | Map Channel 消息发布 | Native + NATS 扩展 |
| MapRemove | Map Channel 删除 | 建立协议适配能力 |
| NotifyCacheEmpty | 缓存通知 | 预留 |
| NotifyChannelState | Channel 状态通知 | 预留 |
| SharedPollRefresh | Shared Poll 刷新 | 预留 |

注意：

Connect、Refresh、Subscribe 等主要是认证或权限控制事件，不能当作普通业务消息统一转发到 NATS。

普通客户端发布消息的主要入口是 Publish。双向订阅流和 MapPublish 也需要根据协议语义建立独立处理能力。

### 3.4 双向订阅流

SubscribeBidirectional 不能简单当成普通的一次性 RPC 处理。

需要：

- 正确处理 gRPC 双向流。
- 识别流中的客户端消息。
- 将消息交给统一内部处理流程。
- 根据协议要求返回对应响应。
- 正确处理客户端断开、取消、超时和流错误。

第一阶段可以先实现基础适配与测试，具体消息转发功能允许后续逐步完善。

---

## 4. Handler 注册与分发系统

### 4.1 设计目标

采用 C + D 模式：

- C：混合处理模式。每个 Proxy 接口可以单独配置 HTTP 或 Native。
- D：Handler 注册模式。可以通过注册新的 Handler 扩展功能，不需要修改 gRPC 主入口的分发逻辑。

### 4.2 统一 Handler 接口

内部业务 Handler 不直接依赖 gRPC Proto 类型。

建议设计统一模型：

```go
type Handler interface {
    Handle(
        ctx context.Context,
        req *ProxyRequest,
    ) (*ProxyResponse, error)
}
```

内部请求：

```go
type ProxyRequest struct {
    Type          string
    Channel       string
    UserID        string
    ClientID      string
    Data          []byte
    RawRequest    any
    Metadata      map[string]string
}
```

内部响应：

```go
type ProxyResponse struct {
    Result  any
    Error   error
}
```

以上结构为初始设计，具体字段需要根据各个 Proxy RPC 的协议定义进行完善，不能为了统一接口而丢失协议字段。

对于不同类型 RPC，可以在统一接口之外提供类型安全的扩展接口。

### 4.3 Registry

```go
type HandlerRegistry interface {
    Register(name string, handler Handler) error
    Get(name string) (Handler, bool)
    List() []string
}
```

要求：

- Handler 名称不能重复注册。
- 支持程序启动时注册内置 Handler。
- 支持后续模块注册自定义 Handler。
- 未注册的 Handler 必须返回明确错误。
- Registry 应支持并发安全访问。

### 4.4 Handler 分发流程

```text
Centrifugo
    |
    v
gRPC Proxy Adapter
    |
    v
转换为内部 ProxyRequest
    |
    v
根据接口类型查询配置
    |
    +---- HTTP 模式 ----> HTTP Handler
    |
    +---- Native 模式 -> Handler Registry
    |
    v
转换为对应 Proto Response
    |
    v
返回 Centrifugo
```

### 4.5 配置示例

```yaml
proxy:
  handlers:
    connect:
      mode: http
      handler: default
      endpoint: http://dms-server/api/proxy/connect
      timeout: 3s

    refresh:
      mode: http
      handler: default
      endpoint: http://dms-server/api/proxy/refresh
      timeout: 3s

    subscribe:
      mode: native
      handler: default

    publish:
      mode: native
      handler: nats_publish

    rpc:
      mode: http
      handler: default
      endpoint: http://dms-server/api/proxy/rpc
      timeout: 5s

    sub_refresh:
      mode: native
      handler: default

    map_publish:
      mode: native
      handler: nats_map_publish
```

注意：

HTTP 模式需要实现对应 Proto Request / Response 与 HTTP 请求 / 响应之间的转换，不能直接假设所有接口使用同一套 JSON 格式。

HTTP 客户端需要支持：

- 请求超时。
- 连接复用。
- 请求上下文传递。
- 错误处理。
- 可配置认证 Header。
- 合理的重试策略。

认证、发布等具有副作用的请求不能不加区分地自动重试。

---

## 5. NATS 消息转发模块

### 5.1 设计目标

接收到符合规则的 Centrifugo 消息后，按照动态路由规则，将消息转发到指定 NATS Subject。

需要支持：

1. 根据 Centrifugo Channel 匹配规则。
2. 根据不同 Proxy 消息来源匹配规则。
3. 从 Channel 中提取变量。
4. 动态生成 NATS Subject。
5. 一条消息可以转发到一个或多个 Subject。
6. 规则支持动态增加、修改、删除和启停。
7. 支持 NATS Core 和 JetStream。
8. NATS 转发成功与否能够影响 Centrifugo Publish 的处理结果。

### 5.2 NATS 配置

```yaml
nats:
  enabled: true

  servers:
    - nats://nats:4222

  connection:
    name: centrifugo-proxy
    timeout: 5s
    reconnect_wait: 2s
    max_reconnects: -1

  publish:
    mode: core
    timeout: 2s
    failure_policy: reject

  routes: []
```

参数说明：

- `mode: core`：使用 Core NATS。
- `mode: jetstream`：使用 JetStream。
- `failure_policy: reject`：NATS 发布失败时拒绝 Centrifugo Publish。
- `failure_policy: allow`：NATS 发布失败时仍允许 Centrifugo Publish。

默认采用 Core NATS + reject。

### 5.3 NATS Core 与 JetStream

| 对比 | Core NATS | JetStream |
|---|---|---|
| 实时发布 | 支持 | 支持 |
| 消息持久化 | 不支持 | 支持 |
| 发布确认 | 不提供持久化 PubAck | 提供 PubAck |
| 消费者离线补偿 | 不支持 | 支持 |
| 消息重投递 | 不支持 | 支持 |
| 使用场景 | 实时消息总线 | 可靠消息处理 |

要求：

- 抽象统一 Publisher 接口。
- Handler 不直接依赖 Core 或 JetStream。
- 通过配置切换底层实现。
- JetStream 支持消息 ID 去重。
- Core NATS 消费者需要自行处理幂等。
- 不要把 Core NATS 的发布成功误认为消息已经持久化。

### 5.4 Publisher 接口

建议：

```go
type Publisher interface {
    Publish(
        ctx context.Context,
        subject string,
        data []byte,
        opts ...PublishOption,
    ) error

    Close() error
}
```

JetStream 的 PubAck 等结果可通过扩展接口或统一发布结果模型提供。

### 5.5 消息来源

路由系统至少预留以下来源：

- `publish`
- `map_publish`
- `subscribe_bidirectional`

每条规则可以指定消息来源。

第一阶段优先实现 `publish`，然后实现 `map_publish`。双向订阅流消息的具体路由语义在协议适配完成后再启用。

---

## 6. NATS 动态路由引擎

### 6.1 匹配类型

支持四种规则匹配模式：

| 类型 | 说明 | 示例 |
|---|---|---|
| exact | 完全匹配 | `$device:394:event` |
| prefix | 前缀匹配 | `$device:` |
| template | 模板匹配并提取变量 | `$device:{device_id}:event` |
| regex | 正则表达式匹配 | 自定义正则 |

第一阶段优先实现 exact、prefix、template。

Regex 可以作为扩展能力，必须考虑性能和规则安全性。

### 6.2 路由配置

```yaml
nats:
  routes:

    - name: device-event
      enabled: true
      source: publish
      priority: 100

      match:
        type: template
        pattern: "$device:{device_id}:event"

      target:
        subject: "device.{device_id}.event"

      continue_on_match: false

    - name: device-command
      enabled: true
      source: publish
      priority: 100

      match:
        type: template
        pattern: "$device:{device_id}:cmd"

      target:
        subject: "device.{device_id}.cmd"

      continue_on_match: false

    - name: device-all
      enabled: true
      source: publish
      priority: 10

      match:
        type: prefix
        pattern: "$device:"

      target:
        subject: "centrifugo.device.{channel}"

      continue_on_match: false
```

### 6.3 变量替换

假设：

Centrifugo Channel：

```text
$device:394:event
```

规则：

```yaml
match:
  type: template
  pattern: "$device:{device_id}:event"

target:
  subject: "device.{device_id}.event"
```

最终 NATS Subject：

```text
device.394.event
```

可用变量：

| 变量 | 说明 |
|---|---|
| `{channel}` | 原始 Centrifugo Channel |
| `{device_id}` | 从模板提取的设备 ID |
| `{user}` | Centrifugo User ID |
| `{client}` | Centrifugo Client ID |
| `{source}` | 消息来源类型 |

未来可以扩展其他变量，但必须统一定义变量来源和转义规则。

### 6.4 多规则匹配策略

采用 C 方案：支持单条命中和多条命中，由规则配置决定。

建议规则字段：

```yaml
continue_on_match: false
```

行为：

- `false`：命中当前规则后停止继续匹配。
- `true`：命中当前规则后继续检查后续规则。

规则按 priority 从高到低排序。

例如：

```yaml
routes:
  - name: device-event-main
    priority: 100
    continue_on_match: true

  - name: device-event-audit
    priority: 50
    continue_on_match: false
```

同一消息命中两条规则，就发布到两个 Subject。

要求：

- 每条规则独立决定是否继续匹配。
- 默认 `continue_on_match: false`。
- 支持多规则 Fan-out。
- 必须限制单条消息最多命中的规则数量，避免配置错误导致无限制发布。
- 对相同 Subject 的重复目标是否去重，应提供明确的配置策略，默认建议去重。

### 6.5 NATS Subject 安全

NATS Subject 与 Centrifugo Channel 的语法不同。

必须：

- 校验最终 Subject 合法性。
- 禁止客户端通过任意输入控制任意 NATS Subject。
- 不允许变量注入非法通配符。
- 不允许变量产生空 Subject 层级。
- 对动态生成的 Subject 进行统一验证。
- 对规则配置进行完整校验。

不能简单将 Centrifugo Channel 原样作为 NATS Subject。

### 6.6 多 Subject 发布的失败语义

多路由发布不具备跨 Subject 原子事务能力。

例如一条消息需要发布到：

```text
device.394.event
device.audit
```

第一个发布成功、第二个发布失败时，无法撤回第一个已经发布的消息。

因此需要定义：

- 记录每个目标 Subject 的发布结果。
- 返回整体成功或失败。
- 默认采用严格策略：所有目标发布成功，才向 Centrifugo 返回成功。
- 任意目标失败，则返回失败。
- 通过 event_id 保证消费者幂等。
- 日志中记录部分成功情况。

必须明确：严格策略只能控制最终响应，不能实现已成功发布消息的回滚。

如果未来要求强可靠的多目标投递，应考虑 JetStream、Outbox 或其他可靠投递机制。

---

## 7. NATS 消息格式

### 7.1 统一消息信封

建议统一使用 Envelope：

```json
{
  "event_id": "0193a6f2-xxxx",
  "source": "centrifugo",
  "source_type": "publish",
  "channel": "$device:394:event",
  "subject": "device.394.event",
  "user": "394",
  "client": "connection-id",
  "timestamp": 1797318000000,
  "data": {
    "message_type": 1,
    "payload": {
      "temperature": 25
    }
  }
}
```

### 7.2 字段定义

| 字段 | 说明 |
|---|---|
| event_id | 消息唯一 ID |
| source | 消息来源 |
| source_type | Proxy 接口类型 |
| channel | 原始 Centrifugo Channel |
| subject | 实际 NATS Subject |
| user | Centrifugo User ID |
| client | Centrifugo Client ID |
| timestamp | 消息接收时间 |
| data | 原始业务消息内容 |

### 7.3 原始消息保留

必须保留原始消息字节。

不能假定客户端发布的数据永远是 JSON。

要求：

- 支持 JSON 消息。
- 支持 Centrifugo binary encoding。
- 正确处理 Proto 中的 `data`、`b64data` 等字段。
- 不要对原始 payload 做不必要的反序列化和重新序列化。
- 如果使用 Envelope 包装消息，确保能够无损保留原始 payload。
- 区分 JSON 原始字节与二进制数据。

### 7.4 Event ID

每条进入 NATS 的消息需要具有唯一 event_id。

如果上游没有提供合适的消息 ID，由 Proxy 生成。

推荐使用 UUIDv7 或其他适合分布式场景的唯一 ID 方案。

相同事件在重试或多目标发布时，应尽可能复用同一个 event_id。

---

## 8. Publish 处理流程

### 8.1 流程

```text
客户端
  |
  v
Centrifugo
  |
  v
Publish Proxy gRPC
  |
  v
Native Publish Handler
  |
  v
解析 Channel 和原始 Data
  |
  v
NATS Router
  |
  v
匹配路由规则
  |
  v
生成一个或多个 NATS Subject
  |
  v
校验 Subject
  |
  v
生成统一 Envelope
  |
  v
NATS Publisher
  |
  +---- 发布成功 ----> 返回 Publish 成功
  |
  +---- 发布失败 ----> 根据 failure_policy 处理
```

### 8.2 failure_policy

`reject`：

- NATS 发布失败。
- 向 Centrifugo 返回符合 Proxy 协议的错误响应。
- Centrifugo 不应将该消息视为成功发布。

`allow`：

- NATS 发布失败。
- 记录错误和指标。
- 仍然允许 Centrifugo 正常完成发布。

### 8.3 无匹配路由

必须支持明确配置：

```yaml
nats:
  publish:
    unmatched_policy: ignore
```

建议默认 `ignore`：

- 没有匹配路由时，不向 NATS 发布。
- 正常返回 Centrifugo Publish 处理结果。
- 记录未匹配数量指标。

未来可扩展 `reject` 模式。

---

## 9. 配置管理与热加载

### 9.1 配置来源

支持：

1. YAML 配置文件。
2. HTTP Admin API 动态修改路由。
3. 配置文件监听和热加载。

### 9.2 原子配置快照

使用：

```go
atomic.Pointer[RouteTable]
```

保存当前生效路由表。

配置更新流程：

```text
接收新配置
   |
   v
解析配置
   |
   v
完整校验
   |
   v
构建新路由表
   |
   v
原子替换当前路由表
   |
   v
新请求使用新配置
```

要求：

- 在途请求可以继续使用旧快照。
- 新请求使用新快照。
- 配置验证失败时保留旧配置。
- 不允许出现部分更新状态。
- 配置更新必须记录版本号。
- 路由匹配过程中不能直接修改共享配置。

### 9.3 文件热加载

使用 fsnotify 或 Viper WatchConfig。

注意：

- 处理编辑器临时文件替换行为。
- 避免重复触发。
- 文件变更后先校验，再替换。
- 热加载失败不能影响当前运行状态。

### 9.4 配置持久化

通过 Admin API 修改的规则，需要支持持久化。

建议：

- 初始配置从 YAML 加载。
- 动态修改写入独立路由配置文件或专门的持久化存储。
- 写入前校验。
- 使用临时文件 + 原子重命名。
- 服务重启后恢复最新配置。

不要让 Admin API 的修改只存在于内存中。

需要明确 YAML 初始配置与动态规则配置的优先级，避免两份配置发生冲突。

---

## 10. HTTP Admin API

使用 Gin 实现管理接口。

### 10.1 接口设计

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | /api/v1/routes | 获取全部路由 |
| GET | /api/v1/routes/:name | 获取单条路由 |
| POST | /api/v1/routes | 新增路由 |
| PUT | /api/v1/routes/:name | 更新路由 |
| DELETE | /api/v1/routes/:name | 删除路由 |
| PATCH | /api/v1/routes/:name/status | 启用或禁用 |
| POST | /api/v1/routes/reload | 重新加载配置 |
| GET | /api/v1/health | 健康检查 |
| GET | /api/v1/version | 版本信息 |

### 10.2 API 要求

- 统一 JSON 响应结构。
- 参数校验。
- 错误码规范。
- 请求日志。
- 路由规则校验。
- 配置版本号。
- 并发更新控制。
- 操作审计日志。

### 10.3 安全

Admin API 不能无保护地暴露到公网。

需要：

- API Token 或其他认证方式。
- 支持配置访问白名单。
- 不允许未认证用户修改路由。
- 敏感配置不能出现在普通日志中。
- 生产环境建议仅内网访问。

---

## 11. Cobra 命令行

使用 Cobra 构建 CLI。

建议命令：

```bash
centrifugo-proxy serve
centrifugo-proxy version
centrifugo-proxy config init
centrifugo-proxy config validate
```

### 11.1 serve

```bash
centrifugo-proxy serve --config ./configs/config.yaml
```

启动：

- gRPC Proxy Server。
- Admin HTTP Server。
- NATS Client。
- Metrics Server。
- 配置监听器。

### 11.2 config init

生成初始配置文件：

```bash
centrifugo-proxy config init
```

### 11.3 config validate

检查配置文件合法性：

```bash
centrifugo-proxy config validate --config ./configs/config.yaml
```

必须检查：

- 配置格式。
- Proxy Handler 配置。
- NATS 配置。
- 路由规则。
- Subject 合法性。
- 重复路由名称。
- 不合法变量。
- 未注册的 Handler。
- 互相冲突的配置。

---

## 12. Prometheus 监控

提供 `/metrics` 接口。

### 12.1 基础指标

gRPC：

```text
centrifugo_proxy_requests_total
centrifugo_proxy_request_duration_seconds
centrifugo_proxy_request_errors_total
```

Handler：

```text
centrifugo_proxy_handler_requests_total
centrifugo_proxy_handler_duration_seconds
```

NATS：

```text
centrifugo_proxy_nats_publish_total
centrifugo_proxy_nats_publish_errors_total
centrifugo_proxy_nats_publish_duration_seconds
centrifugo_proxy_nats_connected
```

路由：

```text
centrifugo_proxy_route_matched_total
centrifugo_proxy_route_unmatched_total
centrifugo_proxy_route_publish_targets_total
centrifugo_proxy_route_publish_partial_failures_total
```

配置：

```text
centrifugo_proxy_config_reload_total
centrifugo_proxy_config_reload_errors_total
centrifugo_proxy_config_version
```

### 12.2 Label 规范

建议使用：

- `proxy_type`
- `handler`
- `result`
- `mode`
- `route`
- `source`

不要使用 device_id、client_id、event_id 等高基数字段作为 Prometheus Label。

---

## 13. 日志规范

使用 Zap。

建议日志字段：

```json
{
  "level": "info",
  "time": "2026-12-15T10:00:00Z",
  "message": "nats publish success",
  "event_id": "0193a6f2-xxxx",
  "channel": "$device:394:event",
  "subject": "device.394.event",
  "route": "device-event",
  "source_type": "publish",
  "duration_ms": 3
}
```

要求：

- 统一结构化日志。
- 请求携带 Trace ID 或 Correlation ID。
- 记录路由匹配情况。
- 记录 NATS 发布成功和失败。
- 记录配置变更。
- 记录多 Subject 部分失败。
- 不记录密码、Token 等敏感信息。
- 不在正常日志中打印完整的大型消息 payload。

---

## 14. 项目目录结构

```text
centrifugo-proxy/
├── cmd/
│   └── centrifugo-proxy/
│       └── main.go
│
├── internal/
│   ├── command/
│   │   ├── root.go
│   │   ├── serve.go
│   │   ├── version.go
│   │   └── config.go
│   │
│   ├── config/
│   │   ├── config.go
│   │   ├── loader.go
│   │   ├── validator.go
│   │   └── watcher.go
│   │
│   ├── server/
│   │   ├── grpc.go
│   │   ├── http.go
│   │   └── lifecycle.go
│   │
│   ├── proxy/
│   │   ├── service.go
│   │   ├── connect.go
│   │   ├── refresh.go
│   │   ├── subscribe.go
│   │   ├── publish.go
│   │   ├── rpc.go
│   │   ├── map.go
│   │   └── stream.go
│   │
│   ├── handler/
│   │   ├── interface.go
│   │   ├── registry.go
│   │   ├── dispatcher.go
│   │   ├── native/
│   │   │   ├── connect.go
│   │   │   ├── publish.go
│   │   │   └── map_publish.go
│   │   └── http/
│   │       ├── client.go
│   │       └── handler.go
│   │
│   ├── router/
│   │   ├── engine.go
│   │   ├── matcher.go
│   │   ├── template.go
│   │   ├── rule.go
│   │   ├── manager.go
│   │   └── validator.go
│   │
│   ├── adapter/
│   │   └── nats/
│   │       ├── client.go
│   │       ├── publisher.go
│   │       ├── core.go
│   │       ├── jetstream.go
│   │       └── envelope.go
│   │
│   ├── admin/
│   │   ├── routes.go
│   │   ├── middleware.go
│   │   └── response.go
│   │
│   ├── observability/
│   │   ├── logger.go
│   │   ├── metrics.go
│   │   └── health.go
│   │
│   └── model/
│       ├── request.go
│       ├── response.go
│       └── envelope.go
│
├── api/
│   └── proto/
│       └── proxy.proto
│
├── configs/
│   └── config.example.yaml
│
├── deployments/
│   └── docker/
│       ├── Dockerfile
│       └── docker-compose.yml
│
├── scripts/
│   └── generate-proto.sh
│
├── test/
│   ├── unit/
│   ├── integration/
│   └── e2e/
│
├── Makefile
├── go.mod
├── go.sum
├── .gitignore
└── README.md
```

目录可以根据实际实现调整，但必须保持协议适配、业务处理、路由、NATS 适配和管理接口之间的职责边界。

---

## 15. 服务生命周期

服务启动顺序：

1. 解析 CLI 参数。
2. 加载配置。
3. 校验配置。
4. 初始化 Zap Logger。
5. 初始化 Prometheus。
6. 建立 NATS 连接。
7. 初始化 Publisher。
8. 初始化 Handler Registry。
9. 注册内置 Handler。
10. 初始化路由引擎。
11. 启动 gRPC Server。
12. 启动 Admin HTTP Server。
13. 启动配置监听。
14. 等待退出信号。

服务关闭：

1. 停止接收新的 gRPC 请求。
2. 优雅停止 gRPC Server。
3. 停止 Admin HTTP Server。
4. 等待在途请求结束，设置最大等待时间。
5. 停止配置监听。
6. 关闭 NATS 连接。
7. 刷新并关闭日志。

所有后台 Goroutine 必须有明确退出机制。

---

## 16. Docker 部署

提供多阶段构建 Dockerfile。

要求：

- 使用 Go 编译阶段。
- 最终镜像尽可能精简。
- 使用非 root 用户运行。
- 支持环境变量覆盖配置。
- 支持 Docker 健康检查。
- 支持 JSON 日志。
- 支持外部 Docker Network。
- 配置文件只读挂载。
- 不将敏感信息写入镜像。

建议容器：

```text
centrifugo-proxy
```

端口规划：

| 端口 | 用途 |
|---|---|
| 9000 | gRPC Proxy |
| 9001 | Admin HTTP |
| 9090 | Prometheus Metrics |

具体端口应支持配置。

---

## 17. 测试要求

### 17.1 单元测试

必须覆盖：

- Handler Registry 注册和查询。
- Handler Dispatcher 分发。
- HTTP Handler。
- Native Handler。
- exact 匹配。
- prefix 匹配。
- template 匹配。
- 变量提取。
- Subject 生成。
- Subject 合法性检查。
- 多规则匹配。
- continue_on_match。
- 多目标发布。
- 配置验证。
- 配置热加载。
- 原子快照更新。

### 17.2 集成测试

使用 Docker 启动 NATS 测试环境。

覆盖：

1. Publish 消息进入 Proxy。
2. Channel 匹配路由规则。
3. 消息成功发布到 NATS。
4. NATS 消费者能够收到消息。
5. NATS 不可用时 reject 策略生效。
6. NATS 不可用时 allow 策略生效。
7. 一条消息转发到多个 Subject。
8. 部分发布失败能够正确记录。
9. 路由动态更新后新请求使用新规则。
10. 配置更新失败时旧规则继续工作。
11. JetStream 发布及 PubAck。
12. 原始二进制消息能够无损传递。

### 17.3 E2E 测试

搭建：

```text
Centrifugo
    |
    v
centrifugo-proxy
    |
    v
NATS
    |
    v
NATS Test Consumer
```

通过真实 Centrifugo 客户端发布消息，检查 NATS 消费者是否收到正确消息。

---

## 18. CI/CD

建议 GitHub Actions 流程：

```text
Push / Pull Request
        |
        v
go fmt 检查
        |
        v
go vet
        |
        v
golangci-lint
        |
        v
单元测试
        |
        v
Race Test
        |
        v
NATS Integration Test
        |
        v
govulncheck
        |
        v
Docker Build
        |
        v
推送镜像
```

要求：

- 测试失败禁止构建发布。
- Docker 使用多阶段构建。
- 镜像支持 Tag。
- 支持推送到阿里云 ACR。
- GitHub Actions Secrets 管理 ACR 凭据。
- 不在代码仓库保存账号密码。

---

## 19. 开发阶段划分

采用分阶段交付，不要一次性堆砌全部功能。

### Phase 1：项目骨架和协议接入

目标：

- 创建 Go 项目。
- 实现 Cobra。
- 实现 Viper。
- 引入正确的 Centrifugo proxy.proto。
- 完成 Proto 代码生成。
- 实现 gRPC Proxy Server。
- 实现基础服务生命周期。
- 实现 version、serve、config init、config validate。

验收：

能够启动 gRPC Proxy，并与对应 Centrifugo 版本建立正常调用。

### Phase 2：Handler 系统

目标：

- 实现统一内部请求和响应模型。
- 实现 Registry。
- 实现 Dispatcher。
- 实现 HTTP Handler。
- 实现 Native Handler。
- 实现按接口配置处理方式。

验收：

Connect、Refresh、Subscribe、Publish 等接口能够根据配置分配不同 Handler。

### Phase 3：NATS 接入

目标：

- 建立 NATS Client。
- 实现统一 Publisher。
- 实现 Core NATS。
- 实现 JetStream。
- 实现消息 Envelope。
- 实现 event_id。
- 实现 Publish Native Handler。

验收：

Centrifugo 普通客户端发布消息，Proxy 能够接收并转发到 NATS，消费者可以正常收到。

### Phase 4：动态路由引擎

目标：

- exact 匹配。
- prefix 匹配。
- template 匹配。
- 变量提取。
- Subject 生成。
- Subject 安全校验。
- 优先级。
- 多规则匹配。
- continue_on_match。
- 多目标发布。
- failure_policy。

验收：

可以通过 YAML 配置不同 Channel 到不同 NATS Subject 的映射，且支持一条消息转发到多个 Subject。

### Phase 5：动态配置和 Admin API

目标：

- 实现 Admin HTTP API。
- 增加路由 CRUD。
- 增加路由启停。
- 实现原子配置快照。
- 实现热加载。
- 实现动态配置持久化。
- 增加管理接口认证。

验收：

运行过程中新增或修改路由，无需重启服务即可生效。

### Phase 6：监控和生产部署

目标：

- Prometheus。
- Zap 结构化日志。
- Dockerfile。
- Docker Compose。
- 健康检查。
- 优雅退出。
- GitHub Actions。
- 完整 README。

验收：

可以通过 Docker Compose 部署服务，Prometheus 能采集指标，服务具备生产环境基本运行能力。

### Phase 7：扩展能力

后续实现：

- MapPublish 消息转发。
- SubscribeBidirectional 消息处理。
- Regex 路由匹配。
- 更多内置 Handler。
- 更完善的消息可靠投递。
- 路由管理页面。
- 多实例运行和配置同步。

---

## 20. 关键设计约束

以下事项必须遵守：

1. 不修改 Centrifugo 源码来实现 Proxy 业务。
2. 不自行简化或重新定义 Centrifugo Proxy Proto。
3. 不将业务逻辑直接写进 gRPC Server。
4. 不允许 Handler 直接操作底层 NATS 连接。
5. NATS Subject 必须经过路由规则生成和合法性校验。
6. 路由配置必须支持动态更新。
7. 配置更新失败必须保留旧配置。
8. 多目标发布必须处理部分失败。
9. 必须保留原始消息字节。
10. 不得假定所有消息 payload 都是 JSON。
11. 连接认证和订阅权限事件不能误当成普通业务消息。
12. 不允许使用无保护的公网 Admin API。
13. 不能将 NATS Core 发布成功描述为持久化成功。
14. 所有关键逻辑必须具备单元测试。
15. 不能为了抽象而过度复杂化第一阶段实现。

---

## 21. Trae 开发执行要求

请按照以下方式执行：

### 第一步：项目调研

先检查：

- 当前工作区是否已经有代码。
- Centrifugo fork 的 `dev` 分支。
- `internal/proxyproto/proxy.proto`。
- Proto 生成所需工具和 Go package。
- 当前 Centrifugo gRPC Proxy 的注册和调用方式。

先给出调研结果和技术实施计划。

### 第二步：制定技术方案

在编码前先明确：

- Proto 代码生成方式。
- gRPC Service 实现方式。
- 内部 Request / Response 模型。
- Handler Registry 设计。
- NATS Publisher 抽象。
- 动态路由规则模型。
- 配置热加载机制。
- 错误映射规则。

遇到协议或架构不确定的地方，优先查看真实源码，不要猜测。

### 第三步：分阶段开发

按照 Phase 1 至 Phase 7 的顺序执行。

每个阶段：

1. 先说明本阶段计划。
2. 实现代码。
3. 添加测试。
4. 执行测试。
5. 修复问题。
6. 更新 README。
7. 汇报完成情况和未完成事项。

### 第四步：代码质量

要求：

- 保持清晰的分层结构。
- 遵循 Go 项目常见工程规范。
- 避免不必要的抽象。
- 避免重复代码。
- 错误必须带上下文。
- 使用 context 控制请求生命周期。
- 正确处理并发。
- 避免 Goroutine 泄漏。
- 不要使用全局可变状态管理业务逻辑。
- 核心逻辑必须有测试。
- 不允许使用 TODO 代替核心功能实现。

### 第五步：文档交付

最终需要交付：

- README.md
- 架构设计文档
- 配置说明
- NATS 路由规则说明
- Admin API 文档
- Proto 生成说明
- Docker 部署说明
- 开发和测试说明
- 示例配置文件

最终项目应当可以独立运行，不依赖修改 Centrifugo 源码即可完成消息接入和 NATS 转发。

**最终验收目标：**

通过配置即可实现：

```text
Centrifugo
    |
    | gRPC Proxy
    v
centrifugo-proxy
    |
    | 根据接口选择 HTTP / Native Handler
    v
Native Publish Handler
    |
    | 动态路由匹配
    v
NATS Router
    |
    +---- device.394.event
    |
    +---- device.audit
    |
    +---- 其他动态配置的 Subject
    |
    v
NATS Core / JetStream
    |
    v
dms-server-queue / 其他业务消费者
```

后续增加新的业务消息类型、NATS 路由规则或 Handler 时，尽量通过注册和配置扩展，不需要修改核心 gRPC 分发架构。