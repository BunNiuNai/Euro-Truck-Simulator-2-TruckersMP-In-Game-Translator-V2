"""Offline protocol and placeholder tests for dict_fidelity."""
import importlib.util
import pathlib
import unittest


HERE = pathlib.Path(__file__).resolve().parent
FIDELITY_PATH = HERE.parent / "fidelity" / "dict_fidelity.py"
spec = importlib.util.spec_from_file_location("dict_fidelity_under_test", FIDELITY_PATH)
fidelity = importlib.util.module_from_spec(spec)
spec.loader.exec_module(fidelity)


class PipelineTsvTests(unittest.TestCase):
    def test_valid_rows(self):
        rows = fidelity.parse_go_pipeline("0\tlocal_dict\t什么鬼\n1\tllm\t〔LLM待接入〕\n", 2)
        self.assertEqual(rows, [("local_dict", "什么鬼"), ("llm", "〔LLM待接入〕")])

    def test_rejects_count_and_bad_rows(self):
        bad = [
            "",
            "0\tlocal_dict\n",
            "1\tlocal_dict\t什么鬼\n",
            "0\t\t什么鬼\n",
            "0\tlocal_dict\t\n",
            "0\tlocal_dict\t什么鬼\textra\n",
            "\n0\tlocal_dict\t什么鬼\n",
        ]
        for stdout in bad:
            with self.subTest(stdout=stdout):
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.parse_go_pipeline(stdout, 1)

    def test_placeholder_contract(self):
        good = [("llm", "〔LLM待接入〕"), ("mixed", "你好〔LLM待接入〕"), ("local_dict", "什么鬼")]
        self.assertEqual(fidelity.placeholder_contract_errors(good, list(good)), [])
        old_raw_marker = [("mixed", "你好llm")]
        go_placeholder = [("mixed", "你好〔LLM待接入〕")]
        self.assertTrue(fidelity.placeholder_contract_errors(old_raw_marker, go_placeholder))
        missing_both = [("llm", "hello")]
        self.assertTrue(fidelity.placeholder_contract_errors(missing_both, list(missing_both)))


class DictTsvTests(unittest.TestCase):
    def test_valid_rows(self):
        rows = fidelity.parse_go_dict("0\ttrue\tfalse\t\n1\tfalse\ttrue\t什么鬼\n", 2)
        self.assertEqual(rows, [(True, False, ""), (False, True, "什么鬼")])

    def test_rejects_bad_rows(self):
        bad = [
            "0\tfalse\ttrue\n",
            "0\tFalse\ttrue\t什么鬼\n",
            "0\tfalse\tyes\t什么鬼\n",
            "0\tfalse\ttrue\t\n",
            "0\tfalse\tfalse\t什么鬼\n",
            "5\tfalse\ttrue\t什么鬼\n",
            "\n",
        ]
        for stdout in bad:
            with self.subTest(stdout=stdout):
                with self.assertRaises(fidelity.FidelityError):
                    fidelity.parse_go_dict(stdout, 1)

    def test_actual_v1_local_routing_counts_api_per_segment(self):
        state, _, calls = fidelity.v1_pipeline_detail("你好 wtf")
        self.assertEqual((state, calls), ("mixed", 0))
        state, _, calls = fidelity.v1_pipeline_detail("你好 qzxvunknown")
        self.assertEqual((state, calls), ("mixed", 1))
        state, _, calls = fidelity.v1_pipeline_detail("wtf")
        self.assertEqual((state, calls), ("local_dict", 0))
        state, _, calls = fidelity.v1_pipeline_detail("...")
        self.assertEqual((state, calls), ("skip_nontext", 0))
        state, _, calls = fidelity.v1_pipeline_detail("why is this not translated")
        self.assertEqual((state, calls), ("llm", 1))

    def test_wire_normalization_applies_to_both_sides(self):
        normalized, changed = fidelity.normalize_wire_messages(["a\tb\r\nc", "plain"])
        self.assertEqual(normalized, ["a b  c", "plain"])
        self.assertEqual(changed, 1)


if __name__ == "__main__":
    unittest.main()
