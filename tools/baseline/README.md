# 阶段 0 基线工具

测量 V1（Python 版）的基线指标，作为 V2 的「不劣化」验收参照。
指标定义与验收目标见 [`../../docs/migration-matrix.md`](../../docs/migration-matrix.md) 第 6 节表 5。

## 两个脚本

| 脚本 | 覆盖指标 | 特性 |
|---|---|---|
| `measure-v1.ps1` | B1 产物大小、B2 冷启动、B3 空闲 RSS、B9 闲置 CPU、B10 测试通过数、B14 游戏 FPS（人工） | 进程级；启动 V1 本体 |
| `pipeline_probe.py` | B7 本地命中率、B5' 本地处理延迟、B6' 请求前开销、B8' 缓存延迟 | 管线级；纯离线，**不启动 GUI** |

实测结果见 [`RESULTS-v1.md`](RESULTS-v1.md)。

## 运行

```powershell
# 进程级（会短暂启动 V1 并自动关闭）
powershell -File tools/baseline/measure-v1.ps1

# 跳过启动 GUI 的部分（无桌面会话，或只想测 B1/B10）
powershell -File tools/baseline/measure-v1.ps1 -SkipProcessRun

# 管线级（自动寻找真实聊天日志；找不到则用合成语料）
python tools/baseline/pipeline_probe.py
python tools/baseline/pipeline_probe.py --corpus my-messages.txt --iterations 5000
```

输出：`tools/baseline/out/baseline-v1-<时间戳>.json|.md` 与 `pipeline-probe-latest.json`。

## 覆盖情况

| 指标 | 自动 | 说明 |
|---|---|---|
| B1 产物大小 | ✅ | 读 `ets2-translator/dist/*.exe` |
| B2 冷启动 | ✅ | 进程启动 → `MainWindowHandle` 出现（代理指标） |
| B3 空闲 RSS | ✅ | 需图形会话 |
| B10 测试通过数 | ✅ | 需正常环境，见下方警告 |
| B9 闲置 CPU | ✅ | 单核百分比（增量法） |
| B14 游戏 FPS | ⚠️ 半自动 | 游戏内采样后 `-SetGameFps <值>` 传入 |
| B7 本地命中率 | ✅ | 有真实日志时为真实流量值 |
| B5'/B6'/B8' | ✅ | 纯离线，任何环境可测 |
| B4 负载 RSS | ❌ 需真实流量 | 需回放日志 + 有效 Provider 配置 |
| B5 首条翻译延迟（含网络） | ❌ 需 API Key | 需真实 Provider |
| B6 Provider 竞速延迟 | ❌ 需 API Key | 需 2 个以上启用 Provider |
| B8 缓存命中率（运行态） | ❌ 需真实流量 | 可由 B7 的离线值近似 |
| B11 Win10 毛玻璃回退 | ❌ 需 Win10 设备 | 本项目在 Win11 上测量 |
| B12 设置窗口打开耗时 | ❌ 需人工秒表 | GUI 交互无法脚本化 |
| B13 热键响应延迟 | ❌ 需高帧率录屏 | 人工逐帧比对 |

## ⚠️ 两个环境陷阱

### 1. Windows PowerShell 5.1 需要 UTF-8 BOM 的 .ps1

`measure-v1.ps1` **必须**保存为 UTF-8 **with BOM**。PowerShell 5.1 会把无 BOM 的
UTF-8 脚本按本地代码页（简中为 GBK）读取，中文注释会破坏语法，报出与真实原因无关的
解析错误。PowerShell 7+ 无此问题。

若需重建 BOM：

```powershell
$p = 'tools\baseline\measure-v1.ps1'
$txt = [IO.File]::ReadAllText($p, (New-Object Text.UTF8Encoding($false)))
[IO.File]::WriteAllText($p, $txt, (New-Object Text.UTF8Encoding($true)))
```

`tools/` 下的 `.py` 脚本不受影响（PEP 3120 规定 Python 源文件默认 UTF-8）。

### 2. 沙箱 / 受限环境会导致 B10 假失败

在受限环境（如重定向了 `TEMP` 的会话）中运行 pytest，`tempfile` 清理临时目录会被
拒绝（`PermissionError: [WinError 5]`），产生**与项目无关的**失败：

实测：同一份代码在本机受限环境下为 `76 passed / 8 failed / 5 error / 2 文件卡死`，
在正常终端为 **`99 passed in 2.01s`**。

因此：
- B10 请在**正常终端**中运行；`measure-v1.ps1` 的结果若含 failed/error，先排查环境。
- 需要在本机受限环境运行时，把 `TEMP`/`TMP` 指向工作区内可写目录可绕开该问题。

## 脚本设计说明

- **只读 V1**：两个脚本都不修改 `ets2-translator/` 下任何文件。
- 但运行 V1 本体时，V1 会按自身逻辑写入 `文档\ETS2 Translator\`（配置与日志）——
  这是 V1 的正常行为，用 `-SkipProcessRun` 可完全避免。
- `pipeline_probe.py` 的语料优先取真实聊天日志（`文档\ETS2MP\logs\chat_*.txt`）
  的最新文件，这样 B7 是**真实流量命中率**而非自造语料的乐观值。
