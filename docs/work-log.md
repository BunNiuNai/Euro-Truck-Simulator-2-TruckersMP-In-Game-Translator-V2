# Translator-V2 工作记录

> 这份文档记录**从项目重写开始到用户实测阶段**做过的全部事情：
> 完成了什么、怎么验证的、发现并修了哪些缺陷、以及我在过程中犯过哪些错误。
>
> 与 `implementation-status.md` 的分工：
> 那份是**状态快照**（现在是什么样），这份是**过程记录**（做过什么、为什么这么做、走过哪些弯路）。

---

## 1. 项目目标与原则

把 V1（Python 桌面程序 `ets2-translator`，ETS2/TruckersMP 游戏内聊天翻译器）
用三语言重写：

| 平面 | 语言 | 职责 |
|---|---|---|
| 业务大脑 | Go | 日志扫描、翻译编排、Provider 竞速、配置、HTTP/SSE |
| Windows 能力层 | C++20 / MSVC | 窗口、托盘、全局热键、输入模拟、WebView2 承载 |
| 界面 | TypeScript + Vue 3 | 悬浮窗、设置窗口 |

**贯穿全程的两条原则（用户明确要求的）：**

1. **P1 ——「功能和现有的项目文件是一样的，只改变代码」**
   功能必须与 V1 一致。不新增 V1 没有的交互、不改 V1 的文案。
2. **「读取每一个文件判断出他是干什么的，用哪种语言来替换比较好」**
   按**职责**决定用哪种语言，一个职责对应一种语言。

**产品形态**：「翻译器作为一个独立的 EXE 文件，读取聊天日志」。
DirectX 悬浮层方案被取消（ADR-014：不做游戏进程注入 / swapchain hook / 内存读写）。

---

## 2. 交付物与当前状态

### 交付物

```
Translator-V2\dist\ets2-translator.exe        单 EXE，约 13.6 MB
Translator-V2\dist\translator_native.exe      native 能力层（单 EXE 时由内嵌资源解出）
Translator-V2\frontend\dist\                  前端产物（已内嵌进 EXE）
```

单 EXE **已实测**：拷进空目录双击即可运行——自动解出内嵌的前端、native 与 resources，
建出悬浮窗并按需弹出设置页。数据目录固定在 `%USERPROFILE%\Documents\ETS2 Translator V2\`。

### 代码规模

> 这里**故意不写行数**：手写的数字必然过期——本文档上一版的三项行数就全部低于实际
> （Go 8,300 → 2026-09-12 接手轮实测 11,263；前端 4,994 → 6,346；C++ 4,030 → 7,388）。
> 需要数字时现算：

```
# Go（不含测试）
find backend -name '*.go' ! -name '*_test.go' | wc -l
find backend -name '*.go' ! -name '*_test.go' -exec cat {} + | wc -l
# 前端
find frontend/src -type f \( -name '*.ts' -o -name '*.vue' \) -exec cat {} + | wc -l
# C++（只算手写源码，**排除** native/build/ 与 native/tests/）
find native/src native/include -type f \( -name '*.cpp' -o -name '*.h' \) -exec cat {} + | wc -l
```

量级（2026-09-12 实测）：Go 约 1.1 万行、前端约 0.6 万行、C++ 约 0.5 万行；
另有 20 个 Go 测试文件、6 个 C++ 测试套件。

### 验证状态

> 结论会过期，**命令不会**。下面是取得结论的方式，动手前自己跑一遍：

```
cd backend   && GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go build ./... \
             && GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go test ./...
cd frontend  && npm run build          # 内部先跑 vue-tsc --noEmit
# C++：测试二进制在 dist/，不在 build/（这一点找错过两次）
cd dist && for t in translator_native_tests.exe translator_native_window_tests.exe \
  translator_native_dispatch_tests.exe translator_native_tray_tests.exe \
  translator_native_hotkey_tests.exe translator_native_input_tests.exe; do ./$t | tail -1; done
