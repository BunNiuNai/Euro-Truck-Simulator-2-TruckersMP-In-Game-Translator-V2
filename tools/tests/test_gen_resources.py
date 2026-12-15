"""Offline tests for resource generation validation and read-only drift checks."""
import copy
import importlib.util
import pathlib
import unittest


HERE = pathlib.Path(__file__).resolve().parent
TOOLS = HERE.parent
MODULE_PATH = TOOLS / "gen_resources.py"
spec = importlib.util.spec_from_file_location("gen_resources_under_test", MODULE_PATH)
gen = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gen)


def targets():
    return [
        ("dictionary.json", gen.build_dictionary()),
        ("providers.json", gen.build_providers()),
        ("config.json", gen.build_config()),
        ("keymap.json", gen.build_keymap()),
    ]


class ResourceValidationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.targets = targets()
        cls.by_name = dict(cls.targets)

    def test_generated_documents_validate(self):
        for name, data in self.targets:
            self.assertEqual(gen.validate_document(name, data), [], name)

    def test_existing_tracked_resources_match_regeneration(self):
        self.assertEqual(gen.compare_existing_resources(self.targets), [])

    def test_ignores_only_generated_date(self):
        current = copy.deepcopy(self.by_name["dictionary.json"])
        current["meta"]["generatedAt"] = "1999-01-01"
        self.assertEqual(gen.generated_at_ignored(self.by_name["dictionary.json"]),
                         gen.generated_at_ignored(current))
        current["slang"]["wtf"]["text"] = "changed"
        self.assertTrue(gen._differences(
            gen.generated_at_ignored(self.by_name["dictionary.json"]),
            gen.generated_at_ignored(current),
        ))

    def test_dictionary_rejects_wrong_types_and_missing_layers(self):
        bad = copy.deepcopy(self.by_name["dictionary.json"])
        bad["slang"]["wtf"]["pauseAfter"] = "yes"
        bad["systemMessages"][0]["patterns"] = []
        bad["promptMapping"] = {"sry": "抱歉"}
        del bad["ets2Terms"]
        problems = gen.validate_document("dictionary.json", bad)
        text = "\n".join(problems)
        self.assertIn("pauseAfter 必须是布尔值", text)
        self.assertIn("patterns 必须是非空字符串数组", text)
        self.assertIn("promptMapping 必须是非空字符串", text)
        self.assertIn("缺少字段: ets2Terms", text)

    def test_provider_rejects_unknown_ids_and_bad_headers(self):
        bad = copy.deepcopy(self.by_name["providers.json"])
        bad["presets"][0]["category"] = "not-a-category"
        bad["presets"][0]["icon"] = "not-an-icon"
        bad["presets"][0]["recommended"] = "yes"
        bad["presets"][0]["templateHeaders"] = {"x": 1}
        bad["presets"][1]["id"] = bad["presets"][0]["id"]
        problems = gen.validate_document("providers.json", bad)
        text = "\n".join(problems)
        self.assertIn("category 未在 categories 中定义", text)
        self.assertIn("icon 未在 icons 中定义", text)
        self.assertIn("recommended 必须是布尔值", text)
        self.assertIn("templateHeaders 必须是字符串到字符串的对象", text)
        self.assertIn("preset id 重复", text)

    def test_config_rejects_extra_fields_and_bad_defaults(self):
        bad = copy.deepcopy(self.by_name["config.json"])
        bad["defaults"]["window_opacity"] = "0.8"
        bad["defaults"]["click_through"] = 0
        bad["defaults"]["accent_color"] = "blue"
        bad["defaults"]["unexpected"] = True
        del bad["defaults"]["theme"]
        problems = gen.validate_document("config.json", bad)
        text = "\n".join(problems)
        self.assertIn("window_opacity 必须是 0..1 的数字", text)
        self.assertIn("click_through 必须是布尔值", text)
        self.assertIn("accent_color 必须是 #RRGGBB", text)
        self.assertIn("defaults 多出字段: unexpected", text)
        self.assertIn("defaults 缺少字段: theme", text)

    def test_keymap_rejects_bool_and_nonpositive_codes(self):
        bad = copy.deepcopy(self.by_name["keymap.json"])
        bad["modifiers"]["shift"] = True
        bad["keys"]["enter"] = 0
        problems = gen.validate_document("keymap.json", bad)
        text = "\n".join(problems)
        self.assertIn("modifiers['shift'] 必须是 1..65535 的整数", text)
        self.assertIn("keys['enter'] 必须是 1..65535 的整数", text)


if __name__ == "__main__":
    unittest.main()
