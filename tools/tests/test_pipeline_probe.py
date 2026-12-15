"""Offline tests for the pipeline probe's local-routing estimate and write policy."""
import importlib.util
import json
import pathlib
import tempfile
import unittest


HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parent
PROBE_PATH = TOOLS / "baseline" / "pipeline_probe.py"
spec = importlib.util.spec_from_file_location("pipeline_probe_under_test", PROBE_PATH)
probe = importlib.util.module_from_spec(spec)
spec.loader.exec_module(probe)


class RoutingEstimateTests(unittest.TestCase):
    def test_mixed_all_local_segments_is_zero_api(self):
        result = probe.analyze_message("你好 wtf", "zh-CN")
        self.assertEqual(result["state"], "mixed_local_only")
        self.assertEqual(result["api_segments"], 0)
        self.assertEqual(result["calls"]["local_dict"], 1)

    def test_mixed_unknown_foreign_segment_requires_api(self):
        result = probe.analyze_message("你好 qzxvunknown", "zh-CN")
        self.assertEqual(result["state"], "mixed_needs_api")
        self.assertEqual(result["api_segments"], 1)
        self.assertEqual(result["api_texts"], ["qzxvunknown"])

    def test_only_unmatched_foreign_segments_are_counted(self):
        segments = [("你好", True), ("foo", False), ("，", True), ("wtf", False)]
        result = probe.analyze_message(
            "fake",
            "zh-CN",
            split_mixed_text=lambda _text, _lang: segments,
            short_phrase_fallback=lambda text: "什么鬼" if text == "wtf" else "",
            should_skip_internal=lambda _text, _lang: False,
            is_non_translatable=lambda _text: False,
        )
        self.assertEqual(result["state"], "mixed_needs_api")
        self.assertEqual(result["api_segments"], 1)
        self.assertEqual(result["api_texts"], ["foo"])
        self.assertEqual(result["calls"]["local_dict"], 1)
        self.assertEqual(result["calls"]["needs_api"], 1)

    def test_pure_messages(self):
        self.assertEqual(probe.analyze_message("  ", "zh-CN")["state"], "skip_empty")
        self.assertEqual(probe.analyze_message("你好", "zh-CN")["state"], "all_target")
        self.assertEqual(probe.analyze_message("...", "zh-CN")["state"], "skip_nontext")
        self.assertEqual(probe.analyze_message("wtf", "zh-CN")["state"], "local_dict")
        self.assertEqual(probe.analyze_message("wtf", "zh-CN")["api_segments"], 0)

    def test_corpus_aggregation_counts_messages_and_segments(self):
        report, api = probe.analyze_corpus(
            ["你好 wtf", "你好 qzxvunknown", "wtf", "..."], "zh-CN"
        )
        self.assertEqual(report["total_messages"], 4)
        self.assertEqual(report["zero_api_messages"], 3)
        self.assertEqual(report["api_required_messages"], 1)
        self.assertEqual(report["api_required_segments"], 1)
        self.assertEqual(api, ["qzxvunknown"])
        self.assertEqual(report["zero_api_rate"], 0.75)


class OutputPolicyTests(unittest.TestCase):
    def test_atomic_write_overwrites_and_leaves_no_temp(self):
        with tempfile.TemporaryDirectory() as td:
            out = pathlib.Path(td) / "nested" / "probe.json"
            out.parent.mkdir()
            out.write_text("old", encoding="utf-8")
            probe.write_report_atomic(out, {"schemaVersion": 2, "ok": True})
            self.assertEqual(json.loads(out.read_text(encoding="utf-8")), {"schemaVersion": 2, "ok": True})
            self.assertEqual([p.name for p in out.parent.iterdir()], ["probe.json"])

    def test_cli_is_read_only_by_default_and_out_writes(self):
        with tempfile.TemporaryDirectory() as td:
            root = pathlib.Path(td)
            corpus = root / "messages.txt"
            corpus.write_text("wtf\n你好 wtf\n", encoding="utf-8")
            default = root / "default.json"
            old_default = probe.DEFAULT_OUT
            probe.DEFAULT_OUT = str(default)
            try:
                self.assertEqual(probe.main(["--corpus", str(corpus), "--iterations", "1"]), 0)
                self.assertFalse(default.exists())
                custom = root / "custom.json"
                self.assertEqual(
                    probe.main(["--corpus", str(corpus), "--iterations", "1", "--out", str(custom)]),
                    0,
                )
                self.assertTrue(custom.exists())
                self.assertEqual(json.loads(custom.read_text(encoding="utf-8"))["schemaVersion"], 2)
                self.assertEqual(
                    probe.main(["--corpus", str(corpus), "--iterations", "1", "--write"]), 0
                )
                self.assertTrue(default.exists())
            finally:
                probe.DEFAULT_OUT = old_default

    def test_empty_corpus_and_nonpositive_iterations_are_errors(self):
        with tempfile.TemporaryDirectory() as td:
            corpus = pathlib.Path(td) / "empty.txt"
            corpus.write_text("\n", encoding="utf-8")
            self.assertEqual(probe.main(["--corpus", str(corpus), "--iterations", "1"]), 2)
            with self.assertRaises(SystemExit) as raised:
                probe.main(["--corpus", str(corpus), "--iterations", "0"])
            self.assertNotEqual(raised.exception.code, 0)


if __name__ == "__main__":
    unittest.main()
