# 实现状态

> 记录时点：前端 SPA 主体完成之后。
> 本文只写**已验证的事实**与**明确的阻塞**，不写计划性描述。

## 1. 一句话状态

Go 业务层已完整移植（150 个用例全绿，与 V1 逐条差分一致；2026-09-12 复测见 §2）；C++ 能力层的窗口模块已真机验证；
前端 SPA 主体写完且类型检查通过，但**构建需要普通终端**（见 §4.2）；`native/webview` 待接入。

## 2. 已实现并已验证

### Go（业务大脑）—— 11 个包，150 个用例，全绿

> **2026-09-12 复测**：本节是记录时点的快照，原值保留不改。当前为 **13 个包**
> （`go test ./...` 报 `ok` 的包数）、**216** 个顶层测试函数（含子测试 236）。

| 模块 | 状态 | 验证方式 |
|---|---|---|
| `internal/dictionary` 五层词典 | 完成 | 与 V1 逐条差分一致 |
| `internal/engine` 翻译编排 | **本轮补齐** | 10 个单元测试 |
| `internal/ingest/chatlog` 聊天日志采集 | 完成 | 单元测试 |
| `internal/providers` 多 Provider 竞速与熔断 | 完成 | 单元测试 + httptest 假 LLM |
| `internal/config` DPAPI / 原子写 / 注册表路径 | 完成 | 单元测试 |
| `internal/logger` 双格式日志与轮转 | 完成 | 单元测试 |
| `internal/api` REST + SSE | **本轮加固** | 含 7 个密钥/深拷贝回归测试 |
| `internal/native` 期望状态主管（ADR-012） | 完成 | 14 个单元测试 |
| `internal/task` 发送方向（AdSender） | **未实现** | — |

### C++（Windows 能力层）—— 301 项断言，全绿

> **2026-09-12 复测**：本节是记录时点的快照，原值保留不改。当前为 **6 个套件 / 443 项
> 断言**（逐套件 `tests 75 / window 120 / dispatch 105 / tray 74 / hotkey 36 / input 33`）。
> 表内 `tray` 当时还没做；`window` 59、`dispatch` 98 也是旧值（现为 120、105）。

| 模块 | 状态 | 验证 |
|---|---|---|
| `json` 极简 JSON DOM | 完成 | 75 项断言 |
| `window` 无边框悬浮窗 | 完成 | 59 项断言，**真机建窗成功** |
| `dispatch` 消息分发 | 完成 | 98 项断言 |
| `input` 输入模拟与剪贴板 | 完成 | 33 项断言（含真实剪贴板往返） |
| `hotkey` 全局热键（双路径） | 完成 | 36 项断言；真机 3 个热键**全部走 `RegisterHotKey`** |
| **`webview` WebView2 宿主** | **本轮完成** | 真机导航成功、页面加载、SSE 连上 |
| `tray` 系统托盘 | 未开始 | — |

`/W4` 零告警。真机确认：建窗、显示、隐藏、改尺寸、鼠标穿透、
**Mica 毛玻璃实际生效**（build 26200）、热键注册、跨进程剪贴板（含中文与 emoji）。

### 显示层（`native/webview`）—— 悬浮窗现在真的能显示页面

ADR-013 的落地：**native 拥有窗口与 WebView，前端退化为纯 SPA**。

真机验证（不是推断）：

| 证据 | 结果 |
|---|---|
| `[webview] 已导航` | `http://127.0.0.1:8791/?page=overlay` |
| SSE 订阅者 | **1** —— WebView2 里的 Vue 应用加载并发起了实时连接 |
| `msedgewebview2` 进程 | 12 个（运行时正常） |
| 用户数据目录 | `%LOCALAPPDATA%\ETS2 Translator V2\WebView2`，9.8 MB |
| 顶层可见窗口 | 存在 |

**SDK 不是构建硬依赖**：CMake 检测 SDK，找到就定义 `TN_HAS_WEBVIEW2=1` 接入，
找不到就只少这些——`webview.cpp` **始终**参与编译，没有 SDK 时走它自己的降级分支。
`capabilities()` 按 `compiled()` 如实上报，所以不会出现「Go 以为页面能显示、
而窗口其实是一块空玻璃」这种最难查的错配。

**页面地址由 Go 决定**（`display.create` 的 `url` 字段）：只有 Go 知道自己监听
哪个端口、前端产物挂在哪。native 只负责把地址显示出来。

**`display.update` 的语义澄清**：它不是「未实现」而是**不需要**——消息经 SSE
从 Go 直达前端，native 不参与内容分发。错误码是 `NOT_NEEDED` 而不是
`UNSUPPORTED`，两者含义完全不同。

### 全局热键：RegisterHotKey 为主、轮询降级（ADR-015 / Q9 已决）

**为什么是双路径**：`RegisterHotKey` 是系统级的、不会被游戏窗口拦截，但它有个硬限制
——同一个 `(mods, vk)` 组合在同一会话内只能注册一次，被别的程序占了就注册不上，
此时功能会**静默失效**（最糟的失败方式）。所以注册失败时降级为轮询：
多耗一点 CPU，但功能还在。

V1 的 README 一直宣称用的是 `RegisterHotKey`（缺陷 D11），实际生效的却一直是
`overlay.py` 里每 50ms 一次的 `GetAsyncKeyState` 轮询；为 `RegisterHotKey` 写的那
203 行 `hotkey_manager.py` 从未被接线（D10）。V2 两条路径都做，并在 IPC 回复里
**如实列出哪些热键降级了**。

**一处与 V1 的差异**：V1 的轮询不支持 `Win` 修饰键（`overlay.py:785-788` 只映射了
Shift/Ctrl/Alt），V2 的 `comboMatches` 支持全部四个——测试里钉住了这条。

### 前端 SPA —— 31 个文件（5522 行是记录时点的值；行数会随代码变动，现算命令见 §5）

Vue 3 + TypeScript + Vite。`vue-tsc` 类型检查通过，依赖只有 `vue` + 三个构建依赖。

| 部分 | 文件 | 状态 |
|---|---|---|
| 悬浮窗 | `src/overlay/` 7 个组件 | 7 段布局与 V1 overlay.py 逐行对齐 |
| 设置页 | `src/settings/` 5 个导航项 | 对应 V1 SettingsDialog 的 5 个 tab |
| 状态层 | `src/composables/` 7 个模块 | 单一 SSE 订阅点 + 重连补齐快照 + 主题 |
| 契约层 | `src/api/` 类型与客户端 | 与 Go 逐字段对应 |
| 设计系统 | `src/styles/tokens.css` | Win11 Fluent 双主题 |

### 设置页功能补齐（与 V1 逐项对齐）

第一版设置页做得**远不如 V1 完整**，根因是我照着 `settings_ui.ProviderEditPanel`
那套做了，而它是缺陷 D3 记录的**未被使用**的那一套——V1 实际在用的是
`main.py:SettingsDialog` 的卡片列表。已按下表逐项补齐：

| 位置 | 补回的内容 |
|---|---|
| 全局 | 鸣谢区块（GitHub / Kook / 硅基流动邀请链接、鸣谢名单、作者、座右铭、反馈文字、展示图）、Cancel 取消按钮 |
| API 配置 | 语言设置卡片（目标语言 + 发送目标语言，各 10 种语言）、📦 预设对话框（搜索 + 分类分组 + 图标 + 手动输入）、测试所有 Provider（逐行结果） |
| Provider | 改为**卡片列表**（V1 实际形态）、启用复选框（文字即名称）、↑↓ 排序、✕ 删除；字段收敛为 V1 的 4 个 |
| 快捷键 | **按键捕获控件**（按下即捕获，含手动输入退路）；只暴露 V1 的 3 个热键 |
| 外观 | 游戏昵称（player_name）、窗口模式改为并列单选 |
| 日志 | 三色标签（info 灰 / warn 橙 / error 红）、📂 打开日志文件夹 |
| 广告发送 | 整块重做：使用说明 + 红色警告、倒计时(分钟)、剩余秒数大号显示、当前发送高亮、**固定 5 条带彩点消息框**、▶开始 / ■暂停、发送日志 |

**同时修正的默认值**（之前写错了）：Provider 的 `weight` 应为 **100**、`timeout` 应为 **8 秒**。

**新记录缺陷 D15**：V1 的 `show_original_text` 配置项存在、悬浮窗也在用，
但**设置界面里没有开关**——用户无法修改它。V2 补上了该开关。

**仍未补齐**（依赖尚未实现的模块，不是遗漏）：

| 项 | 依赖 |
|---|---|
| 广告发送的**实际执行** | native 输入模拟 `input.send` + Go `internal/task`。UI 与状态机已完整，点「开始」会正常倒计时、轮转、高亮，但每次发送都会失败并在发送日志里记录真实原因 |
| Provider 的 📥 模型拉取 | 后端 `GET /api/providers/{id}/models` |
| 悬浮窗输入栏的热键唤起 | native 全局热键（ADR-015 / Q9） |


