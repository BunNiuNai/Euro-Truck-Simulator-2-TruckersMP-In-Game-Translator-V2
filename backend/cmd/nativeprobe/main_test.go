package main

import "testing"

func TestAcceptExpectedUnsupportedError(t *testing.T) {
	p := &probe{quiet: true}
	body := p.acceptResponse(
		"未知能力回报",
		"totally.unknown",
		"event.error",
		[]byte(`{"ok":false,"code":"UNSUPPORTED","message":"未知命令"}`),
		true,
	)
	if len(p.fails) != 0 {
		t.Fatalf("合法 UNSUPPORTED 不应记失败: %v", p.fails)
	}
	if body["code"] != "UNSUPPORTED" {
		t.Fatalf("没有返回错误 body 供后续 code 校验: %#v", body)
	}
}

func TestUnexpectedErrorStillFails(t *testing.T) {
	p := &probe{quiet: true}
	p.acceptResponse("建窗", "display.create", "event.error", []byte(`{"ok":false,"code":"CREATE_FAILED","message":"失败"}`), false)
	if len(p.fails) != 1 {
		t.Fatalf("普通请求的 event.error 应记一项失败，实际 %v", p.fails)
	}
}

func TestExpectedErrorRequiresWellFormedError(t *testing.T) {
	cases := []string{
		`{"code":"UNSUPPORTED","message":"缺 ok:false"}`,
		`{"ok":"false","code":"UNSUPPORTED"}`,
		`{"ok":false,"code":""}`,
		`{"ok":false}`,
	}
	for _, raw := range cases {
		p := &probe{quiet: true}
		p.acceptResponse("未知能力回报", "totally.unknown", "event.error", []byte(raw), true)
		if len(p.fails) != 1 {
			t.Errorf("畸形 event.error %s 应记失败，实际 %v", raw, p.fails)
		}
	}
}

func TestExpectedErrorRejectsNormalSuccess(t *testing.T) {
	p := &probe{quiet: true}
	p.acceptResponse("未知能力回报", "totally.unknown", "native.stateChanged", []byte(`{"ok":true}`), true)
	if len(p.fails) != 1 {
		t.Fatalf("未知命令返回成功应记失败，实际 %v", p.fails)
	}
}

func TestSuccessRequiresExplicitBooleanOK(t *testing.T) {
	cases := []string{
		`{}`,
		`{"ok":false}`,
		`{"ok":"true"}`,
		`{"ok":null}`,
	}
	for _, raw := range cases {
		p := &probe{quiet: true}
		p.acceptResponse("显示窗口", "display.visible", "native.stateChanged", []byte(raw), false)
		if len(p.fails) != 1 {
			t.Errorf("缺少显式 ok:true 的响应 %s 应记失败，实际 %v", raw, p.fails)
		}
	}
}

func TestSuccessWithOKAndHelloSpecialCase(t *testing.T) {
	p := &probe{quiet: true}
	p.acceptResponse("显示窗口", "display.visible", "native.stateChanged", []byte(`{"ok":true}`), false)
	if len(p.fails) != 0 {
		t.Fatalf("普通成功响应被误判: %v", p.fails)
	}
	p.acceptResponse("握手", "native.hello", "native.ready", []byte(`{"versionMatch":true}`), false)
	if len(p.fails) != 0 {
		t.Fatalf("不带 ok 的 native.ready 被误判: %v", p.fails)
	}
	p.acceptResponse("握手", "native.hello", "native.stateChanged", []byte(`{"ok":true}`), false)
	if len(p.fails) != 1 {
		t.Fatalf("握手错误类型应失败，实际 %v", p.fails)
	}
}

func TestMalformedPayload(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "{", `"text"`} {
		p := &probe{quiet: true}
		p.acceptResponse("测试", "display.visible", "native.stateChanged", []byte(raw), false)
		if len(p.fails) != 1 {
			t.Errorf("payload %q 应记一项失败，实际 %v", raw, p.fails)
		}
	}
}

func TestExpectAppliedRequiresAllAndNoSkipped(t *testing.T) {
	p := &probe{quiet: true}
	p.expectApplied("重放", map[string]any{
		"applied": []any{"display", "hotkeys"},
		"skipped": []any{},
	}, "display", "hotkeys")
	if len(p.fails) != 0 {
		t.Fatalf("完整重放被误判: %v", p.fails)
	}

	p = &probe{quiet: true}
	p.expectApplied("重放", map[string]any{
		"applied": []any{"display"},
		"skipped": []any{},
	}, "display", "hotkeys")
	if len(p.fails) != 1 {
		t.Fatalf("缺 hotkeys 应失败，实际 %v", p.fails)
	}

	p = &probe{quiet: true}
	p.expectApplied("重放", map[string]any{
		"applied": []any{"display", "hotkeys"},
		"skipped": []any{"hotkeys"},
	}, "display", "hotkeys")
	if len(p.fails) != 1 {
		t.Fatalf("有 skipped 项应失败，实际 %v", p.fails)
	}
}
