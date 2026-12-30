// 接收方向翻译编排 —— V1 单条消息路径的逐行等价：
//
//	_flush_llm（单条分支）→ _translate_with_mixed_lang → _call_api 的本地部分
//
// 顺序不可变（每个分支都有真实语义）：
//  1. 混合语言拆分：全目标语言 → 原样返回；纯外来 → 整条 callAPI；混合 → 逐片段 callAPI
//  2. callAPI：非文字跳过 → 已是目标语言跳过 → 本地词典拦截 → 同文本合并 → LLM → 后处理
//
// 注意：词典拦截发生在 callAPI 层，因此对混合文本的**外来片段**同样生效
// （V1 行为：如 "你好 wtf" 的 "wtf" 片段会命中词典 → "你好什么鬼"，零 API 调用）。
//
// 批量路径在 batch.go，与这里的单条路径共用 finish()（写缓存与统计只有一处实现）。
package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/BunNiuNai/ets2-translator-v2/backend/internal/cache"
	"github.com/BunNiuNai/ets2-translator-v2/backend/internal/dictionary"
	"github.com/BunNiuNai/ets2-translator-v2/backend/internal/domain"
)

// LLMCaller 是引擎对 LLM 的抽象。
// 真实实现由 internal/providers 提供（竞速/轮转/熔断），
// 另外两个返回值是本次实际生效的 Provider label 与模型名。
type LLMCaller interface {
	Call(ctx context.Context, text string) (translated, provider, model string, err error)
}

// CallResult 是携带缓存维度的调用结果。Cacheable=false 表示这次“成功”只是
// 未配置 Provider 的占位文案，不能当成译文保存。
type CallResult struct {
	Translated string
	Provider   string
	Model      string
	Target     string
	Scope      string
	Cacheable  bool
}

// ScopedLLMCaller 是 LLMCaller 的可选扩展；真实 Provider 适配器实现它，
// 让缓存键涵盖目标语言、启用 Provider、模型与请求配置。
type ScopedLLMCaller interface {
	CallScoped(ctx context.Context, text string) (CallResult, error)
}

// CacheScoper 报告某目标语言下当前请求配置的稳定标识，供查找缓存用。
type CacheScoper interface {
	CacheScope(target string) string
}

// DefaultBatchSeparator 与 V1 translator.py:216 的 BATCH_SEPARATOR 一致。
const DefaultBatchSeparator = "\n---\n"

// inFlightWait 与 V1 translator.py:622 的 `event_to_await.wait(timeout=10.0)` 一致。
const inFlightWait = 10 * time.Second

// CacheSize 与 V1 translator.py 的 CACHE_SIZE 一致。
const CacheSize = 1000

// Translator 是接收方向引擎。
type Translator struct {
	// Target 对应 cfg.target_language
	Target string

	// BatchSeparator 对应 V1 的 BATCH_SEPARATOR（"\n---\n"）。
	// 空字符串按 DefaultBatchSeparator 处理。
	BatchSeparator string

	Dict *dictionary.Dictionary
	LLM  LLMCaller

	// Cache 是翻译结果缓存，对应 V1 translator.py 的 self._cache。
	//
	// key 是**整条原文**，value 是**整条最终译文**——与 V1 完全一致。
	// 不要改成片段级缓存：混合文本的重组语义依赖整条结果。
	// 为 nil 表示不缓存（测试与差分工具用）。
	Cache *cache.LRU

	// InFlight 把同原文的并发请求合并成一次真实调用，
	// 对应 V1 translator.py:612-627 的 _in_flight / _in_flight_results。
	// 为 nil 表示不合并。
	//
	// ⚠️ 它与 Cache 是**两回事**，不要互相替代：
	//   Cache    是「这句以前翻过」——跨时间，存的是最终译文，容量 1000
	//   InFlight 是「这句**此刻**正在翻」——跨并发，存的是给等待者传结果的中转，
	//            超过 300 条整体清空（V1 translator.py:304-307）
	InFlight *cache.InFlight

	// Batch 是批量翻译器（V1 translator.py:354-363 的 0.3 秒聚集窗口）。
	// 为 nil 表示逐条翻译——API 的同步入口与测试都走这条。
	Batch *Batcher

	// OnTranslateFailed 在某条消息翻译失败、界面已回退显示原文时被调用，
	// 参数是（原文, 失败原因）。为 nil 表示不通知。
	//
	// 界面上不再展示失败原因（用户要求「翻不出来就显示原文」），所以原因
	// 只能靠这条回调进日志——否则 Provider 挂了、密钥失效这类问题在界面上
	// 完全看不出来，日志里也查不到。
	OnTranslateFailed func(original, reason string)

	mu    sync.Mutex
	stats domain.Stats

	// lastProvider / lastModel 是**最近一次真实调用**生效的 Provider 与模型，
	// 对应 V1 的 self._last_provider / self._last_model（translator.py:269-270、
	// 写入点 631-632）。合并命中的请求没有自己的 Provider，
	// V1 记日志时取的也是这个全局值，所以这里保持同样的语义。
	lastMu       sync.Mutex
	lastProvider string
	lastModel    string
}

