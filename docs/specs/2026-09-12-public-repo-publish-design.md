# 把 V2 发布到新的公开仓库 — 设计（spec）

| 项 | 内容 |
|---|---|
| 日期 | 2026-09-12 |
| 状态 | 设计已确认（Release 推迟） |
| 目标仓库 | `BunNiuNai/Euro-Truck-Simulator-2-TruckersMP-In-Game-Translator-V2`（公开） |
| 本机源 | `y:\翻译器项目\Translator-V2`（master，已含接手轮全部改动） |

---

## 0. 目标

把 V2 的**代码**发布到一个新的公开仓库；**文档一律不上传**。打包好的单 EXE 作为 Release 附件（**本轮暂不发，推迟**）。

**明确不做的**：不传 `docs/`、不传任何 `README.md`、不传 V1（`ets2-translator/`）。
V1 已有自己的公开仓库（`…-In-Game-Translator`，2026-08-15 建），本地那份留作历史参考。

---

## 1. 怎么排除文档（核心决策）

| 做法 | 结论 |
|---|---|
| `.gitignore` 排除 | ❌ **无效**——已跟踪的文件不会被忽略，照样推上去 |
| 在本地仓库删掉文档再推 | ❌ 破坏刚建好的历史，且本地仍需保留文档 |
| **导出目录 + 全新初史** | ✅ 采用 |

**做法**：把代码文件复制到一棵干净的导出树 → `git init` → 单笔提交 → 推到新仓库。
**本地 `Translator-V2` 仓库完全不动。**

**代价与对策**：GitHub 上没有开发历史（本地有）；本地与新仓库会分叉。
→ 导出动作写成**可重复运行的脚本** `tools/export-public.ps1`。将来每次发布重跑一次，不靠手抄——否则第二次就要靠记忆挑文件。

---

## 2. 文件清单规则

**包含**（能编译/构建/运行所需的一切）：

- Go：`backend/**/*.go`、`go.mod`、**3 个 embed 占位 `README.txt`**
- C++：`native/src/**`、`native/include/**`、`native/tests/**`、`native/CMakeLists.txt`、`native/tools/leak-probe.ps1`
- 前端：`frontend/src/**`、`index.html`、`package.json`、`package-lock.json`、`tsconfig.json`、`vite.config.ts`、`public/xintubiao.png`
- 资源：`resources/*.json`（运行期必需：缺 `dictionary.json` 会直接以「加载词库失败」退出）
- 脚本：`tools/*.ps1`、`tools/*.py`（构建与验证工具）
- `.gitignore`

**排除**：`docs/**`、全部 `README.md`、`tools/baseline/**`、`tools/fidelity/out/**`（生成的测量数据）、`native/tools/probe-logs/**`（15 个 0 字节探测日志）

### ⚠️ 三个 `README.txt` 必须保留

`backend/internal/embedded/{frontend,native,resources}/README.txt` 是 **`//go:embed all:<目录>` 的占位文件**：目录为空时 `go build` **直接失败**（`pattern matches no files`）。它们自己的内容就写着"不要删掉它"。

所以「不上传文字说明文件」**不能照字面执行**——这三个 `.txt` 是构建要件，不是文档。它们不影响对外观感（内容是一句技术说明）。

---

## 3. exe 与版本号

- EXE 已打包：`dist/ets2-translator.exe`，10.1 MB（本轮重打，已在空目录冒烟验证：`/api/health` 正常、JS 资源 200 且字节数与 `frontend/dist` 一致）
- **推迟**：本轮不发 Release。
- **待定**：exe 内报的版本号是 `v2.0.0-dev`（`backend/internal/api/api.go:346` 硬编码，打包脚本的 `-ldflags` 未注入版本）。用户已决定"另外指定版本号"，**具体值待用户给出**——做 Release 时再处理，届时给 `tools/build-exe.ps1` 加 `-Version` 参数并在 `-ldflags` 里 `-X` 注入。

---

## 4. 不可逆性与防护

仓库为**公开**：推上去即公开，删库也可能已被缓存或 fork。

因此，**推送前必须**：

1. 扫描一遍常见密钥形态（`sk-`、`gho_`、`ghp_`、`AKIA`、私钥头等），确认导出树干净。**不假设**「密钥在 DPAPI 加密的配置文件里」——要验。
2. 把**完整文件清单**摆给用户过目，明确说"要推了"，**用户点头才 push**。

---

## 5. 验收标准

1. 导出树**克隆到空目录**后可独立构建：`go build ./...` 通过
2. 前端 `npm ci && npm run build` 通过
3. 新仓库里**搜不到任何 `.md`**（GitHub 页面直接搜）
4. 导出脚本可**重复运行**：第二次运行得到同样的文件集（幂等）
5. 本地 `Translator-V2` 仓库的 `git status` 保持干净（除了本轮新增的脚本与本文档）

---

## 6. 待办（本轮之后）

- 用户给出具体版本号 → 给打包脚本加 `-Version` 参数 → 重打 exe
- 发 Release（tag = 该版本号），附件 = 单 EXE
- `tools/export-public.ps1` 纳入版本控制，供后续每次发布复用
