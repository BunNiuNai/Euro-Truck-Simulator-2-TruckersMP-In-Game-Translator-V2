# README 重写 + 对外可见文档修正 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: 用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务执行。步骤用复选框（`- [ ]`）跟踪。

**Goal:** 把根 `README.md` 重写成"使用者能上手 + 开发者能读懂模块如何协作"的门面，并修掉会随代码上传的错误描述。

**Architecture:** 不改任何产品代码。README 的每一条调用关系都必须来自本轮三路 agent 的逐行核对结果（带 `file:line`），**不得转述 `docs/`**——本轮已核实 20+ 处文档与代码不符。

**Tech Stack:** Markdown + Mermaid（GitHub 原生渲染）。

**规格**：[`docs/specs/2026-09-12-readme-architecture-design.md`](../specs/2026-09-12-readme-architecture-design.md)

**已验证的事实来源**（写 README 时逐条对照，不要凭印象）：
- 后端：`cmd/translator/main.go`、`internal/{api,native,providers,engine,ingest/chatlog}` 的调用链与消息类型表
- native：`native/src/{dispatch,pipe,window,webview,tray,hotkey,input}.cpp` 与 `include/translator_native.h`
- 前端：`frontend/src/{main.ts,api/client.ts,composables/*}`

---

## Task 1：重写根 `README.md`

**Files:**
- Modify: `Translator-V2/README.md`（整体重写）

- [ ] **Step 1: 建工作分支**

```bash
cd y:/翻译器项目/Translator-V2
git checkout -b docs/readme-architecture
```

- [ ] **Step 2: 写"这是什么" + "下载与使用"两节**

要求：
- 首段说清**它是什么**（读 TruckersMP 聊天日志 → 翻译 → 悬浮窗显示，带反向翻译发送），读者不需要看代码就懂
- 保留 P1 那句（**但去掉它对 `docs/migration-matrix.md` 的引用**——那份文档不在仓库里）
- 「下载与使用」写：从 Releases 下载 `ets2-translator.exe`、**双击即用**、首次运行建数据目录 `文档\ETS2 Translator V2\`、在设置页填 Provider 与 API Key（20 组预设）
- 系统要求：Windows 10 1809+ / 11 x64、**WebView2 运行时**（Win11 内置；Win10 随 Edge）；并明确**不再需要单独安装 VC++ 运行库**（C++ 层已静态链接运行库）
- 已知限制：**独占全屏模式下悬浮窗不可见**（V1 同样如此）

- [ ] **Step 3: 写"技术栈与分层"节**

保留现有的三层 ASCII 图（它是对的），保留「边界铁律」（Go 是唯一业务大脑；C++ 只做 Windows 能力）与「判定宪法」（按**职责**而不是按文件决定语言）。

⚠️ 现有的分层图里写着 `经 REST + WS 通信` ——**改成 REST + SSE**。SSE 的依据：`frontend/src/api/client.ts:6`（"ADR-016：用 SSE 而不是 WebSocket"）、`backend/internal/api/events.go`。

- [ ] **Step 4: 写"项目结构"节**

目录树**去掉 `docs/`**（仓库里没有），保留 `backend/ native/ frontend/ resources/ tools/`。

每个目录给一句话职责，并**逐个列出 `backend/internal/` 的包**。⚠️ 两个包只有 `doc.go`、零引用，**不要写成"输出层""重放层"**：

```
internal/sink        仅 doc.go，无实现（输出实际由 api.Server.Publish 直发）
internal/capability  仅 doc.go，无实现（期望状态重放的实现在 internal/native）
```

- [ ] **Step 5: 写"模块之间怎么互相运行"——三条数据流**

用 Mermaid 时序图 + 图下文字，每条流都要能指回代码：

**流 A：游戏聊天 → 界面**
```
chatlog.Source.run（500ms 轮询 source.go:116）→ tailOnce（source.go:180）
 → ParseLine（parse.go:73）→ 去重 → out
 → engine.Batcher.Run（batch.go:74，独占 out，唯一消费者）
    ├─ preTranslate：自身消息/缓存命中 → 立刻出结果
    └─ 攒批：首条起 300ms / 满 8 条立即冲刷
 → Translator.callAPI（engine.go:336）：跳过 → 词典 → 同文本合并 → 竞速 → 后处理
 → main 消费循环（main.go:1540）→ api.Publish("message.translated") → hub → SSE
