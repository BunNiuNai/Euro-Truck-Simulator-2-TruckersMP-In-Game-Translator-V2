# 验证证据（阶段 B / C）

> 这份文档只记**实际执行过的命令与当时的原始输出**。
> `implementation-status.md` 的「可信度折扣清单」逐项在这里收口：
> 每一项要么给证据，要么写明**为什么验证不了**。
>
> 记录日期：2026-09-12。执行环境：Windows 11 26200，Go 1.27.1，Node v25.8.1，
> Edge 152.0.4191.66，PowerShell 5.1。
>
> ⚠️ **不要把本文的结论当成当前事实**——它们带日期，会过期。要看现状就跑一遍命令。

---

## B1 前端在真实浏览器里跑通（CDP）

**背景**：`implementation-status.md` 曾写着「这台机器无 Chrome/Edge……那条路径**没有人真的在浏览器里看过**」。实测该说法已过期——Edge 装在
`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`。

**方法**：headless Edge + CDP。用 Node 自带全局 `WebSocket`（v25）直连 CDP，
**没有引入任何 npm 依赖**。脚本：[`tools/cdp-verify.mjs`](../tools/cdp-verify.mjs)。

**命令**

```bash
# 后端（不带 native，只要 HTTP/SSE）
cd backend && GOCACHE=Y:/翻译器项目/Translator-V2/.gocache \
  go run ./cmd/translator -addr 127.0.0.1:8799 -native= -frontend ../frontend/dist

# Edge + CDP
"…/msedge.exe" --headless=new --disable-gpu --remote-debugging-port=9333 \
  --remote-allow-origins=* --user-data-dir='Y:\翻译器项目\.edge-cdp-verify' \
  "http://127.0.0.1:8799/?page=overlay"

node tools/cdp-verify.mjs 9333 http://127.0.0.1:8799
```

**结果：6 项全过**

```
PASS  悬浮窗渲染出内容  — innerText 长度 93
PASS  页面连上了 SSE  — sseClients = 1
PASS  加载时拉取了消息快照  — 1 次
PASS  设置页有导航项  — nav button × 5
PASS  密钥框假提示已消失  — 未出现
PASS  密钥输入框存在
控制台错误 0 条
```

**两个踩坑记录（都不是产品问题，是验证方法的问题）**

1. **后端必须带 `-frontend`**。单 EXE 的前端是 `go:embed` 进去的，而打包脚本
   结束时会清空 embed 中转目录（只留占位 `README.txt`），所以 `go run` 起的后端
   **没有任何前端文件可发**。第一次跑出来的是 `innerText` 长度 18 + 两个 404。
2. **脚本必须先强制重新导航**再读页面。初版直接读"当前页面"，读到的是上一次
   遗留的错误页，一次就误判了四项。

**⚠️ 未验证的部分**：`F5 后消息不清空`——只验证了**机制**（页面加载时会
`GET /api/messages` 拉快照，即 `useMessages.ts:155` 的 `resyncMessages` 注册在
首次连接上），**没有验证行为**。行为级验证需要至少一条真实聊天消息，而验证脚本
**不往用户的聊天日志里写东西**。要补这一项，需要真实游戏聊天流量。

---

## B2 真实 SSE 缓冲溢出帧

**背景**：折扣清单里写着「没造出**真实**的缓冲溢出帧（需要一个阻塞不读的消费端）」。

**关键澄清**：hub 级的丢弃记账**本来就有测试**（`TestHubCountsDropsAndReportsGap`）。
真正没被跑过的是「记账 → handler 真的写一帧 `resync.required` 到 HTTP 响应」这段，
它活在 `internal/api/events.go` 的 handler 循环里。

**方法**：Go 测试。连上 `/api/events` 但**不读响应体**，每帧塞 4 KB 载荷
（载荷太小的话 handler 写得比灌得还快，OS 发送缓冲永远卡不住，通道也就填不满），
灌 `subBuffer × 4` 帧。

**命令与结果**

```bash
go test ./internal/api/ -run TestSSEOverflowEmitsResyncRequired -v
```

```
=== RUN   TestSSEOverflowEmitsResyncRequired
    events_overflow_test.go:71: 收到溢出帧: data: {"type":"resync.required","payload":{"dropped":768}}
--- PASS: TestSSEOverflowEmitsResyncRequired (0.02s)
PASS
```

**数字自洽**：灌入 1024 帧 − 缓冲 256 帧 = **丢弃 768 帧**，与帧里报的完全一致。

---

## B3 设置窗口端到端

