#!/usr/bin/env python
"""Translator V2 — V1 翻译管线的离线本地估算探针。

这里输出的是 **Python 本地估算**，不是 V1 真实端到端延迟，也不是 V2 Go
实现的实测结果：

* B7：按 ``split_mixed_text → 逐外文片段 _call_api 本地拦截`` 的顺序模拟。
  已经属于目标语言的片段不送 API；混合消息仅未命中的外文片段计为需 API。
  字典翻译只用于判断是否拦截，本脚本不会做 LLM 翻译或验证译文质量。
* B5'：测 V1 本地原语（词典查询、语言检测、混合拆分）以及本地路由决策的
  耗时；不包含网络、真实 Provider 竞速、队列与界面。
* B6'：只构造一个请求 payload 并 json.dumps 的本地开销。
* B8'：固定热点 key 的 LRU get / 连续 eviction put 的本地开销。

输出默认只打印到终端。只有传 ``--out PATH`` 或 ``--write`` 才原子写 JSON。
脚本只读取 V1 源码与聊天日志；当前脚本自身不会改 V1 或仓库跟踪文件。
"""
from __future__ import annotations

import argparse
import glob
import json
import os
import statistics
import sys
import tempfile
import time
from collections import Counter
from datetime import datetime

# 中文控制台在 Windows 上默认用本地代码页，统一改为 UTF-8 避免乱码
for _stream in (sys.stdout, sys.stderr):
    if hasattr(_stream, "reconfigure"):
        try:
            _stream.reconfigure(encoding="utf-8", errors="replace")
        except (ValueError, OSError):
            pass

# ── 定位 V1 源码 ──────────────────────────────────────────────
HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", "..", ".."))
V1_DIR = os.path.join(ROOT, "ets2-translator")
DEFAULT_OUT = os.path.join(HERE, "out", "pipeline-probe-latest.json")
if not os.path.isdir(V1_DIR):
    sys.exit(f"[错误] 未找到 V1 目录：{V1_DIR}")
sys.path.insert(0, V1_DIR)

import chat_dictionary as cd                      # noqa: E402
import monitor as mon                             # noqa: E402
import translator as tr                           # noqa: E402
from config import get_documents_path             # noqa: E402


# ── 合成语料：贴近 TMP 真实聊天的样例 ─────────────────────────
SYNTHETIC = [
    # 纯俚语 / 缩写（应被第 1 层命中）
    "wtf", "sry", "ty", "gg", "brb", "afk", "idk", "np", "lol", "ez",
    "k", "ok", "hi", "hello", "bye", "gn", "bro", "noob", "stfu", "tamam",
    # 短语（第 2 层）
    "thank you", "good luck", "have fun", "gute reise", "o/", "<3", ":)", "ahaha",
    # 结构化（第 3 层）
    "rec ban", "report Player123", "kick someone",
    # 系统消息（关键词回退）
    "cannot connect to server", "connection established", "automatically reconnected",
    # ETS2 词汇
    "truck", "trailer", "convoy", "no collision", "gas station", "toll gate",
    # 混合语言（目标语言片段保留；外文片段仍逐个经过本地拦截）
    "你好 where are you", "привет how are you", "sa arkadasim", "你好 wtf", "你好 unknownword",
    # 完整句子（应走 LLM）
    "why did you ram me at the toll gate just now",
    "please stop blocking the road near Duisburg",
    "anyone wants to convoy from Calais to Rotterdam",
    "that was a really nice overtake man",
    "i will report you for that reckless driving",
    "is there a ferry from Dover to Calais today",
    "my truck has 40 percent damage after that crash",
    "wait for me at the gas station please",
    # 非文字（应被跳过）
    "...", "12345", "!!!", "???", "😀😀", "-", "  ",
]


