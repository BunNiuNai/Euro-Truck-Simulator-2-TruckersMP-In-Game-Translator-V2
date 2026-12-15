#!/usr/bin/env python
"""Translator V2 — 保真度对拍（Go 实现 vs V1 Python 实现）

把同一批消息同时喂给两侧，逐条比对判定结果。它是本地判定/重组的回归
对拍工具，不是真实 LLM 翻译质量、网络或端到端性能的证明：

    默认        管线级：模拟的缓存状态 + 译文
                （混合拆分 → 片段级跳过/词典 → LLM 占位 → 后处理 → 重组）
    --dict      词库级：非文字判定 / 词典命中 / 译文三个字段

用法：
    python dict_fidelity.py                       # 管线级，用真实聊天日志
    python dict_fidelity.py --dict                # 词库级
    python dict_fidelity.py --messages a.txt
    python dict_fidelity.py --limit 5000
    python dict_fidelity.py --out-dir D           # 输出到别处，不动仓库证据

退出码：0 = 所有行逐条一致且占位契约通过；1 = 有差异或占位契约失败；
        2 = 输入/Go 执行/TSV 协议错误（对拍没有完整完成）。

Go 输出是 TSV：必须逐行校验列数、连续编号、非空字段和布尔字面量；不能
只比较总行数。Python 与 Go 都使用同一份经过“制表符/换行替换为空格”的
wire 文本，防止写入时清洗、比较时未清洗造成的错位。
"""
from __future__ import annotations

import argparse
import glob
import json
import os
import subprocess
import sys
import tempfile
from collections import Counter
from datetime import datetime

for _s in (sys.stdout, sys.stderr):
    if hasattr(_s, "reconfigure"):
        try:
            _s.reconfigure(encoding="utf-8", errors="replace")
        except (ValueError, OSError):
            pass

HERE = os.path.dirname(os.path.abspath(__file__))
V2 = os.path.abspath(os.path.join(HERE, "..", ".."))
REPO = os.path.dirname(V2)
V1_DIR = os.path.join(REPO, "ets2-translator")
BACKEND = os.path.join(V2, "backend")
OUT = os.path.join(HERE, "out")

sys.path.insert(0, V1_DIR)
import chat_dictionary as cd          # noqa: E402
import monitor as mon                 # noqa: E402
from config import get_documents_path  # noqa: E402
from translator import (               # noqa: E402
    _should_skip_internal,
    fix_leftover_shorthand,
    preserve_mention_prefix,
    reassemble_mixed,
    split_mixed_text,
)

GO = os.environ.get("GO_BIN") or r"C:\Go\bin\go.exe"

# 与 Go 侧 dictcmp -pipeline / main.go 的桩完全一致的占位符
LLM_PLACEHOLDER = "〔LLM待接入〕"


class FidelityError(RuntimeError):
    """Go 执行、TSV 格式或输入输出协议错误（退出码 2）。"""


# ───────────────────────────────────────────────────────────────
# V1 侧：本地流程模拟
# ───────────────────────────────────────────────────────────────

def v1_call_api(text: str, target: str) -> tuple[str, str]:
    """模拟 V1 _call_api 的本地部分：跳过 → 词典 → LLM占位 → 后处理。

    词典拦截发生在 callAPI 层，因此混合文本的外来**片段**也会经过它
    （"你好 wtf" → "你好什么鬼"）。这是与原语级统计的关键差异。
    返回的 state=="llm" 表示真实实现会进入一次 API 请求。
    """
    if cd.is_non_translatable(text):
        return "skip_nontext", text
    if _should_skip_internal(text, target):
        return "skip_target", text
    quick = cd.short_phrase_fallback(text)
    if quick:
        return "local_dict", quick
    out = fix_leftover_shorthand(LLM_PLACEHOLDER)
    out = preserve_mention_prefix(text, out)
    return "llm", out


