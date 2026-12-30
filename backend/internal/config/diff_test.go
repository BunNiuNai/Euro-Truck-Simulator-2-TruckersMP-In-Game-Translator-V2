package config

import (
	"strings"
	"testing"
)

func sample() *Config {
	return &Config{WindowOpacity: 0.8, PlayerName: "测试"}
}

func TestDiffConfig_TopLevelField(t *testing.T) {
	before := sample()
	after := before.Clone()
	after.WindowOpacity = 0.5
	after.ClickThrough = true

	got := DiffConfig(before, after)
	want := []string{
		`window_opacity: 0.8 → 0.5`,
		`click_through: false → true`,
	}
	if len(got) != len(want) {
		t.Fatalf("期望 %d 条改动，得到 %d: %v", len(want), len(got), got)
	}
	for _, w := range want {
		found := false
		for _, g := range got {
			if g == w {
				found = true
			}
		}
		if !found {
			t.Errorf("缺少改动 %q，实际 %v", w, got)
		}
	}
}

func TestDiffConfig_NoChange(t *testing.T) {
	c := sample()
	if got := DiffConfig(c, c.Clone()); len(got) != 0 {
		t.Fatalf("无改动应返回空，得到 %v", got)
	}
}

func TestDiffConfig_SecretsNeverInLog(t *testing.T) {
	before := sample()
	before.LLMProviders = []Provider{{
		ID: "p1", Label: "主", Endpoint: "https://a", Model: "m1",
		APIKey: "sk-OLD-SECRET-123", Enabled: true,
		ExtraHeaders: map[string]string{"Authorization": "Bearer OLD"},
	}}
	after := before.Clone()
	after.LLMProviders[0].APIKey = "sk-NEW-SECRET-456"
	after.LLMProviders[0].ExtraHeaders["Authorization"] = "Bearer NEW"
	after.LLMProviders[0].Model = "m2"

	got := DiffConfig(before, after)
	joined := strings.Join(got, "\n")
	for _, leak := range []string{"sk-OLD", "sk-NEW", "Bearer"} {
		if strings.Contains(joined, leak) {
			t.Fatalf("日志泄露明文 %q：%s", leak, joined)
		}
	}
	if !strings.Contains(joined, "llm_providers[0](主).model") ||
		!strings.Contains(joined, `api_key: ****`) ||
		!strings.Contains(joined, "Authorization=****") {
		t.Fatalf("改动明细不完整：%s", joined)
	}
}

func TestDiffConfig_ProviderAddedRemoved(t *testing.T) {
	before := sample()
	before.LLMProviders = []Provider{
		{ID: "a", Label: "A", Model: "m"},
		{ID: "b", Label: "B", Model: "m"},
	}
	after := sample()
	after.LLMProviders = []Provider{
		{ID: "b", Label: "B", Model: "m"},
		{ID: "c", Label: "C", Endpoint: "https://c", Model: "m3"},
	}
	got := strings.Join(DiffConfig(before, after), "\n")
	if !strings.Contains(got, "llm_providers(A): <删除>") {
		t.Errorf("应报告 A 被删除：%s", got)
	}
	// B 只是换了位置，不该被报成改动
	if strings.Contains(got, "(B)") {
		t.Errorf("B 未改动却出现在明细里：%s", got)
	}
	if !strings.Contains(got, "llm_providers[1](C): <新增>") {
		t.Errorf("应报告 C 新增：%s", got)
	}
}
