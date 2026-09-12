# 发布 V2 到公开仓库 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: 用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务执行本计划。步骤用复选框（`- [ ]`）跟踪。

**Goal:** 把 Translator-V2 的**代码**（无任何文档）发布到新的公开仓库 `BunNiuNai/Euro-Truck-Simulator-2-TruckersMP-In-Game-Translator-V2`。

**Architecture:** 不改本地仓库的历史。用一个**可重复运行的导出脚本**产出一棵"只含代码"的树，在那棵树里 `git init -b main` 建全新初史，推到新仓库。判据是「`git ls-files` 减去一组排除模式」——新增代码文件自动进入导出，文档目录必须显式加进排除表。

**Tech Stack:** PowerShell 7 / Windows PowerShell、git、`gh` CLI 2.92（已登录 `BunNiuNai`，token 含 `repo`）。

**前置事实（已核实）：**

- 本地 `Translator-V2` 是 git 仓库，`master` 干净；`gh` 已认证；无远端
- 目标仓库名在账号下**不冲突**（已有的是 V1 的 `…-In-Game-Translator`）
- `backend/internal/api/api.go:346` 的 `var Version = "v2.0.0-dev"` —— 版本号注入**不在本计划范围**（Release 推迟）

---

## Task 1：导出脚本（本地分支上）

**Files:**
- Create: `Translator-V2/tools/export-public.ps1`

- [ ] **Step 1: 建工作分支**

```bash
cd y:/翻译器项目/Translator-V2
git checkout -b chore/publish-public-repo
```

Expected: `Switched to a new branch 'chore/publish-public-repo'`

- [ ] **Step 2: 写导出脚本**

创建 `tools/export-public.ps1`：

```powershell
# Translator V2 —— 导出一棵"只含代码"的树，用于发布到公开仓库
#
# 为什么是脚本而不是手工挑文件：这个动作每次发布都要做一遍，手挑必然
# 漏掉或多带。判据固定为「git 跟踪的文件 − 下面那组排除模式」：
#   · 新增的**代码**文件会自动进入导出树（这是我们要的）
#   · 新增的**文档**目录必须显式加进 $Exclude（这是有意的）
# 宁可文档意外出现（一眼能看见），也不要代码意外消失（编译不过，
# 但报错原因不指向导出脚本）。
#
# 用法：
#   powershell -File tools\export-public.ps1 -OutDir ..\..\v2-public
#
[CmdletBinding()]
param(
    # 导出目标目录。会被**清空重建**——别指向任何你还要用的目录。
    [Parameter(Mandatory = $true)][string]$OutDir
)

$ErrorActionPreference = 'Stop'
$V2 = Split-Path -Parent $PSScriptRoot

# 排除模式：匹配相对路径（PowerShell 正则，不区分大小写）
$Exclude = @(
    '^docs/',                     # 全部文档
    'README\.md$',                # 任何位置的 README.md
    '^tools/baseline/',           # V1 基线测量工具与结果
    '^tools/fidelity/out/',       # 生成的测量数据
    '^native/tools/probe-logs/'   # 探测日志（15 个 0 字节文件）
)

# 必须存在的文件：缺任何一个就中止。
# 前三个 README.txt 是 //go:embed 的**占位文件**——目录为空时
# `//go:embed all:<目录>` 会让 go build 直接失败（pattern matches no files）。
# 它们是构建要件，不是文档，所以**不在**排除表里。
$MustHave = @(
    'backend/go.mod',
    'backend/internal/embedded/frontend/README.txt',
    'backend/internal/embedded/native/README.txt',
    'backend/internal/embedded/resources/README.txt',
    'resources/dictionary.json',
    'frontend/package.json',
    'frontend/index.html',
    'native/CMakeLists.txt'
)

# ── 1. 取跟踪文件清单 ──────────────────────────────────────
# core.quotepath=false：否则含中文的路径会被 git 转义成 \346\224\266 这种形式
$all = git -c core.quotepath=false -C $V2 ls-files
if ($LASTEXITCODE -ne 0) { throw 'git ls-files 失败' }

$keep = @()
$dropped = @()
foreach ($f in $all) {
    $p = $f -replace '\\', '/'
    $hit = $false
    foreach ($pat in $Exclude) {
        if ($p -match $pat) { $hit = $true; break }
    }
    if ($hit) { $dropped += $p } else { $keep += $p }
}

