# 覆盖矩阵：V1 能力 → V2 状态

> 把 `migration-matrix.md` 的五张表逐行搬过来，**每行只允许四种状态**：
>
> - `已验（实测）` —— 本轮亲手跑过，有命令与原始输出（见 `verification-evidence.md`）
> - `已验（单测）` —— 有具名测试覆盖（给出测试函数名）
> - `未验` —— 没有直接证据，并写明缺什么
> - `有意不做` —— 按 P1 不该做，给出理由
>
> **不允许出现含糊状态。** 拿不准的一律归 `未验`。
>
> 记录日期 2026-09-12。⚠️ 结论会过期，看现状请重跑命令。
>
> **免责说明**：`未验`不等于"没实现"——很多能力的实现存在且有单测，只是**没有
> 端到端跑过**（例如需要真实游戏、真实 API 配额、或需要人工点击）。本表衡量的是
> **证据强度**，不是完成度。

---

## 1. 核心翻译（C）

| # | 能力 | 状态 | 证据 / 缺什么 |
|---|---|---|---|
| C1 | 实时聊天翻译（日志 → 译文） | 已验（单测） | `cmd/translator` 的 7 个 `TestEndToEnd*` 覆盖「日志行 → 译文」全管线 |
| C2 | 反向翻译发送（中文 → 目标语言 → 游戏） | 已验（单测） | `internal/compose` 7 个用例：隐藏窗口→发送→恢复、失败也要恢复窗口、并发 BUSY；`TestChatLogConfirmer` 覆盖日志回读确认。**游戏内实际送达未验**（需真实游戏） |
| C3 | 系统消息翻译 | 已验（单测） | `dictionary.TestSystemMessageFallback` |
| C4 | 全员翻译 + 跳过自己 | 已验（单测） | `engine.TestSelfMessageIsNotTranslated`、`TestBatchBypassesSelfAndCachedMessages` |
| C5 | 游戏昵称识别（自动 + 手动） | 未验 | 反向发现记录 **V1 自己也不生效**（`_self_name_ref["name"]` 全仓无写入点）。V2 的对齐状态未核实 |
| C6 | 服务器名自动识别 | **未验** | ⚠️ 见下方「发现 2」——`ingest` 包**没有任何测试文件** |
| C7 | 聊天去重（玩家+内容+时间戳） | **未验** | 同上，`ingest` 无测试 |

---

## 2. 智能翻译引擎（E）

