#!/usr/bin/env python
"""Translator V2 — 从 V1 数据生成 resources/*.json

把 V1 里「硬编码在 Python 模块中」的数据抽成 V2 的 JSON 资源文件（ADR-006）：

    Translator-V2/resources/dictionary.json   ← chat_dictionary.py
    Translator-V2/resources/providers.json    ← provider_presets.py
    Translator-V2/resources/config.json       ← config.py:AppConfig（去掉 V1 兼容字段）

这一步同时验证 ADR-006 的 schema 是否可落地。

用法：
    python gen_resources.py            # 生成/覆盖
    python gen_resources.py --check    # 只校验，不写盘（CI 用）

只读取 V1 源码，不修改 V1 任何文件。
"""
from __future__ import annotations

import argparse
import copy
import json
import os
import re
import sys
from datetime import date

for _s in (sys.stdout, sys.stderr):
    if hasattr(_s, "reconfigure"):
        try:
            _s.reconfigure(encoding="utf-8", errors="replace")
        except (ValueError, OSError):
            pass

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
V1_DIR = os.path.join(ROOT, "ets2-translator")
OUT_DIR = os.path.join(ROOT, "Translator-V2", "resources")

if not os.path.isdir(V1_DIR):
    sys.exit(f"[错误] 未找到 V1 目录：{V1_DIR}")
sys.path.insert(0, V1_DIR)

import chat_dictionary as cd          # noqa: E402
import provider_presets as pp         # noqa: E402
import win32_constants as wk          # noqa: E402
from config import AppConfig          # noqa: E402

TODAY = date.today().isoformat()

# V2 不迁移的 V1 兼容字段（ADR-008：不写兼容层）
DROPPED_CONFIG_FIELDS = {"api_endpoint", "api_key", "api_model", "version"}


def build_dictionary() -> dict:
    """chat_dictionary.py → dictionary.json（五层术语 + ETS2 词汇）"""
    slang = {
        token: {"text": text, "pauseAfter": bool(pause)}
        for token, (text, pause) in cd.SLANG_TOKENS.items()
    }
    system_msgs = [
        {"patterns": list(patterns), "text": text}
        for patterns, text in cd.SYSTEM_MESSAGE_FALLBACK.items()
    ]
    return {
        "schemaVersion": 1,
        "meta": {
            "generatedFrom": "ets2-translator/chat_dictionary.py",
            "generatedAt": TODAY,
            "note": "五层术语处理：slang(第1层) / phrases(第2层) / structuredActions(第3层) "
                    "/ promptMapping(第4层) / ets2Terms(第5层保留层)",
        },
        "slang": slang,
        "phrases": dict(cd.PHRASE_FALLBACK),
        "structuredActions": dict(cd.STRUCTURED_ACTIONS),
        "systemMessages": system_msgs,
        "ets2Terms": dict(cd.ETS2_TERMS),
        "promptMapping": cd.PROMPT_MAPPING,
    }


def build_providers() -> dict:
    """provider_presets.py → providers.json（20 组预设 + 图标 + 分类）"""
    presets = []
    for p in pp.PRESETS:
        presets.append({
            "id": p.id,
            "name": p.name,
            "websiteUrl": p.website_url,
            "apiKeyUrl": p.api_key_url,
            "endpoint": p.endpoint,          # base URL，不含 /chat/completions
            "apiFormat": p.api_format,       # "openai" | "anthropic"
            "defaultModel": p.default_model,
            "modelsUrl": p.models_url,
            "icon": p.icon,
            "iconColor": p.icon_color,
            "category": p.category,
            "templateHeaders": dict(p.template_headers),
            "templateBody": dict(p.template_body),
            "description": p.description,
            "recommended": bool(p.recommended),
        })
    return {
        "schemaVersion": 1,
        "meta": {
            "generatedFrom": "ets2-translator/provider_presets.py",
            "generatedAt": TODAY,
            "endpointNote": "endpoint 为 base URL；完整地址由 buildEndpoint() 拼接："
                            "anthropic → {base}/v1/messages，其余 → {base}/v1/chat/completions",
        },
        "categories": [{"id": cid, "label": label} for cid, label in pp.CATEGORIES],
        "icons": dict(pp.PROVIDER_ICONS),
        "presets": presets,
    }