**能验证到什么程度（如实说明）**

- ❌ **右键 → Settings 那条手势**：做不到。它需要 OS 级合成鼠标，而本机的合成输入
  被系统拒绝（`SetCursorPos` 返回 False；`SendInput` 报成功但光标不动）。
  这是**环境限制**，不是代码问题。要验证它只能靠人工点一次。
- ✅ **`settings.open` 那条代码路径**：可以确定性触发。`main.go:1437-1446` 在
  `needSetup`（无启用 Provider，或任一启用 Provider 密钥为空）时自动调用它。

**方法**：把配置里两个 Provider 的密钥置空 → 重启程序 → 观察 native 日志与
`/api/health` 的 `sseClients`。

**结果**

```
[native] 设置窗口已从属于悬浮窗（owner 关系，随悬浮窗层级）
[native] 设置窗口已创建 691x700
[webview] 设置窗口已就绪（与悬浮窗共享同一个 Environment）
[native] 设置窗口几何: 358,189 691x700

/api/health → sseClients = 2   nativeAlive = true
```

**`sseClients = 2` 是这里的硬证据**：悬浮窗与设置窗口**两个页面都真的加载并连上了
SSE**，比"窗口对象被创建了"强得多——后者可能只是一块空玻璃。

**配置已还原**：还原后 SHA256 `65d595231ecfe415`，与改动前逐字节一致；
`target_language` 回到 `zh-CN`；真实翻译恢复正常（`thanks a lot` → `谢谢`）。

---

## B4 基线指标

| 指标 | 实测值 | 备注 |
|---|---|---|
| 单 EXE 体积 | **10,722,304 字节（10.23 MB）** | 含前端产物 + native + resources |
| 冷启动 → `/api/health` 可用 | **1595 ms** | 含 native 启动与握手 |
| 空闲 RSS：ets2-translator | 22.8 → 23.6 MB | 30 秒采样 3 次 |
| 空闲 RSS：translator_native | 17.1 MB（平稳） | 同上 |
| **空闲 RSS：WebView2（6 个进程）** | **344 MB** | 见下 |
| 空闲 CPU：ets2-translator | ~1.4% 单核 | Δ0.21s / 15s |
| 空闲 CPU：translator_native | ~0.2% 单核 | Δ0.03s / 15s |

### ⚠️ WebView2 的内存足迹（需要正视）

```
PID 40736   123.6 MB
PID 13816    20.5 MB
PID 7112     71.9 MB
PID 8216     37.7 MB
PID 16024    20.0 MB
PID 43520    70.3 MB
合计 6 个进程，344 MB
```

**空闲总足迹 ≈ 384 MB**（Go 23 + native 17 + WebView2 344）。

`migration-matrix.md` 的基线表明确写着：

> **B3/B4 是 ADR-003 / ADR-013 的复核依据。** 若 WebView2 方案内存劣化明显，
> 需重新评估前端选型。

**本文只报数、不做判定**，但如实记两条供决策：

1. 这是 Chromium 多进程模型的**常态**，且工作集包含可回收的共享页，不等于全部独占内存；
2. 与 V1（Python + tkinter，单进程）相比这**是显著劣化**——虽然 V1 的 B3 基线当时
   **没测**（基线表里是「⬜ 待测」），所以**没有可比的数字**，只能说量级差异明显。

**要重新评估前端选型的话，这是触发点。** 本文不擅自下结论。

---

## B5 真实 Provider 端到端

用户配置里已有**可用的真实 API Key**（两个 Provider，均指向 SiliconFlow、不同模型），
所以这一项不需要额外提供 Key 就能做。

### 已验

| 项 | 结果 |
|---|---|
| 单条真实翻译 | `good morning everyone` → **大家早上好**，`provider`/`model` 回填为 `Qwen/Qwen2.5-7B-Instruct`，`cache=llm`，`detected=英语` |
| Provider 连通性测试 | 用**故意填错的密钥**打真实上游 → `{"success":false,"message":"API Key 无效 (401)"}`（说明是真打的，不是本地短路） |
| **多 Provider 竞速** | 见下 |
| **模型列表 + 两段式排序** | 见下 |

### 竞速：全部并行，且只有赢家被记账（**与 V1 逐行一致**）

`providers.go:270-290` 对每个 active provider 起一个 goroutine，确实是**全部并行**。

但 `providerHealth` 里只有一项——这不是 bug。`providers.go:298-302` 在**第一个成功**
的 provider 上 `cancel()` 其余请求并**立即返回**，输家的 outcome 永不被处理，
所以只有赢家会 `noteResult`。

