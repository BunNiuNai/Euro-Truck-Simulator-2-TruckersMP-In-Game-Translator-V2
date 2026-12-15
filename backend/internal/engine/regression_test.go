package engine

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BunNiuNai/ets2-translator-v2/backend/internal/domain"
)

// scopedStub 模拟真实 Provider 适配器：同一实例可在运行中切换模型/Provider。
type scopedStub struct {
	mu     sync.Mutex
	scope  string
	calls  int
	result CallResult
}

func (s *scopedStub) setScope(scope string) {
	s.mu.Lock()
	s.scope = scope
	s.mu.Unlock()
}

func (s *scopedStub) CacheScope(string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scope
}

func (s *scopedStub) CallScoped(_ context.Context, text string) (CallResult, error) {
	s.mu.Lock()
	s.calls++
	scope := s.scope
	res := s.result
	s.mu.Unlock()
	if res.Translated != "" {
		return res, nil
	}
	res.Translated = "译[" + scope + "]:" + text
	res.Provider, res.Model = "P", scope
	res.Target, res.Scope, res.Cacheable = "zh-CN", scope, true
	return res, nil
}

func (s *scopedStub) Call(ctx context.Context, text string) (string, string, string, error) {
	res, err := s.CallScoped(ctx, text)
	return res.Translated, res.Provider, res.Model, err
}

func (s *scopedStub) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestCacheKeyIsolatesTargetLanguage(t *testing.T) {
	llm := &fakeLLM{}
	tr := newTranslator(t, llm, true)

	tr.Target = "zh-CN"
	first := tr.Translate(context.Background(), ev("hello world"))
	if first.CacheState != "llm" {
		t.Fatalf("第一次中文翻译状态 = %q", first.CacheState)
	}

	tr.Target = "ja-JP"
	second := tr.Translate(context.Background(), ev("hello world"))
	if second.CacheState == "hit" {
		t.Fatal("切换目标语言后不应命中另一种语言的缓存")
	}
	if llm.callCount() != 2 {
		t.Fatalf("新目标语言应实际发起调用，调用次数 = %d", llm.callCount())
	}

	tr.Target = "zh-CN"
	third := tr.Translate(context.Background(), ev("hello world"))
	if third.CacheState != "hit" || third.Translated != first.Translated {
		t.Fatalf("切回原目标语言应命中匹配的缓存，得到 state=%q text=%q", third.CacheState, third.Translated)
	}
	if llm.callCount() != 2 {
		t.Fatalf("匹配的缓存命中不应再调用 LLM，调用次数 = %d", llm.callCount())
	}
}

func TestCacheKeyIsolatesProviderModelScope(t *testing.T) {
	llm := &scopedStub{scope: "model-A"}
	tr := newTranslator(t, llm, true)

	first := tr.Translate(context.Background(), ev("hello world"))
	if !strings.Contains(first.Translated, "model-A") {
		t.Fatalf("第一份译文 = %q", first.Translated)
	}

	llm.setScope("model-B")
	second := tr.Translate(context.Background(), ev("hello world"))
	if second.CacheState == "hit" {
		t.Fatal("切换模型/Provider 后不应命中旧作用域缓存")
	}
	if !strings.Contains(second.Translated, "model-B") {
		t.Fatalf("第二份译文 = %q", second.Translated)
	}
	if llm.callCount() != 2 {
		t.Fatalf("新作用域应实际调用，次数 = %d", llm.callCount())
	}

	llm.setScope("model-A")
	third := tr.Translate(context.Background(), ev("hello world"))
	if third.CacheState != "hit" || third.Translated != first.Translated {
		t.Fatalf("切回原作用域应命中对应缓存，得到 state=%q text=%q", third.CacheState, third.Translated)
	}
}

func TestPlaceholderNeverCachedOrCountedTranslated(t *testing.T) {
	llm := &scopedStub{
		scope: "unconfigured",
		result: CallResult{
			Translated: "〔未配置 Provider〕", Provider: "STUB", Target: "zh-CN",
			Scope: "unconfigured", Cacheable: false,
		},
	}
	tr := newTranslator(t, llm, true)

	first := tr.Translate(context.Background(), ev("hello world"))
	second := tr.Translate(context.Background(), ev("hello world"))
	if first.CacheState != "placeholder" || second.CacheState != "placeholder" {
		t.Fatalf("占位两次状态应为 placeholder，得到 %q / %q", first.CacheState, second.CacheState)
	}
	if llm.callCount() != 2 {
		t.Fatalf("未配置占位不能写成功缓存，实际只调用 %d 次", llm.callCount())
	}
	if st := tr.Stats(); st.Translated != 0 {
		t.Fatalf("占位不应计为成功翻译，Translated = %d", st.Translated)
	}
}