| # | 能力 | 状态 | 证据 / 缺什么 |
|---|---|---|---|
| E1 | 多模型并行竞速 | 已验（单测）+ 已验（实测·部分） | `providers.TestRaceFastestWins` / `TestRaceSkipsInvalidResult` / `TestRaceAllFail`；**实测**：配置里两家 Provider 真实调用，代码确认对每家起 goroutine（`providers.go:270`） |
| E2 | 20 组 Provider 预设 | 已验（单测） | `api.TestPresetsServedFromResource`；`resources/providers.json` 实测 20 条 |
| E3 | 模型列表拉取 | **已验（实测）** | 真实 SiliconFlow：**94 个模型**、`latencyMs=61`、两段式排序生效（唯一的预览版模型排在第 94 位） |
| E4 | Provider 熔断回退 | 已验（单测） | `providers.TestBreakerOpensAfter3Failures` / `TestBreakerResetsOnSuccess` / `TestCoolingProviderSkipped`。**真实配额下的熔断未验** |
| E5 | 批量翻译（0.3s 窗口 / 满 8 条） | 已验（单测） | `engine.TestBatchMergesMessagesIntoOneCall` / `TestBatchFlushesImmediatelyWhenFull` / `TestBatchConstantsMatchV1`。**真实 Provider 下的合并未验**（批量走 ingest 管线，需真实聊天流量） |
| E6 | 批量分隔符泄漏回退 | 已验（单测） | `engine.TestBatchFallsBackPerMessageWhenSeparatorMissing` |
| E7 | LRU 缓存 1000 条 | 已验（单测） | `cache.TestLRUCapacity1000` / `TestLRUEvictsOldest` 等 6 个；`engine.TestCacheHitAvoidsLLM` |
| E8 | 混合语言智能拆分 | 已验（单测） | `cmd/translator.TestEndToEndMixedLanguage` / `TestEndToEndDictHitInsideMixedSegment` |
| E9 | 同文本并发请求合并 | 已验（单测） | `cache.TestInFlightMergesConcurrent` 等 5 个；`engine.TestInFlightMergesConcurrentIdenticalRequests` |
| E10 | DPAPI 加密存储 API Key | 已验（单测） | `config` 包（DPAPI + 原子写 + 损坏备份） |
| E11 | 发送目标语言（10 种） | 未验 | 代码存在（`sendTargetLanguage`），无具名测试；端到端未验 |
| E12 | 非文字内容跳过翻译 | 已验（单测） | `dictionary.TestIsNonTranslatable` |
| E13 | 五层术语处理 | 已验（单测） | `dictionary` 包 18 个用例：俚语、短语回退、结构化（`TestStructuredPhraseWithName`）、后处理补译、@mention 保留 |
| ~~E14~~ | ~~多 Provider 轮转分流~~ | 有意不做 | V1 的 `_rr_index` 全项目无读取，**该功能不存在**（D12）。实现它等于新增功能 |
| ~~E15~~ | ~~Provider 权重排序~~ | 有意不做 | `weight` 在 V1 运行时同样从未被读取（全仓零读取点）。2026-09-12 已修正 `migration-matrix.md` 里"高 weight 优先"的错误承诺 |
| E16 | API 格式双支持（OpenAI / Anthropic） | 已验（单测） | `providers.TestAnthropicFormatFixed`（V1 的 anthropic 分支是坏的，V2 修正——属有意差异，见 D13） |
| E17 | 一键测试全部 Provider | 已验（单测）+ 已验（实测） | `api.TestProviderTestEndpoint`；**实测**：故意填错密钥打真实上游 → `{"success":false,"message":"API Key 无效 (401)"}` |
| E18 | 语言检测（14 种） | 已验（单测） | `dictionary.TestGuessSourceLanguage`；`engine` 的语言检测用例 |
| E19 | Provider 管理（增删改上下移启用） | 已验（单测） | `api.TestConfigGetAndPut`；前端操作未做端到端 |

---

## 3. 窗口与交互（W）