核对 V1 `translator.py:646-690`：V1 用 `as_completed` 循环，同样在第一个成功时
`self._note_provider_result(label, True)` 后**立刻 return**，并用
`executor.shutdown(wait=False, cancel_futures=True)` 取消其余。

**行为一致 → 按 P1 必须保留。** 推论：一直输的那家永远不会累积失败、也就永远不会
进入熔断——这是 V1 的既有行为，不是 V2 引入的。

### 模型列表：94 个真实模型，两段式排序生效

```
POST /api/providers/models  →  success=true, latencyMs=61, error='', 94 个模型

前 8 个：
   BAAI/bge-large-en-v1.5
   BAAI/bge-large-zh-v1.5
   BAAI/bge-m3
   BAAI/bge-reranker-v2-m3
   baidu/ERNIE-Image-Turbo
   ByteDance-Seed/Seed-OSS-36B-Instruct
   deepseek-ai/DeepSeek-OCR
   deepseek-ai/DeepSeek-R1

含预览关键词（preview/beta/alpha/deprecated）的：1 个，出现在第 94 位（末尾）
```

全库唯一的预览版模型被排到了最后一位，**非预览段在前、预览段在后**的两段式排序
在真实数据上成立（此前只用本地假服务测过）。

### 未验（注明原因）

| 项 | 为什么没做 |
|---|---|
| **批量合并（0.3s 窗口 / 满 8 条只调 1 次）** | 批量走的是 ingest 管线（聊天日志 → Batcher），`/api/translate` 是单条接口不进批。要验需要真实聊天流量，或另写 Go 测试驱动（用假 LLM 的 13 个用例已覆盖逻辑，**真实 LLM 下的合并未验**） |
| **熔断（连续 3 次失败 → 冷却）** | 需要把某家 Provider 的密钥改坏并制造 3 次失败。会消耗真实配额且要改用户配置，本轮未做 |
| **超时（`[请求超时]` 文案）** | 需要把 endpoint 指向不响应的地址；等效场景在单元测试里覆盖（httptest 假服务），**真实网络超时未验** |

---

## C1 运行期改语言——**原文档结论已过期**

`implementation-status.md` 的「已知差异与限制」写着「运行期改语言不生效：
接收方向与发送方向的目标语言都在启动时固定（`OnConfigChanged` 目前只热应用广告与热键）」。

**该结论已过期**：`main.go:1260-1300` 的 `OnConfigChanged` 对接收与发送**两个方向**
都调了 `SetTarget`，并清空翻译缓存。

**实测**

```
改前 /api/health → targetLang = zh-CN
（写配置文件 target_language = ja）
等 7 秒（热重载 3 秒轮询）
改后 /api/health → targetLang = ja        ← 进程没有重启
（还原配置文件）
还原后           → targetLang = zh-CN
```

**配置已还原**（SHA256 与改动前一致）。

---

## ⚠️ 一个坑：**程序开着的时候 `go test ./internal/ipc` 会失败**

本轮踩到一次，差点误报成"代码回归"。实测：

```
# 程序在跑（translator_native.exe 常驻）
--- FAIL: TestCrossLanguageHelloPingShutdown (5.02s)
--- FAIL: TestClientDetectsPeerClose (5.01s)
FAIL	…/internal/ipc	10.328s
ok 包数 = 12   FAIL 包数 = 1

# 杀掉 ets2-translator.exe 与 translator_native.exe 之后
ok  …/internal/ipc	0.423s
ok 包数 = 13   FAIL 包数 = 0
```

**原因**：`ipc` 的跨语言用例会 spawn 一个 `translator_native.exe` 去过命名管道握手，
而 native 有**单实例保护**——已经有一个在跑时，新起的那个**启动即退出（退出码 2）**，
测试于是卡在握手上直到 5 秒超时。

**这不是代码问题，是测试隔离问题**（用例没有把自己与真实运行的实例隔离开）。
判据很好认：**两个用例都恰好卡在 5.0 秒左右**。看到这个形态先看有没有程序在跑，
不要急着怀疑代码。

---

## 本轮改过的用户数据（全部已还原）

| 动作 | 还原方式 | 核对 |
|---|---|---|
| B3：置空两个 Provider 的密钥 | `cp config.json.verifybak config.json` | SHA256 `65d595231ecfe415` 逐字节一致 |
| C1：`target_language` 改成 `ja` | 同上 | `zh-CN`；真实翻译恢复正常 |

备份文件保留在 `config.json.verifybak`，**确认无误后可自行删除**。