### 设计：Windows 11 Fluent

| 项 | 做法 |
|---|---|
| Token 命名 | 对齐 WinUI 3（layer / stroke / text 三级层次），不是自创一套 |
| 主题 | 深色 / 浅色 / 跟随系统，与 Win11「颜色 → 选择模式」一致 |
| 设置页布局 | 顶部 tab → **左侧导航 + 右侧内容**（Win11 设置应用形态） |
| 控件 | ToggleSwitch（40×20 全圆角）、圆角按钮、聚焦下划线输入框 |
| 动效 | Fluent motion 曲线（`cubic-bezier(0, 0, 0, 1)`） |
| 字体 | Segoe UI Variable → Segoe UI → Microsoft YaHei UI |
| 图标 | Segoe Fluent Icons 码位，字体缺失时优雅退化 |

**消息语义色全部保留**：译文金、玩家名蓝、自己绿、错误红是信息载体（读者靠颜色
区分消息类型），不是装饰。浅色主题下被压深以保证对比度（`#ffd700` → `#8a6400`）。

**顺带修复**：原 CSS 把悬浮窗底色写成不透明纯黑，会**完全盖住** native 的
Mica/Acrylic 材质 —— `applyBlur` 等于白做。现在底色带 alpha，材质能透上来，
这也正是 Win11 Acrylic 窗口的做法。alpha 由配置的 `window_opacity` 驱动，
且没有 V1 用 Win32 `-alpha` 时的拖影问题。

**主题贯通到 native**（不只是前端换色）：窗口材质的深浅由
`DWMWA_USE_IMMERSIVE_DARK_MODE` 决定，它原本硬编码为深色。现在新增
`theme.set` IPC 命令与 `display.create` 的 `dark` 字段，浅色主题下 native
会同步切换，避免「浅色内容 + 深色材质」的错配。

### 与 V1 的功能等价

- 176 条真实聊天消息逐条差分：**176/176 完全一致**
- 真实管线零 API 调用率 **42.0%**

## 3. 本轮发现并修复的问题全部是**真实缺陷**，不是重构：

| # | 问题 | 后果 | 处理 |
|---|---|---|---|
| 1 | `domain` 结构体无 JSON tag | 前端按 camelCase 读全是 `undefined` | 加 tag |
| 2 | `cache.LRU` 从未接入生产代码 | V1 的翻译结果缓存功能丢失，重复消息白调 API | engine 接入 |
| 3 | 统计功能完全没实现 | 悬浮窗统计条恒为 0 | engine 累加 + api 暴露 + SSE 推送 |
| 4 | self 消息未跳过翻译 | 自己的中文消息被送去翻译，浪费 API | 按 V1 语义跳过 |
| 5 | `api.Config()` 是浅拷贝 | 调用方改返回值会**改到真实配置** | 深拷贝 |
| 6 | `GET /api/config` 回显明文密钥 | 曾按 V2 自加的「密钥不离开 Go 进程」做了脱敏哨兵，但那套机制引发一连串只在它身上才可能发生的缺陷（两个 Provider 密钥串成同一个值、界面显示"尚未配置"而实际能用） | **已整套删除**，改回 V1 做法：GET 回真值、界面直接回显、加密只发生在落盘那一刻（`main.py:1318/1377`、`config.py:359`） |
| 7 | 心跳协程 `return` 不取消 context | 失联后永不重连 | 显式通知通道 |
| 8 | `s.client` 在重放前置位 | 暴露「已连接但期望状态未重放」的中间态 | 移到重放之后 |
| 9 | `hitTestZone` 未处理极小窗口 | 整窗变成缩放区，内容点不到 | 边框与标题带按尺寸收缩 |
| 10 | **命名管道用了同步 I/O** | Go 与 C++ **完全无法通信**（详见 §3.1） | 两端改 overlapped |
| 11 | `pipeConn.Close` 抢 `readMu` | Close 与读循环互等，退出时挂死 | 关闭标记改原子变量 |
| 12 | **`native.replay` 没应用热键** | 实现了热键却忘了改 replay 那一支，重连后**热键不会被恢复** | replay 里真正 apply；端到端跑一次才发现 |
| 13 | **input 测试污染用户剪贴板** | `testClipboardOwnerPersists` 写完后没还原，每跑一次测试用户的剪贴板就变成 `persist-2` | 测试结束还原原值 |
| 14 | `native` 子进程输出被丢弃 | 看不到热键降级、材质是否生效等诊断 | 接到 Go 的 stdout/stderr |
| 15 | **`printf` 与 `wprintf` 混用** | C 标准规定每个流只有**一个方向**，首次 `printf` 后 stdout 即字节导向，再调 `wprintf` 会**静默失败**——banner 的「管道: xxx」整行凭空消失，`[webview] 已导航` 只剩个空前缀 | 统一走 `printf` + UTF-8 转换 |
| 16 | **配置里的 `click_through` 是 `true`** | 悬浮窗处于鼠标穿透：**拖不动、缩不了、右键无反应**——用户实际报的就是这三个症状（详见 §3.2） | 置回 `false`（V1 默认值也是 false） |
| 17 | `app-region: drag` 在本机不产生任何位移 | 走官方推荐的 `IsNonClientRegionSupportEnabled` 做拖拽，设置回读为 TRUE、CSS 也确实在产物里，但真实鼠标拖动位移恒为 (0,0)；而且它只支持拖动、不支持缩放 | 放弃该路径，改前端 mousedown → IPC（见 §3.2） |
| 18 | WebView2 铺满客户区后宿主收不到 `WM_NCHITTEST` | 原先设计的「WebView 内缩 6px，边缘交给宿主窗口」**不成立**：子窗口 HWND 始终铺满客户区，`put_Bounds` 只裁剪绘制、不裁剪命中测试。曾据此以为缩放可用 | 内缩归零（恢复 V1 满幅观感），缩放改走同一套 IPC |
| 19 | `capture-overlay.ps1` 依赖调用方预加载 WinForms | 被当子脚本调用时 `SystemInformation` 找不到类型，**截图静默失败**，测试却报「像素变化 0%」 | 改用 `GetSystemMetrics`，去掉程序集依赖 |
| 20 | `test-window-interaction.ps1` 漏声明 `keybd_event` | 右键测试在收尾按 ESC 时抛异常——**在测试做完之后**才炸，结果极易被误读 | 补上声明 |
| 21 | PowerShell 里逗号优先级高于加号 | `'左边缘', $r.Left + 3, $cy` 被解析成数组拼接，探测点全跑到屏幕外，得到一堆无意义结果 | 算术先算好再入数组 |

### 3.1 管道死锁：本轮最严重的一个缺陷

**现象**：Go 通过命名管道连 C++ 时，Go 卡在写、C++ 读到 `ERROR_BROKEN_PIPE(109)`，
两边日志互相矛盾。而且 **Go 的 context 超时完全无效**——阻塞发生在系统调用内部，
`context` 只能中断 channel 等待，中断不了 `syscall`。这就是之前
「一条测试命令卡 15 分钟」的原因。

**根因**：**Windows 会序列化以同步方式打开的句柄上的所有 I/O 操作**。
而 `internal/ipc` 的结构是「常驻读循环 + 调用方写请求」：

```
goroutine A: ReadFile(handle, …)   // 阻塞等对端发数据
goroutine B: WriteFile(handle, …)  // 想发请求 —— 但被排到 A 后面
```

A 等数据，数据要等 B 的写完成，而 B 要等 A 让出句柄 → 必然死锁。

**定位过程**（记下来免得重走）：

| 步骤 | 结果 |
|---|---|
| .NET 的同步 `NamedPipeClientStream` 手工握手 | **成功** → 排除 native 侧实现 |
| `syscall.CreateFile` 同步打开、单线程读写 | **成功** → 排除协议与帧格式 |
| 同一句柄上先起阻塞读、再写 | **卡死** → 锁定根因 |

**修复**：两端都改成 **overlapped（重叠）I/O**。
`CreateNamedPipeW` 加 `FILE_FLAG_OVERLAPPED`，客户端 `CreateFile` 同样加，
读写用 `OVERLAPPED` + 事件等待。副作用是**等待可以带超时**，
顺带消灭了「不可中断」。

**这不是沙箱问题，是我们的代码缺陷**，一直存在——只是此前被沙箱的
「拒绝访问」挡住（`t.Skip`），权限放开后才暴露出来。

**效果**：`internal/ipc` 的测试从「10 秒 + 挂死」变成 **0.38 秒全通过**；
全量 Go 测试 12 个包共 **4.5 秒**。