```
**图下必须点明**：批处理器**不能塞进 `Translate`**——`Translate` 是同步单条入口，第一条就会卡住消费循环，批次永远是 1（`batch.go:1-11`）。

**流 B：用户输入 → 翻译 → 发进游戏**
```
POST /api/compose/send（api.go:723）→ compose.Sender.Send（compose.go:96）
 → SendTranslator.Translate → providers 竞速
 → Validate（compose.go:196：空/与原文相同/CJK>30% → FAIL_TRANSLATION）
 → busy.TryLock（失败 → BUSY）→ 藏窗 → 等 250ms
 → IPC "input.send"（native.go:1162）→ dispatch.cpp:779 → input.cpp:214 六步序列
    （按呼出热键 → 等 500ms → 写剪贴板 → Ctrl+V → 等 500ms → 回车 → 等 500ms）
 → ChatLogConfirmer.Wait（confirm.go:35）回读日志确认
 → OK_CONFIRMED / OK_UNCONFIRMED / FAIL_SEND / BUSY
```

**流 C：控制面 / 期望状态重放（ADR-012）**
```
Supervisor.desired（native.go:277）持有期望状态（display/hotkeys/tray）
 写入端：SetDisplay/SetOpacity/SetVisible/SetClickThrough/SetTray/SetHotkeys
重连：Run → ensureProcess → dial → Handshake("native.hello")
 → replayWith（native.go:943）发 "native.replay"
 → dispatch.cpp:478 逐段 apply → 回 {applied[], skipped[], actualState}
 → 成功后才置 s.client（顺序重要：否则消费者会看到"已连接但期望状态尚未重放"）
```

- [ ] **Step 6: 写"IPC 协议"**

- **帧格式**：`[4 字节小端长度][UTF-8 JSON]`，上限 8MB（`translator_native.h:22`）
- **握手**：Go 先发 `native.hello{protocolVersion}`，native 回 `native.ready{protocolVersion, capabilities[], versionMatch, actualState}`
- **心跳**：Go 每 1s `ping`，连续 **3 次**无 `pong` 判死重连（`native.go:33-34`）；native 只被动应答，**没有自己的心跳定时器**
- **必须 overlapped I/O**：Windows 对同步句柄会序列化其上所有 I/O，而 Go 侧是"常驻读循环 + 调用方写请求"，必然死锁；且阻塞在系统调用里，**context 超时救不回来**（`pipeconn.go:1-21`）
- **消息类型表**：Go→native **18 种**，native→Go **6 种事件**，两边对得上（照抄核对结果，不要自己编）

- [ ] **Step 7: 写"REST + SSE 契约"**

- REST **21 条路由**（方法 + 路径 + 一句话）
- SSE **10 种事件**（type + 一句话）
- **两种恢复机制的区别**（这是最容易讲错的地方）：
  - `id:` / `Last-Event-ID` 补发：重连时补发断线期间的帧，后端保留最近 512 帧
  - `resync.required`：**订阅者缓冲（256）溢出丢帧**时发的控制帧，前端收到后重拉快照
  - ⚠️ **补发盖不住两种况**：整页重新加载（浏览器已无事件号）、订阅者缓冲溢出（帧已被后端丢掉）——所以每次 `onOpen` 都要重拉快照

- [ ] **Step 8: 写"关键不变量"（选 6-8 条最有价值的）**

从三路核对结果里挑，每条**一句话说清"不这样做会出什么事"**：
- `WM_CLOSE` 是**隐藏不是销毁**（交回 `DefWindowProc` 会真销毁，Go 以为它还可见 → "按了 Alt+F4 就再也回不来"）
- 托盘必须**自己的线程**（`TrackPopupMenu` 是模态的，堵在主线程会堵死管道读取 → 心跳超时 → 判死重连 → 窗口重建）
- 窗口拖动**不用系统模态循环**（同理阻塞主线程），也**不用 CSS `app-region`**（实测位移恒为 0 且不支持缩放）
- 消息内容**一律 `{{ }}` 插值、永不用 `v-html`**（玩家名与聊天内容来自其他玩家，是不可信输入；V1 用 tkinter 天然没有注入面，换 WebView 后出现了）
- 竞速**只记赢家**（与 V1 逐行一致：V1 也是首个成功就 return）
- 配置**只有一个对象**（多点持有多份副本会互相用旧值覆盖）
- 只有标题带可拖（整块画布可拖会让滚动/选中/输入全部失效）

- [ ] **Step 9: 保留"安全硬约束（ADR-014）"整段**

现有内容准确，**原样保留**。

- [ ] **Step 10: 写"构建与开发"**

修正过期项：
- **Node 版本写成实测值**（v25.8.1，README 现在写的是 v24.9.0）
- **删掉那段把"阶段 0 管道未实现"当成"已验证"的记录**（`[phase 0] named pipe server not implemented yet`——管道早就实现了）
- 命令逐个核过再写：`go build ./...`、`cmake -S native -B build -G "Visual Studio 17 2022" -A x64`（注意：CMake 输出目录是 `dist/`，不是 `build/`）、`npm run build`
- 说明 `go test -race` 在本机不可用（cgo 只认 gcc/clang，不认 MSVC），所以并发正确性靠**显式设计 + 用例**保证

- [ ] **Step 11: 写"已知限制与未验证"**

诚实列出（本轮 B/C 阶段刚验过的）：
- 游戏内实际效果未验（需要真实游戏）
- 右键手势与键盘输入未验（本机合成输入被系统拒绝）
- 批量合并在真实 Provider 下未验、熔断/超时的真实网络路径未验
- `internal/ingest` **没有任何测试**（唯一数据源的解析层）

- [ ] **Step 12: 自查 + 提交**

逐条核对：README 里每个编号/路径/函数名是否与代码一致？Mermaid 语法能否渲染（GitHub 上会渲染，本地无法验证渲染效果，但语法要对）？

```bash
git add README.md
git commit -m "docs: 重写 README，补上模块之间如何运行的完整说明"
```

---

## Task 2：修 `frontend/package.json` 的 description

**Files:**
- Modify: `Translator-V2/frontend/package.json:6`

- [ ] **Step 1: 改**

把：

```json
  "description": "经 REST + WS 与 Go 通信（ADR-013）",
