package compose

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestValidateForTargetScripts(t *testing.T) {
	cases := []struct {
		name, src, out, target string
		want                   bool
	}{
		{"中文目标接受中文译文", "Hello", "你好世界", "zh-CN", true},
		{"中文目标拒绝英文回显", "你好", "Hello world", "zh-CN", false},
		{"中文目标接受已是中文", "你好吗", "你好吗", "zh-CN", true},
		{"英文目标接受英文", "你好", "Hello there", "en", true},
		{"英文目标拒绝中文回显", "你好", "你好朋友", "en", false},
		{"英文目标接受已是英文", "Hello there!", "Hello there!", "en", true},
		{"纯数字原样放行", "12345", "12345", "en", true},
		{"法语目标接受法语", "你好", "Bonjour tout le monde", "fr", true},
		{"日语目标接受假名", "你好", "こんにちは", "ja", true},
		{"日语目标拒绝中文冒充", "你好", "你好朋友", "ja", false},
		{"韩语目标接受韩文", "你好", "안녕하세요", "ko", true},
		{"俄语目标接受西里尔", "你好", "Привет", "ru", true},
		{"俄语目标拒绝英文", "你好", "Hello", "ru", false},
		{"空译文", "你好", "   ", "zh-CN", false},
		{"未知目标", "你好", "Hello", "xx", false},
	}
	for _, tc := range cases {
		if got := ValidateForTarget(tc.src, tc.out, tc.target); got != tc.want {
			t.Errorf("%s: ValidateForTarget(%q,%q,%q)=%v want %v", tc.name, tc.src, tc.out, tc.target, got, tc.want)
		}
	}
}

func TestSendUsesDynamicTargetLanguage(t *testing.T) {
	for _, tc := range []struct {
		target, input, translated string
	}{
		{"zh-CN", "Hello", "你好世界"},
		{"ja", "你好", "こんにちは"},
	} {
		target := tc.target
		n := &fakeNative{}
		s := New(Options{
			Translate:      func(string) (string, error) { return tc.translated, nil },
			TargetLanguage: func() string { return target },
			Native:         n,
			Confirm:        func(string) bool { return true },
			HideDelay:      time.Millisecond,
		})
		out := s.Send(context.Background(), tc.input)
		if out.Result != ResultOKConfirmed {
			t.Errorf("target %s: result = %s (%s)", tc.target, out.Result, out.Message)
		}
		if got := strings.Join(n.order(), " → "); got != "visible:false → send:"+tc.translated+" → visible:true" {
			t.Errorf("target %s: native calls = %s", tc.target, got)
		}
	}
}

func TestInvalidTargetTranslationNeverSends(t *testing.T) {
	n := &fakeNative{}
	s := New(Options{
		Translate:      func(string) (string, error) { return "Hello", nil },
		TargetLanguage: func() string { return "zh-CN" },
		Native:         n,
		Confirm:        func(string) bool { return true },
		HideDelay:      time.Millisecond,
	})
	out := s.Send(context.Background(), "你好")
	if out.Result != ResultFailTranslate {
		t.Fatalf("result = %s, want %s", out.Result, ResultFailTranslate)
	}
	for _, call := range n.order() {
		if strings.HasPrefix(call, "send:") {
			t.Fatalf("无效译文被发送: %v", n.order())
		}
	}
}
