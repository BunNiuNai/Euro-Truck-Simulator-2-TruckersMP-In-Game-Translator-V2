package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// recordingTransport 替代真实网络，记录每条请求实际收到的 context 截止时间。
// 这样不用真的睡过 8 秒，也能证明长超时没有被 HTTP Client 的硬上限截掉。
type recordingTransport struct {
	mu        sync.Mutex
	remaining []time.Duration
}

func (rt *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	deadline, ok := req.Context().Deadline()
	remaining := time.Duration(-1)
	if ok {
		remaining = time.Until(deadline)
	}
	rt.mu.Lock()
	rt.remaining = append(rt.remaining, remaining)
	rt.mu.Unlock()

	body := `{"choices":[{"message":{"content":"你好世界"}}]}`
	if req.Method == http.MethodGet || strings.HasSuffix(req.URL.Path, "/models") {
		body = `{"data":[{"id":"test-model"}]}`
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func TestConfiguredTimeoutAboveEightSecondsPropagates(t *testing.T) {
	p := provider("SlowAllowed", "https://provider.invalid")
	p.Timeout = 12
	c := newClient(p)
	rt := &recordingTransport{}
	c.http = &http.Client{Transport: rt}
	if c.http.Timeout != 0 {
		t.Fatalf("HTTP Client 不应再设置硬超时，实际 %v", c.http.Timeout)
	}

	res, err := c.Translate(context.Background(), "hello world")
	if err != nil {
		t.Fatalf("翻译失败: %v", err)
	}
	if res.Translated != "你好世界" {
		t.Fatalf("译文 = %q", res.Translated)
	}
	if tc := c.TestConnection(context.Background(), p); !tc.Success {
		t.Fatalf("连通测试失败: %s", tc.Message)
	}
	if fm := c.FetchModels(context.Background(), p); !fm.Success {
		t.Fatalf("模型列表失败: %s", fm.Error)
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()
	if len(rt.remaining) != 3 {
		t.Fatalf("三条路径都应发出请求，实际 %d 条", len(rt.remaining))
	}
	for i, remaining := range rt.remaining {
		if remaining <= 8*time.Second || remaining > 12*time.Second {
			t.Errorf("第 %d 条请求的截止时间剩余 %v，未传播配置的 12 秒超时", i+1, remaining)
		}
	}
}

type cancelTransport struct {
	started chan struct{}
	once    sync.Once
}

func (rt *cancelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.once.Do(func() { close(rt.started) })
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestRequestCancellationPropagates(t *testing.T) {
	p := provider("Blocked", "https://provider.invalid")
	p.Timeout = 30
	c := newClient(p)
	rt := &cancelTransport{started: make(chan struct{})}
	c.http = &http.Client{Transport: rt}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-rt.started
		cancel()
	}()

	start := time.Now()
	_, err := c.Translate(ctx, "hello world")
	if err == nil {
		t.Fatal("取消后的请求应返回错误")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("取消未及时传播，耗时 %v", elapsed)
	}
}

func TestCacheScopeIncludesTargetModelAndProvider(t *testing.T) {
	base := provider("A", "https://provider.invalid")
	baseScope := newClient(base).CacheScope("zh-CN")

	if other := newClient(base).CacheScope("ja-JP"); other == baseScope {
		t.Fatal("不同目标语言必须得到不同的缓存作用域")
	}
	changedModel := base
	changedModel.Model = "another-model"
	if other := newClient(changedModel).CacheScope("zh-CN"); other == baseScope {
		t.Fatal("更换模型必须改变缓存作用域")
	}
	changedProvider := base
	changedProvider.ID = "B"
	if other := newClient(changedProvider).CacheScope("zh-CN"); other == baseScope {
		t.Fatal("增加/更换 Provider 必须改变缓存作用域")
	}
}