// Stats 返回统计快照。对应 V1 message_types.TranslationStats。
func (t *Translator) Stats() domain.Stats {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stats
}

// ResetStats 清零统计（配置变更后重新计数用）。
func (t *Translator) ResetStats() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stats = domain.Stats{}
}

// ClearCache 清空翻译结果缓存。
//
// 配置变更时**必须**调：没配 Provider 时返回的占位文案「〔未配置 Provider〕」
// 不报错，会被当成正常译文写进缓存（key 是原文）。用户在设置页配好 Key 之后
// 再看同一条消息会走缓存命中、根本到不了 LLM，于是「配了也没用」。
// 换目标语言、换 Provider 之后，旧译文同样不该继续复用。
func (t *Translator) ClearCache() {
	if t.Cache != nil {
		t.Cache.Clear()
	}
}

// Translate 处理**一条**领域事件，返回成品消息。
//
// 这是同步的单条入口：不经过批量窗口，调用方拿到结果才返回。
// API 的 /api/translate 与测试用它；聊天日志那条高频链路走 Batcher，
// 否则同步等待会把 0.3 秒的聚集窗口彻底废掉（循环卡在第一条上，
// 后面几条根本没机会入批）。
func (t *Translator) Translate(ctx context.Context, ev *domain.Event) domain.RenderedMessage {
	if msg, done := t.preTranslate(ev); done {
		return msg
	}
	return t.finish(ev, t.translateOne(ctx, ev.Text))
}

// preTranslate 处理两类「不进批次」的消息，顺序与 V1 消费循环一致：
//  1. 自己的消息：原样输出，计入 self_skipped（translator.py:328-338）
//  2. 翻译结果缓存命中：直接返回，计入 cached（translator.py:340-352）
//
// done=true 表示已经可以直接输出。V1 里这两类都在 `batch.append(msg)` **之前**
// 就 continue 了，所以它们必须绕过批量窗口——放进批次会让它们平白多等 0.3 秒，
// 而且缓存命中的消息根本不该占用批量的 8 个名额。
func (t *Translator) preTranslate(ev *domain.Event) (domain.RenderedMessage, bool) {
	if ev.IsSelf {
		t.mu.Lock()
		t.stats.SelfSkipped++
		t.mu.Unlock()
		return domain.RenderedMessage{
			ID:         ev.ID,
			Speaker:    ev.Speaker,
			Original:   ev.Text,
			Translated: ev.Text,
			Lang:       DetectLanguage(ev.Text),
			Timestamp:  ev.Timestamp,
			IsSelf:     true,
			IsSystem:   ev.IsSystem,
			CacheState: "self_skip",
		}, true
	}

	if t.Cache != nil {
		target := t.targetNow()
		if hit, ok := t.Cache.Get(t.cacheKey(ev.Text, target, t.llmScope(target))); ok {
			t.mu.Lock()
			t.stats.Cached++
			t.mu.Unlock()
			return domain.RenderedMessage{
				ID:         ev.ID,
				Speaker:    ev.Speaker,
				Original:   ev.Text,
				Translated: hit,
				Lang:       DetectLanguage(ev.Text),
				Timestamp:  ev.Timestamp,
				IsSelf:     ev.IsSelf,
				IsSystem:   ev.IsSystem,
				CacheState: "hit",
			}, true
		}
	}
	return domain.RenderedMessage{}, false
}

