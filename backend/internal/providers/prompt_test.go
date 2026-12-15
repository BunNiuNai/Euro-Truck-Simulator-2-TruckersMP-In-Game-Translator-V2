package providers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/BunNiuNai/ets2-translator-v2/backend/internal/config"
)

func TestCallProviderSelectsPromptForInput(t *testing.T) {
	for _, tc := range []struct {
		name, input, wantPrompt string
	}{
		{"single", "hello", "BATCH-CHECK"},
		{"batch", "hello\n---\nhi", "BATCH-CHECK"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, raw := openAIServer(t, "你好世界", 0)
			c := New(Options{
				Providers:    []config.Provider{provider("A", srv.URL)},
				Target:       "zh-CN",
				SystemPrompt: func(string) string { return "LEGACY-PROMPT" },
				PromptFor: func(_ string, input string) string {
					if strings.Contains(input, "\n---\n") {
						return "BATCH-CHECK"
					}
					return "SINGLE-CHECK"
				},
			})
			p := provider("A", srv.URL)
			if _, err := c.callProvider(context.Background(), p, tc.input, "zh-CN"); err != nil {
				t.Fatalf("callProvider: %v", err)
			}
			var payload struct {
				Messages []struct {
					Role, Content string
				} `json:"messages"`
			}
			if err := json.Unmarshal(*raw, &payload); err != nil {
				t.Fatal(err)
			}
			if len(payload.Messages) != 2 || payload.Messages[0].Role != "system" || payload.Messages[1].Role != "user" {
				t.Fatalf("messages 结构异常: %+v", payload.Messages)
			}
			gotPrompt := payload.Messages[0].Content
			if tc.name == "single" && !strings.Contains(gotPrompt, "SINGLE-CHECK") || tc.name == "batch" && !strings.Contains(gotPrompt, "BATCH-CHECK") {
				t.Fatalf("选错 prompt: %q", gotPrompt)
			}
			if strings.Contains(gotPrompt, "LEGACY-PROMPT") {
				t.Fatalf("PromptFor 应优先于静态 SystemPrompt: %q", gotPrompt)
			}
			if payload.Messages[1].Content != tc.input {
				t.Fatalf("user 输入被改写: %q", payload.Messages[1].Content)
			}
		})
	}
}

func TestAllowSameOutputOnlyWhenEnabled(t *testing.T) {
	for _, allow := range []bool{false, true} {
		srv, _ := openAIServer(t, "Bonjour", 0)
		c := New(Options{
			Providers:       []config.Provider{provider("A", srv.URL)},
			Target:          "fr",
			AllowSameOutput: allow,
		})
		res, err := c.Translate(context.Background(), "Bonjour")
		if allow {
			if err != nil || res.Translated != "Bonjour" {
				t.Errorf("AllowSameOutput=true: res=%+v err=%v", res, err)
			}
		} else if err == nil {
			t.Error("默认仍应拒绝原文=译文")
		}
	}
}
