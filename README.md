# 🚛 ETS2 / TruckersMP 游戏内聊天翻译器

> ### 联机聊天，不再只看懂一半。
> 让 ETS2 × TruckersMP 的每一次对话，都自动说你的语言。

<p align="center">
  <img src="frontend/public/xintubiao.png" width="180" alt="ETS2 Translator" />
</p>

**你在游戏里打汉字，队友看到的是英文。队友打日语、俄语、西班牙语，你看到的是中文。**
聊天日志自动读取、实时翻译、悬浮窗常驻游戏上方、热键一键发送——一条龙贯通，从头到尾不用切屏。

[![Go](https://img.shields.io/badge/Go-1.23+-00ADD8?logo=go&logoColor=white)](#)
[![C++20](https://img.shields.io/badge/C++-20-00599C?logo=cplusplus&logoColor=white)](#)
[![Vue 3](https://img.shields.io/badge/Vue-3-42B883?logo=vue.js&logoColor=white)](#)
[![TypeScript](https://img.shields.io/badge/TypeScript-3178C6?logo=typescript&logoColor=white)](#)
[![Windows 10+](https://img.shields.io/badge/Windows-10%201809%2B-0078D6?logo=windows&logoColor=white)](#)
[![版本](https://img.shields.io/badge/版本-v0.12.4-3b82f6)](#)

<p align="center">
  <strong>不注入 · 不 Hook · 不改内存 · 不拦封包</strong><br/>
  单文件运行，内置界面、资源、WebView2 能力层，不需要装 Python 或 VC++ 运行库。
</p>

---

## ✨ 三句话讲清楚

| 之前 | 现在 |
|---|---|
| 😵 满屏外语，看不懂队友在说什么 | 📥 **收到就翻译**——新消息自动提取、翻译成你的语言，悬浮窗直接展示 |
| ⌨️ 想回一句外语，要切出去开翻译软件再复制粘贴 | 📤 **想说就发送**——悬浮窗输中文，按 `Shift+Y` 一键送入游戏聊天框 |
| 🪟 窗口切来切去，游戏体验被打断 | 🪟 **始终在眼前**——置顶悬浮窗、鼠标穿透、透明度与主题随心调 |

---

## 🎯 它能帮你做什么

### 接收翻译——队友说什么，你看中文
- 自动读取 TruckersMP 客户端聊天日志，**约 500ms** 增量轮询，新消息不错过
- 智能批处理：**300ms** 窗口攒批、满 **8 条**立即冲刷，速度与质量兼得
- 多语言混合也能处理：按目标文字系统识别、拆分、保留原文
- 内置 **术语 / 俚语 / 短语** 词库，游戏黑话和专业名词翻得准
- 多 Provider **并发竞速**：谁先返回谁上，失败自动熔断冷却、恢复参与
- LRU 缓存按目标语言 / 模型 / Provider 隔离，命中直接出结果
- 支持 **10 种语言**：简体中文、英语、日语、韩语、法语、德语、西班牙语、俄语、葡萄牙语、意大利语

### 发送翻译——你说中文，队友看英文
- 悬浮窗输入中文，程序按你设定的**发送目标语言**翻译并校验
- 自动**隐藏悬浮窗 → 模拟热键 → 写入剪贴板 → Ctrl+V → 回车**
- 发送后自动**回读聊天日志**确认是否送达，结果清晰透明
- 发送失败会尽量恢复旧剪贴板；并发发送有单锁互斥
- 已经是目标语言的文本自动跳过，不会重复翻译

### 而且，它很懂你的游戏习惯
- **全局热键**自定义：呼出/隐藏、发送，全由你定
- **外观自由**：深色 / 浅色 / 跟随系统，强调色、背景透明度、字号、窗口位置随手调
- **鼠标穿透**：窗口不再挡你开车，透明背景只作用于背景层，文字保持清晰
- **系统托盘**：最小化不打扰，右键快速操作
- **悬浮窗右键菜单**：设置、退出；消息区支持原生复制（可复制译文），输入框支持 `Esc` 清空并收起
- **广告消息定时发送**：轮播车队公告、招募信息，后台常驻
- **20 组 Provider 预设**：DeepSeek、硅基流动、OpenAI、Claude、Gemini、Kimi、GLM、Ollama 本地模型等，选一个填 Key 就能用

---

## 🚀 全流程：从下载到开聊，5 分钟搞定

### ① 下载并启动
- 双击 `dist/ets2-translator.exe`，**单文件即用**
- 系统要求：**Windows 10 1809+ / Windows 11（64 位）**
- 界面基于系统 **WebView2**（Win11 自带，Win10 装了 Edge 一般也有）
- 无命令行黑框，无 Python、无 VC++ 运行库依赖

### ② 配置翻译服务
打开设置 → **API / Provider**：
1. 从内置 **20 组预设**里选一个（推荐 DeepSeek / 硅基流动等）
2. 填入你自己的 API Key（程序不内置 Key，密钥用 Windows **DPAPI 本地加密**存储）
3. 点「测试连接」确认可用，或「拉取模型」选择想用的模型
4. 需要多个服务竞速？点「添加」，配几个都行

### ③ 调整语言与界面
- **接收目标语言**：默认 `简体中文`（`zh-CN`）
- **发送目标语言**：默认 `English`（`en`）
- 外观：主题、强调色、背景透明度、字号、最大消息数
- 热键：聊天 `Y`、发送 `Shift+Y`、复制 `Ctrl+C`、粘贴 `Ctrl+V`

### ④ 进入游戏，让翻译器跟着你
1. 启动 **TruckersMP** 进入 ETS2 联机
2. 翻译器自动发现**最新的聊天日志**并从头读取
3. 队友说话 → 翻译成你的语言 → **悬浮窗**即时显示（原文 + 译文 + 语言标签）
4. 轮到你说话 → 在悬浮窗输入 → 按 **`Shift+Y`** → 自动翻译并送进游戏聊天框
5. 想暂时隐藏窗口？按 **`Y`** 或走托盘；不满意就调外观，改完保存即生效

### ⑤ 收尾与排错
- 全部配置和日志存于 `%USERPROFILE%\Documents\ETS2 Translator V2\`，不污染游戏目录
- 设置页可查看 / 刷新 / 删除日志，调试日志默认关闭
- 常见问题：确认 WebView2 可用、Provider 测试通过、以同样权限运行（游戏用管理员时翻译器也需要）

> ⚠️ **独占全屏下，Windows 独立悬浮窗不会显示**。请使用 **窗口化** 或 **无边框全屏**。
> ⚠️ 本工具不修改游戏内存、不注入、不 Hook，使用前请自行了解 TruckersMP 服务器规则。

---

## 🧰 为什么是它——技术底子

```text
Vue 3 SPA（Native 宿主 WebView2）
        │  REST 命令 + SSE 事件（断线补发 / 快照重同步）
        ▼
Go 业务核心（唯一业务大脑、唯一配置事实源）
        │  Named Pipe：4 字节长度 + UTF-8 JSON，帧 ≤ 8MB
        ▼
C++20 Win32 能力层（窗口、WebView2、托盘、热键、输入、剪贴板）
        │
        ▼
TruckersMP 聊天日志 / 游戏聊天窗口
```

- **三层解耦**：Go 管业务与状态机，C++ 只做系统能力，前端只做界面
- **native 可重启自愈**：期望状态重放、心跳、能力门控，窗口重建不丢状态
- **SSE 增量事件**：带 `Last-Event-ID` 的断线补发与溢出重同步
- **配置单一事实源**：差异合并 + 原子写，旧页面不会覆盖新字段
- **输入安全**：聊天内容只做文本插值，禁止 HTML 注入；密钥不进日志
- **发送逐项校验**：每一步 SendInput 结果都检查，失败给出明确错误码

---

## 📁 仓库结构

| 目录 | 内容 |
|---|---|
| `dist/ets2-translator.exe` | 🚀 **单文件发布产物**（前端 + native + 资源全部内嵌） |
| `backend/` | Go 业务层：采集、翻译流水线、Provider、缓存、配置、本地 API |
| `native/` | C++20 Win32 / WebView2 能力层：窗口、托盘、热键、输入、IPC |
| `frontend/` | Vue 3 + TypeScript 单页界面：悬浮窗、设置、主题 |
| `resources/` | 默认配置、术语词库、热键表、Provider 预设 |
| `tools/` | 构建、资源生成、验证工具（开发用，非运行时依赖） |

---

## 🛠 开发与构建

```powershell
# 一键重建可运行单文件 EXE
powershell -NoProfile -ExecutionPolicy Bypass -File tools/build-exe.ps1
```

<details>
<summary>分开跑测试 / 构建（点开）</summary>

```powershell
cd backend
go test ./...
go vet ./...

cd ../frontend
npm test          # 32 项纯函数测试
npm run typecheck
npm run build

cd ..
cmake -S native -B build -G "Visual Studio 17 2022" -A x64
cmake --build build --config Release
ctest --test-dir build -C Release --output-on-failure
```

</details>

---

## 🧭 已知限制（诚实说明）

1. **不注入、不 Hook、不改内存**——这是底线，也是它不会出现在游戏进程里的原因。
2. **独占全屏不可见**——Windows 独立窗口的固有限制，请使用窗口化 / 无边框。
3. 拉丁语系**短句语言识别**是启发式，不保证词级判断 100% 准确。
4. 剪贴板**只恢复纯文本**，其他格式无法还原。
5. 预设只是起点，各厂商 API 版本、模型、额度与条款各不相同。
6. 本地 HTTP API 会返回真实密钥，**不要把端口暴露到公网**，不要把数据目录提交进仓库。

---

## 📜 版本与历史

- 当前版本：**v0.12.4**（含悬浮窗缩放、自动滚动、发送链路可靠性等修复）
- 旧版 V1（Python + Tkinter）已冻结，不再并行维护；历史文档合并至本文
- 早期架构草案、实施计划、审计报告可通过 Git 历史找回

<p align="center"><sub>为跑在 Euro Truck Simulator 2 × TruckersMP 上的每一句对话而做。</sub></p>