type translationResult struct {
	text, state, provider, model string
	// target/scope 是产生此结果时的缓存维度；finish 只按这些维度写缓存。
	target, scope string
	cacheable     bool
	failed        bool
}

func (t *Translator) llmScope(target string) string {
	if scoped, ok := t.LLM.(CacheScoper); ok && scoped != nil {
		return scoped.CacheScope(target)
	}
	// 自定义 LLMCaller 没有提供维度时，至少隔离实现类型/实例。
	return fmt.Sprintf("unscoped:%T:%p", t.LLM, t.LLM)
}

func (t *Translator) cacheKey(text, target, scope string) string {
	// 长度前缀避免 scope/target/text 的拼接产生歧义。
	return fmt.Sprintf("%d:%s%d:%s%s", len(scope), scope, len(target), target, text)
}

// finish 把译文组装成成品消息，并计入统计、写入缓存。
//
// 单条路径与批量路径**共用这一处**：两条路都要写缓存、都要计 translated。
// V1 的 _flush_llm 两个分支各写了一遍同样的代码，于是只有其中一边记得写缓存
// 时就会出一半消息永远走不到缓存的怪事——这里刻意不重复。
func (t *Translator) finish(ev *domain.Event, res translationResult) domain.RenderedMessage {
	if !res.failed {
		t.mu.Lock()
		t.stats.Translated++
		t.mu.Unlock()
	}

	// 翻译失败 → 界面直接显示原文，不再显示「[翻译失败] …」。
	//
	// 为什么在 finish 里统一处理：单条、批量整批失败、混合片段失败最终都
	// 经过这里，改一处三条路径同时生效。状态**仍然是 error**：
	//   · 不写缓存（否则 Provider 恢复后同一条消息仍命中失败结果，见 D14）
	//   · 不计入 translated 统计
	//   · 前端据 Translated == Original 判定为普通消息，不用错误样式，
	//     原文行也不会重复显示（MessageItem 的 original !== translated 判断）
	// 失败原因通过 OnTranslateFailed 进日志，界面上看不到。
	if res.state == "error" {
		reason := res.text
		res.text = ev.Text
		res.provider, res.model = "", ""
		res.cacheable = false
		if t.OnTranslateFailed != nil {
			t.OnTranslateFailed(ev.Text, reason)
		}
	}

	// 只缓存完整成功且有真实译文的最终结果。错误、占位文案、混合片段失败、
	// 批量缺项/分隔符回退原文都不能固化，否则故障恢复后仍会命中失败文本。
	if t.Cache != nil && res.cacheable && !res.failed {
		t.Cache.Put(t.cacheKey(ev.Text, res.target, res.scope), res.text)
	}

	if res.provider == "" && res.state == "llm" {
		res.provider, res.model = t.lastUsed()
	}
	return domain.RenderedMessage{
		ID:         ev.ID,
		Speaker:    ev.Speaker,
		Original:   ev.Text,
		Translated: res.text,
		Lang:       DetectLanguage(ev.Text),
		Timestamp:  ev.Timestamp,
		IsSelf:     ev.IsSelf,
		IsSystem:   ev.IsSystem,
		CacheState: res.state,
		Provider:   res.provider,
		Model:      res.model,
	}
}

// SetTarget 在锁保护下切换目标语言。
//
// ⚠️ 不要在运行期直接写 `t.Target = x`。字符串是两个机器字（指针+长度），
// 一边改一边读可能读到「旧指针 + 新长度」这种撕裂值，随后就是越界访问或崩溃。
// 字段保持公开只是为了构造时赋值方便，运行期一律走 SetTarget / targetNow。
func (t *Translator) SetTarget(lang string) {
	t.mu.Lock()
	t.Target = lang
	t.mu.Unlock()
}

// targetNow 读取当前目标语言（与 SetTarget 配对）。
func (t *Translator) targetNow() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Target
}