def build_config() -> dict:
    """config.py:AppConfig → config.json（V2 默认配置模板）"""
    from dataclasses import asdict
    raw = asdict(AppConfig())
    fields = {k: v for k, v in raw.items() if k not in DROPPED_CONFIG_FIELDS}

    # ── V2 新增字段（V1 没有，不属于 P1 迁移范围）────────────────
    # 设置窗口的位置由 V2 持久化；V1 的 AppConfig 只有 settings_win_w/h。
    # 默认 -1 表示首次打开由 native 居中，不沿用 V1 的绝对屏幕坐标。
    fields.setdefault("settings_win_x", -1)
    fields.setdefault("settings_win_y", -1)
    # 主题在 V1 里不存在：V1 的悬浮窗写死深色，设置页另有一套 VS Code 配色
    # （缺陷 D1）。V2 引入统一的主题切换，取值与 Win11 的「个性化 → 颜色 →
    # 选择模式」一致，因此还需要 native 侧配合切换沉浸式深色模式。
    fields["theme"] = "dark"

    return {
        "configVersion": 1,
        "meta": {
            "generatedFrom": "ets2-translator/config.py:AppConfig",
            "generatedAt": TODAY,
            "note": "V2 全新配置目录，不读 V1 配置（ADR-008）。"
                    "已移除 V1 兼容字段：api_endpoint / api_key / api_model。"
                    "theme 为 V2 新增字段（V1 无此配置）。",
        },
        "defaults": fields,
    }


def build_keymap() -> dict:
    """win32_constants.py → keymap.json（键名映射表外置，缺陷 D7）

    V1 里这张表存在两份、热键解析器有 4 处实现（1 处死代码），行为还不一致。
    V2 统一为「单一 JSON 表 + 单一 Go 解析器」，C++ 侧也用同一份表，
    从根上消除漂移。

    注意：KEY_NAME_MAP ⊆ SPECIAL_VK 且取值相同，因此合并为一个 keys 表。
    """
    return {
        "schemaVersion": 1,
        "meta": {
            "generatedFrom": "ets2-translator/win32_constants.py",
            "generatedAt": TODAY,
            "note": "键名映射表外置（缺陷 D7）。合并 KEY_NAME_MAP 与 SPECIAL_VK；"
                    "modFlags 采 Win32 的 MOD_* 取值，其中 win 是 V2 新增"
                    "（V1 的 _MOD_VK_MAP 定义了 win 但热键解析器不接受它）。",
        },
        "modifiers": dict(wk._MOD_VK_MAP),
        "keys": dict(wk.SPECIAL_VK),
        # modFlags 必须覆盖 V1 解析器接受的全部**别名**：
        # V1 的 ("shift","shft") / ("ctrl","control") / ("alt",) 在三个解析器里一致；
        # win/windows 仅出现在 _MOD_VK_MAP 中（V1 没有解析器用它，V2 启用，见 D7）。
        # 漏掉别名会导致 "ctrl+c" 这类配置静默失效——已由单元测试覆盖。
        "modFlags": {
            "shift": wk.MOD_SHIFT, "shft": wk.MOD_SHIFT,
            "ctrl": wk.MOD_CONTROL, "control": wk.MOD_CONTROL,
            "alt": wk.MOD_ALT,
            "win": 0x0008, "windows": 0x0008,
        },
    }


CONFIG_DEFAULTS_KEYS = {
    "target_language", "send_target_language", "window_opacity", "font_size",
    "max_messages", "player_name", "window_mode", "click_through",
    "win_x", "win_y", "win_w", "win_h",
    "settings_win_x", "settings_win_y", "settings_win_w", "settings_win_h",
    "chat_hotkey", "copy_hotkey", "paste_hotkey", "enter_hotkey", "send_hotkey",
    "debug_log", "show_language_label", "show_original_text", "accent_color",
    "ad_messages", "ad_countdown", "llm_providers", "theme",
}
CONFIG_BOOL_KEYS = {"click_through", "debug_log", "show_language_label", "show_original_text"}
CONFIG_INT_KEYS = {
    "font_size", "max_messages", "win_x", "win_y", "win_w", "win_h",
    "settings_win_x", "settings_win_y", "settings_win_w", "settings_win_h",
}
CONFIG_STR_KEYS = {
    "target_language", "send_target_language", "player_name", "window_mode",
    "chat_hotkey", "copy_hotkey", "paste_hotkey", "enter_hotkey", "send_hotkey",
    "accent_color", "ad_countdown", "theme",
}
HEX_COLOR = re.compile(r"^#[0-9a-fA-F]{6}$")