```

改为：

```json
  "description": "经 REST + SSE 与 Go 通信（ADR-016）",
```

（`ADR-013` 是"native 承载 WebView2"，与通信方式无关；通信方式由 **ADR-016** 定为 SSE。）

- [ ] **Step 2: 验证构建没被破坏**

```bash
cd frontend && npm run build 2>&1 | tail -3
```
Expected: `✓ built in ...`（`description` 不参与构建，但要确认没手抖改坏 JSON）

- [ ] **Step 3: 提交**

---

## Task 3：修 `frontend/README.md`

**Files:**
- Modify: `Translator-V2/frontend/README.md`

- [ ] **Step 1: 改三处**

1. `:9` 与 `:51` 的「REST + WebSocket」→ SSE；`/ws`（**不存在的端点**）→ `/api/events`
2. `:38-41` "V1 的两种模式保持不变" → 外观页的模式选择器**已移除**（V1 的「切换模式」是死功能 D20，悬浮窗始终是悬浮窗；`window_mode` 字段仅为老配置兼容保留）。依据 `frontend/src/settings/tabs/AppearanceTab.vue:104-109`
3. `:27-33` 的交互清单：注明拖拽范围**小于** V1——V1 整个画布可拖，V2 只有 32px 标题带

- [ ] **Step 2: 提交**

---

## Task 4：修 `backend/README.md`

**Files:**
- Modify: `Translator-V2/backend/README.md`

- [ ] **Step 1: 改三处**

1. `:20` `api` 写「REST + WebSocket」→ SSE
2. `:18` `sink` 写「输出层」→ **只有 `doc.go`、零引用**；输出实际由 `api.Server.Publish` 直发
3. `:19` `capability` 写「期望状态重放（ADR-012）」→ **只有 `doc.go`、零引用**；实现在 `internal/native`

- [ ] **Step 2: 提交**

---

## Task 5：修 `native/README.md`

**Files:**
- Modify: `Translator-V2/native/README.md`

- [ ] **Step 1: 改那张表**

`:11-16` 把 `hotkey`/`tray`/`input`/`window`/`webview` **全标「⬜ 未实现」**——实际五个全部完整实现，且 `CMakeLists.txt:139-159` 有各自的测试目标（tray 74 断言、window 120、dispatch 105、input 33、hotkey 36）。

同时 `:11` 说 `main.cpp` 负责「消息分发」——分发的实际位置是 `dispatch.cpp`（`main.cpp:4` 自己写明），且实现的类型有 18 条不是 3 条。

- [ ] **Step 2: 提交**

---

## Task 6：修各包 `doc.go` 与 `domain/types.go` 注释

**Files:**
- Modify: `Translator-V2/backend/internal/providers/doc.go`
- Modify: `Translator-V2/backend/internal/dictionary/doc.go`
- Modify: `Translator-V2/backend/internal/logger/doc.go`
- Modify: `Translator-V2/backend/internal/domain/types.go:44`

- [ ] **Step 1: 逐处改**

1. `providers/doc.go:13,18` 写「轮转分流：单 Provider 直连；多 Provider 按轮转索引分配」——而 `providers.go:11-13` 明确写「**只有并行竞速，没有轮转**，`_rr_index` 是 V1 残留（D12）」。改成竞速的说法。
2. `dictionary/doc.go:8` 写的层序与 `Lookup` 实际顺序不符——按 `dictionary.go:218-296` 的实际顺序改。
3. `logger/doc.go:7` 写「保留 7 个文件」——`logger.go:10-12,31` 明确是**按时间保留 7 天**，`max_files` 从未被读取。
4. `domain/types.go:44` 的 `CacheState` 取值清单只有 3 个——实际有 11 个（`skip_empty/all_target/mixed/skip_nontext/skip_target/local_dict/llm/error/self_skip/hit/fallback`）。

- [ ] **Step 2: 验证注释改动没碰代码**

```bash
cd backend && GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go build ./... && \
  GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go test ./... -count=1 2>&1 | grep -cE "^ok "