| # | 能力 | 状态 | 证据 / 缺什么 |
|---|---|---|---|
| W1 | 毛玻璃（Mica / Acrylic + 回退） | 已验（单测）+ 已验（实测·部分） | C++ 6 套件 443 断言全过，含真实建窗与 Mica 生效。**重试耗尽分支**本机永远触发不到（mica 一次就成功） |
| W2 | 四段式纵向布局 | 已验（实测） | CDP：悬浮窗 `innerText` 93 字符、渲染正常 |
| W3 | 配色体系 | 已验（实测） | CDP：设置页 5 个导航项渲染正常，0 控制台错误 |
| W4 | 系统级全局热键 | 已验（单测）+ 已验（实测） | `native.TestHotkeysAreResolvedBeforeSend`；**实测**：native 日志「重放热键：1 个，其中 0 个降级」 |
| W5 | 热键自定义（点击捕获） | 已验（单测） | `native.TestUnresolvableHotkeyIsReported`（解析不了的会被列出，不静默丢弃） |
| W6 | 5 个可配置热键 | 有意不做（只注册 1 个） | V1 从头到尾只注册一个全局热键；`copy`/`enter` 在 V1 只被设置界面采集、**从未注册**。V2 曾注册三个，代价是抢走用户的系统按键（§5.5） |
| W7 | 系统托盘 + 菜单（7 项） | 已验（实测） | native 日志「[tray] 托盘图标已添加」；C++ tray 套件 74 断言。**点击后的动作需人工**（合成鼠标被系统拒绝） |
| W8 | 输入框常驻 + 回车发送 | 未验 | 需真实键盘输入（合成输入被系统拒绝） |
| W9 | 译文金色高亮 | 未验 | 视觉项，本轮未截图比对 |
| W10 | 消息时间戳右对齐 | 未验 | 同上 |
| W11 | 语言标签开关 | 未验 | 开关存在，未端到端验 |
| W12 | 原文显示开关 | 未验 | 同上 |
| W13 | 消息分割线 + 最大条数 | 已验（单测） | `api.TestMessageRingBounded` |
| W14 | 窗口透明度 | 已验（实测·上轮） | `work-log.md` §5.3 记录了用 `GetLayeredWindowAttributes` 读回的验证（0.95→242 / 0.45→115 / 0.70→179）。本轮未复验 |
| W15 | 字体大小 | 未验 | — |
| W16 | 显示模式（2 值） | 有意不做（保 V1 行为） | V1 的「切换模式」是死功能：`_apply_mode` 无视配置、永远设成无边框置顶（D20）。V2 保持同样行为 |
| W17 | 鼠标穿透 | 已验（实测·上轮） | 上轮实测过 `WS_EX_TRANSPARENT` 标志位与拖拽/缩放/右键三个症状的因果 |
| W18 | 拖拽移动 + 边缘缩放 | 已验（实测·上轮） | `tools/test-window-interaction.ps1`：拖动 (141,81)、缩放 (120,90) 均 PASS（**当时合成输入还正常**，之后本机合成输入被系统拒绝） |
| W19 | 窗口位置与大小记忆 | 已验（单测） | `native.TestEventUpdatesActualState`；去抖落盘链路见 D18 |
| W20 | 北京时间显示 | 未验 | — |
| W21 | 状态提示 | 未验 | — |
| W22 | 输入栏中文输入（IME） | 未验 | 需人工输入中文 |
| W23 | 悬浮窗置于游戏画面之上 | 未验 | **需真实游戏**（窗口化/无边框全屏下） |
| W24 | ~~独占全屏限制提示~~ | 有意不做 | v1.3 已取消（属新增功能，违反 P1） |
| W25 | 消息区右键菜单（Settings / Exit） | 未验（手势） | **右键手势需 OS 级合成鼠标，本机被系统拒绝**；`settings.open` 的代码路径已验（见 B3），但"右键弹出菜单"这一步没验 |
| **W26** | **设置窗口（独立窗口）** | **已验（实测）** | **B3**：native 日志「设置窗口已从属于悬浮窗 / 已创建 691x700 / 与悬浮窗共享同一个 Environment」，且 **`sseClients = 2`**（两个页面都真加载并连上 SSE）。⚠️ 右键手势那条仍未验 |

---

## 4. 日志与诊断（L）

| # | 能力 | 状态 | 证据 / 缺什么 |
|---|---|---|---|
| L1 | 统一日志格式 | 已验（单测） | `logger.TestTranslationLogFormat` / `TestLineFormat` |
| L2 | 日志自动轮转（7 天 / 2MB） | 已验（单测） | `logger.TestRotateWhenExceedingMaxSize` / `TestRotateSequence` / `TestDateRolloverOpensNewFile` |
| L3 | 内存缓冲 500 行 | 已验（单测） | `logger.TestBufferBoundedAt500` / `TestRecentLimits` |
| L4 | 日志页：打开目录 / 删除 / 刷新 | 已验（单测） | `api.TestLogsGetAndDelete` |
| L5 | 日志目录诊断文案 | **未验** | 三种文案在 `ingest` 里，而该包无测试（见发现 2） |
| L6 | 调试日志开关（`%TEMP%`） | 已验（实测·上轮） | `work-log.md`：开启后文件里出现 `clipboard_set: text="DBG-PROBE", len=9` |
| L7 | 启动自检与状态上报 | 未验 | 端到端未验 |
| L8 | 定期日志清理（每 6 小时） | 已验（单测） | `logger.TestCleanupRemovesOldByMtime`；**6 小时定时**本身未等到 |
| L9 | native 存活状态（内部机制） | 已验（实测） | `/api/health` 的 `nativeAlive` 在 native 未启动时报 `false`、启动后报 `true`（本轮多次观测） |

