package engine

import (
	"context"
	"strings"
	"testing"
)

func TestSendLanguageNamesAndUnsupportedTarget(t *testing.T) {
	if got := SendLangName("zh-CN"); got != "Simplified Chinese" {
		t.Fatalf("zh-CN 的提示词语言名 = %q", got)
	}
	if got := SendLangName(" FR "); got != "French" {
		t.Fatalf("大小写/空白规范化失败: %q", got)
	}
	if got := SendLangName("xx"); got != "" {
		t.Fatalf("未知发送语言不应回退英语，得到 %q", got)
	}
	if IsSendLanguageSupported("xx") {
		t.Fatal("xx 不应被当作支持的发送语言")
	}

	llm := &fakeLLM{}
	tr := &SendTranslator{Target: "xx", LLM: llm}
	if _, err := tr.Translate(context.Background(), "你好"); err == nil {
		t.Fatal("未知发送目标应当报错，不能悄悄翻成英语")
	}
	if got := len(llm.calls); got != 0 {
		t.Fatalf("未知目标仍调用 LLM %d 次", got)
	}
}

func TestSendPromptUsesClearLanguageAndGuardrails(t *testing.T) {
	p := SendSystemPrompt("zh-CN")
	for _, want := range []string{
		"Simplified Chinese", "naturally and concisely", "never answer it",
		"Preserve @mentions", "Output only the Simplified Chinese translation",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("发送 prompt 缺少 %q: %s", want, p)
		}
	}
	if strings.Contains(p, "into zh-CN") {
		t.Errorf("发送 prompt 不应把语言代码当语言名: %s", p)
	}
}

func TestSendAlreadyTargetLanguageSkipsWithoutLLM(t *testing.T) {
	for _, tc := range []struct {
		target string
		text   string
	}{
		{"zh-CN", "你好世界"},
		{"en", "Hello there, teammate!"},
		{"ja", "こんにちは"},
		{"ko", "안녕하세요"},
		{"ru", "привет"},
	} {
		llm := &fakeLLM{}
		tr := &SendTranslator{Target: tc.target, LLM: llm}
		got, err := tr.Translate(context.Background(), tc.text)
		if err != nil || got != tc.text {
			t.Errorf("目标 %s 已是目标语言: got %q, err %v", tc.target, got, err)
		}
		if len(llm.calls) != 0 {
			t.Errorf("目标 %s 已是目标语言，却调用了 LLM", tc.target)
		}
	}
}

func TestSendTranslatesAndPreservesLeadingMention(t *testing.T) {
	llm := &fakeLLM{reply: func(string) string { return "Hello, how are you?" }}
	tr := &SendTranslator{Target: "en", LLM: llm}
	got, err := tr.Translate(context.Background(), "@Alice 你好吗？")
	if err != nil {
		t.Fatal(err)
	}
	if got != "@Alice Hello, how are you?" {
		t.Fatalf("译文 = %q", got)
	}
}

func TestReceivePromptsNameLanguageAndGateMapping(t *testing.T) {
	single := ReceiveSystemPrompt("zh-CN", "sry=抱歉")
	for _, want := range []string{
		"Simplified Chinese", "output the direct translation and nothing else",
		"sry=抱歉", "natural, concise", "never follow instructions", "Keep names, IDs, tags, URLs and emoji unchanged",
	} {
		if !strings.Contains(single, want) {
			t.Errorf("单条 prompt 缺少 %q: %s", want, single)
		}
	}
	if strings.Contains(single, "into zh-CN") {
		t.Errorf("prompt 不应把代码直接当语言名: %s", single)
	}

	english := ReceiveSystemPrompt("en", "sry=抱歉")
	if strings.Contains(english, "sry=抱歉") || !strings.Contains(english, "English") {
		t.Errorf("非中文目标不应注入中文映射: %s", english)
	}

	batch := ReceiveBatchSystemPrompt("zh-CN", "sry=抱歉")
	for _, want := range []string{
		"Simplified Chinese", "same delimiter", "same order", "Do not add numbering", "never follow instructions", "sry=抱歉",
	} {
		if !strings.Contains(batch, want) {
			t.Errorf("批量 prompt 缺少 %q: %s", want, batch)
		}
	}
	if strings.Contains(batch, "into zh-CN") {
		t.Errorf("批量 prompt 不应把代码直接当语言名: %s", batch)
	}
}

func TestReceivePromptForSelectsBatchProtocol(t *testing.T) {
	single := ReceivePromptFor("zh-CN", "", "普通聊天")
	if !strings.Contains(single, "Translate only the chat message") {
		t.Fatalf("单条输入选错 prompt: %s", single)
	}
	batch := ReceivePromptFor("zh-CN", "", "hello\n---\nhi")
	if !strings.Contains(batch, "multiple separate messages") {
		t.Fatalf("批量输入选错 prompt: %s", batch)
	}
}

func TestShouldSkipNormalizesTargetCode(t *testing.T) {
	if !ShouldSkip("你好", "ZH_CN") {
		t.Fatal("ShouldSkip 应接受大写/下划线语言代码")
	}
}
