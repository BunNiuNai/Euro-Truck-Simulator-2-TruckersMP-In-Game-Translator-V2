# native/ — C++ Windows 能力层

阶段 1 起在主链路。**不含任何业务逻辑**（非目标 N3）。

## 当前能力（诚实清单）

| 模块 | 状态 | 说明 |
|---|---|---|
| `src/json.*` | ✅ 已实现 | 极简 JSON DOM（自测 75 项断言全过） |
| `src/pipe.*` | ✅ 已实现 | Named Pipe 服务端 + 帧编解码（含短读短写循环） |
| `src/main.cpp` | ✅ 已实现 | **传输与生命周期**：单实例、建管道、消息泵、收发帧（文件头写明「消息分发在 dispatch.cpp」） |
| `src/dispatch.cpp` | ✅ 已实现 | **消息分发**：17 种命令的处理与回复（抽出来是为了能脱离管道自测） |
| `src/hotkey.*` | ✅ 已实现 | `RegisterHotKey` 为主 + 50ms 轮询降级；降级如实上报（36 断言） |
| `src/tray.*` | ✅ 已实现 | `Shell_NotifyIcon` + 右键菜单；**跑在自己的线程上**（`TrackPopupMenu` 是模态的）74 断言 |
| `src/input.*` | ✅ 已实现 | `SendInput` + 剪贴板（33 断言，含真实剪贴板往返） |
| `src/window.*` | ✅ 已实现 | 透明置顶、毛玻璃、穿透、拖拽缩放、单实例互斥体（120 断言） |
| `src/webview.*` | ✅ 已实现 | WebView2 宿主（ADR-013）；**未找到 SDK 时整模块降级为空实现**，能力清单如实不含 `webview` |
| ~~`overlay/`~~ | ❌ 取消 | DirectX 渲染层（ADR-011 / ADR-014） |
| ~~`capture/`~~ | ❌ 取消 | WGC 捕获（Q3 已决不做） |

> `native.ready` 里的 `capabilities` 字段**只列已实现的**。夸大能力会让 Go 侧以为某个
> 功能可用——那是 ADR-012「期望状态 vs 实际状态」比对失效的根源。

## 为什么自己写 JSON 解析器

不引入 `nlohmann/json` 之类的原因有三条：

1. ADR-005「C++ 组织方式约束」要求单元小而自证、依赖少；
2. 构建环境拉取第三方源码不可靠，**不可验证的依赖风险高于自己写 300 行**；
3. 我们只需要很小的子集（解析 Go 发来的命令、序列化发给 Go 的事件）。

支持范围：`null` / `true` / `false` / 数字 / 字符串（含 `\uXXXX` 与代理对）/ 数组 / 对象。
不做：注释、`NaN`/`Infinity`、深度 > 64（超过即报错，避免栈溢出）。

**解析失败一律返回 false + 错误描述，绝不抛异常、绝不越界读。**

自测覆盖：正常路径、UTF-8 与代理对、全部错误路径（未闭合、尾随逗号、非法转义、
前导零、小数点后无数字、指数无数字、超深嵌套）、序列化往返、UTF-8 编码。

> 自测确实抓到过一个真 bug：`{"a":01}`（JSON 不允许前导零）最初被错误接受。

## 运行自测

```powershell
cmake -S native -B native/build -G "Visual Studio 17 2022" -A x64
cmake --build native/build --config Release
dist\translator_native_tests.exe        # 退出码 0 表示全过
# 或者：
cmake --build native/build --config Release --target run-tests
```

## IPC 协议

帧格式：`[4 字节小端长度][UTF-8 JSON payload]`，上限 8MB。
消息类型见 `include/translator_native.h`，完整表见 `docs/architecture.md` §8.2。

已实现的消息：

| 类型 | 方向 | 说明 |
|---|---|---|
| `native.hello` | Go → Native | 握手，携带 `protocolVersion`；不一致会在 `native.ready.versionMatch` 回报 |
| `native.ready` | Native → Go | 回报协议版本、**实际能力清单**、连接状态 |
| `ping` / `pong` | 双向 | 心跳（Go 侧 1 秒一次，连续 3 次无响应判定失联） |
| `shutdown` | Go → Native | 优雅退出 |
| `event.error` | Native → Go | 未实现或非法消息**必须明确回报**，不静默忽略 |

**为什么未实现的消息要回 `UNSUPPORTED` 而不是忽略**：静默忽略会让 Go 侧以为命令生效了，
用户看到的是「设置了没反应」——这类失效最难查。

## 与 Go 侧的验证

`backend/internal/ipc` 有跨语言端到端测试：Go 启动 native 进程 → 通过 Named Pipe
握手 → 心跳 → 调用未实现的消息确认回报 `UNSUPPORTED` → `shutdown` 优雅退出。

```powershell
cd backend
go test ./internal/ipc/... -v
```

> ⚠️ **受限沙箱（如某些 AI 会话环境）禁止打开命名管道**，这两个用例会 **SKIP**
> 并打印说明，而不是假装通过。请在**普通终端**运行以获得权威结果。
> 另外：测试里**不能**用 `bytes.Buffer` 接子进程输出（会创建匿名管道而被拦），
> 已改为写文件——见 `ipc_test.go` 的 `startNative`。

## 构建

```powershell
cmake -S native -B native/build -G "Visual Studio 17 2022" -A x64
cmake --build native/build --config Release
dist\translator_native.exe --version    # translator_native protocol=1
```

## C++ 组织方式约束（ADR-005，因「AI 生成 + 人工排错」而定）

1. **单元要小而自证**：每个模块能独立编译，并附带可直接运行的验证入口。
2. **优先用库，不手写 COM**：确需直接调 `ICoreWebView2` 时，COM 交互集中隔离在 `webview/`。
3. **IPC 边界要可观测**：`pipe/` 把收发帧打印到 stdout（Go 侧可捕获诊断）。
4. **失败要显式**：所有 Win32 调用检查返回值并回报 `event.error`，不静默忽略。