def timed(fn, items, iterations):
    """对 items 循环调用 fn，返回 (每次调用耗时 us 的统计, 调用总次数)。"""
    samples = []
    n = 0
    # 预热，避免首次导入/缓存影响
    for it in items[: min(len(items), 32)]:
        fn(it)
    for _ in range(iterations):
        for it in items:
            t0 = time.perf_counter_ns()
            fn(it)
            t1 = time.perf_counter_ns()
            samples.append((t1 - t0) / 1000.0)  # ns -> us
            n += 1
    samples.sort()
    return {
        "calls": n,
        "mean_us": round(statistics.fmean(samples), 3),
        "p50_us": round(samples[len(samples) // 2], 3),
        "p95_us": round(samples[int(len(samples) * 0.95)], 3),
        "max_us": round(samples[-1], 3),
    }, n


def load_real_corpus(limit=5000):
    """从 TruckersMP 聊天日志提取真实消息。失败返回 ([], 原因)。"""
    try:
        log_dir = os.path.join(get_documents_path(), "ETS2MP", "logs")
    except Exception as exc:                       # noqa: BLE001
        return [], f"无法确定文档目录: {exc}"
    if not os.path.isdir(log_dir):
        return [], f"日志目录不存在: {log_dir}"

    files = []
    for pat in ("chat_*_log.txt", "chat_*_log_*.txt", "chat_*.txt"):
        files = sorted(glob.glob(os.path.join(log_dir, pat)),
                       key=os.path.getmtime, reverse=True)
        if files:
            break
    if not files:
        return [], f"日志目录存在但无 chat_* 文件: {log_dir}"

    msgs = []
    try:
        with open(files[0], "r", encoding="utf-8", errors="replace") as fh:
            for line in fh:
                cm = mon.parse_line(line)
                if cm and cm.text:
                    msgs.append(cm.text)
                    if len(msgs) >= limit:
                        break
    except OSError as exc:
        return [], f"读取日志失败: {exc}"
    return msgs, f"{os.path.basename(files[0])}（{len(msgs)} 条）"


def _classify_call(text, target_lang, *, short_phrase_fallback=cd.short_phrase_fallback,
                   should_skip_internal=tr._should_skip_internal,  # noqa: SLF001
                   is_non_translatable=cd.is_non_translatable):
    """模拟 V1 Translator._call_api 进入网络前的本地拦截顺序。

    返回 (状态, 需要 API 的文本片段列表)。这只判断本地拦截，不生成 LLM 译文。
    """
    # V1 Translator._should_skip 先判非文字，再判已是目标语言。
    if is_non_translatable(text):
        return "skip_nontext", []
    if should_skip_internal(text, target_lang):
        return "skip_target", []
    # _call_api 在 _should_skip 之后才查词典（零 API）。
    if short_phrase_fallback(text):
        return "local_dict", []
    return "needs_api", [text]


def analyze_message(text, target_lang, *, split_mixed_text=tr.split_mixed_text,
                    short_phrase_fallback=cd.short_phrase_fallback,
                    should_skip_internal=tr._should_skip_internal,  # noqa: SLF001
                    is_non_translatable=cd.is_non_translatable):
    """模拟一条消息的本地路由：正确拆分 mixed，记录真正需 API 的片段。

    结果中的 state 是本地估算标签，不是 V1/V2 的缓存状态字段：
      skip_empty / all_target / mixed_local_only / mixed_needs_api /
      skip_nontext / skip_target / local_dict / needs_api
    """
    calls = {"local_dict": 0, "skip_nontext": 0, "skip_target": 0, "needs_api": 0}
    api_texts = []

    def classify_call(piece):
        state, need = _classify_call(
            piece, target_lang,
            short_phrase_fallback=short_phrase_fallback,
            should_skip_internal=should_skip_internal,
            is_non_translatable=is_non_translatable,
        )
        calls[state] += 1
        api_texts.extend(need)
        return state

    result = {"state": "", "api_segments": 0, "api_texts": [], "calls": calls}
    if not text or not text.strip():
        result["state"] = "skip_empty"
        return result
    segments = split_mixed_text(text, target_lang)
    if not segments:
        result["state"] = "skip_empty"
        return result

    foreign = [s for s, is_target in segments if not is_target]
    target_segments = [s for s, is_target in segments if is_target]
    if not foreign:
        result["state"] = "all_target"
        return result

    if not target_segments:
        # 纯外文：_call_api 拿整段做本地拦截；命中就零 API。
        result["state"] = classify_call(text)
        result["api_segments"] = len(api_texts)
        result["api_texts"] = api_texts
        return result

    # 混合：只处理非目标语言片段；空白片段不会调用 _call_api。
    for fseg in foreign:
        stripped = fseg.strip()
        if not stripped:
            continue
        classify_call(stripped)
    result["api_texts"] = api_texts
    result["api_segments"] = len(api_texts)
    result["state"] = "mixed_needs_api" if api_texts else "mixed_local_only"
    return result


def analyze_corpus(corpus, target_lang):
    """逐消息估算并聚合；返回 (B7 报告, 所有需要 API 的外文片段)。"""
    states = Counter()
    calls = Counter()
    api_messages = 0
    api_segments = 0
    api_texts = []
    for text in corpus:
        result = analyze_message(text, target_lang)
        states[result["state"]] += 1
        calls.update(result["calls"])
        if result["api_segments"]:
            api_messages += 1
            api_segments += result["api_segments"]
            api_texts.extend(result["api_texts"])
        else:
            # 纯外文 local_dict/skip_nontext/skip_target 也零 API；state 已计入。
            pass
    total = len(corpus)
    if total == 0:
        raise ValueError("语料为空，无法计算比例")
    report = {
        "kind": "python-local-estimate",
        "note": "按 V1 本地拦截顺序模拟；仅说明需进入 API 的片段，未调用真实 LLM，不代表 V2 Go 实测",
        "total_messages": total,
        "zero_api_messages": total - api_messages,
        "zero_api_rate": round((total - api_messages) / total, 4),
        "api_required_messages": api_messages,
        "api_required_rate": round(api_messages / total, 4),
        "api_required_segments": api_segments,
        "message_states": dict(sorted(states.items())),
        "local_calls": dict(sorted(calls.items())),
    }
    return report, api_texts


def write_report_atomic(path, report):
    """在同目录写临时文件、fsync 后 os.replace；失败不留半截报告。"""
    target = os.path.abspath(path)
    directory = os.path.dirname(target) or "."
    os.makedirs(directory, exist_ok=True)
    payload = json.dumps(report, ensure_ascii=False, indent=2) + "\n"
    fd, tmp = tempfile.mkstemp(prefix=".pipeline-probe-", suffix=".tmp", dir=directory)
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
            fh.write(payload)
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp, target)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise
    return target


def positive_int(value):
    try:
        number = int(value)
    except ValueError as exc:
        raise argparse.ArgumentTypeError("必须是正整数") from exc
    if number <= 0:
        raise argparse.ArgumentTypeError("必须是正整数")
    return number


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--corpus", help="自定义语料文件，每行一条消息")
    ap.add_argument("--iterations", type=positive_int, default=3000, help="微基准每轮迭代次数（默认 3000）")
    ap.add_argument("--write", action="store_true", help=f"原子写入默认报告 {DEFAULT_OUT}")
    ap.add_argument("--out", help="原子写入指定 JSON 路径（隐含写入；不传则不写文件）")
    ap.add_argument("--target-lang", default="zh-CN")
    args = ap.parse_args(argv)

    print()
    print("=== Translator V2 · V1 本地管线估算（非端到端，不调用 LLM） ===")
    print(f"  V1 目录 : {V1_DIR}")
    print(f"  Python  : {sys.version.split()[0]}")
    print()

    # ── 语料 ──
    if args.corpus:
        with open(args.corpus, "r", encoding="utf-8", errors="replace") as fh:
            corpus = [ln.strip() for ln in fh if ln.strip()]
        corpus_src = f"文件 {args.corpus}"
        if not corpus:
            print("[错误] 自定义语料为空，无法估算。", file=sys.stderr)
            return 2
    else:
        corpus, corpus_src = load_real_corpus()
        if not corpus:
            corpus = SYNTHETIC
            corpus_src = f"合成语料（真实日志不可用：{corpus_src}）"

    print(f"[语料] {corpus_src}")
    print(f"       共 {len(corpus)} 条")
    print()

    # ── B7：正确的混合拆分后本地估算 ──
    b7, api_texts = analyze_corpus(corpus, args.target_lang)
    total = b7["total_messages"]
    print("[B7] 本地路由估算（Python 模拟，不是 V2 实测）")
    print(f"       零 API 消息           : {b7['zero_api_messages']:>6}  ({b7['zero_api_rate']:6.1%})")
    print(f"       至少一段需 API 的消息 : {b7['api_required_messages']:>6}  ({b7['api_required_rate']:6.1%})")
    print(f"       真正需 API 的外文片段 : {b7['api_required_segments']:>6}")
    print(f"       消息路径分布          : {b7['message_states']}")
    print(f"       外文片段本地分流      : {b7['local_calls']}")
    print("       注：混合消息只有未命中本地拦截的外文片段进入 API；全本地 mixed 也计零 API。")
    print()

    # ── 本地路径延迟 ──
    dict_items = [t for t in corpus if cd.short_phrase_fallback(t)] or SYNTHETIC[:20]
    # 用实际需要 API 的片段做语言检测/拆分成本代表；若不存在则退回整条语料。
    api_items = api_texts[:32] or [t for t in corpus if t.strip()] or ["hello"]

    print(f"[B5'] 本地处理耗时估算（不含网络/Provider 竞速/界面，迭代 {args.iterations} 轮）")

    m_dict, _ = timed(cd.short_phrase_fallback, dict_items, args.iterations)
    print(f"       词典查询      均值 {m_dict['mean_us']:>8.1f} us | p95 {m_dict['p95_us']:>8.1f} us")

    m_lang, _ = timed(tr.detect_language, api_items, args.iterations)
    print(f"       语言检测      均值 {m_lang['mean_us']:>8.1f} us | p95 {m_lang['p95_us']:>8.1f} us")

    m_split, _ = timed(lambda t: tr.split_mixed_text(t, args.target_lang), corpus, args.iterations)
    print(f"       混合语言拆分  均值 {m_split['mean_us']:>8.1f} us | p95 {m_split['p95_us']:>8.1f} us")

    m_prompt, _ = timed(lambda t: tr._receive_system_prompt(args.target_lang), api_items[:1], args.iterations)
    print(f"       prompt 构造   均值 {m_prompt['mean_us']:>8.1f} us | p95 {m_prompt['p95_us']:>8.1f} us")

    def local_routing(text):
        analyze_message(text, args.target_lang)

    m_full, n_full = timed(local_routing, corpus, max(1, args.iterations // 4))
    print(f"       本地路由模拟  均值 {m_full['mean_us']:>8.1f} us | p95 {m_full['p95_us']:>8.1f} us（{n_full} 次）")
    print("       （只到本地拦截/拆分决策为止；不含真实翻译，不是端到端延迟）")
    print()

    # ── B8' LRU 缓存 ──
    print("[B8'] LRU 缓存延迟")
    lru = tr.LRUCache(1000)
    for i in range(1000):
        lru.put(f"key{i}", f"val{i}")

    def cache_get(_):
        lru.get("key500")

    m_get, _ = timed(cache_get, [0], args.iterations * 10)
    print(f"       缓存命中读取  均值 {m_get['mean_us']:>8.1f} us | p95 {m_get['p95_us']:>8.1f} us")

    counter = {"i": 0}

    def cache_put(_):
        counter["i"] += 1
        lru.put(f"k{counter['i']}", "v")

    m_put, _ = timed(cache_put, [0], args.iterations * 10)
    print(f"       缓存写入      均值 {m_put['mean_us']:>8.1f} us | p95 {m_put['p95_us']:>8.1f} us")
    print()

    # ── B6' 请求前本地开销 ──
    print("[B6'] 发起 LLM 请求前的本地开销")
    sample_text = api_texts[0] if api_texts else "hello"

    def build_payload(_):
        payload = {
            "model": "deepseek-chat",
            "messages": [
                {"role": "system", "content": tr._receive_system_prompt(args.target_lang)},
                {"role": "user", "content": sample_text},
            ],
            "temperature": 0,
            "max_tokens": tr._max_output_tokens(sample_text),
        }
        json.dumps(payload, ensure_ascii=False)

    m_payload, _ = timed(build_payload, [0], args.iterations * 2)
    print(f"       payload 构造  均值 {m_payload['mean_us']:>8.1f} us | p95 {m_payload['p95_us']:>8.1f} us")
    print()

    # ── 有明确假设的占比换算，不是对网络/引擎实现的结论 ──
    print("=== 假设换算（仅本地路由估算 vs 假设网络时间；不是端到端实测） ===")
    local_us = m_full["mean_us"]
    for api_ms in (200, 500, 2000):
        api_us = api_ms * 1000
        ratio = local_us / (api_us + local_us)
        print(f"  若 LLM 往返 {api_ms:>5} ms → 本地路由估算占比 {ratio * 100:8.4f}%"
              f"  （本地 {local_us:.1f} us / 假设合计 {api_us + local_us:.0f} us）")
    print()
    print("  注意：上表用假设的固定往返替换真实网络；未测 Provider 重试/竞速、")
    print("        排队、后处理与界面，也不能据此断言语言实现“无影响”。")
    print()

    # ── 报告 ──
    report = {
        "schemaVersion": 2,
        "tool": "Translator V2 pipeline probe (V1 local estimate)",
        "method": "python-local-estimate",
        "measuredAt": datetime.now().isoformat(timespec="seconds"),
        "v1Dir": V1_DIR,
        "python": sys.version.split()[0],
        "corpus": {"source": corpus_src, "size": total},
        "caveats": [
            "B7 与 B5 full-local 是 Python 端本地拦截/路由模拟，不是 V1/V2 端到端实测。",
            "没有调用 LLM/网络/真实 Provider，也没有验证译文正确性或缓存状态。",
            "comparison 使用假设的固定 LLM 往返时间，不能推断语言实现或用户感知延迟。",
        ],
        "B7_local_estimate": b7,
        "B5_local_latency_us": {
            "dict_lookup_hit_samples": m_dict,
            "detect_language": m_lang,
            "split_mixed": m_split,
            "prompt_build": m_prompt,
            "local_routing_simulation": m_full,
        },
        "B8_lru_us": {"get_hot": m_get, "put_with_eviction": m_put},
        "B6_pre_request_us": m_payload,
        "comparison": [
            {"assumed_api_ms": ms, "local_share_pct": round(local_us / (ms * 1000 + local_us) * 100, 6)}
            for ms in (200, 500, 2000)
        ],
    }

    out = None
    if args.out:
        out = args.out
    elif args.write:
        out = DEFAULT_OUT
    if out:
        target = write_report_atomic(out, report)
        print(f"JSON 报告已原子写入: {target}")
    else:
        print("JSON 未写盘（使用 --out PATH 或 --write 才会写报告）")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