def _is_int(value) -> bool:
    return isinstance(value, int) and not isinstance(value, bool)


def _nonempty_str(value) -> bool:
    return isinstance(value, str) and bool(value.strip())


def _keys_problem(out, label, obj, expected):
    if not isinstance(obj, dict):
        out.append(f"{label} 必须是对象")
        return False
    missing = sorted(set(expected) - set(obj))
    extra = sorted(set(obj) - set(expected))
    if missing or extra:
        if missing:
            out.append(f"{label} 缺少字段: {', '.join(missing)}")
        if extra:
            out.append(f"{label} 多出字段: {', '.join(extra)}")
        return False
    return True


def _validate_meta(problems, name, data, expected_keys):
    meta = data.get("meta")
    if not _keys_problem(problems, f"{name}: meta", meta, expected_keys):
        return
    for key in expected_keys:
        if not _nonempty_str(meta.get(key)):
            problems.append(f"{name}: meta.{key} 必须是非空字符串")


def _validate_string_map(problems, name, label, value, *, allow_empty_value=False):
    if not isinstance(value, dict) or not value:
        problems.append(f"{name}: {label} 必须是非空对象")
        return
    for key, text in value.items():
        if not _nonempty_str(key):
            problems.append(f"{name}: {label} 的键必须是非空字符串")
        if not isinstance(text, str) or (not allow_empty_value and not text.strip()):
            problems.append(f"{name}: {label}[{key!r}] 必须是字符串")