def v1_pipeline_detail(text: str, target: str = "zh-CN") -> tuple[str, str, int]:
    """模拟 V1 接收方向单条消息的本地流程，并返回需 API 的片段次数。

    返回 (state, translated_text, api_calls)。api_calls 是模拟 _call_api
    走到 LLM 占位的次数：纯外文最多 1 次，混合消息逐外文片段累计；被本地
    拦截的片段为 0。调用方据此统计一条消息是否真的零 API，而不是只看
    state=="mixed" 就误认为一定需要 API。

    这是对 V1 本地判定/重组路径的模拟，不执行真实 LLM、网络或缓存。
    """
    if not text or not text.strip():
        return "skip_empty", text, 0
    segments = split_mixed_text(text, target)
    if not segments:
        return "skip_empty", text, 0

    foreign = [s for s, is_target in segments if not is_target]
    if not foreign:
        return "all_target", text, 0

    target_segs = [s for s, is_target in segments if is_target]
    if not target_segs:
        state, out = v1_call_api(text, target)
        return state, out, int(state == "llm")

    translations: dict[str, str] = {}
    api_calls = 0
    for fseg in foreign:
        stripped = fseg.strip()
        if not stripped:
            translations[fseg] = fseg
        else:
            state, out = v1_call_api(stripped, target)
            translations[fseg] = out
            if state == "llm":
                api_calls += 1
    return "mixed", reassemble_mixed(segments, translations), api_calls


def v1_pipeline(text: str, target: str = "zh-CN") -> tuple[str, str]:
    """兼容入口：返回 (state, translated_text)。"""
    state, out, _ = v1_pipeline_detail(text, target)
    return state, out


def v1_dict_results(messages: list[str]) -> list[tuple[bool, bool, str]]:
    out = []
    for text in messages:
        non_trans = cd.is_non_translatable(text)
        trans = cd.short_phrase_fallback(text)
        out.append((non_trans, bool(trans), trans))
    return out


# ───────────────────────────────────────────────────────────────
# Go 侧与严格输出协议
# ───────────────────────────────────────────────────────────────

def run_go(args: list[str]) -> subprocess.CompletedProcess:
    env = dict(os.environ)
    env["GOCACHE"] = os.path.join(V2, ".gocache")
    try:
        proc = subprocess.run(
            [GO, "go", "run", "./cmd/dictcmp", *args],
            cwd=BACKEND, env=env, capture_output=True, text=True, encoding="utf-8",
        )
    except OSError as exc:
        raise FidelityError(f"无法启动 Go 工具 {GO}: {exc}") from exc
    if proc.returncode != 0:
        detail = (proc.stderr or proc.stdout or "")[-2000:]
        raise FidelityError(f"Go 侧执行失败（exit {proc.returncode}）：{detail}")
    return proc


def _check_index(raw: str, expected: int, where: str) -> None:
    if raw != str(expected):
        raise FidelityError(
            f"{where} 的编号无效：期望 {expected}，实际 {raw!r}（要求从 0 连续且不重排）"
        )


def parse_go_pipeline(stdout: str, expected_count: int) -> list[tuple[str, str]]:
    """严格解析 `dictcmp -pipeline`：每行恰好 `i\\tstate\\ttranslation`。"""
    lines = stdout.splitlines()
    if len(lines) != expected_count:
        raise FidelityError(f"管线级 Go 输出行数不符：期望 {expected_count}，实际 {len(lines)}")
    rows: list[tuple[str, str]] = []
    for expected, line in enumerate(lines):
        where = f"管线级 TSV 第 {expected + 1} 行"
        if line == "":
            raise FidelityError(f"{where} 为空行")
        parts = line.split("\t")
        if len(parts) != 3:
            raise FidelityError(f"{where} 应为 3 列，实际 {len(parts)} 列：{line[:160]!r}")
        index, state, translation = parts
        _check_index(index, expected, where)
        if not state.strip():
            raise FidelityError(f"{where} 的状态为空")
        if not translation:
            raise FidelityError(f"{where} 的译文为空")
        rows.append((state, translation))
    return rows