```
Expected: `13`

- [ ] **Step 3: 提交**

---

## Task 7：合并、导出、推送

- [ ] **Step 1: 合并回 master**

```bash
cd y:/翻译器项目/Translator-V2
git checkout master && git merge --no-ff docs/readme-architecture
git branch -d docs/readme-architecture
```

- [ ] **Step 2: 验证三端仍绿**

```bash
cd backend && GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go build ./... && \
  GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go test ./... -count=1 2>&1 | grep -cE "^ok "
cd ../frontend && npm run build 2>&1 | tail -2
```
Expected: `13` 与 `✓ built in ...`

> ⚠️ 跑 `go test` 前确认**程序没在运行**——native 有单实例保护，会让 `internal/ipc` 的两个用例卡到 5 秒超时（详见 `verification-evidence.md`）。

- [ ] **Step 3: 导出并推送**

```bash
cd y:/翻译器项目/Translator-V2
rm -rf y:/翻译器项目/.publish-new
powershell -File tools/export-public.ps1 -OutDir "y:/翻译器项目/.publish-new"
cd y:/翻译器项目/.publish-v2 && cp -r y:/翻译器项目/.publish-new/. . && git add -A
git status --short          # 确认只有预期的文件
git commit -m "..."
git -c http.proxy=http://127.0.0.1:7897 push origin main
```

- [ ] **Step 4: 远端核对**

```bash
R=BunNiuNai/Euro-Truck-Simulator-2-TruckersMP-In-Game-Translator-V2
gh api "repos/$R/git/trees/main?recursive=1" --jq '.tree[] | select(.type=="blob") | .path' | grep -ci '\.md$'
```
Expected: **1**（只有 `README.md`）。且 README 里搜不到 `WebSocket`、`docs/`。

---

## 验收

1. README 里**不再出现** `WebSocket` / `WS`（除历史说明外）、**不再列 `docs/` 目录**、**不再贴阶段 0 的中间状态**
2. 编辑器里 Mermaid 代码块语法正确（GitHub 上能渲染）
3. `go build` + `go test`（13 包）+ `npm run build` 全绿
4. 公开仓库里 `.md` 仍只有 `README.md`
