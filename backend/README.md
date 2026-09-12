# backend/ — Go 业务大脑

模块路径：`github.com/BunNiuNai/ets2-translator-v2/backend`（占位，可改；改后同步 CI 与打包脚本）

## 包职责

每个包的 `doc.go` 写明了「职责 / V1 来源 / 不变量」三件事，改代码前请先读它。

| 包 | 职责 | V1 来源 |
|---|---|---|
| `domain` | 领域对象与错误码 | `message_types.py` |
| `ingest` | Source 接口 + chatlog 实现 | `monitor.py` |
| `engine` | 批处理 / 混合语言 / 语言检测 / 后处理 | `translator.py` |
| `providers` | **并行竞速** / 熔断 / 模型拉取 / 连通测试（**没有轮转**——V1 的 `_rr_index` 全项目无读取，不存在该功能） | `translator.py` + `model_fetcher.py` |
| `dictionary` | 五层术语处理 | `chat_dictionary.py` |
| `cache` | LRU 1000 + 同文本合并 | `translator.py` |
| `config` | 配置 / DPAPI / 原子写 / 热重载 | `config.py` |
| `logger` | 日志轮转 + 内存缓冲 | `logger.py` |
| `task` | 广告发送器 / 发送链路 | `main.py` + `compose_sender.py` |
| ~~`sink`~~ | **只有 `doc.go`、零引用**——输出实际由 `api.Server.Publish` 直发 | `overlay.py` |
| ~~`capability`~~ | **只有 `doc.go`、零引用**——期望状态重放的实现在 `internal/native` | 新增 |
| `ipc` | Named Pipe 帧编解码 + 心跳 | 新增 |
| `api` | REST + SSE（ADR-016；**不是 WebSocket**） | 新增 |

## 依赖策略

阶段 0 **不引入任何第三方模块**，`go build ./...` 无需网络即可通过。
阶段 1 起按需加入 `golang.org/x/sys/windows`（DPAPI / 注册表）与
`golang.org/x/sync`（singleflight）。

## 构建

```powershell
cd backend
go build ./...
go test ./...
go run ./cmd/translator --version
```

## 待办

- **OF-1**：单实例互斥体归 native（`native/window`）。Go 启动时需等待
  `native.ready` 才能确定自己是否为唯一实例，见 `docs/architecture.md` §4.3 启动顺序。