def parse_go_dict(stdout: str, expected_count: int) -> list[tuple[bool, bool, str]]:
    """严格解析词库级输出：每行恰好 `i\\tnontext\\thit\\ttranslation`。"""
    lines = stdout.splitlines()
    if len(lines) != expected_count:
        raise FidelityError(f"词库级 Go 输出行数不符：期望 {expected_count}，实际 {len(lines)}")
    rows: list[tuple[bool, bool, str]] = []
    for expected, line in enumerate(lines):
        where = f"词库级 TSV 第 {expected + 1} 行"
        if line == "":
            raise FidelityError(f"{where} 为空行")
        parts = line.split("\t")
        if len(parts) != 4:
            raise FidelityError(f"{where} 应为 4 列，实际 {len(parts)} 列：{line[:160]!r}")
        index, nontext_raw, hit_raw, translation = parts
        _check_index(index, expected, where)
        for label, raw in (("是否非文字", nontext_raw), ("是否命中", hit_raw)):
            if raw not in ("true", "false"):
                raise FidelityError(f"{where} 的{label}不是布尔字面量：{raw!r}")
        hit = hit_raw == "true"
        if hit and not translation:
            raise FidelityError(f"{where} 标记命中词库但译文为空")
        if not hit and translation:
            raise FidelityError(f"{where} 标记未命中词库但译文非空：{translation[:80]!r}")
        rows.append((nontext_raw == "true", hit, translation))
    return rows


def placeholder_contract_errors(
    py_rows: list[tuple[str, str]], go_rows: list[tuple[str, str]]
) -> list[str]:
    """逐行校验两侧的 LLM 占位契约，防止旧版内部标记冒充结果。

    * `state=="llm"` 的行必须带真实占位符；
    * 同一行两侧必须在“是否含占位符”上一致（允许 mixed 仅部分片段是 LLM）；
    * 非 LLM 状态若一侧意外含占位符，也会由两侧不一致/空占位规则暴露。
    """
    issues: list[str] = []
    for i, ((p_state, p_out), (g_state, g_out)) in enumerate(zip(py_rows, go_rows)):
        p_has = LLM_PLACEHOLDER in p_out
        g_has = LLM_PLACEHOLDER in g_out
        if p_state == "llm" and not p_has:
            issues.append(f"#{i} Python 的 llm 行缺少占位符 {LLM_PLACEHOLDER}: {p_out!r}")
        if g_state == "llm" and not g_has:
            issues.append(f"#{i} Go 的 llm 行缺少占位符 {LLM_PLACEHOLDER}: {g_out!r}")
        if p_has != g_has:
            issues.append(
                f"#{i} 占位契约不一致：Python hasPlaceholder={p_has}，Go hasPlaceholder={g_has}"
            )
    return issues


def go_pipeline_results(msg_path: str, expected_count: int) -> list[tuple[str, str]]:
    proc = run_go(["-pipeline", msg_path, os.path.join(V2, "resources")])
    return parse_go_pipeline(proc.stdout, expected_count)


def go_dict_results(msg_path: str, expected_count: int) -> list[tuple[bool, bool, str]]:
    proc = run_go([msg_path, os.path.join(V2, "resources")])
    return parse_go_dict(proc.stdout, expected_count)


# ───────────────────────────────────────────────────────────────
# 语料与输出
# ───────────────────────────────────────────────────────────────

def synthetic_messages() -> list[str]:
    msgs = list(cd.SLANG_TOKENS.keys())
    msgs += list(cd.PHRASE_FALLBACK.keys())
    msgs += list(cd.ETS2_TERMS.keys())
    msgs += [
        "rec ban", "report someplayer", "ban Player123", "kick SPACE_99",
        "cannot connect to server", "connection established",
        "thank youuu", "goood luck", "have fuuun", "sryyy", "srry", "srrry",
        "ty bro", "wtf are you doing at the toll gate",
        "@Player123 hello", "你好 where are you", "...", "12345", "😀😀",
        "why did you ram me near Duisburg", "  spaced  out  ", "WTF!", "ｗｔｆ",
    ]
    return [m for m in msgs if m]


def real_messages(limit: int) -> tuple[list[str], str]:
    log_dir = os.path.join(get_documents_path(), "ETS2MP", "logs")
    if not os.path.isdir(log_dir):
        return [], f"日志目录不存在: {log_dir}"
    files: list[str] = []
    for pat in ("chat_*_log.txt", "chat_*_log_*.txt", "chat_*.txt"):
        files = sorted(glob.glob(os.path.join(log_dir, pat)),
                       key=os.path.getmtime, reverse=True)
        if files:
            break
    if not files:
        return [], "日志目录中无 chat_* 文件"

    msgs: list[str] = []
    with open(files[0], "r", encoding="utf-8", errors="replace") as fh:
        for line in fh:
            cm = mon.parse_line(line)
            if cm and cm.text:
                msgs.append(cm.text)
                if len(msgs) >= limit:
                    break
    return msgs, os.path.basename(files[0])