**新增工具** `cmd/pipedbg`：把 I/O 放在单独 goroutine、主线程到点就打印
「卡在哪一步」并退出，所以它**永远不会挂住**。普通工具在管道死锁时只会一起卡死，
这个工具是唯一能给出诊断的。它还内置了上面那张对照表的三个实验。

**新增缺陷记录**：**D14** —— V1 会把 `[网络错误] …` 这类错误文案一起写进 LRU 缓存，
导致网络恢复后同一条消息仍然一直报错。V2 明确不缓存错误状态（有意差异）。

### 3.2 「窗口拖不动、缩不了、右键无反应」的根因与拖拽方案

用户报了三个症状，看起来像是同一类窗口问题。实测证明它们是**两个独立的**原因，
而真正的主因一开始完全没被怀疑到。

**主因：悬浮窗一直处于鼠标穿透状态。**

持久化配置 `config.json` 里 `click_through` 是 `true`。这是**之前做硬件验证时
测 `display.setClickThrough` 留下的残留**，之后一直没关。窗口的
`GWL_EXSTYLE` 里确实带着 `WS_EX_TRANSPARENT(0x20)`：

```
exStyle = 0x000801A8 = LAYERED | WINDOWEDGE | TOOLWINDOW | TRANSPARENT | TOPMOST
                                      ↑ 鼠标穿透
```

鼠标穿透意味着**窗口收不到任何鼠标消息**，于是拖动、缩放、右键同时失效——
用户看到的三个症状是同一个开关造成的。

排查时踩的坑值得记下来：探针在窗口各处调 `WindowFromPoint`，返回的都是
`Chrome_RenderWidgetHostHWND`。当时把它当成了 overlay 自己的 WebView2 子窗口，
于是误判「鼠标确实落在 overlay 上」。实际上穿透之后窗口被跳过，
那返回的是**后面 Electron 窗口**的渲染部件——**类名相同，来源完全不同**。
判断窗口归属不能只看类名，要么查 `WS_EX_TRANSPARENT`，要么直接看标志位。

**次因：拖拽/缩放的实现路径全部走不通。**

| 试过的做法 | 结果 |
|---|---|
| CSS `app-region: drag` + `ICoreWebView2Settings9::IsNonClientRegionSupportEnabled` | 官方推荐做法。设置 `put` 与回读的 HRESULT 都是 `0x00000000`、当前值为 TRUE，CSS 也确实在构建产物里，但**真实鼠标拖动位移恒为 (0,0)**。社区反馈里还需要 `--enable-features=msWebView2EnableDraggableRegions`，且它只支持拖动、**不支持缩放** |
| WebView 内缩 6px，边缘交给宿主窗口的 `WM_NCHITTEST` | 子窗口 HWND 始终铺满客户区，`put_Bounds` 只裁剪**绘制**不裁剪**命中测试**：光标停在四边，指针始终是 `IDC_ARROW` |
| `WM_NCLBUTTONDOWN` 交给系统模态移动循环 | 这条循环会**阻塞 native 主线程**，而管道读取正跑在该线程上。心跳每 1s 一次、超时 5s，一次稍长的拖动就会被判成断线并重连、窗口跟着重建 |

**最终方案**（`native/src/window.cpp` + `composables/useWindowDrag.ts`）：

前端只判断「按在哪个区域」（标题带 → `caption`，最外圈 → 对应的边/角），
区域名经 `POST /api/window/move` → Go → `window.beginMoveResize` 下发；
native 的 `beginMoveResize` **只记下起点就立刻返回**，位移由主循环每轮调用
`tickMoveResize` 逐帧推进，左键松开即结束（用 `GetAsyncKeyState` 轮询，而不是
等前端的 mouseup——拖动中途鼠标常常移出窗口，那时前端再也收不到 mouseup，
窗口会一直粘在鼠标上）。

副产物是主线程全程不被占用，管道与心跳都正常。代价是没有 Aero Snap 贴边吸附
（那只有系统模态循环才带），悬浮窗不需要它。

几何算法与 V1 `overlay.py:466-533` 逐条对齐：边缘带宽 `BORDER = 8`、
最小尺寸 `MIN_W/MIN_H = 280×250`（V1 `overlay.py:432` 的 `minsize`）、
缩放用**增量**且**边算边钳制**（顶到最小尺寸后继续外拖、再往回拖能立刻响应）。

**与 V1 的两处实现差异**（都已在代码注释中标注）：

1. V1 **整个画布都能拖**（非边框区域一律 `fleur` 光标）；V2 只有标题带能拖。
   整个画布可拖会让滚动、选中、输入全部失效。
2. 标题带的光标用 `default` 而非 V1 的 `fleur`——V1 的 fleur 施在整个画布上，
   而这里只是一条 32px 的标题带。

**验证**（`tools/test-window-interaction.ps1`，用真实合成鼠标输入而非
`PostMessage`——后者绕过命中测试与鼠标捕获，测出来的「成功」是假的）：

```
拖动  移动 (141,81)   期望 (140,80)   PASS
缩放  尺寸变化 (120,90) 期望 (120,90)  PASS
右键  像素变化 3.53%  菜单为 V1 的 Settings/Exit  PASS
```

**遗留**：拖动/缩放改变了窗口实际位置，但 Go 的期望状态没跟着更新——
V1 有 `_schedule_save_position()`（去抖 1000ms 后落盘），V2 还没有。
不补的话，重连重放（ADR-012）会把窗口弹回旧位置。

### 3.3 设置窗口：从「什么都不弹」到真的创建第二个窗口

**现象**：右键 → Settings 时，悬浮窗上弹一句「浏览器拦截了新窗口，请允许弹出窗口」。

**那句提示本身是错的**，而且错得很坏：WebView2 里根本没有「允许弹出窗口」这种
设置可以改，用户照着它排查只会白费功夫。真实原因是 native 侧收到
`NewWindowRequested` 之后**只做了 `put_Handled(TRUE)` 就返回**——网页里的
`window.open` 于是拿到 `null`，前端只能猜一个原因来报错。