def validate_document(name: str, data) -> list[str]:
    """离线 schema 校验：覆盖四个资源的顶层、字段类型、标识与基本取值域。

    只验证结构与基本类型，不联网、不调用 Provider、不判断模型是否仍然可用。
    """
    problems = []
    if not isinstance(data, dict):
        return [f"{name}: 顶层必须是对象"]

    if name == "dictionary.json":
        expected = {"schemaVersion", "meta", "slang", "phrases", "structuredActions",
                    "systemMessages", "ets2Terms", "promptMapping"}
        _keys_problem(problems, name, data, expected)
        if not _is_int(data.get("schemaVersion")) or data.get("schemaVersion") != 1:
            problems.append(f"{name}: schemaVersion 必须是整数 1")
        _validate_meta(problems, name, data, {"generatedFrom", "generatedAt", "note"})

        slang = data.get("slang")
        if not isinstance(slang, dict) or not slang:
            problems.append(f"{name}: slang 必须是非空对象")
        else:
            for token, entry in slang.items():
                if not _nonempty_str(token):
                    problems.append(f"{name}: slang 的 token 必须是非空字符串")
                if not _keys_problem(problems, f"{name}: slang[{token!r}]", entry, {"text", "pauseAfter"}):
                    continue
                if not _nonempty_str(entry.get("text")):
                    problems.append(f"{name}: slang[{token!r}].text 必须是非空字符串")
                if not isinstance(entry.get("pauseAfter"), bool):
                    problems.append(f"{name}: slang[{token!r}].pauseAfter 必须是布尔值")
        for layer in ("phrases", "structuredActions", "ets2Terms"):
            _validate_string_map(problems, name, layer, data.get(layer))
        if not _nonempty_str(data.get("promptMapping")):
            problems.append(f"{name}: promptMapping 必须是非空字符串（不是对象）")

        messages = data.get("systemMessages")
        if not isinstance(messages, list) or not messages:
            problems.append(f"{name}: systemMessages 必须是非空数组")
        else:
            for i, entry in enumerate(messages):
                if not _keys_problem(problems, f"{name}: systemMessages[{i}]", entry, {"patterns", "text"}):
                    continue
                patterns = entry.get("patterns")
                if (not isinstance(patterns, list) or not patterns
                        or any(not _nonempty_str(p) for p in patterns)):
                    problems.append(f"{name}: systemMessages[{i}].patterns 必须是非空字符串数组")
                if not _nonempty_str(entry.get("text")):
                    problems.append(f"{name}: systemMessages[{i}].text 必须是非空字符串")
        return problems

    if name == "providers.json":
        expected = {"schemaVersion", "meta", "categories", "icons", "presets"}
        _keys_problem(problems, name, data, expected)
        if not _is_int(data.get("schemaVersion")) or data.get("schemaVersion") != 1:
            problems.append(f"{name}: schemaVersion 必须是整数 1")
        _validate_meta(problems, name, data, {"generatedFrom", "generatedAt", "endpointNote"})
        category_ids = set()
        categories = data.get("categories")
        if not isinstance(categories, list) or not categories:
            problems.append(f"{name}: categories 必须是非空数组")
        else:
            for i, category in enumerate(categories):
                if not _keys_problem(problems, f"{name}: categories[{i}]", category, {"id", "label"}):
                    continue
                cid = category.get("id")
                if not _nonempty_str(cid):
                    problems.append(f"{name}: categories[{i}].id 必须是非空字符串")
                elif cid in category_ids:
                    problems.append(f"{name}: categories id 重复: {cid}")
                else:
                    category_ids.add(cid)
                if not _nonempty_str(category.get("label")):
                    problems.append(f"{name}: categories[{i}].label 必须是非空字符串")
        icons = data.get("icons")
        _validate_string_map(problems, name, "icons", icons)
        icon_ids = set(icons) if isinstance(icons, dict) else set()

        presets = data.get("presets")
        preset_ids = set()
        preset_keys = {
            "id", "name", "websiteUrl", "apiKeyUrl", "endpoint", "apiFormat",
            "defaultModel", "modelsUrl", "icon", "iconColor", "category",
            "templateHeaders", "templateBody", "description", "recommended",
        }
        if not isinstance(presets, list) or not presets:
            problems.append(f"{name}: presets 必须是非空数组")
        else:
            for i, preset in enumerate(presets):
                label = f"{name}: presets[{i}]"
                if not _keys_problem(problems, label, preset, preset_keys):
                    continue
                pid = preset.get("id")
                if not _nonempty_str(pid):
                    problems.append(f"{label}.id 必须是非空字符串")
                elif pid in preset_ids:
                    problems.append(f"{name}: preset id 重复: {pid}")
                else:
                    preset_ids.add(pid)
                for key in ("name", "websiteUrl", "endpoint", "apiFormat",
                            "icon", "iconColor", "category", "description"):
                    if not _nonempty_str(preset.get(key)):
                        problems.append(f"{label}.{key} 必须是非空字符串")
                for key in ("apiKeyUrl", "defaultModel", "modelsUrl"):
                    if not isinstance(preset.get(key), str):
                        problems.append(f"{label}.{key} 必须是字符串（可为空）")
                if preset.get("apiFormat") not in {"openai", "anthropic"}:
                    problems.append(f"{label}.apiFormat 必须是 openai 或 anthropic")
                if not isinstance(preset.get("recommended"), bool):
                    problems.append(f"{label}.recommended 必须是布尔值")
                if not isinstance(preset.get("templateHeaders"), dict) or any(
                        not isinstance(k, str) or not isinstance(v, str)
                        for k, v in preset.get("templateHeaders", {}).items()):
                    problems.append(f"{label}.templateHeaders 必须是字符串到字符串的对象")
                if not isinstance(preset.get("templateBody"), dict):
                    problems.append(f"{label}.templateBody 必须是对象")
                if isinstance(preset.get("iconColor"), str) and not HEX_COLOR.fullmatch(preset["iconColor"]):
                    problems.append(f"{label}.iconColor 必须是 #RRGGBB")
                if isinstance(pid, str) and preset.get("category") not in category_ids:
                    problems.append(f"{label}.category 未在 categories 中定义: {preset.get('category')!r}")
                if isinstance(pid, str) and preset.get("icon") not in icon_ids:
                    problems.append(f"{label}.icon 未在 icons 中定义: {preset.get('icon')!r}")
        return problems

    if name == "config.json":
        expected = {"configVersion", "meta", "defaults"}
        _keys_problem(problems, name, data, expected)
        if not _is_int(data.get("configVersion")) or data.get("configVersion") != 1:
            problems.append(f"{name}: configVersion 必须是整数 1")
        _validate_meta(problems, name, data, {"generatedFrom", "generatedAt", "note"})
        defaults = data.get("defaults")
        if not isinstance(defaults, dict):
            problems.append(f"{name}: defaults 必须是对象")
            return problems
        missing = sorted(CONFIG_DEFAULTS_KEYS - set(defaults))
        extra = sorted(set(defaults) - CONFIG_DEFAULTS_KEYS)
        if missing:
            problems.append(f"{name}: defaults 缺少字段: {', '.join(missing)}")
        if extra:
            problems.append(f"{name}: defaults 多出字段: {', '.join(extra)}")
        for key in CONFIG_BOOL_KEYS & set(defaults):
            if not isinstance(defaults[key], bool):
                problems.append(f"{name}: defaults.{key} 必须是布尔值")
        for key in CONFIG_INT_KEYS & set(defaults):
            if not _is_int(defaults[key]):
                problems.append(f"{name}: defaults.{key} 必须是整数")
        for key in CONFIG_STR_KEYS & set(defaults):
            if not isinstance(defaults[key], str):
                problems.append(f"{name}: defaults.{key} 必须是字符串")
        for key in (CONFIG_STR_KEYS - {"player_name", "ad_countdown"}) & set(defaults):
            if isinstance(defaults[key], str) and not defaults[key].strip():
                problems.append(f"{name}: defaults.{key} 不能为空字符串")
        if "window_opacity" in defaults:
            opacity = defaults["window_opacity"]
            if isinstance(opacity, bool) or not isinstance(opacity, (int, float)) or not 0 <= opacity <= 1:
                problems.append(f"{name}: defaults.window_opacity 必须是 0..1 的数字")
        if isinstance(defaults.get("font_size"), int) and defaults["font_size"] <= 0:
            problems.append(f"{name}: defaults.font_size 必须为正整数")
        if isinstance(defaults.get("max_messages"), int) and defaults["max_messages"] <= 0:
            problems.append(f"{name}: defaults.max_messages 必须为正整数")
        for key in ("win_w", "win_h", "settings_win_w", "settings_win_h"):
            if isinstance(defaults.get(key), int) and defaults[key] <= 0:
                problems.append(f"{name}: defaults.{key} 必须为正整数")
        if isinstance(defaults.get("theme"), str) and defaults["theme"] not in {"dark", "light"}:
            problems.append(f"{name}: defaults.theme 必须是 dark 或 light")
        if isinstance(defaults.get("accent_color"), str) and not HEX_COLOR.fullmatch(defaults["accent_color"]):
            problems.append(f"{name}: defaults.accent_color 必须是 #RRGGBB")
        ads = defaults.get("ad_messages")
        if not isinstance(ads, list) or any(not isinstance(x, str) for x in ads):
            problems.append(f"{name}: defaults.ad_messages 必须是字符串数组")
        if "llm_providers" in defaults and not isinstance(defaults["llm_providers"], list):
            problems.append(f"{name}: defaults.llm_providers 必须是数组")
        return problems

    if name == "keymap.json":
        expected = {"schemaVersion", "meta", "modifiers", "keys", "modFlags"}
        _keys_problem(problems, name, data, expected)
        if not _is_int(data.get("schemaVersion")) or data.get("schemaVersion") != 1:
            problems.append(f"{name}: schemaVersion 必须是整数 1")
        _validate_meta(problems, name, data, {"generatedFrom", "generatedAt", "note"})
        for layer, max_value in (("modifiers", 0xFFFF), ("keys", 0xFFFF), ("modFlags", 0xFFFF)):
            value = data.get(layer)
            if not isinstance(value, dict) or not value:
                problems.append(f"{name}: {layer} 必须是非空对象")
                continue
            for key, number in value.items():
                if not _nonempty_str(key):
                    problems.append(f"{name}: {layer} 的键必须是非空字符串")
                if not _is_int(number) or not 0 < number <= max_value:
                    problems.append(f"{name}: {layer}[{key!r}] 必须是 1..{max_value} 的整数")
        return problems

    return [f"未知资源: {name}"]