# ── 2. 自检：必需文件一个都不能少 ──────────────────────────
$missing = @()
foreach ($m in $MustHave) {
    if ($keep -notcontains $m) { $missing += $m }
}
if ($missing.Count -gt 0) {
    Write-Host '以下必需文件不在导出结果里：' -ForegroundColor Red
    $missing | ForEach-Object { Write-Host "  $_" -ForegroundColor Red }
    Write-Host '可能是被 $Exclude 误伤，或文件已从仓库删除。中止。' -ForegroundColor Red
    exit 1
}

# ── 3. 清空并重建目标目录 ──────────────────────────────────
if (Test-Path $OutDir) {
    Write-Host "清空已存在的目标目录：$OutDir" -ForegroundColor Yellow
    Get-ChildItem -Path $OutDir -Force | Remove-Item -Recurse -Force
} else {
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
}

# ── 4. 拷贝 ────────────────────────────────────────────────
foreach ($rel in $keep) {
    $src = Join-Path $V2 ($rel -replace '/', '\')
    $dst = Join-Path $OutDir ($rel -replace '/', '\')
    $dstDir = Split-Path -Parent $dst
    if (-not (Test-Path $dstDir)) { New-Item -ItemType Directory -Force -Path $dstDir | Out-Null }
    Copy-Item -LiteralPath $src -Destination $dst -Force
}

# ── 5. 汇总 ────────────────────────────────────────────────
Write-Host ''
Write-Host "导出完成：$($keep.Count) 个文件 → $OutDir" -ForegroundColor Green
Write-Host "排除：$($dropped.Count) 个文件" -ForegroundColor DarkGray
foreach ($pat in $Exclude) {
    $n = ($dropped | Where-Object { $_ -match $pat }).Count
    Write-Host ("  {0,-30} {1}" -f $pat, $n) -ForegroundColor DarkGray
}
```

- [ ] **Step 3: 跑两次，确认幂等**

```bash
cd y:/翻译器项目/Translator-V2
powershell -File tools/export-public.ps1 -OutDir "y:/翻译器项目/.publish-check/run1" | tail -8
powershell -File tools/export-public.ps1 -OutDir "y:/翻译器项目/.publish-check/run2" | tail -8
cd "y:/翻译器项目/.publish-check" && diff <(cd run1 && find . -type f | sort) <(cd run2 && find . -type f | sort) && echo "两次导出文件集一致 ✅"
```

Expected: 两次的文件集 `diff` 无输出。

- [ ] **Step 4: 确认排除生效**

```bash
cd "y:/翻译器项目/.publish-check/run1"
echo "--- 应为空：任何 .md ---" && find . -name '*.md' | head
echo "--- 应为空：探测日志 ---" && find . -path '*probe-logs*' | head
echo "--- 应存在：三个 embed 占位 ---" && find . -name 'README.txt'
echo "--- 文件总数 ---" && find . -type f | wc -l
```

Expected: 前两条**无输出**；第三条列出 **3 个** `README.txt`；总数约 155。

- [ ] **Step 5: 提交**

```bash
cd y:/翻译器项目/Translator-V2
git add tools/export-public.ps1 docs/specs/2026-09-12-public-repo-publish-design.md docs/plans/2026-09-12-public-repo-publish.md
git commit -m "$(cat <<'EOF'
chore: 新增导出脚本，把 V2 代码发布到公开仓库

判据是「git ls-files − 排除模式」而不是文件白名单：新增代码会自动进入
导出树，新增文档目录必须显式加进排除表——宁可文档意外出现（一眼看得见），
也不要代码意外消失（编译不过但报错不指向导出脚本）。

自检守住三个 //go:embed 占位 README.txt：它们是构建要件不是文档，
缺了 go build 直接失败。脚本每次运行都校验必需文件在位。

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
```

---

## Task 2：合并到 master

- [ ] **Step 1: 合并**

```bash
cd y:/翻译器项目/Translator-V2
git checkout master
git merge --no-ff chore/publish-public-repo -m "$(cat <<'EOF'
Merge branch 'chore/publish-public-repo'：导出脚本

发布用的导出脚本与设计/计划文档。导出树的判据是 git 跟踪文件减去
排除模式，并自检三个 //go:embed 占位文件在位。

Co-Authored-By: Claude Code <noreply@anthropic.com>
EOF
)"
git branch -d chore/publish-public-repo
git status --porcelain
```

Expected: 合并成功；`git status` 空。

---

## Task 3：导出并验证可独立编译

**这是整个计划的核心验证**——如果导出树少了任何编译必需的文件，这一步就会失败。

- [ ] **Step 1: 导出到独立目录**

```bash
cd y:/翻译器项目/Translator-V2
rm -rf "y:/翻译器项目/.publish-v2"
powershell -File tools/export-public.ps1 -OutDir "y:/翻译器项目/.publish-v2" | tail -8
```

Expected: 打印文件数（约 155）与各类排除计数。

- [ ] **Step 2: 在导出树里建全新初史**

```bash
cd "y:/翻译器项目/.publish-v2"
git init -b main
git add -A
git -c core.autocrlf=false commit -q -m "ETS2/TruckersMP 游戏内聊天翻译器 V2 —— Go + C++20 + TypeScript"
git log --oneline && echo "--- 文件数 ---" && git ls-files | wc -l
```

Expected: 一条提交；文件数与 Step 1 一致。

- [ ] **Step 3: 克隆到空目录，验证 Go 能独立编译**

```bash
rm -rf "y:/翻译器项目/.publish-verify"
git clone -q "y:/翻译器项目/.publish-v2" "y:/翻译器项目/.publish-verify"
cd "y:/翻译器项目/.publish-verify/backend"
GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go build ./... && echo "GO BUILD exit=0 ✅"
```

Expected: `GO BUILD exit=0 ✅`。**失败就停下来**——说明导出树缺文件，先修 Task 1 的排除表，不要手动往导出树里塞文件。

- [ ] **Step 4: 验证 Go 测试也能跑**

```bash
cd "y:/翻译器项目/.publish-verify/backend"
GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go test ./... -count=1 2>&1 | grep -cE "^ok "
GOCACHE=Y:/翻译器项目/Translator-V2/.gocache go test ./... -count=1 2>&1 | grep -cE "^FAIL"
```

Expected: 第二条 `0`；第一条 **13**（与合并后的 master 一致——测试文件都在导出树里）。

> ⚠️ **这里的 13 个 `ok` 含一个"假绿"**：`internal/ipc` 的跨语言用例会 spawn
> `dist/translator_native.exe`，而 `dist/` 是构建产物、不在导出树里。缺 exe 时该用例
> **Skip 而不是 FAIL**，包照样报 `ok`。所以导出树里 ipc 这一格等于没测。
> 这不是导出脚本的问题（native 是构建产物，本来就不该进源码仓库），但**别把它当成
> "跨语言链路已验证"**——真实验证在本地 `Translator-V2` 里做过了。

> 若第一条小于 13 但第二条是 0，说明某些测试文件被误排除；**报告 BLOCKED**，不要调低期望值。

- [ ] **Step 5: 验证前端能独立构建**

```bash
cd "y:/翻译器项目/.publish-verify/frontend"
npm ci 2>&1 | tail -3
npm run build 2>&1 | tail -4
```

> `npm ci` **不加 `--ignore-scripts`**：vite 依赖的 esbuild 需要它的安装脚本
> 把平台二进制接上，跳过脚本会让构建在无关的地方失败。

Expected: `✓ built in ...`（内部含 `vue-tsc --noEmit`）。若因**网络**失败，如实记录并跳过，不要伪造结果——但要明确标注"前端构建未在本环境验证"。

- [ ] **Step 6: 确认导出树里没有文档**

```bash
cd "y:/翻译器项目/.publish-verify"
echo "--- .md 文件（应为空）---" && git ls-files | grep -i '\.md$' | head
echo "--- 探测日志目录（应为空）---" && git ls-files | grep 'probe-logs' | head
echo "--- tools/baseline（应为空）---" && git ls-files | grep 'tools/baseline' | head
echo "--- 三个占位 README.txt（应为 3）---" && git ls-files | grep -c 'README\.txt$'
```

Expected: 前三**无输出**；最后一条 **3**。

---

## Task 4：密钥扫描与清单过目（**人工闸门，必须停下**）

**推送即公开，不可撤回。这一步不允许跳过。**

- [ ] **Step 1: 扫描常见密钥形态**

```bash
cd "y:/翻译器项目/.publish-v2"
echo "=== 可疑字符串 ==="
grep -rInE 'sk-[A-Za-z0-9]{16,}|gho_[A-Za-z0-9]{20,}|ghp_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|-----BEGIN [A-Z ]*PRIVATE KEY-----|xox[baprs]-' . --exclude-dir=.git || echo "（无可疑字符串）"
echo
echo "=== api_key 出现在哪些文件里（应只有 schema/类型定义，不含真值）==="
grep -rIln 'api_key' . --exclude-dir=.git
echo
echo "=== 用户数据目录是否被带进来（应为空）==="
ls -d ./Documents ./logs 2>/dev/null || echo "（无）"
```

Expected: 第一条**无可疑字符串**；第二条列出的文件都是 schema/类型/API 客户端代码；第三条无。

- [ ] **Step 2: 生成并展示清单**

```bash
cd "y:/翻译器项目/.publish-v2"
echo "=== 按目录统计 ===" && git ls-files | awk -F/ '{if (NF==1) print "(根)"; else print $1"/"$2}' | sort | uniq -c | sort -rn
echo
echo "=== 顶层文件 ===" && git ls-files | grep -v '/'
echo
echo "=== 收尾用：占位 README.txt 的内容（确认不含不该公开的信息）==="
for f in $(git ls-files | grep 'README\.txt$'); do echo "--- $f"; cat "$f"; done
```

- [ ] **Step 3: 停下来，把清单交给用户**

把上两步的**原始输出**贴给用户，并明确说明：

- 将创建**公开**仓库 `BunNiuNai/Euro-Truck-Simulator-2-TruckersMP-In-Game-Translator-V2`
- 将推送 **N** 个文件、1 笔提交
- 推上去即公开，删除也可能已被缓存或 fork
- **等用户明确说"推"再进 Task 5**

---

## Task 5：建仓库并推送

- [ ] **Step 1: 建公开仓库**

```bash
gh repo create BunNiuNai/Euro-Truck-Simulator-2-TruckersMP-In-Game-Translator-V2 \
  --public \
  --description "ETS2/TruckersMP 游戏内聊天实时翻译工具 V2 —— Go + C++20 + TypeScript 三语言重写" \
  --source "y:/翻译器项目/.publish-v2" \
  --remote origin \
  --push
```

Expected: 打印仓库 URL 与推送结果。

- [ ] **Step 2: 核实远端状态**

```bash
cd "y:/翻译器项目/.publish-v2"
git remote -v
git log --oneline -1
git ls-remote --heads origin
```

Expected: `origin` 指向新仓库；远端有 `refs/heads/main`；本地与远端 SHA 一致。

---

## Task 6：验收

- [ ] **Step 1: 仓库里搜不到任何 .md**

```bash
gh api "repos/BunNiuNai/Euro-Truck-Simulator-2-TruckersMP-In-Game-Translator-V2/git/trees/main?recursive=1" \
  --jq '.tree[].path' > /tmp/remote-files.txt
echo "=== 远端 .md 文件（应为空）===" && grep -i '\.md$' /tmp/remote-files.txt || echo "（无）"
echo "=== 远端文件总数 ===" && wc -l < /tmp/remote-files.txt
echo "=== 三个占位 README.txt（应为 3）===" && grep -c 'README\.txt$' /tmp/remote-files.txt
echo "=== 本地与远端文件集是否一致 ===" && diff <(cd "y:/翻译器项目/.publish-v2" && git ls-files | sort) <(sort /tmp/remote-files.txt) && echo "一致 ✅"
```

Expected: `.md` 无输出；文件数一致；占位文件 3 个。

- [ ] **Step 2: 确认本地仓库未受影响**

```bash
cd y:/翻译器项目/Translator-V2
git status --porcelain && echo "(空=干净)"
git log --oneline -3
```

Expected: 工作区干净；`master` 上是本轮的合并提交。

- [ ] **Step 3: 清理临时目录（保留导出树）**

```bash
rm -rf "y:/翻译器项目/.publish-check" "y:/翻译器项目/.publish-verify"
ls -d "y:/翻译器项目/.publish-v2" && echo "导出树保留：它是新仓库的本地克隆源，后续更新从这里推"
```

- [ ] **Step 4: 汇报**

向用户报告：仓库 URL、文件数、验收输出、以及**未做的事**（Release 与版本号注入仍待定，见 spec §6）。

---

## 后续（不在本计划内）

- 用户给出具体版本号 → 给 `tools/build-exe.ps1` 加 `-Version` 参数并用 `-ldflags -X` 注入 → 重打 exe
- 发 Release（tag = 版本号），附件 = 单 EXE
- 将来每次更新：重跑 `export-public.ps1` → 在导出树提交 → `git push`
