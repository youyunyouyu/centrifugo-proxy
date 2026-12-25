# Proto 文件来源说明

本项目使用的 proxy.proto 来自 Centrifugo fork 的 dev 分支：

- 来源 URL: https://github.com/youyunyouyu/centrifugo/blob/dev/internal/proxyproto/proxy.proto
- Centrifugo fork: https://github.com/youyunyouyu/centrifugo (dev 分支)
- 包名: `centrifugal.centrifugo.proxy`
- go_package: `"./;proxyproto"`

## 生成产物

以下三个文件直接复制自 Centrifugo fork 的 `internal/proxyproto/` 目录：

| 文件 | 大小 | 说明 |
|-----|-----|------|
| proxy.pb.go | 147,798 bytes | Proto 消息结构生成代码 |
| proxy_grpc.pb.go | 30,977 bytes | gRPC Service 生成代码 |
| raw.go | 540 bytes | 自定义 `Raw []byte` 类型定义 |

## 生成流程（Centrifugo fork 内部使用）

```bash
protoc -I ./ proxy.proto --go_out=. --go-grpc_out=.
gomodifytype -file proxy.pb.go -all -w -from "[]byte" -to "Raw"
bash generate_tags.sh  # 移除部分 User 字段的 omitempty
gofmt -w proxy.pb.go proxy_grpc.pb.go
```

## 如需重新生成

需要安装以下工具：
- protoc (>= v7.34.0)
- protoc-gen-go
- protoc-gen-go-grpc
- github.com/FZambia/gomodifytype@latest
- github.com/fatih/gomodifytags@v1.13.0

**注意**：直接用 protoc 生成会丢失 `gomodifytype`（`[]byte` → `Raw`）和 `generate_tags.sh`（JSON tag 修改）的后处理。除非必要，否则保持使用 fork 已生成的产物。

## Proto Service

`CentrifugoProxy` — 13 个 RPC：

| RPC | 类型 | Phase 1 处理 |
|-----|------|-------------|
| Connect | Unary | 默认接受 |
| Refresh | Unary | 默认不过期 |
| Subscribe | Unary | 默认接受 |
| Publish | Unary | 默认允许发布 |
| RPC | Unary | 默认空响应 |
| SubRefresh | Unary | 默认不过期 |
| SubscribeUnidirectional | Server Stream | Unimplemented |
| SubscribeBidirectional | Bidi Stream | Unimplemented |
| NotifyCacheEmpty | Unary | 默认空响应 |
| NotifyChannelState | Unary | 默认空响应 |
| MapPublish | Unary | 默认允许发布 |
| MapRemove | Unary | 默认允许删除 |
| SharedPollRefresh | Unary | 默认空响应 |