// TranslateText 是给 api 层用的便捷入口：只关心一段文本，不构造完整事件。
func (t *Translator) TranslateText(text string) domain.RenderedMessage {
	return t.Translate(context.Background(), &domain.Event{Text: text, Origin: "api"})
}

// TargetLanguage 返回目标语言（供 /api/health 与 /api/stats 展示）。
// 方法名不能叫 Target——那与字段 Target 冲突。
func (t *Translator) TargetLanguage() string { return t.targetNow() }

// batchSeparator 返回批量分隔符，未配置时用 V1 的默认值。
func (t *Translator) batchSeparator() string {
	if t.BatchSeparator != "" {
		return t.BatchSeparator
	}
	return DefaultBatchSeparator
}

// noteUsed 记录最近一次真实调用生效的 Provider 与模型。
func (t *Translator) noteUsed(provider, model string) {
	if provider == "" {
		return
	}
	t.lastMu.Lock()
	t.lastProvider, t.lastModel = provider, model
	t.lastMu.Unlock()
}

// lastUsed 读取最近一次真实调用生效的 Provider 与模型。
func (t *Translator) lastUsed() (string, string) {
	t.lastMu.Lock()
	defer t.lastMu.Unlock()
	return t.lastProvider, t.lastModel
}

// translateOne = _translate_with_mixed_lang + _call_api（本地部分）。
//
// 返回值依次是：译文、缓存状态、生效 Provider、生效模型。
// 缓存状态取值：skip_empty / all_target / mixed /
// skip_nontext / skip_target / local_dict / llm / error。
func (t *Translator) translateOne(
	ctx context.Context, text string,
) translationResult {
	if strings.TrimSpace(text) == "" {
		return translationResult{text: text, state: "skip_empty"}
	}

	// 目标语言取一次快照：本函数中间可能被 SetTarget 改掉，而分段、判定、
	// 重组必须用**同一个**目标语言，否则会拼出半新半旧的结果。
	target := t.targetNow()
	scope := t.llmScope(target)

	segments := SplitMixedText(text, target)
	if len(segments) == 0 {
		return translationResult{text: text, state: "skip_empty"}
	}

	var foreign []Segment
	hasTarget := false
	for _, seg := range segments {
		if seg.IsTarget {
			hasTarget = true
		} else {
			foreign = append(foreign, seg)
		}
	}

	if len(foreign) == 0 {
		// 全部已是目标语言——不译（V1 _translate_with_mixed_lang 的纯目标分支）
		return translationResult{text: text, state: "all_target", target: target, scope: scope}
	}

	if !hasTarget {
		// 纯外来——整条走 callAPI
		return t.callAPI(ctx, text)
	}

	// 混合：每个外来片段单独走 callAPI（片段级词典拦截在此生效）
	//
	// V1 translator.py:413-418 在这里 try/except，片段翻译失败就**回退原文片段**。
	// V2 的 callAPI 不抛异常（返回 err.Error() 文本 + "error" 状态），
	// 所以这里要显式判断：否则失败文案会被当成译文嵌进句子中间，
	// 变成「你好 [网络错误] 世界」这种东西。
	translations := make(map[string]string, len(foreign))
	provider, model := "", ""
	cacheable, failed := true, false
	for _, fseg := range foreign {
		stripped := strings.TrimSpace(fseg.Text)
		if stripped == "" {
			translations[fseg.Text] = fseg.Text
			continue
		}
		part := t.callAPI(ctx, stripped)
		if part.state == "error" || part.state == "placeholder" || part.failed {
			translations[fseg.Text] = fseg.Text // V1 fallback to original
			cacheable, failed = false, true
			continue
		}
		if part.provider != "" {
			provider, model = part.provider, part.model
		}
		if part.target != target || part.scope != scope {
			cacheable = false // 翻译期间配置/目标已切走，不用混合快照污染缓存
		}
		translations[fseg.Text] = part.text
	}
	return translationResult{
		text: ReassembleMixed(segments, translations), state: "mixed",
		provider: provider, model: model, target: target, scope: scope,
		cacheable: cacheable, failed: failed,
	}
}