def normalize_wire_messages(messages: list[str]) -> tuple[list[str], int]:
    """把 TSV 无法无损表示的 tab/CR/LF 换为空格，并返回被改动的条数。"""
    out = []
    changed = 0
    for m in messages:
        wire = m.replace("\t", " ").replace("\r", " ").replace("\n", " ")
        if wire != m:
            changed += 1
        out.append(wire)
    return out, changed


def write_text_atomic(path: str, content: str) -> None:
    target = os.path.abspath(path)
    directory = os.path.dirname(target) or "."
    os.makedirs(directory, exist_ok=True)
    fd, tmp = tempfile.mkstemp(prefix=".fidelity-", suffix=".tmp", dir=directory)
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(content)
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp, target)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


# ───────────────────────────────────────────────────────────────
# 主流程
# ───────────────────────────────────────────────────────────────

def main(argv=None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--messages", help="自定义消息文件（每行一条）")
    ap.add_argument("--limit", type=int, default=5000)
    ap.add_argument("--show", type=int, default=20, help="最多显示多少条差异")
    ap.add_argument("--dict", action="store_true", help="词库级对拍（默认是管线级）")
    ap.add_argument("--out-dir", default=OUT, help="证据输出目录（默认 tools/fidelity/out）")
    args = ap.parse_args(argv)
    if args.limit <= 0 or args.show < 0:
        print("[错误] --limit 必须 > 0 且 --show 必须 >= 0", file=sys.stderr)
        return 2

    mode = "词库级（非文字/命中/译文）" if args.dict else "管线级（状态+译文）"
    print()
    print("=== 保真度对拍：Go 实现 vs V1 Python 实现（本地判定/占位模拟） ===")
    print(f"  模式: {mode}")

    try:
        if args.messages:
            with open(args.messages, "r", encoding="utf-8", errors="replace", newline="") as fh:
                messages = [ln.rstrip("\r\n") for ln in fh if ln.strip()]
            src = args.messages
        else:
            messages, src = real_messages(args.limit)
            if not messages:
                messages = synthetic_messages()
                src = f"合成语料（真实日志不可用：{src}）"
        if not messages:
            raise FidelityError("消息语料为空，无法对拍")
        messages, wire_changed = normalize_wire_messages(messages)

        print(f"  语料来源: {src}")
        print(f"  消息条数: {len(messages)}")
        out_dir = os.path.abspath(args.out_dir)
        os.makedirs(out_dir, exist_ok=True)
        msg_path = os.path.join(out_dir, "fidelity-messages.txt")
        write_text_atomic(msg_path, "".join(m + "\n" for m in messages))

        if args.dict:
            py = v1_dict_results(messages)
            go = go_dict_results(msg_path, len(messages))
            api_calls: list[int] | None = None
            py_pipeline = None
        else:
            details = [v1_pipeline_detail(m) for m in messages]
            py_pipeline = [(state, out) for state, out, _ in details]
            py = py_pipeline
            api_calls = [calls for _, _, calls in details]
            go = go_pipeline_results(msg_path, len(messages))
    except FidelityError as exc:
        print(f"[错误] 对拍未完成：{exc}", file=sys.stderr)
        return 2
    except OSError as exc:
        print(f"[错误] 无法读取语料或写输出：{exc}", file=sys.stderr)
        return 2

    if len(py) != len(go):
        print(f"[错误] 结果条数不一致：Python {len(py)} vs Go {len(go)}", file=sys.stderr)
        return 2

    contract_errors = []
    if not args.dict:
        assert py_pipeline is not None
        contract_errors = placeholder_contract_errors(py_pipeline, go)

    diffs = []
    for i, (p, g) in enumerate(zip(py, go)):
        if p != g:
            diffs.append((i, messages[i], p, g))

    measured_at = datetime.now().isoformat(timespec="seconds")
    print(f"  对拍时间: {measured_at}")
    print()
    zero_api = None
    if args.dict:
        py_hit = sum(1 for p in py if p[1])
        py_skip = sum(1 for p in py if p[0])
        print(f"  Python 侧: 命中 {py_hit} / 非文字 {py_skip} / 需 LLM {len(py) - py_hit - py_skip}")
        if py:
            # 这只是**词库原语**的零调用率，不代表真实管线。
            print(f"  词库原语零调用率: {(py_hit + py_skip) / len(py):.1%}")
    else:
        assert py_pipeline is not None and api_calls is not None
        hist = Counter(state for state, _ in py_pipeline)
        print("  Python 侧状态分布:")
        for state, n in sorted(hist.items(), key=lambda kv: -kv[1]):
            print(f"    {state:<14} {n:>4}  ({n / len(py_pipeline):.1%})")
        zero_api = sum(1 for calls in api_calls if calls == 0)
        api_messages = len(api_calls) - zero_api
        print(f"  Python 模拟零 API 消息: {zero_api}/{len(api_calls)} ({zero_api / len(api_calls):.1%})")
        print(f"  需进入 LLM 占位的外文片段调用总数: {sum(api_calls)}（分布不按 mixed 一刀切）")
    print()

    if diffs:
        print(f"❌ 发现 {len(diffs)} 条差异（最多显示 {args.show} 条）：")
        print()
        print(f"  {'#':>5}  {'消息':<32} {'Python':<40} Go")
        print("  " + "-" * 96)
        for i, text, p, g in diffs[: args.show]:
            shown = text if len(text) <= 30 else text[:29] + "…"
            print(f"  {i:>5}  {shown:<32} {str(p):<40} {str(g)}")
    if contract_errors:
        print(f"❌ LLM 占位契约失败 {len(contract_errors)} 处（最多显示 {args.show} 条）：")
        for issue in contract_errors[: args.show]:
            print(f"    {issue}")

    diff_path = os.path.join(out_dir, "fidelity-diff.tsv")
    if diffs:
        lines = ["index\ttext\tpython\tgo\n"]
        for i, text, p, g in diffs:
            lines.append(
                "\t".join(
                    [str(i), text.replace("\t", " ").replace("\r", " ").replace("\n", " "), str(p), str(g)]
                ) + "\n"
            )
        write_text_atomic(diff_path, "".join(lines))
        print(f"  完整差异已写入: {diff_path}")
    else:
        # 不保留上一次运行的旧差异文件，否则会和本次“通过”的摘要互相矛盾。
        if os.path.exists(diff_path):
            os.remove(diff_path)
            print(f"  已移除旧差异文件: {diff_path}")

    ok = not diffs and not contract_errors
    summary = {
        "schemaVersion": 1,
        "tool": "Translator V2 dict_fidelity",
        "measuredAt": measured_at,
        "mode": "dict" if args.dict else "pipeline",
        "corpus": {"source": src, "count": len(messages), "wireNormalized": wire_changed},
        "pythonRows": len(py),
        "goRows": len(go),
        "differentRows": len(diffs),
        "placeholderContractErrors": len(contract_errors),
        "placeholderContractPassed": (not contract_errors) if not args.dict else None,
        "zeroApiMessages": zero_api,
        "result": "pass" if ok else "fail",
        "note": "本地判定/占位模拟；不是真实 LLM 译文质量或端到端验证",
    }
    summary_path = os.path.join(out_dir, "fidelity-summary.json")
    write_text_atomic(summary_path, json.dumps(summary, ensure_ascii=False, indent=2) + "\n")
    print(f"  本次摘要已写入: {summary_path}")
    print()

    if ok:
        if args.dict:
            print(f"✅ 词库级逐条一致：{len(messages)} 条消息的行数、编号、布尔值、译文均匹配")
        else:
            print(f"✅ 管线级逐条一致：{len(messages)} 条消息的状态、译文与占位契约均匹配")
        return 0

    print(
        f"❌ 对拍失败：译文/状态差异 {len(diffs)} 条，占位契约失败 {len(contract_errors)} 处"
    )
    return 1


if __name__ == "__main__":
    sys.exit(main())