**实现要点**（改完才知道的几条硬约束，来自
[NewWindowRequestedEventArgs.NewWindow 文档](https://learn.microsoft.com/en-us/dotnet/api/microsoft.web.webview2.core.corewebview2newwindowrequestedeventargs.newwindow)）：

1. **两个窗口必须共享同一个 WebView2 Environment**——回填的 WebView 必须与发起方
   同 Environment。而同一个 user data folder 在一个进程里**也只能有一个
   Environment**，所以把 Environment 改成了进程内单例（`envSlot()`），创建期间的
   请求排队等待。原来的写法是每个 `WebViewHost` 各建一个，加第二个窗口时会直接失败。
2. **不能自己去 Navigate 那个 WebView**：文档原话是 "cannot be navigated"，
   WebView2 会自己把它导航到请求的 URI。手动导航会导致双重导航。
3. **所有 settings 必须在 `put_NewWindow` 之前设完**，否则不会对新 WebView 生效。
4. 建 Controller 是**异步**的，而 `put_NewWindow` 必须在事件处理返回之前完成——
   所以要取 `ICoreWebView2Deferral` 把处理延长到异步结束。

另外顺手修掉一个一直存在的窗口生命周期缺陷：用户点标题栏的 × 时是系统直接
`DestroyWindow`，不经过 `OverlayWindow::destroy()`，于是 `hwnd_` 会一直指向已销毁
的窗口、`valid()` 永远为真（悬浮窗那条「窗口已销毁」的日志因此从来没打印过）。
现在由 `WM_DESTROY` 回调 `onDestroyed()` 统一清理。

**⚠️ 验证状态：代码已实现，但端到端未验证。**

原因是本机的**合成输入被系统拒绝了**，三种注入方式全部失效：

| 方式 | 结果 |
|---|---|
| `SetCursorPos` | 返回 `False`，光标纹丝不动 |
| `mouse_event`（绝对移动） | 无任何效果 |
| `SendInput`（结构体已修正为 40 字节） | 返回 `1`（报告成功）但光标依然不动 |
| 向 WebView 子窗口 `PostMessage` 鼠标消息 | 消息投递成功，但 Chromium 校验真实输入，直接忽略 |

桌面名检查显示输入桌面与线程桌面都是 `Default`（不是会话隔离问题）。这台机器装了
ToDesk 与 GameViewer 两个虚拟显示适配器，最可能是**有远程桌面会话在接管光标**。

因此 §3.2 里 `tools/test-window-interaction.ps1` 那三项（拖动 / 缩放 / 右键）的
**PASS 是输入注入还正常时测出来的**；设置窗口这一条**只能靠一次真人点击确认**。

## 4. 阻塞项

### 4.1 沙箱禁止命名管道客户端（影响跨进程联调）

native 作为服务端正常，但 Go 侧 `open \\.\pipe\...` 一律 `Access is denied`。
**应对**：消息分发已抽成 `native/src/dispatch.cpp`，测试直接喂 JSON 帧驱动它，
分发逻辑已被完整验证；只剩「帧怎么走过管道」这一层未在本环境验证。

### 4.2 沙箱禁止匿名管道（影响前端构建）—— **已解除**

`vite build` 曾失败于 `spawn EPERM`：esbuild 的 JS 包装要通过 `stdio: 'pipe'`
与子进程通信，而受限模式禁止创建匿名管道。
（`esbuild-wasm` 的 Node 入口同样调用 `child_process.spawn`，救不了。）

**现已解除**：会话的文件策略放宽到 `danger-full-access` 后，`npm run build`
可直接使用标准的 esbuild 路径。产物比当时的绕过方案**小得多**
（JS 111 KB vs 384 KB），因为标准路径会做 tree-shaking。

当时的绕过脚本 `frontend/sandbox-build.mjs` 已删除——它记录的四个 spawn 陷阱
（配置文件打包、TS 转译、`net use` 枚举网络驱动器、`define` 替换）
只在受限环境有意义，留在这里只会让人困惑「为什么有两套构建」。

```powershell
cd Translator-V2\frontend
npm install
npm run build          # 标准路径，无需任何绕过
```

### 4.3 WebView2 SDK

已解除。SDK（`1.0.4191.47`）已下载解压到 `.sdk/webview2`，
`WebView2.h` 与 x64 的 `WebView2Loader.dll` / `Static.lib` 齐全。

## 5. 代码规模

> 本表原有三行数字**全部低于实际**（已删，不再手写行数）。需要时现算，
> 命令见 [`work-log.md`](work-log.md) 的「代码规模」节。

2026-09-12 量级：Go 约 1.1 万行（不含测试）/ 20 个测试文件；
C++ 手写源码约 0.6 万行 / 6 个测试套件 443 断言；Vue + TS 约 0.6 万行 / 31 文件。

## 6. 下一步（按依赖顺序）

### 本轮补完的（原先列在这里的 1/2/5 三项）

1. **`native/tray` 系统托盘** —— ✅ **已实现并验证**。原生侧
   `Shell_NotifyIconW` + 弹出菜单 + GDI 生成的图标（与 V1 同一外观）；
   命令只回报给 Go，做什么由 Go 决定（矩阵 W7）。
   **托盘跑在自己的线程上**：`TrackPopupMenu` 是模态的，放主线程会把管道
   读取一起堵死，心跳 5 秒超时就会误判断线——悬浮窗拖动当初踩的是同一个坑。
   启动日志已确认：`能力: pipe, json, window, input, hotkey, tray, webview（全部已实现）`、
   `重放：应用 3 项，跳过 0 项`、`[tray] 托盘图标已添加`。
2. **窗口位置记忆**（D18）—— ✅ **已实现**。native 在拖动/缩放**结束**后上报
   `event.windowChanged`，Go 更新期望状态并去抖 1000ms 落盘（与 V1
   `overlay.py:420` 的 `after(1000, ...)` 一致）。
   关键约束：落盘走 `NoteDisplayBounds` **而不是** `SetDisplay`——后者会下发
   `display.create`，而 native 是「先销毁再重建」，用户每次拖完窗口都会闪一下。
3. **手动发送链路** —— ✅ **已实现**。新增 `internal/compose`
   （V1 `compose_sender.py` 的等价物）+ 发送方向的翻译
   （V1 `translator.py:906` `translate_for_send`，**与接收方向目标语言、
   system prompt 都不同**，此前 V2 完全缺失）。
   已验证：未配置 Provider 时 `POST /api/compose/send` 返回
   `FAIL_TRANSLATION` 且**悬浮窗保持可见**——校验失败发生在藏窗之前。
4. **配置并发保护**（审计第 1 项）—— ✅ **已完成**。
   配置原先有**多个副本**：`api` 持一份、`cmd/translator` 持一份；托盘改一份、
   `PUT /api/config` 改另一份，互相用旧值覆盖回去。
   现在 `api.Options.Config` 注入**同一个对象**，所有写入（`PUT /api/config`、
   托盘 `click_through` / `switch_mode`、悬浮窗与设置窗口几何的去抖落盘）
   统一走 `srv.UpdateConfig`（持 `s.mu` 就地改，**不敢再换指针**：
   换成 `s.cfg = incoming.Clone()` 会让 `a.cfg` 指向旧对象，
   「一边改、另一边用旧值覆盖」立刻复活）。
   锁外读也一并清了：落盘改用 `srv.Config()`（持 `RLock` **深拷贝**），
   此前 `config.Save(a.cfg)` 是在锁外序列化整个结构体（含 `Providers` 切片），
   与并发写入相撞就是撕裂读；日志里的新值改为在锁内捕获到局部变量。
5. **广告发送统一到 Go**（审计第 2 项）—— ✅ **已完成**。
   后端 `internal/task.AdSender` 与 `/api/ad/start|stop|status` 早就写好了，
   但**没有任何生产调用者**：真正的循环跑在 `AdTab.vue` 自己的 `setTimeout` 里，
   页面一关（`onBeforeUnmount` 清计时器）发送就停——正好把 V1 的 D17 缺陷
   换个地方复现，而界面上海写着「✓ 发送由后台持续驱动，关掉设置界面也不会中断」。
   现在前端**不持有任何定时器**：开关走 REST，状态与日志走 SSE 的
   `ad.status` / `ad.log`（这两个事件后端一直在发，而前端连 `EventType`
   里都没有它们，自然没有订阅者——「状态机在 Go 侧」只停留在注释里）。
   顺带修掉一个静默错误：`/api/ad/start` 现在接受请求体里的 `messages` /
   `countdown`。因为 V1 的 `_ad_start` 直接读 Entry 控件，「改完消息不点保存、
   直接点开始」用的就是屏幕上那份内容；只读已保存的配置会**发送上一次保存的
   旧消息**——界面显示新文本、发出去的是旧的，这种错最难被发现。
   端到端已验证：`POST /api/ad/start`（body 写 60 分钟、配置里是 5 分钟）
   → 返回 `intervalMin:60, remainingSec:3600`；SSE 5 秒收到 5 帧 `ad.status`（1 Hz）、
   `remainingSec` 由 3600 递减到 3594；`ad.log` 收到「开始发送，间隔 45 分钟」「已暂停」；
   `POST /api/ad/stop` 后 `running:false, currentIndex:-1`。
6. **P0-1 批量翻译** —— ✅ **已实现**（`internal/engine/batch.go`）。
   ⚠️ 关键判断：**不能**把 0.3 秒窗口塞进 `Translator.Translate` 里等。
   main 的消费循环是同步逐条调 `Translate` 的（`main.go`），第一条就把循环
   卡在翻译上，后面的消息根本没机会入批——批次永远只有 1 条，
   代码看起来实现了批量，实际一次都没合并过。V1 能攒起来是因为它的消费线程
   只负责「取 + 攒 + 到期冲刷」。所以照搬那个形状：`Batcher.Run` 独占 source，
   一边取一边攒，成品从 results 出去，main 只消费成品（也天然避开了
   「main 卡在递消息、批量器卡在递结果」的互锁）。
   参数逐一对照 V1：窗口 300ms（`translator.py:215`）、上限 8 条（`:360`）、
   分隔符 `\n---\n`（`:216`）、每 50 条统计日志（`:372`）。
   三处容易做错、都已按 V1 定死：**批量请求整段合并后一次性走 `callAPI`**（`:447-448`，
   不逐条做混合语言拆分，夹在中间的纯中文也会被一起送翻——这是 V1 的真实行为）；
   **批内出错整批显示同一条错误文案**（`:483-497`，且不再逐条回退，
   否则会把「Provider 挂了」放大成 4 倍失败请求）；**拆分失败才逐条回退**（`:453-462`）。
   新增 13 个测试（`batch_test.go`）。
   其中一条锁住了容易误判的行为：`早上好 hello` 的结果是 `早上好你好`、**没有空格**——
   V1 的 `split_mixed_text` 把空白并入前片段、送翻的是 `strip()` 过的、
   `reassemble_mixed` 是 `"".join`，三者合起来空格本来就消失。别「修」它。
7. **P0-2 同文本并发合并** —— ✅ **已接线**。`cache.InFlight`（`cache.go:93-188`）
   此前全仓库只有它自己的测试引用。现已按 V1 `translator.py:612-627` 的顺序接进
   `callAPI`：跳过 → 词典 → **合并** → LLM → 后处理。测试：
   5 个同文本并发请求只真正翻 1 次；3 条不同原文各翻一次。
8. **P0-3 日志记 provider/model** —— ✅ **已修**。`_last_provider` / `_last_model`
   的语义（`translator.py:269-270`、写入点 `631-632`）在 `Translator` 上实现，
   单条与批量两条路都带上；本地词典命中这类没有真实调用的情况保持为空
   （不凭空编一个 Provider）。
9. **`ensureProcess` 崩溃后不再拉起** —— ✅ **已修**。
   判据原本是 `s.launched != nil`，而 `s.launched` 只在 `teardown` 里清空，
   崩溃不走那条路。后果：**native 挂过一次以后，悬浮窗/热键/托盘永久消失**，
   Go 侧只是无限重试一个再也不会有人监听的管道名，日志里只有「连接失败」。
   现改为按 `Proc.Alive()` 判存活（不能无脑 teardown：native 启动慢时会造成
   杀→拉死循环）。新增 3 个测试。
10. **P1-4 退出链路** —— ✅ **已补齐**。① native 优雅退出：发协议里的 `shutdown`
    请它自己收尾（撤销托盘图标）再 Kill 直连进程。
    ⚠️ 这里**连续踩了两次顺序坑**：放在 main 的退出收尾里 → 那时
    `srv.Run(ctx)` 已返回并 teardown 过连接，`client == nil`，一个字节都没发出去；
    改到 `Supervisor.Run` 的 ctx 结束分支里 → 一样拿不到连接，因为 Run 的失败路径
    在进 select 之前就把 `s.client` 置空了。唯一可靠的位置是**取消 ctx 之前**，
    故新增 `quit()` 作为唯一退出入口（托盘 Quit / 右键 Exit / Ctrl+C 三条路都走它，
    用 `sync.Once` 防重复）。端到端确认到 `[native] 收到 shutdown，准备退出`。
    ② 退出时补落盘悬浮窗与设置窗口几何（1 秒去抖内退出就白拖了，V1 `_shutdown`
    里显式 `_save_position`）；③ `Source.Wait(5s)`（V1 的 join 超时，只 cancel
    不等待会让管道里最后几条消息随进程消失）；④ 日志清理从「只在启动跑一次」
    改为每 6 小时一次（ADR-007 与 `logger/doc.go` 早就这么写，但定时任务一直没实现）。
11. **P1-3 配置热重载** —— ✅ **已接线**。`Watcher`（3 秒 mtime 轮询，
    V1 `translator.py:290-303`）此前**没有任何调用点**，所以手改 config.json
    完全不生效。现在走 `UpdateConfig` + 新增的 `NotifyConfigChanged()`，
    与 `PUT /api/config` **共用同一条热应用路径**（另写一份的话，将来加字段
    只会改到一边）。同一处补上了 `SetProviders` / `SetTarget` 的调用
    （此前零调用点）：改 Provider 列表或目标语言现在真的生效，不用重启。
    端到端已验证：手改 `target_language` 为 `ja`，6 秒后 `/api/health` 的
    `targetLang` 变成 `ja`。发送方向的 `SendTranslator.Target` 也补了锁保护的
    `SetTarget`（裸字段热改会读到撕裂的字符串头）。
12. **P1-2 启动自检三件套** —— ✅ **已实现**。
    ① 启动诊断（文档目录 + 聊天日志状态）与 ③ 连通性自检结果作为 System 消息
    插进消息列表（V1 `main.py:119-162`）；② 没有可用 Provider 时自动打开设置页。
    ⚠️ V1 里 ② 与 ③ 是**互斥**的（`main.py:1472-1485`）：要引导配置时不跑自检。
    不照抄这个互斥就会同时弹出设置页和一条「连通性测试失败」，用户还没开始配
    就先收到一条失败消息。
    另一个必须处理的点：SSE **不补发**订阅之前的事件，所以自检要等到
    `SubscriberCount() > 0` 才发，否则会推给零个订阅者——「诊断进界面」变成
    「诊断进空气」，而且不报错；超时会如实记一条 WARN。
    端到端已验证（`-native=` 显式禁用 native 后 curl 成为第一个订阅者，
    收到 `文档目录: ...\n聊天日志: 最新日志: ...`）。
13. **`/api/health` 增加 `version`** —— ✅ 已加（`api.Version`，可用 ldflags 注入）。
    此前界面 header 自己硬编码版本号、健康检查里根本没这个字段，
    两处各说各话，升级时只会改到一处。
14. **前端三项**（`config.reloaded` 不再丢弃未保存改动、服务器名连上后主色蓝、
    header 版本取自 health）—— ✅ 已完成。顺带发现触发面比预期更大：
    **SSE 重连的 `resync()` 同样会吃掉改动**，一并修了。
    **反向核实**：全局热键**本来就是接好的**（`OverlayApp.vue` 已在处理
    `hotkey` 事件），且后端注册的是 `copy` / `send` / `focus` **三个**。
15. **SSE 补发 / 丢弃告警 / 消息快照** —— ✅ **已实现**。
    「EventSource 自己会重连」只说对了一半——**重连不补发断线期间的事件**。
    前端原本靠每次 `onOpen` 重拉一轮快照，但那只能覆盖 health/config/stats
    这类「有当前值」的状态，**补不了消息**：断线那几秒进来的聊天消息永久消失，
    界面上没有任何痕迹。现在：
    · 每帧带 SSE 标准的 `id: N`，后端保留最近 512 帧；
      客户端重连时 `Last-Event-ID` 由浏览器自动带回，后端据此补发
      （也接受 `?lastEventId=` 便于手工验证）。
    · 订阅者缓冲（256）满而丢帧时**记账**，并在腾出空位后先发一帧
      `resync.required{dropped:N}`——丢弃本身是设计选择（不能因为前端慢
      就拖住翻译主流程），但默默丢弃不行：前端会凭空少消息且自己看不出来。
      告警按 10 秒限流，成片丢弃时不会把日志本身淹掉。
    · 新增 `GET /api/messages?limit=N` 消息快照环（200 条，时间正序）。
      补发盖不住「**整个页面重新加载**」——那时 Last-Event-ID 已经没了，
      而前端的消息列表在 JS 内存里、刷新即清空。
      V1 的悬浮窗列表是进程内长期持有的，刷新界面这个动作在 V1 里不存在。
    端到端已验证：订阅到 #9 → 断开 5 秒 → 带 `lastEventId=9` 重连，
    补发 **#10–#18 共 9 帧、连续且紧接上次**；不带该参数的全新连接只收新帧。
    新增 12 个测试（`events_test.go`）。
16. **`scaffold.py --force` 的危险** —— ✅ **已修**。
    脚本会生成 `native/src/main.cpp`、`native/CMakeLists.txt`、
    `native/include/translator_native.h`，而这三个在骨架之后都被大幅改写
    （消息泵、托盘命令、窗口几何上报、CMakeLists 新增 8 个源文件）。
    `--force` 一下就会把程序打回「编译不过」或「起来是个空壳」的状态，
    而且没有任何即时提示。
    脚本文档字符串里原本有一份「不要 --force」的名单，但**只有 3 条、且漏了
    `native/` 全部三个文件**——手写名单一定会过期，所以改成**自动判据**：
    磁盘内容 ≠ 本脚本会生成的内容 ⇒ 视为已被手工改写，拒绝覆盖。
    实测 `python tools/scaffold.py --force`：11 个文件被保护（原名单只有 3 个），
    6 个关键文件的 SHA256 全部未变。确要丢弃时用 `--overwrite-handwritten`。
17. **P1-8 单 EXE 打包** —— ✅ **已实现**。新增 `internal/embedded` +
    `tools/build-exe.ps1`，产出 `dist/ets2-translator.exe`（12.4 MB）。
    嵌入三样：前端产物（`FrontendFS` → `http.FS`）、native 二进制、**以及
    `resources/`**。
    ⚠️ 第三样是实测才发现的：只嵌前端与 native 的「单 EXE」**根本起不来**——
    程序第一件事就是读 `resources/dictionary.json`，读不到会直接以
    「加载词库失败：未加载到任何词条」退出。而它**看起来是构建成功的**，
    只有把它拷到一个空目录里跑才会暴露。
    两个设计取舍：
    · 用**目录**嵌入而不是直接嵌具体文件。`//go:embed 不存在的文件`
      会让 `go build`/`go test`/`go vet` 全部直接失败——只要构建产物没拷进来，
      整个后端就编译不过，而报错只说「pattern matches no files」，
      看不出是打包脚本没跑。目录里放占位文件让嵌入始终成立，
      真产物缺失时在运行期回退（`FrontendFS()`/`NativeBinary()` 返回 nil）。
    · 解包到数据目录而不是临时目录（临时目录里的东西可能被清理工具删掉，
      而 native 是常驻进程），且只在内容/长度不同时才重写。
      前端判据是 `index.html` 是否存在、资源判据是 `dictionary.json`——
      只看目录存不存在会把「只有占位文件的空目录」当成真产物
      （那种情况下每个页面请求都 404，而启动日志一切正常）。
    优先级：`-frontend` 目录 > 内嵌；`-native` 显式给定 > 内嵌 > 自动查找
    （用 `flag.Visit` 区分「显式传空」与「用默认值」，否则 `-native=`
    这个「不启动 native」的开关会失效）。
    端到端已验证：把 exe 单独拷进空目录运行 → 进程存活、`/api/health`
    报 `nativeAlive:true`、内嵌资源与 native 均解出、native 握手/热键重放/
    托盘正常、`GET /` 200 且 `/assets/*.js` 200（116 KB）。
    **重打并复验过一次**（在 native 的 WebView2 回收改动合入之后）：
    exe 从 12700 KB 增至 13416 KB，独立目录运行仍全绿。
    ⚠️ 已知小瑕疵：构建脚本保留占位 `README.txt` 是为了让 `//go:embed` 成立，
    但它会被一起嵌进去、并解到数据目录的 `resources/README.txt`。
    无害（没人读它），但属于用户数据目录里的一处多余文件。
    修法：构建脚本拷贝时排除 `README.txt`（或让 `Resources()` 跳过它）。
18. **P1-5 `debug_log`** —— ✅ **已实现**。新增 `internal/debuglog`（V1
    `input_sender.py:27-35` / `overlay.py:63-67` 的等价物）：写
    `%TEMP%/ets2_translator_debug.log`，格式逐字对齐 `HH:MM:SS.mmm [pid] msg`，
    追加不轮转、默认关、**写失败静默**（V1 用 `except: pass` 兜住——
    调试输出把功能搞挂是最不可接受的失败方式）。
    每次写「打开-追加-关闭」而不长期持有句柄：native 是**另一个进程**也会写同一
    文件（V1 里输入模拟与窗口同进程，V2 拆成了两个），只有这样才不互相截断。
    接线：`bootstrap` 与 `OnConfigChanged` 都调 `SetEnabled`（勾上要立刻生效，
    否则用户得重启一次才知道有没有用）。这是 `cfg.debug_log` 的**唯一**消费者，
    此前它是个死配置——设置页能改、config.json 里有、没有代码读它。
    端到端已验证：开启后启动打印 `调试日志: 已开启 → <路径>`，
    触发一次剪贴板写入后文件里出现
    `21:42:20.380 [31472] clipboard_set: text="DBG-PROBE", len=9`。
19. **C++ 五个缺陷（子代理完成，本轮集成验证）** —— ✅ 托盘线程三处
    （joinable 重复赋值 `std::terminate`、`destroy()` 在 hwnd 未发布时挂死、
    失败路径不 join）、悬浮窗 `WM_CLOSE`＝隐藏（复用**已有**的
    `event.stateChanged` 回报，未新增消息类型；设置窗口语义不变）、
    毛玻璃 200/800/2000ms 三次重试 + 显示后重应用、窗口位置钳制与**居中**、
    native 单实例接线（退出码 2）。
    测试从 5 套件 303 断言增至 **6 套件 438 断言**，`/W4` 零警告；
    并补上了 `enable_testing()/add_test()`——此前 README 给的 `ctest` 命令
    实际永远报 "No tests were found"。
    ⚠️ 子代理纠正了我一处错误：我按旧笔记写「V1 未记住位置时 y 取屏高 1/3」，
    它读 V1 源码确认 `overlay.py:394-399` 是 `(sh-h)//2`（两轴真居中），
    且 `implementation-status.md` 那行本就是把「偏 1/3」列为**缺陷现状**。
    集成验证（新 native + Go 全链路）：`nativeAlive:true`、握手、能力、
    热键重放、托盘、WebView 导航全部正常；二次启动 native 输出
    「已有一个 translator_native 实例在运行，本次启动直接退出（退出码 2）」。
20. **前端消费 SSE 补发 / `resync.required` / `/api/messages`**（子代理完成）—— ✅。
    `EventType` 加 `resync.required`；`useEvents` 拦下该帧 → `console.warn` +
    复用既有 `runResync()`；`useMessages` 新增 `resyncMessages()`/`mergeSnapshot()`，
    注册为**模块级** `onResync`（挂组件上迟早会漏注册，而漏注册的症状是
    「消息静默地少了」）。
    ⚠️ 子代理指出我给的合并规则**会乱序**，并顺带挖出一个更严重的坑：
    断线很久、列表与快照**零重叠**时，若把「不在快照里的条目」都当成更新，
    补回的新消息会被插到旧消息前面、再被 `max_messages` 从尾部**整段裁掉**——
    用户一条新消息都看不到，而且下一轮 resync 结果相同，**永远回不到正确状态**。
    修法用免费信号：请求**之前**就在、又不在快照里的条目只可能是「更老」，
    不能当锚点；请求**之后**才进列表的才是更新的。
    另修正：`RenderedMessage.id` 是 ingest 内容键 `speaker|text|timestamp`，
    能判「同一条」但不能比大小，所以排序倚赖快照位次而非 id。
21. **热键聚焦重试** —— ✅ 已按 V1 补齐。`overlay.py:835-849` 是「立即
    `focus_set()`，再在 +50ms / +150ms 各重试一次」，V2 此前只做一次。
    重试不是保守起见：Go 侧在推 hotkey 事件**之前**才刚 `SetForegroundWindow`，
    Windows 的前台锁定让「刚置前就设焦点」经常不生效，单次调用表现为
    「按了热键没反应」。重试时窗口已不可见则放弃（等价 V1 的
    `root.state() == "withdrawn"` 检查），避免打断用户正在别处打的字。
    `send` 分支**不**重试：`submit()` 是程序化提交、不依赖焦点，
    重试反而会在提交后把焦点抢回来。
22. **清掉 4 个 tab 的死 `emit('change')`** —— ✅ 已完成（10 处：6 处调用 +
    4 处 `defineEmits` 声明）。`SettingsApp` 的 `@change="markDirty"` 早已移除
    （脏标记改由 composable 内部按字段记录），但 4 个 tab 仍在 emit 一个
    没人听的事件。
    删除方式：**先逐行校验内容再删**（每一待删行都必须真的含 `emit`，
    否则中止、不做任何修改）——因为是按行号删，行号一旦错位就会删掉真实代码。
    一处坑：**不能用 `WriteAllLines`**，它按 `Environment.NewLine` 写成 CRLF，
    会把整个文件的行尾都换掉、造成满屏 diff；原文件是 LF，所以用
    `-join "`n"` 显式保持。构建 exit 0，并检查过没有留下空函数体。

### 端到端验证（真实聊天日志 → 悬浮窗渲染）

往真实聊天日志追加一行 `[Global] [HH:MM:SS] ProbePlayer (E 999): hello from the integration probe`，
走完整条链路后截图确认（日志事后按字节数还原）：

```
/api/messages  [ProbePlayer] hello from the integration probe => 〔未配置 Provider〕 (state=llm)
翻译日志        2026-09-11 21:45:31 - STUB- - hello from the integration probe - 〔未配置 Provider〕
悬浮窗          [英语] [ProbePlayer] 21:45:30
                〔未配置 Provider〕
                hello from the integration probe
                统计条 已翻译: 1  命中: 0  节流: 0%
```

这是本项目**第一次**让真实消息走完 `chatlog 扫描 → engine → 批处理 → SSE → Vue 渲染`。
顺带确认：**译文在第 2 行、原文在第 3 行**是 V1 的设计
（`overlay.py:665-674` 与 `MessageItem.vue:47-59` 逐行一致），不是顺序错误。

### 错误文案的 `[` 前缀（一条真实的单点偏差，已修）

**先更正一处我自己写错的判断**：我曾把这里记成「V2 的错误文案不带 `[`，一整类 V1 行为失效」。
**这是错的**。`domain.ErrorCode.Message()`（`domain/types.go:109-135`）**已经**逐字实现了
V1 `_format_error`（`translator.py:725-745`）的九条文案，而且**每条都带 `[` 前缀**——
`[网络错误]` / `[请求超时]` / `[认证失败]` / `[权限不足]` / `[请求过于频繁]` /
`[服务器错误 {code}]` / `[HTTP 错误 {code}]` / `[响应格式错误]` / `[翻译失败] {detail}`。

我当时看到的 `〔未配置 Provider〕` 是 **`placeholderLLM` 占位桩**的字符串
（未配置 Provider 时的替身），根本不是错误路径。把占位桩的输出当成了错误文案。

**真正的偏差只有一处**：`ErrAllProvidersFail` 是唯一不带前缀的
（原为 `"所有 Provider 发送翻译失败"`）。而 V1 里这条错误是从 `_call_api_internal`
抛出的 `Exception("所有 Provider 翻译失败")`，由 `_flush_llm` 的 except 接住后走
`_format_error` 的**兜底分支** → `f"[翻译失败] {exc}"`，**在界面上是带前缀的**。

已改为 `"[翻译失败] 所有 Provider 发送翻译失败"`。前缀不是装饰：渲染层靠它判断
「这条是不是错误」——`overlay.py:667` 用它选错误样式、`:673` 用它决定**隐藏原文行**
（出错时原文没有参考价值），`MessageItem.vue:36-38`/`:57-59` 照抄了同样两条判断。
少了它，两条行为一起失效，错误与正常译文长得一模一样。

13 个 Go 包全绿，没有测试断言过旧文案。

### 接手须知：可信度折扣清单

**下面这些是「已完成」标签之下的折扣**。它们不是"待办"，是"没被真正验证过"——
写在这里是因为它们分散在三份子代理报告里，最容易在交接时丢掉。
**不要把本节的东西当成已验证。**

| 项 | 实际验证到了什么 | 没验证到什么 |
|---|---|---|
| 前端：F5 后聊天记录不清空 | 真 HTTP 契约 + 真前端模块在 Node 里跑通（25 条断言）+ 后端实际服务的 bundle 里确实含该逻辑 | **没有真浏览器**。这台机器无 Chrome/Edge，WebView2 运行时里也没有可独立启动的 `msedgewebview2.exe`。那条路径**没有人真的在浏览器里看过** |
| 前端：`resync.required` 处理 | 注入帧走真实分发路径 | 没造出**真实**的缓冲溢出帧（需要一个阻塞不读的消费端） |
| 前端：Last-Event-ID 补发 | 后端侧端到端验过（#9 → 补发 #10..#18） | 前端侧没做成端到端（Node 里没有 `EventSource`） |
| C++：毛玻璃重试**耗尽**分支 | 纯函数测试 + 代码走查；`WM_SHOWWINDOW` 重应用实测过一次 | 本机 build 26200 下 mica 一次就成功，**永远排定不到那个定时器**，耗尽分支没跑过 |
| C++：位置钳制的多显示器/缩放 | 合成屏幕尺寸的纯函数边界断言 | 没真的换分辨率/改 DPI 实测过 |
| C++：`WM_CLOSE`→隐藏 的 Go 侧消费 | native 侧实测（窗口 `exists:true, visible:false`、主动推 `event.stateChanged`）+ 读 Go 源码确认 `handleEvent` 有该分支 | 当时没起 Go 后端跑全链路。**已于后续轮次补上**：新 native 与 Go 的集成验证通过（`nativeAlive:true`、握手、热键重放、托盘、WebView 导航），但"隐藏后 Go 的 actual 状态确实变为 false"这一条仍未直接观测 |
| Go：批量翻译 | 13 个单元测试（含"3 条窗口内到达只调 1 次 LLM"、满 8 条立刻冲刷、拆分失败回退、整批失败只打一次） | 没有在真实 Provider 下跑过多条并发消息（无 API Key） |
| 整体：`api.sendAd` | — | 前端已不再调用它（广告改走 `/api/ad/*`）。`/api/send` 仍是活端点，故保留绑定，属**已知的未使用代码** |

**当前验证总量**（最近一次全量执行）：
Go `build`/`vet` 干净、13 个包全绿；前端 `vue-tsc` + `vite build` exit 0；
C++ 测试：本会话**独立跑过全部 6 个测试二进制**（它们在 `dist/`，不在 `build/`——
CMake 的输出目录指向 dist，这一点找错过两次），6/6 全部输出「=== 全部通过 ===」。
**断言数也已独立核对：443**，逐套件
`dispatch 105 / window 120 / tests 75 / tray 74 / hotkey 36 / input 33`，
与子代理报告的分解完全一致（438 基线 + 新增 5）。这一条不再是转述。单 EXE 独立目录运行、SSE 补发、配置热重载、
启动自检、广告状态机、真实消息端到端各有一次实测。

### 已知未做（下一轮）

- ~~**WebView2 进程泄漏**~~ —— **已修，但根因不是我原先写的那条。**
  ⚠️ **更正**：我曾把「6 个残留的 `msedgewebview2.exe`」记成本程序退出时泄漏。
  **这个判断是错的。** 逐个查命令行后确认：它们的父进程是 **SearchHost.exe**、
  `--webview-exe-name=SearchHost.exe`、user-data-dir 在
  `MicrosoftWindows.Client.CBS_cw5n1h2txyewy` 下——**是 Windows 外壳（搜索）自己的
  WebView2**，常驻系统组件。我用了「`msedgewebview2.exe` 总数」这个判据，
  把系统那 6 个混了进来。**正确判据**是 WebView2 写进子进程命令行的
  `--webview-exe-name=translator_native.exe` 与 user-data-dir 含 `ETS2 Translator V2`。

  **真凶**（实测复现并已修）：缺陷在**断开连接**路径，不是退出路径。
  Go 断开后 native 不退出（等重连，设计如此），但当时只销毁了悬浮窗——
  设置窗口的 HWND 与 controller 没人动，**它的页面继续活着**，
  里面的 `EventSource` 持续重连。实测：断开后 SSE 订阅者停在 1 不退；
  重连后仍是 1（**新悬浮窗页面根本没加载**），浏览器主进程还是原来那个 PID，
  而 `settings.open` 复用了旧 WebView 还回 `ready:true`——因为窗口已销毁而
  `impl_->controller` 非空，`attach()` 走了「已建好」的早退分支。
  **这正是我撞到「新后端立刻被旧页面订阅上、真前端成了第二个订阅者」的成因**，
  我当时归因到了错误的对象上。
  修法：断开时先 `webview.close()`（两个 controller）再销毁两个窗口。
  修后重连实测 SSE 恢复 2、浏览器主进程换了新 PID。
  退出路径另加了显式有序的 `shutdownForExit`：先取子进程句柄 → 关全部 controller
  → 最后释放进程级共享 Environment（`envSlot()` 那份 ComPtr 此前**从不释放**，
  引用计数永远不归零）→ `MsgWaitForMultipleObjects` + 5s 硬超时等子进程退出。
  ctest 6/6、断言 438 → **443**。
  未验证：崩溃（WER）与跨权限强杀两条路径没测，不能断言同样干净。
- **P1-7 模型拉取**：**经用户明确决定「做」**（我原本判定不做，理由是 📥 只存在于
  V1 的死文件 `settings_ui.py`；用户选择在 V2 中补齐这个能力）。
  后端已完成并验证：新增 `POST /api/providers/models`，扩展 `ProviderTester`
  接口（`providerAdmin` 与测试替身各补一处实现）。
  实测三例：不可达 endpoint → `200 {"success":false,"models":[],
  "error":"Get \"https://…\": dial tcp: lookup …: no such host"}`；
  空 endpoint → `200 {"success":false,"models":[],"error":"… unsupported protocol scheme \"\""}`；
  错误方法 → 405。
  **成功路径也已实测**：起一个本地假 `GET /v1/models`（HttpListener 返回
  三个模型）把 endpoint 指过去，得到
  `200 {"success":true,"models":["probe-model-a","probe-model-b","zzz-sorted-last"],
  "error":"","latencyMs":12}`。同一个 endpoint 打给 `/api/providers/test`
  则返回 `success:false` +「API 响应格式异常，请确认 API 地址指向
  chat/completions 端点」——**这是对的**：假服务返回的是模型列表不是
  chat completion，测试端点理应拒绝；它同时证明两个端点拿同样的输入做的是
  不同的事。**模型排序已实测确认**，规则比预想的复杂：`parseOpenAIModelList`
  （`providers.go:702-709`）是**两段式**排序——非预览版在前、预览版在后，
  段内按字典序（不分大小写）；预览标记是
  `["preview","beta","alpha","deprecated"]`，用 `strings.Contains` 匹配。
  用逆序输入 `zeta, alpha, mid, omega, beta` 实测，输出
  `mid, omega, zeta, alpha, beta`（非预览组排成 mid/omega/zeta，
  预览组 alpha/beta 落到最后），与代码推算**逐字一致**——若没排序，
  输出就该是输入序。
  ⚠️ 记一笔我在这里犯的错：我第一眼判断这个输出「既非输入序也非字典序」，
  怀疑是排序 bug（甚至怀疑过 Go 的 map 随机迭代），又打了一次调用去确认
  顺序是否稳定。**其实是我的测试数据无效**——`alpha` 与 `beta` 恰好是预览
  关键词，被分进了第二段。**教训：看到"奇怪"的输出，先读代码再下结论。**
  两个刻意的设计：**失败走 200 + `success:false` 而不是 HTTP 错误**
  （多半是用户 endpoint/密钥填错，弹「服务器故障」会把他引到错误方向）；
  `models` 显式规整成 `[]`（nil 会序列化成 `null`，前端 `for...of` 会抛异常
  而不是显示「没有模型」）。
  ⚠️ 一处**文案风格不一致**（尚未处理，见下）：`/api/providers/test` 返回的是
  V1 格式的面向用户中文（`message`），而 `/api/providers/models` 的 `error`
  是 **Go 原始错误、面向开发者**。前端 UI 已被告知要把两者分开呈现
  （中文概括给用户 + 原始错误作技术细节），但两个端点本身风格不统一，
  将来若要统一，应当以 V1 的 `[网络错误] …` 那套为准。
  前端 📥 按钮：已实现并**构建通过**——实测 `npm run build` exit 0（该脚本
  内部先跑 `vue-tsc --noEmit`，故类型检查也过），CSS 29.65→31.46 KB、
  JS 113.45→115.81 KB。
  它把 `error`（Go 原始错误）与给用户的中文概括**分开呈现**（`fail` 与
  `detail` 两个字段），并额外区分了 `provider`（后端跑通、Provider 失败，
  即 `success:false`）与 `transport`（HTTP 请求本身失败）两类失败。
  **这个区分我没要求，但它是对的**：后端对 Provider 失败返回的是
  200 + `success:false`，与真正的网络失败不是一回事，混为一谈会把用户
  引向错误的排查方向。
  **未验证**：没有真浏览器，这个按钮的实际交互没有人点过；
  端到端只到「构建通过 + 后端端点实测」为止。

### 尚未完成（四路独立审计的结论，按严重度排序）

> **状态更新**：下表里 **P0-1 / P0-2 / P0-3 / P1-3 / P1-4 已完成**，
> 见上面第 6~12 项（含验证证据）。**P1-7 经查证改为「不必做」**——
> 📥 按钮只存在于 V1 的死文件 `settings_ui.py`，活着的 `main.py` 里没有，
> 实现它等于凭空造 V1 没有的功能，违反 P1。
> 其余条目仍然有效。

四路审计代理逐个读完了 V1 的全部 Python 源码（14 个文件、约 5000 行）
并与 V2 对照。**下面每一条都有 file:line 证据**，不是猜的。

#### P0 —— 核心功能失效或回归

| # | 项 | 证据与后果 |
|---|---|---|
| P0-1 | **批量翻译整条链路缺失** | V1 `translator.py:215,357-363` 有 0.3s 聚集窗口 + 满 8 条合并成一次请求，`translator.py:447-462` 还有「分隔符拆分失败则逐条重译」的回退。V2 `engine.go:38-39` 的 `BatchSeparator` 字段声明后**无人读取**。后果：每条消息一次 API 调用，突发流量下请求数成倍 |
| P0-2 | **同文本并发合并未接线** | `cache/cache.go:93-188` 的 `InFlight` 写得很完整（含 V1 的 300 条上限整体清空），但**全仓库只有它自己的测试引用它**；`engine/engine.go:213` 直连 LLM。多人同时刷同一句话时收益完全消失 |
| P0-3 | **翻译日志缺 provider/model** | `engine.go:213` 把 `LLM.Call` 返回的 provider/model 丢掉了，于是 `RenderedMessage.Provider/Model` 恒为空，日志退化成 `时间 - - - 原文 - 译文`——「哪家 Provider 生效」无法复原。（「只记真实翻译」这一半已修） |

#### P1 —— 功能缺失

| # | 项 | 证据 |
|---|---|---|
| P1-1 | **单实例保护完全没接线** | `native/src/window.cpp:177-198` 有 `SingleInstance` 类与单测，但**启动路径无人调用**；二次启动既无互斥也无「已在运行」提示（V1 `main.py:29-40`） |
| P1-2 | **启动自检三件套缺失** | ① 无 Key 不自动开设置页（V1 `main.py:1471-1485`）② 启动不做 Provider 连通性自检（`main.py:128-162`）③ 启动诊断（文档目录/日志状态）只进 stdout 不进界面（`main.py:119-126`）——前端 notice 通道已就绪，缺的只是 Go 侧的发布者 |
| P1-3 | **配置热重载是半成品** | `config/config.go:391-427` 的 `Watcher`（3s mtime，V1 同款）**无调用点**；只有 `PUT /api/config` 触发 `OnConfigChanged`，而它不调 `providers.Client.SetProviders`（该函数也无调用点）、不更新 `sendTr.Target`。**手改 config.json 不生效**，改 Provider 列表要重启 |
| P1-4 | **退出链路降级** | native 是被 Go `Kill` 掉的（不发 `shutdown`，托盘图标不显式撤销，V1 `tray_icon.py:156-162` 会 `NIM_DELETE`）；去抖 1s 内的窗口移动会丢（V1 退出时显式 `_save_position`）；`source.Stop()` 只 cancel 不等待 goroutine（V1 join 5s 并告警）；日志定期清理（V1 每 6 小时）只在启动跑一次 |
| P1-5 | **debug_log 是死配置** | V1 用它开关 `input_sender`/`overlay` 的调试输出（`input_sender.py:22-35` 写 `%TEMP%/ets2_translator_debug.log`）；V2 只剩 `config.go:90` 一个字段，三端无消费者 |
| P1-6 | **每 50 条消息的统计日志缺失** | V1 `translator.py:371-377`；V2 无等价物（只有 `/api/stats` 与 SSE） |
| P1-7 | **模型拉取没有落地出口** | 后端 `Client.FetchModels` **早就有且忠于 V1**，缺的是 API 端点与设置页那个 📥 按钮 |
| P1-8 | **打包成单一 EXE** | Go `go:embed` 前端产物 + native 二进制；V1 对应 `build_exe.py` |

#### P2 —— 细节与打磨

- 窗口位置恢复不做屏幕内钳制，默认 y 在屏高 1/3 而非居中（`window.cpp:265-272` vs `overlay.py:388-399`）
- 服务器名连上后不变主色蓝（`overlay.py:569`；V2 恒为次级色）
- header 版本号硬编码 `v2.0.0-dev`，而 `/api/health` 的响应里根本没有 version 字段
- 毛玻璃只应用一次，没有 V1 的 3 次重试与 `<Map>` 后重应用（`overlay.py:96-102,355-377`）
- 窗口关闭应＝隐藏而非退出（V1 `main.py:85,210-212`；V2 `overlayProc` 无 `WM_CLOSE` 分支，会落到 `DefWindowProc` 销毁窗口）
- 混合消息里某个外来片段翻译失败时，V1 回退原文片段（`translator.py:413-418`），V2 会把 `[翻译失败]…` 嵌进译文中间

#### 已确认**不必做**的（审计的反向发现，避免白做工）

- **`settings_ui.py`（710 行）在 V1 里从未被实例化**（`main.py:327` 标 DEPRECATED）。
  它的 Weight/Timeout 输入、📥 拉取模型、单家测试、`ModelFetchDialog` 都是**死 UI**。
  V2 对齐 `main.py` 的卡片列表是**正确的**。
- **`message_display.py`（206 行）在 V1 里无人 import** —— 它的 4 项统计、
  Switch Mode/Hide 菜单、箭头式行格式都是死代码。
- `provider_presets.match_preset_from_endpoint` 只服务于 V1 的 v1→v2 配置迁移，
  V2 无迁移故无对应实现。
- 顶层 `api_endpoint/api_key/api_model` 的「无 Provider 单 API 兜底」路径
  按 ADR-008 有意删除。
- `Provider.weight` 在 V1 运行时同样从未被读取，属继承性死配置。
- 自动识别游戏昵称（`main.py:105-117`）：**V1 自己也不生效**
  （`_self_name_ref["name"]` 全仓无写入点）。


### 已知差异与限制

- **「切换模式」是死功能**（V1 缺陷 D20）：V1 `overlay.py:_apply_mode` 的文档字符串
  写着 "always borderless overlay"，它无视 `window_mode` 强制设成无边框置顶。
  V2 保持同样行为（只改配置值），不凭空造一个 V1 没有的独立窗口模式。
- ~~**运行期改语言不生效**~~ —— ⚠️ **本条已作废（2026-09-12）**。
  该结论写于 `OnConfigChanged` 只热应用广告与热键的时期。现在
  `main.go:1260-1300` 对接收与发送**两个方向**都调了 `SetTarget` 并清空翻译缓存。
  **实测**：改配置文件 `target_language` → 7 秒后 `/api/health` 的 `targetLang`
  从 `zh-CN` 变 `ja`（进程未重启）。证据见 [`verification-evidence.md`](verification-evidence.md) 的 C1 节。
- **发送的两阶段提示合成了一句**：V1 依次显示「翻译中...」→「正在发送到游戏...」，
  V2 一次请求走完，显示「翻译并发送中...」。文案不同，信息量相同。
- **端到端验证仍受输入注入阻塞**（§3.3）：托盘、位置记忆、发送链路里
  需要**真实点击/按键**的部分只能靠人工确认。