def generated_at_ignored(data):
    """生成日期随当天变化；比对时只忽略这个非语义字段。"""
    normalized = copy.deepcopy(data)
    if isinstance(normalized.get("meta"), dict):
        normalized["meta"].pop("generatedAt", None)
    return normalized


def _differences(expected, current, path="$", out=None, limit=12):
    if out is None:
        out = []
    if len(out) >= limit:
        return out
    if type(expected) is not type(current):
        out.append(f"{path}: 类型 {type(expected).__name__} != {type(current).__name__}")
        return out
    if isinstance(expected, dict):
        for key in sorted(set(expected) | set(current)):
            child = f"{path}.{key}"
            if key not in current:
                out.append(f"{child}: 现有资源缺少")
            elif key not in expected:
                out.append(f"{child}: 现有资源多出")
            else:
                _differences(expected[key], current[key], child, out, limit)
            if len(out) >= limit:
                break
    elif isinstance(expected, list):
        if len(expected) != len(current):
            out.append(f"{path}: 长度 {len(expected)} != {len(current)}")
        else:
            for i, (a, b) in enumerate(zip(expected, current)):
                _differences(a, b, f"{path}[{i}]", out, limit)
                if len(out) >= limit:
                    break
    elif expected != current:
        out.append(f"{path}: 生成内容不同")
    return out