func TestBatchPartialMissingItemIsNotCached(t *testing.T) {
	const sep = "\n---\n"
	llm := &fakeLLM{reply: func(s string) string {
		if strings.Contains(s, sep) {
			// 两条输入只回一条译文：第一条有效，第二条必须回退而不是缓存空译。
			return "你好 one" + sep + ""
		}
		return "你好 two"
	}}
	tr := newTranslator(t, llm, true)

	got, _ := runBatcher(t, tr, 120*time.Millisecond, 0, []domain.Event{
		batchEvent(0, "hello one"),
		batchEvent(1, "hello two"),
	})
	if got[0].CacheState != "llm" || got[0].Translated != "你好 one" {
		t.Fatalf("批量中有效项应保留译文，得到 state=%q text=%q", got[0].CacheState, got[0].Translated)
	}
	if got[1].CacheState == "hit" || got[1].Translated == "" {
		t.Fatalf("缺失子项应回退原文且不当作缓存命中，得到 state=%q text=%q", got[1].CacheState, got[1].Translated)
	}
	if got[1].Translated != "hello two" {
		t.Fatalf("缺失子项应回退原文，得到 %q", got[1].Translated)
	}
	if st := tr.Stats(); st.Translated != 1 {
		t.Fatalf("仅一个完整成功子项应计成功，Translated = %d", st.Translated)
	}

	before := llm.callCount()
	hit := tr.Translate(context.Background(), ev("hello one"))
	if hit.CacheState != "hit" {
		t.Fatalf("完整成功的子项应可命中缓存，得到 %q", hit.CacheState)
	}
	retry := tr.Translate(context.Background(), ev("hello two"))
	if retry.CacheState == "hit" {
		t.Fatal("缺失回退的子项不应命中成功缓存")
	}
	if llm.callCount() != before+1 || retry.Translated != "你好 two" {
		t.Fatalf("缺失子项下次应重试成功，得到 calls=%d text=%q", llm.callCount(), retry.Translated)
	}
}

func TestBatcherCancelDoesNotFlushAfterReturn(t *testing.T) {
	llm := &fakeLLM{}
	tr := newTranslator(t, llm, false)
	b := NewBatcher(tr, 50*time.Millisecond, 8)
	src := make(chan domain.Event, 1)
	results := make(chan domain.RenderedMessage, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src <- batchEvent(0, "hello")

	done := make(chan struct{})
	go func() {
		b.Run(ctx, src, results)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("取消后批处理 Run 未退出")
	}
	time.Sleep(70 * time.Millisecond)
	select {
	case got := <-results:
		t.Fatalf("取消不应再冲刷/交付译文: %+v", got)
	default:
	}
	if llm.callCount() != 0 {
		t.Fatalf("取消后不应调用 LLM，实际 %d 次", llm.callCount())
	}
}

// blockingLLM 故意忽略 ctx，模拟 native/网络调用在停止时仍晚返回成功结果。
type blockingLLM struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockingLLM) Call(context.Context, string) (string, string, string, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return "迟到的译文", "FakeProvider", "fake-model", nil
}

func TestBatcherCancelDuringCallDoesNotDeliverCountOrCache(t *testing.T) {
	llm := &blockingLLM{started: make(chan struct{}), release: make(chan struct{})}
	tr := newTranslator(t, llm, true)
	b := NewBatcher(tr, 5*time.Millisecond, 8)
	src := make(chan domain.Event, 1)
	results := make(chan domain.RenderedMessage, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src <- batchEvent(0, "hello")

	done := make(chan struct{})
	go func() {
		b.Run(ctx, src, results)
		close(done)
	}()
	select {
	case <-llm.started:
	case <-time.After(time.Second):
		t.Fatal("等待批处理进入 LLM 调用超时")
	}
	cancel()
	close(llm.release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("取消后批处理未退出")
	}
	select {
	case got := <-results:
		t.Fatalf("停止期间晚归的结果不应交付: %+v", got)
	default:
	}
	if st := tr.Stats(); st.Translated != 0 || st.Cached != 0 {
		t.Fatalf("取消时晚归结果不应计入成功统计: %+v", st)
	}
	key := tr.cacheKey("hello", tr.targetNow(), tr.llmScope(tr.targetNow()))
	if _, ok := tr.Cache.Get(key); ok {
		t.Fatal("取消时晚归结果不应写入译文缓存")
	}
}