```

2026-09-12 实测（接手轮）：Go 13 包全绿；前端 exit 0；C++ 6 套件 443 断言全过
（75/120/105/74/36/33）。

（前端产物体积不写在这里：它每次构建都变——本行初稿写的 115.82 KB，
在写完后的同一轮里就变成了 115.78 KB，正好是本节想说的那件事。）

⚠️ 上一版这里写的是「13 个包全绿 FAIL=0」——当时确实如此，但后来
`internal/ipc` 的用例因为"拿 tray.set 充当未实现消息、而托盘后来实现了"而失效，
这句话在若干轮里都是**不成立**的。**别把本节的结论当成当前事实，跑一遍再说。**

---

## 3. 架构落地要点

| 决策 | 内容 |
|---|---|
| **ADR-012** | Go 持有**期望状态**，native 持有**实际状态**；重连时 `native.replay` 全量重放 |
| **ADR-013** | native 承载 WebView2；前端是纯 SPA；两个窗口共享**同一个**进程级 Environment |
| **ADR-014** | 不做游戏注入 / swapchain hook / 内存读写 / 抓包；独占全屏下不做悬浮窗 |
| **ADR-015** | 全局热键以 `RegisterHotKey` 为主、轮询为降级；降级必须如实上报 |
| **ADR-016** | 用 SSE（`/api/events`）而不是 WebSocket |

**IPC**：命名管道 `\\.\pipe\ets2translator-native-v1`，帧格式 `[4 字节小端长度][UTF-8 JSON]`，
两端都用 **overlapped I/O**（Go 请求、native 应答）。

**依赖策略**：Go 零第三方依赖（`syscall.NewLazyDLL`、`syscall.RegOpenKeyEx`）；
前端只依赖 `vue` / `@vitejs/plugin-vue` / `vite` / `vue-tsc`。

---

## 4. 完成的功能（对照原定清单）

### P0 —— 核心功能

| # | 项 | 关键点 |
|---|---|---|
| P0-1 | **批量翻译** | V1 有 0.3s 聚集窗口、满 8 条合并成一次请求、分隔符拆分失败则逐条回退。V2 原先完全没有。**关键判断：不能把窗口塞进 `Translate` 里等**——main 的消费循环是同步逐条的，第一条就卡住循环，批次永远只有 1 条。照 V1 的形状拆成「取 + 攒 + 到期冲刷」独占 source。新增 13 个测试 |
| P0-2 | **同文本并发合并** | `cache.InFlight`（V1 `_in_flight` 的等价物）此前全仓只有它自己的测试引用。按 V1 顺序接进 `callAPI`：跳过 → 词典 → 合并 → LLM → 后处理 |
| P0-3 | **日志记 provider/model** | V1 的 `_last_provider` / `_last_model` 语义。此前被丢弃，日志退化成 `时间 - - - 原文 - 译文` |

### P1 —— 功能补齐

| # | 项 | 说明 |
|---|---|---|
| P1-1 | 单实例接线 | `SingleInstance` 类此前有单测但启动路径无人调用 |
| P1-2 | **启动自检三件套** | ① 文档目录/聊天日志诊断 ② 无可用 Provider 时自动开设置页 ③ 连通性自检结果作为 System 消息插入消息列表。**V1 里 ② 与 ③ 互斥**（`main.py:1472-1485`），照抄 |
| P1-3 | **配置热重载** | `Watcher`（3s mtime 轮询）此前**零调用点**，手改 config.json 不生效。现在与 `PUT /api/config` 共用同一条热应用路径（`NotifyConfigChanged`），并补上 `SetProviders` / `SetTarget` 调用 |
| P1-4 | 退出链路 | native 优雅 `shutdown`（撤销托盘图标）+ 位置补落盘 + `Source.Wait(5s)` + 日志清理改为每 6 小时 |
| P1-5 | `debug_log` | 此前是**死配置**（设置页能改、没有代码读它）。新增 `internal/debuglog`，写 `%TEMP%\ets2_translator_debug.log`，格式照抄 V1 |
| P1-6 | 每 50 条统计日志 | 随批量器一起实现 |
| P1-7 | 模型拉取端点 + 📥 按钮 | 见下方「反向发现」——经用户明确要求才做 |
| P1-8 | **单 EXE 打包** | `go:embed` 前端产物 + native + **resources**（第三样是实测才发现的，缺了起不来） |

### P2 —— 打磨

窗口位置钳制与居中、服务器名主色、`/api/health` 的 version 字段、Mica 重试、
`WM_CLOSE` 改为隐藏、混合片段失败回退原文。

### Go↔native 审计项

`ensureProcess` 崩溃后重启、托盘线程三处缺陷、设置页丢失未保存改动、
SSE 的 `id`/重放/丢弃告警/消息快照端点、`scaffold.py --force` 危险。

---

## 5. 用户实测阶段发现并修复的缺陷

这一阶段的问题**几乎全部是"程序自认为在工作、日志上看不出异常"的类型**——
靠单元测试发现不了，只有真的用起来才会露出来。

### 5.1 「双击是纯命令行」

**两个 bug 叠加：**

1. **默认模式错了**：不带参数跑的是 `runTail`（命令行演示：把日志读一遍打到 stdout），
   既不建窗口也不起服务。**而双击恰恰是普通用户唯一的启动方式。**
   → 默认改为服务模式，演示模式降级为显式 `-tail`。
2. **窗口是空白的**：`disp.URL` 的判据只看了 `-frontend` 目录，**没考虑内嵌前端**。
   双击时没有 `-frontend` → `disp.URL` 留空 → native **不建 WebView** → 空白窗口，
   而日志同时写着「显示层将没有内容可显示」。

顺带：加 `-H=windowsgui`（双击不弹黑框）+ 启动失败弹系统对话框
（V1 `main.py:1489-1491` 就是这么做）——因为 GUI 构建会丢弃 stdout/stderr。

### 5.2 「窗口完全不透明」

`window_opacity` 是个**完全没接线的死设置**。曾经的注释写着
「统一由前端承担（`--window-alpha` 取 `window_opacity`）」，但**前端从来没有实现那一半**，
整个前端只有各元素自己的 `opacity` 规则。于是 native 被写死 1.0、CSS 也没做，
两边都没生效。

→ 改回 V1 的做法：native 窗口级 alpha = `cfg.WindowOpacity`。

### 5.3 「调不透明度没反应」

`display.create` 只在**建窗时读一次** opacity，运行期改配置要重启才生效。
新增协议消息 **`display.opacity`**（只改窗口级 alpha，**不重建窗口**，所以不闪），
在 `OnConfigChanged` 里下发。

**实测验证**：改配置 → 等热重载 → 用 Win32 `GetLayeredWindowAttributes` 读回：

```
配置 0.95 → alpha 242 ✓     配置 0.45 → alpha 115 ✓     配置 0.70 → alpha 179 ✓
```

### 5.4 「设置窗口浮不到游戏之上」（**改了四轮才对**）

**V1 的做法（`main.py:353-361`）：**

```python
self.top = tk.Toplevel(parent)      # parent = 悬浮窗
self.top.transient(parent)          # ← 从属窗口（Win32 的 owned window）
self.top.grab_set()                 # 模态
```

**从属窗口永远显示在它的 owner 之上。** 悬浮窗是 TOPMOST 的，所以设置窗口天然压在游戏上面——
V1 从不"抢前台"。

我前面四轮全在"想办法把窗口抬上去"，本质都是在跟 z 序打架：

| 轮次 | 我做的 | 为什么没用 |
|---|---|---|
| 1 | `settings.open` 路径加抬升 | 用户走的是 `window.open` 路径 |
| 2 | 加"失去激活就撤销置顶" | 与 `SetForegroundWindow` 的失败路径打架，撤销立刻触发 |
| 3 | 改用 `AttachThreadInput` 抢前台 | 改对了，但只改了创建路径 |
| 4 | 复用分支补 `childProvider` | 仍是在跟 z 序打架 |

**最终解**：设置窗口创建后把悬浮窗设为它的 **owner**（`GWLP_HWNDPARENT`）。
一次建立、永久生效，不受前台锁、不受游戏是否重新置顶影响。

### 5.5 「游戏里按回车没反应」

`desiredHotkeys` 把全局热键 `send` 绑到了 **`cfg.EnterHotkey`**——那是"游戏里提交聊天"的
**裸回车**（`enter_hotkey = 'enter'`，无修饰键）。

**`RegisterHotKey` 是独占的**：注册成功后 Windows 把那个键从**所有程序**手里拿走。
于是用户在游戏里按回车毫无反应，而且现象上完全看不出是翻译器干的。

顺着这条线还发现 `copy` 绑在 `ctrl+c` 上——同样会**在所有程序里**把 Ctrl+C 截走。

→ 按 V1 收回：**只注册 `focus` 一个**（V1 从头到尾只有一个全局热键），
并加一道保险：**不带修饰键的组合一律不注册**。

验证：`[native] 重放热键：3 个` → `1 个`。

### 5.6 「测试说密钥无效、但翻译明明能用」（**根因是 V2 自创的机制**）

V1 的密钥处理简单到没有出错空间：

```python
config.py:219   llm_providers: list[dict]           # 纯字典，没有 id
main.py:1318    key_entry.insert(0, p["api_key"])   # 真实密钥直接填进输入框
main.py:1377    providers[i]["api_key"] = key_entry.get().strip()  # 保存直接读回
config.py:359   只在落盘时加密
```

**V1 里根本没有 `__UNCHANGED__` 这种东西**（全仓搜过）。V2 自创了"哨兵 + 按 id 还原"，
然后一连串缺陷全部只在它身上才可能发生：

| 现象 | 根因 |
|---|---|
| 测试按钮报 401 | 按 id 还原，而设置页新建的 Provider **没有 id** → 还原成空串 |
| 界面显示「尚未配置」 | 前端把哨兵当成空值，与实际相反 |
| **两个 Provider 密钥串成同一个值** | `byID[""]` 冲突，两个空 id 都写进同一个键 |
| **API Key 框里出现模型名** | 上一条的传播结果 |

→ **整套删除**（`MaskedAPIKey` / `maskAPIKeys` / `restoreAPIKeys` / `providerKeyFor` /
前端的 `MASKED`/`keyDraft`/`commitKey`），改回 V1 的做法：
GET 返回真实密钥、界面直接回显、PUT 原样写回、加密只发生在落盘那一刻。

验证：翻译恢复（`{"provider":"Qwen/Qwen2.5-7B-Instruct","translation":"早上好"}`）。

### 5.7 广告发送报「请至少填写一条广告消息」

诊断日志一次定位：

```
decode错误=json: cannot unmarshal number into Go struct field .countdown of type string
字段数=5  非空数=5  倒计时=""
```

**五条消息一直都在、也传到了后端。** 坏在 `countdown`：前端是 `<input type="number">`，
Vue 的 `v-model` **自动把值转成数字**，而 Go 声明的是 `string` → **整包解码失败**。

然后才是真正伤人的一步：解码失败后代码**静默回落到"读已保存的配置"**（那份是空的），
于是报"请至少填写一条广告消息"——**错误文案把用户和排查的人都指向了完全相反的方向**。

→ 三处修改：① `countdown` 用 `json.RawMessage` 接，数字和字符串都认；
② 请求体存在但解不开时**明确报 400**，不再静默回落（只有完全没 body 才回落）；
③ **保留诊断日志**（这段代码有两条语义完全不同的分支）。

另按用户要求：**广告内容在"点开始"那一刻落库**（V1 的广告消息本来就是配置的一部分）。

### 5.8 「不管发什么，进去的都是字母 v」

```cpp
// 4) Ctrl+V 粘贴
pressCombo(0, kVKV, req.holdMs);      // ← 修饰键掩码传的是 0
```

注释明明写着「Ctrl+V 粘贴」，实际按的是**一个裸 V**。
广告发送与手动发送**共用这条序列**，所以两边症状一样。

`pressCombo` 本身的实现是**对的**（含"逆序释放修饰键"的注释），
错的是调用点把修饰键写成了 0。

**这类 bug 特别难查**：每一步 `SendInput` 都返回成功、日志里也没有异常，
只有盯着游戏窗口看才会发现内容不对。

### 5.9 「修复明明做了，用户那边毫无变化」

`extractEmbeddedNative` 的过期判断是**比文件大小**：

```go
if fi.Size() == int64(len(data)) { return target }   // 一样大 → 跳过重写
```

我当时写的理由是"native 每次重新构建几乎一定改变长度，算哈希不划算"。
**这次一个 token 的改动（`0` → `TN_MOD_CONTROL`）编译出来字节数完全相同**，
于是解包逻辑判定"已经是同一份"，继续用旧二进制。

→ 改成按**内容**比较。200 KB 的读盘在启动时完全可忽略。

### 5.10 「按呼出热键后鼠标找不到」

V1 `overlay.py:966-977` 的 `_click_on_widget`：把光标 `SetCursorPos` 到输入框中心，
再补一次左键按下/抬起（主要动机是强制 Tk 把焦点给输入框）。

V2 只需要前一半（前端会自己 `focus()`），落点选窗口**底部**（输入栏所在），
而且**不点击**——多点一下会打断用户可能正在做的拖拽。

### 5.11 「API 页的下拉框还是白的」

`tokens.css` 已声明 `color-scheme: dark`，但**下拉弹层由宿主渲染**，在 WebView2 里不保证跟随。
→ 不依赖 `color-scheme`，给 `select` 与 **`option`** 显式指定主题变量。

### 5.12 其他

- **服务器名不显示**：查证后确认链路早已接好（`main.go` 的回调 + 前端的 `source.status` 处理），
  V1 也**跳过历史**（`monitor.py:184`），所以启动之前写下的 `Connecting to ... server...` 两边都看不到。
- **鸣谢区加小米 MiMo 邀请链接**（用户提供文案）。
- **native 的输出被丢弃**：GUI 构建下 `os.Stdout` 无效，native 的全部诊断（能力协商、
  热键重放、每一步窗口操作）都被系统丢掉。改为**同时写
  `%TEMP%\ets2_translator_native.log`**——这是后面几次排查能拿到证据的前提。

---

## 6. 我在过程中犯的错误

**诚实记录，因为这些错误的模式比单个 bug 更重要。**

### 6.1 用一次测量下结论，而没确认测量的前提

- 读到"窗口没有分层" → 断定"`window_opacity` 从未接线、Mica 是主因"。
  **真相是我测的那个窗口，是进程还持有旧值时创建的**（配置改成 0.6 之后没重启）。
- 因此我推翻了**自己更早那个正确的结论**（"拖滑块要重启才生效"）。

### 6.2 把旧信息当成当前事实

- 拿**很多轮之前** grep 到的 `chatlog.New(..., nil)` 断言"服务器名回调没接"——
  而 `main.go` 里早就接好了。照着这个错误前提改文件，还用字符串操作把 `main.go` 切坏了一段。

### 6.3 在已有成熟解法的地方自己重新发明

- `window.cpp:460-475` 早就有处理"后台进程抢不到前台"的 `AttachThreadInput` 方案，
  注释里连 V1 的行号都标了。我却自己写了个裸 `SetForegroundWindow`。

### 6.4 把不同层的东西混为一谈

- 曾说"WebView 的背景本来就是透明的"——那说的是 `put_DefaultBackgroundColor`
  （管"页面透明处显示什么"），管不了**页面自己画了什么**。据此推的方案 A 直接让窗口完全不透明。

### 6.5 用错误的跨层假设

- 看到 `〔未配置 Provider〕` 就断定"错误文案缺 `[` 前缀、一整类 V1 行为失效"。
  **那是 `placeholderLLM` 占位桩的输出，根本不是错误路径**——
  `domain.ErrorCode.Message()` 早就逐字实现了 V1 的九条文案且都带 `[` 前缀。

### 6.6 破坏性的字符串操作

- 用"按标记删除"的方式改 `main.go`，匹配到了错误的结束标记，吃掉了一段代码。
- 用 `Set-Location` 之后写相对路径给 `[IO.File]::ReadAllText`——
  **PowerShell 的 `Set-Location` 不改 .NET 的当前目录**，导致读到空路径。

### 一句话总结这些错误

**看到"奇怪"的现象，先读代码/读 V1，再下结论。**
我在这上面反复犯错，而每次代价都是好几轮来回。

---

## 7. 未验证与遗留

### 7.1 需要外部条件才能真正验证的

| 项 | 缺什么 |
|---|---|
| 真实第三方 Provider 的完整行为 | 没有真实 API Key——真实世界的模型列表（几百条、preview/beta 后缀排序）、限流、超时都没跑过 |
| WebView2 里的界面交互 | 前端验证是在**无头 Chromium** 里做的，真实原生窗口里的交互没有系统测过 |
| 多显示器 / DPI 缩放 | 窗口钳制只有纯函数断言 |
| 毛玻璃重试**耗尽**分支 | 本机 Mica 一次就成功，排定不到那个定时器 |
| 崩溃（WER）/ 跨权限强杀 | 未测，不能断言与正常退出同样干净 |
| `resync.required` 的真实缓冲溢出帧 | 需要一个阻塞不读的消费端 |
| 批量翻译的真实并发 | 没有 API Key |

### 7.2 已知设计取舍

- **`window_opacity` 现在是整窗 alpha**，所以文字会跟着透明。用户接受这个折中
  （"文字清晰"与"半透明可调"在 Windows 上互斥，除非用逐像素 alpha，
  而它与 WebView2 子窗口配合的代价远超收益）。
- **只注册一个全局热键**（呼出输入栏）。V1 的 `copy_hotkey` / `enter_hotkey`
  只被设置界面采集、从未注册；V2 曾注册三个，代价是抢走用户的系统按键。
- **只有 32px 标题带可拖动**（不是整个画布）；1px 分隔线（V1 是 70 个 `─`）；
  不透明度由窗口 alpha 负责（V1 是 tkinter `-alpha`）。

### 7.3 反向发现：V1 里的死代码，**不要实现**

- `settings_ui.py`（710 行）在 V1 里**从未被实例化**（`main.py:327` 标 DEPRECATED）
- `message_display.py`（206 行）无人 import
- `model_fetcher.py` 只被上面那个死文件引用 → **📥 拉取模型在 V1 活代码里不存在**
  （用户明确要求后才在 V2 补上，实现时按 V2 新增能力处理、并在注释里注明）
- `provider_presets.match_preset_from_endpoint` 只服务 V1 的配置迁移
- 顶层 `api_endpoint/api_key/api_model` 的兜底路径按 ADR-008 有意删除
- `Provider.weight` 在 V1 运行时同样从未被读取
- 自动识别游戏昵称：**V1 自己也不生效**（`_self_name_ref["name"]` 全仓无写入点）

---

## 8. 协作方式的建议

这一阶段暴露出来的、值得延续的做法：

1. **遇到"功能行为不对"，先读 V1 对应的实现，再决定怎么改。**
   哨兵机制、设置窗口 owner 关系、光标跳转、热键范围——**每一次去读 V1 都直接找到了答案**，
   而每一次自己推都绕了好几轮。
2. **改完之后要验证"改动真的生效了"。**
   构建绿、测试绿都不代表**运行中的进程**是新的（见 5.9）。
   改 native 之后固定做一次 `dist` 与解包产物的**哈希比对**。
3. **同一句错误文案对应多种原因时，把它拆开。**
   广告的"请至少填写一条广告消息"一度同时来自前端预检、后端校验、解码失败回落三处，
   导致来回好几轮才定位。
4. **"修复无效"要先确认修复跑起来了**，再去怀疑修复本身。
5. **读运行时状态之前，先确认那个进程持有的就是你刚改的配置。**

---

*本文档由 AI 助手在项目实测阶段结束时整理。所有数字与结论均来自本会话中实际执行过的
构建、测试与运行验证；未验证的部分已在第 7 节明确标注。*
