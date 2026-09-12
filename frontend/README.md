# frontend/ — TypeScript SPA

## 为什么不是 Wails / Tauri（ADR-003 / ADR-013）

两个框架都要自己拥有窗口（HWND）。而 ADR-005 已把全部 Windows 底层能力
（含窗口操作）划给 C++，若窗口由框架创建、毛玻璃/穿透/拖拽由 native 操作，
就会出现「一个 HWND 两个所有者」的竞态。

因此：**native 宿主 WebView2，前端退化为纯 SPA**，通过 **REST + SSE** 与 Go 通信
（推送用 SSE 而不是 WebSocket，见 ADR-016。此前这里写的是 WebSocket，是过期的说法）。
好处是前端不依赖任何桌面框架，开发期可以直接在浏览器里对着 Go 调试。

## 开发

```powershell
cd frontend
npm install
npm run dev        # Vite dev server，浏览器直接打开即可调试
npm run typecheck
npm run build      # 产物给 native/Go 加载
```

## 边界（ADR-009）

**只做呈现与输入，不持有业务状态。** 配置、日志、统计的唯一事实源在 Go。

## 显示层（ADR-011）

只有一条路径：WebView 透明置顶窗口。

⚠️ **V1 的"切换模式"是死功能**（缺陷 D20）：`overlay.py:_apply_mode` 无视配置、
无条件设成无边框置顶，所以设置页里的模式选择器在 V2 中**已移除**——悬浮窗始终是
悬浮窗。`window_mode` 配置字段仅为老配置兼容保留，不驱动任何行为
（`settings/tabs/AppearanceTab.vue` 有说明）。

交互范围**严格等于 V1 的 5 项**，不得超出（首要原则 P1）：
滚动消息、拖拽移动、边缘缩放、消息区右键菜单（Settings / Exit）、热键复制译文。

⚠️ **拖拽范围比 V1 小**（记录在案的实现差异）：V1 是**整个画布**都能拖，
V2 只有 **32px 标题带**。整块画布可拖会让滚动、选中、输入全部失效。

**明确不做**：点击消息复制、消息悬停高亮——V1 均无此功能。

## 配色

唯一来源为 V1 `overlay.py:32-34`：`#4494FC` / `#60A8FF` / `#70B8FF`。
V1 存在的三套品牌色并存与 `accent_color` 死配置问题（对照表 D1）在 V2 中修复。

## ⚠️ V2 新引入的安全面：HTML 注入

V1 用 tkinter `Text` 控件渲染消息，**天然没有 HTML 注入面**。
V2 换成 WebView 之后这个面出现了——而聊天内容与玩家名**全部来自联机服务器上的
其他玩家**，是不可信输入。

规则：

- 渲染动态数据**一律用 `textContent`**，禁止 `innerHTML` / `insertAdjacentHTML` / `outerHTML`。
- 需要富文本时，用 `document.createElement` 逐节点构造，不要拼 HTML 字符串。
- 任何来自 `/api/*` 或 `/api/events`（SSE）的字符串都按不可信处理。

这是 V2 相对 V1 的**新增风险**，不属于「功能对齐」范畴，必须在实现中守住。