---

## 5. 其他（O）

| # | 能力 | 状态 | 证据 / 缺什么 |
|---|---|---|---|
| O1 | 配置热重载（3 秒） | **已验（实测）** | **C1**：改配置文件 `target_language` → 7 秒后 `/api/health` 从 `zh-CN` 变 `ja`，**进程未重启** |
| O2 | 配置原子写 + 损坏备份 | 已验（单测） | `config` 包 |
| O3 | 主目录不可写时回退 `%LOCALAPPDATA%` | 已验（单测） | `logger.TestUnusableDirDegradesToMemoryOnly` 覆盖同类降级；config 的回退路径有单测 |
| O4 | 单实例互斥体 | 已验（实测·上轮） | 二次启动 native 输出「已有一个 translator_native 实例在运行…退出码 2」（见 D18/implementation-status） |
| O5 | 广告定时发送 | 已验（单测）+ 已验（实测·上轮） | `task` 包；上轮实测 `POST /api/ad/start` 返回 `intervalMin:60, remainingSec:3600`、SSE 5 秒收 5 帧 `ad.status`。**真实发送进游戏未验** |
| O6 | 发送链路日志回读确认 | 已验（单测） | `compose.TestChatLogConfirmer` / `TestChatLogConfirmerWithoutSelfName` |
| O7 | 发送并发互斥 | 已验（单测） | `compose.TestConcurrentSendIsBusy` |
| O8 | 剪贴板保存与恢复 | 已验（单测） | C++ input 套件 33 断言（含真实剪贴板往返） |
| O9 | 剪贴板复制译文 | 未验 | `copy` 热键**有意不注册**（见 W6），所以这条能力当前不可达——**V1 里同样不可达** |
| O10 | 程序图标 / 打包 | **已验（实测）** | 单 EXE 10.23 MB，从空目录运行通过；已发 GitHub Release |
| O11 | 5 态发送结果枚举 | 已验（单测） | `domain` + `compose` 的 SendResult 断言 |

---

## 发现（写这一节是为了让 `未验` 不只是一堆灰格子）

### 发现 1：`/api/providers/models` 端点的测试缺口（上一轮记录）

`handleProviderModels` 与测试替身 `fakeProviders.FetchModels` **都没有对应用例**；
`api_test.go` 的 `fetched` 字段只写不读。本轮补了真实端点实测（94 个模型），
但**仍然没有单测**。

### 发现 2：⚠️ `ingest` 包的测试**从未被写**

`migration-matrix.md` §5.1 明确列了 V2 **必须新增**的测试：

> | `backend/internal/ingest` | 日志解析、双 glob、切档、去重、系统消息、服务器名 |
> | 理由：**唯一数据源，V1 零测试覆盖**（见 D5） |

而实测：

```
$ go test ./... | grep ingest
?   github.com/BunNiuNai/ets2-translator-v2/backend/internal/ingest        [no test files]
?   github.com/BunNiuNai/ets2-translator-v2/backend/internal/ingest/chatlog [no test files]
```

**这两个包一个测试文件都没有，承诺从未兑现。** 影响面：C6（服务器名）、C7（去重）、
L5（日志目录诊断文案）在证据上全是空的。

这是本矩阵里**最该优先补的一项**——它是唯一数据源的解析层，出错会导致
译文错位、重复或漏消息，而且没有任何回归保护。

### 其他无测试文件的包（一并列出）

```
internal/capability     无测试文件
internal/debuglog       无测试文件
internal/domain         无测试文件
internal/embedded       无测试文件
internal/sink           无测试文件
internal/ingest         无测试文件
internal/ingest/chatlog 无测试文件
```

`capability` 与 `sink` 是编排层（ADR-012 期望状态重放、消息出站），
`domain` 是共享类型与九条错误文案——**错误文案在 V1 是逐字对齐的硬要求**，
却没有测试钉住。