// callAPI = V1 _call_api（translator.py:601-644）。
//
// 顺序不可换：
//  1. _should_skip          —— 非文字 / 已是目标语言，直接原样返回
//  2. 本地词典拦截           —— 俚语/短语命中则零 API 调用
//  3. 同文本并发合并         —— 相同原文的并发请求只真正翻一次
//  4. LLM                   —— Provider 竞速
//  5. 出口后处理            —— 仅单条消息，批量请求跳过
func (t *Translator) callAPI(
	ctx context.Context, text string,
) translationResult {
	target := t.targetNow()
	scope := t.llmScope(target)
	// 1) 跳过：非文字 或 已是目标语言（对应 _should_skip）
	if t.Dict != nil && dictionary.NonTranslatable(text) {
		return translationResult{text: text, state: "skip_nontext", target: target, scope: scope}
	}
	if ShouldSkip(text, target) {
		return translationResult{text: text, state: "skip_target", target: target, scope: scope}
	}

	// 2) 本地词典拦截：俚语/短语直接命中，零 API 调用
	if t.Dict != nil {
		if quick, ok := t.Dict.Lookup(text); ok {
			return translationResult{text: quick, state: "local_dict", target: target, scope: scope, cacheable: true}
		}
	}

	// 3~4) 真实调用。元数据随本次调用返回，超时重试与其他并发请求
	// 不会互相覆盖 Provider/模型/占位标记。
	type callMeta struct {
		provider, model, target, scope string
		cacheable                      bool
	}
	call := func(ctx context.Context) (string, callMeta, error) {
		var out, provider, model, gotScope, gotTarget string
		cacheable := true
		var err error
		if scoped, ok := t.LLM.(ScopedLLMCaller); ok {
			var r CallResult
			r, err = scoped.CallScoped(ctx, text)
			out, provider, model, gotScope, cacheable = r.Translated, r.Provider, r.Model, r.Scope, r.Cacheable
			gotTarget = r.Target
		} else {
			out, provider, model, err = t.LLM.Call(ctx, text)
		}
		if err != nil {
			return "", callMeta{}, err
		}
		if gotScope == "" {
			gotScope = scope
		}
		if gotTarget == "" {
			gotTarget = target
		}
		if !cacheable {
			// 未配置 Provider 的占位输出不是译文，不覆盖“最近使用”、不缓存。
			return out, callMeta{target: gotTarget, scope: gotScope}, nil
		}
		t.noteUsed(provider, model)

		// 出口后处理**只对单条消息**做——V1 translator.py:634 的
		// `if BATCH_SEPARATOR not in text`。
		//
		// 批量请求的整段译文里混着分隔符，在这里补译缩写或保留 @mention
		// 会串到别的消息上（比如把第 3 条的 @名字 挪到第 1 条前面）。
		if !strings.Contains(text, t.batchSeparator()) {
			if t.Dict != nil {
				out = t.Dict.FixLeftoverShorthand(out)
			}
			out = dictionary.PreserveMentionPrefix(text, out)
		}
		return out, callMeta{
			provider: provider, model: model, target: gotTarget, scope: gotScope, cacheable: true,
		}, nil
	}

	var out string
	var err error
	var meta callMeta
	shared := false
	if t.InFlight != nil {
		var raw any
		out, raw, shared, err = t.InFlight.DoValue(
			ctx, t.cacheKey(text, target, scope), inFlightWait,
			func(ctx context.Context) (string, any, error) {
				s, m, err := call(ctx)
				return s, m, err
			},
		)
		if err == nil {
			meta, _ = raw.(callMeta)
		}
	} else {
		out, meta, err = call(ctx)
	}
	if err != nil {
		return translationResult{text: err.Error(), state: "error", target: target, scope: scope, failed: true}
	}
	if !meta.cacheable {
		return translationResult{
			text: out, state: "placeholder", target: meta.target, scope: meta.scope,
			cacheable: false, failed: true,
		}
	}
	return translationResult{
		text: out, state: "llm", provider: meta.provider, model: meta.model,
		target: meta.target, scope: meta.scope, cacheable: !shared,
	}
}