def compare_existing_resources(targets, out_dir=OUT_DIR) -> list[str]:
    """读回磁盘资源，做 schema 校验并与本次重新生成的内存结果比对（只读）。"""
    problems = []
    for name, expected in targets:
        path = os.path.join(out_dir, name)
        if not os.path.isfile(path):
            problems.append(f"{name}: 缺少现有资源 {path}")
            continue
        try:
            with open(path, "r", encoding="utf-8") as fh:
                current = json.load(fh)
        except (OSError, UnicodeDecodeError, json.JSONDecodeError) as exc:
            problems.append(f"{name}: 无法读取/解析现有资源: {exc}")
            continue
        for problem in validate_document(name, current):
            problems.append(f"现有资源: {problem}")
        diffs = _differences(generated_at_ignored(expected), generated_at_ignored(current))
        if diffs:
            problems.append(f"{name}: 现有资源与重新生成结果不一致: " + "; ".join(diffs))
    return problems


def summarize(name: str, data: dict) -> str:
    if name == "dictionary.json":
        return (f"slang={len(data['slang'])} phrases={len(data['phrases'])} "
                f"structured={len(data['structuredActions'])} "
                f"systemMessages={len(data['systemMessages'])} "
                f"ets2Terms={len(data['ets2Terms'])}")
    if name == "providers.json":
        cats = {}
        for p in data["presets"]:
            cats[p["category"]] = cats.get(p["category"], 0) + 1
        return f"presets={len(data['presets'])} icons={len(data['icons'])} 分类={cats}"
    if name == "config.json":
        return f"defaults={len(data['defaults'])} 字段"
    if name == "keymap.json":
        return (f"modifiers={len(data['modifiers'])} keys={len(data['keys'])} "
                f"modFlags={list(data['modFlags'])}")
    return ""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--check", action="store_true", help="只校验，不写盘")
    args = ap.parse_args()

    targets = [
        ("dictionary.json", build_dictionary()),
        ("providers.json", build_providers()),
        ("config.json", build_config()),
        ("keymap.json", build_keymap()),
    ]

    # ── 校验：内存生成结果的完整结构与类型 ──
    problems = []
    for name, data in targets:
        problems.extend(validate_document(name, data))
    if args.check:
        problems.extend(compare_existing_resources(targets))

    if problems:
        print("[校验失败]")
        for p in problems:
            print("  -", p)
        sys.exit(1)

    print("[校验通过] 生成结果的结构/类型正确" + ("，且与现有资源逐字段一致（忽略 meta.generatedAt）" if args.check else ""))
    for name, data in targets:
        print(f"  {name:<18} {summarize(name, data)}")

    if args.check:
        print("\n--check 模式：未写盘")
        return

    os.makedirs(OUT_DIR, exist_ok=True)
    enc = "utf-8"
    for name, data in targets:
        path = os.path.join(OUT_DIR, name)
        with open(path, "w", encoding=enc, newline="\n") as fh:
            json.dump(data, fh, ensure_ascii=False, indent=2)
            fh.write("\n")
        print(f"  已写入 {os.path.relpath(path, ROOT)}  "
              f"({os.path.getsize(path):,} bytes)")


if __name__ == "__main__":
    main()
