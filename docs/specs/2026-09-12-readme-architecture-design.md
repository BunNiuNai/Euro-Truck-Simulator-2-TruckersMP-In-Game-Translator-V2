# README 重写 + 对外可见文档修正 — 设计（spec）

| 项 | 内容 |
|---|---|
| 日期 | 2026-09-12 |
| 状态 | 待用户确认 |
| 目标文件 | `README.md`（重写）+ 4 份对外可见文档（修正） |

---

## 0. 目标

GitHub 上的 README 目前有"原则、工具链版本、安全约束"，但**没有模块之间如何运行**。
本次把它写成"使用者能上手 + 开发者能读懂结构"的完整门面，并**同时修掉那些会随代码
上传、读者直接看得见的错误描述**。

**事实来源**：本轮派了三路 agent 逐行读代码，产出带 `file:line` 的事实清单
（后端 Go / native C++ / 前端 TS）。**README 里每一条调用关系都必须来自那份清单，
不得转述 `docs/` 里的说法**——本次核实中已发现 20+ 处文档与代码不符。

---

## 1. README 结构（已与用户确认：两者并重 + Mermaid）

| 节 | 内容 | 来源 |
|---|---|---|
| 这是什么 | 一段话 + 首要原则 P1 | — |
| 下载与使用 | 单 EXE、系统要求（WebView2）、配置 Provider、已知限制 | **新增** |
| 技术栈与分层 | 三层图 + 为什么按职责分语言 | 现有 + 代码 |
| **模块之间怎么互相运行** | 三条数据流时序图 + IPC 协议 + REST/SSE 契约 | **新增**，全部带 `file:line` |
| 项目结构 | 目录树（**去掉仓库里没有的 `docs/`**）+ 每包一句话职责 | 修正 |
| 安全硬约束（ADR-014） | 保留现有整段 | 现有 |
| 构建与开发 | 常用命令 | 修正过期项 |
| 已知限制与未验证 | 诚实列出没验过的部分 | **新增** |

### 要写进"模块之间怎么互相运行"的硬事实（摘要）

- **三条数据流**：聊天→界面（`chatlog.Source` → `engine.Batcher` → `providers.Translate` → `api.Publish` → SSE）、输入→游戏（`compose.Sender` → IPC `input.send` → `input.cpp` 六步序列 → `ChatLogConfirmer`）、控制面（`Supervisor.desired` → `native.replay`）
- **IPC**：4 字节小端长度 + UTF-8 JSON，上限 8MB；Go 先发 `native.hello`，native 回 `native.ready`；心跳 1s、连续 3 次失败判死；**两端都必须 overlapped I/O**（同步句柄会被 Windows 序列化 I/O，且阻塞在系统调用里、context 超时救不回来）
- **18 种消息类型**（Go→native）+ 6 种事件（native→Go），**两边对得上**
- **REST 21 条路由 + SSE 10 种事件**；`id:`/`Last-Event-ID` 补发 + `resync.required` 两种机制的**区别**（补发盖不住"整页刷新"与"订阅者缓冲溢出"）
- **关键不变量**：批量不能塞进 `Translate`（会废掉 0.3s 窗口）、竞速只记赢家（与 V1 逐行一致）、`WM_CLOSE` 是隐藏不是销毁（交回 `DefWindowProc` 会导致"按了 Alt+F4 就再也回不来"）、托盘必须自己线程（`TrackPopupMenu` 模态会堵死管道）、消息内容一律 `{{ }}` 插值不用 `v-html`（玩家名是不可信输入）

---

## 2. 要修的对外可见文档（本次范围）

| 文件 | 问题 | 依据 |
|---|---|---|
| `README.md:11` | 写"经 REST + **WS** 通信" | 代码是 SSE（`frontend/src/api/client.ts:6`） |
| `frontend/package.json:6` | `description` 写"经 REST + **WS** 与 Go 通信（ADR-013）" | 同上。**这个字段在仓库首页可见** |
| `frontend/README.md:9`、`:51` | 同上，且提到**根本不存在的 `/ws` 端点** | 同上 |
| `frontend/README.md:38-41` | 说"V1 的两种模式保持不变"，但外观页的模式选择器**已移除** | `AppearanceTab.vue:104-109` |
| `backend/README.md:18-20` | `sink` 写"输出层"（该包**只有 doc.go、零引用**）；`capability` 写"期望状态重放"（同样只有 doc.go）；`api` 写"REST + WebSocket" | `internal/sink/doc.go`、`internal/capability/doc.go` |
| `native/README.md:11-16` | 把 `hotkey`/`tray`/`input`/`window`/`webview` **全标"⬜ 未实现"**，实际五个全部完整实现 | `CMakeLists.txt:139-159` 有各自测试目标；tray 74 断言 |
| 各包 `doc.go` | `providers/doc.go` 写"轮转分流"；`dictionary/doc.go` 所写层序与 `Lookup` 实际顺序不符；`logger/doc.go` 写"保留 7 个文件"（实际按 7 天）；`domain/types.go:44` 的 `CacheState` 取值清单不全 | 三路 agent 各自的核对结果 |

**不在本次范围**：`docs/` 下的架构文档（不上传，读者看不到）——用户明确只做对外可见的。

---

## 3. 验证标准

1. README 里**每一条调用关系/协议事实**都能指回代码（写的时候逐条核）
2. README 里不再有"REST + WS"、不再列 `docs/` 目录、不再贴阶段 0 的中间状态当"已验证"
3. 工具链表里的版本与实测一致（Node 是 **v25.8.1**，不是 v24.9.0）
4. 改完 `go build ./...` 与 `npm run build` 仍 exit 0（`package.json` 的 description 改动不能破坏构建）
5. 导出树里**不含** `docs/`（沿用现有规则），README 更新已同步到公开仓库

---

## 4. 已知的、本次**不**处理的

- `docs/` 下架构文档的 20+ 处冲突（用户选择暂不处理）
- 两处代码侧不一致：`OverlayApp.vue:292` 写死 `:send-ready="true"`；设置窗口标题带无拖动绑定
- `internal/sink` 与 `internal/capability` 两个死包（只有 doc.go、零引用）——**README 里不会把它们写成"输出层/重放层"**
