// Package cache LRU 翻译缓存与同文本并发合并。
//
// V1 来源：
//   - LRUCache              translator.py:228~247（容量 1000）
//   - _in_flight / 结果表    translator.py:612~644（_call_api 的请求合并）
//
// 不变量：
//   - LRU 容量 1000，命中后移到队尾，超限淘汰最旧
//   - 同文本合并只对**真正并发**的请求生效；后到的请求不会命中历史结果
//     （V1 的 _in_flight_results 只在等待事件期间被读取）
//   - 等待超时（V1 为 10 秒）后不再等待，自己翻译——绝不因为合并而卡住
package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// ── LRU ──────────────────────────────────────────────────────

// LRU 是容量受限的最近最少使用缓存。对应 V1 的 LRUCache。
type LRU struct {
	mu    sync.Mutex
	max   int
	ll    *list.List // 队尾 = 最近使用，队首 = 最久未用
	items map[string]*list.Element
}

type lruEntry struct{ key, value string }

// NewLRU 创建容量为 max 的缓存（V1 用 1000）。
func NewLRU(max int) *LRU {
	if max <= 0 {
		max = 1
	}
	return &LRU{max: max, ll: list.New(), items: make(map[string]*list.Element, max)}
}

// Get 取缓存并把该键移到队尾。未命中返回 ("", false)。
func (c *LRU) Get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return "", false
	}
	c.ll.MoveToBack(el)
	return el.Value.(*lruEntry).value, true
}

// Put 写入并维护容量上限（超限时淘汰队首）。
func (c *LRU) Put(key, value string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		el.Value.(*lruEntry).value = value
		c.ll.MoveToBack(el)
	} else {
		c.items[key] = c.ll.PushBack(&lruEntry{key, value})
	}
	for c.ll.Len() > c.max {
		oldest := c.ll.Front()
		if oldest == nil {
			break
		}
		c.ll.Remove(oldest)
		delete(c.items, oldest.Value.(*lruEntry).key)
	}
}

// Len 返回当前条目数。
func (c *LRU) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ll.Len()
}

// Clear 清空缓存。
func (c *LRU) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ll.Init()
	c.items = make(map[string]*list.Element, c.max)
}

// ── 同文本并发合并 ────────────────────────────────────────────

// InFlight 把「相同原文的并发请求」合并成一次真实调用。
//
// 对应 V1 的 _in_flight（等待事件）+ _in_flight_results（结果传递）。
type InFlight struct {
	mu         sync.Mutex
	pending    map[string]*flight
	results    map[string]string
	maxResults int
}

// flight 是某一次真实调用的结果信箱。等待者只读自己等待的那一次调用，
// 不再从 key 对应的全局 results 表里取结果：旧 result 不能冒充本次成功。
type flight struct {
	done   chan struct{}
	result string
	value  any
	err    error
}

// NewInFlight 创建合并器。maxResults 对应 V1 的「超过 300 条整体清空」。
func NewInFlight(maxResults int) *InFlight {
	if maxResults <= 0 {
		maxResults = 300
	}
	return &InFlight{
		pending:    map[string]*flight{},
		results:    map[string]string{},
		maxResults: maxResults,
	}
}

// Do 执行 fn，若已有相同 key 的请求在飞则等待其结果。
//
// 返回 shared=true 表示复用了别人刚完成的结果，本次**没有**调用 fn。
// wait 超时或对方失败时，会自己调用 fn（V1 行为：绝不因合并而卡住）。
func (f *InFlight) Do(
	ctx context.Context,
	key string,
	wait time.Duration,
	fn func(context.Context) (string, error),
) (string, bool, error) {
	res, _, shared, err := f.DoValue(ctx, key, wait, func(ctx context.Context) (string, any, error) {
		out, err := fn(ctx)
		return out, nil, err
	})
	return res, shared, err
}

// DoValue 与 Do 相同，但额外把本次调用的元数据（例如实际 Provider/模型）
// 随结果交给所有等待者，避免等待者读取另一个并发请求的全局“最近值”。
func (f *InFlight) DoValue(
	ctx context.Context,
	key string,
	wait time.Duration,
	fn func(context.Context) (string, any, error),
) (string, any, bool, error) {
	f.mu.Lock()
	existing, hasExisting := f.pending[key]
	if hasExisting {
		f.mu.Unlock()
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-existing.done:
			if existing.err == nil {
				return existing.result, existing.value, true, nil
			}
			// 对方失败 -> 本次自己翻译，不能读另一个调用的旧结果。
		case <-timer.C:
			// 等待超时 -> 本次自己翻译，绝不因合并卡住。
		case <-ctx.Done():
			return "", nil, false, ctx.Err()
		}
		res, value, err := f.callDirect(ctx, key, fn)
		return res, value, false, err
	}
	fl := &flight{done: make(chan struct{})}
	f.pending[key] = fl
	f.mu.Unlock()
	res, value, err := f.callOwner(ctx, key, fn, fl)
	return res, value, false, err
}

// callOwner 执行唯一发布到 pending[key] 的调用，并把结果直接交给本次等待者。
func (f *InFlight) callOwner(
	ctx context.Context, key string, fn func(context.Context) (string, any, error), fl *flight,
) (string, any, error) {
	defer func() {
		if r := recover(); r != nil {
			f.finish(key, fl, "", nil, context.Canceled)
			panic(r)
		}
	}()
	res, value, err := fn(ctx)
	f.finish(key, fl, res, value, err)
	if err != nil {
		return "", nil, err
	}
	return res, value, nil
}

// callDirect 是超时/失败后的独立重试，不接管其他调用创建的 pending 条目。
func (f *InFlight) callDirect(
	ctx context.Context, key string, fn func(context.Context) (string, any, error),
) (string, any, error) {
	res, value, err := fn(ctx)
	if err != nil {
		return "", nil, err
	}
	f.mu.Lock()
	f.rememberResult(key, res)
	f.mu.Unlock()
	return res, value, nil
}

func (f *InFlight) finish(key string, fl *flight, res string, value any, err error) {
	f.mu.Lock()
	fl.result, fl.value, fl.err = res, value, err
	if err == nil {
		f.rememberResult(key, res)
	}
	// 只删除自己的信箱；超时的等待者可能已另起一次调用。
	if f.pending[key] == fl {
		delete(f.pending, key)
	}
	close(fl.done)
	f.mu.Unlock()
}

// rememberResult 维护诊断用的有界历史表；它不参与等待者的结果读取。
func (f *InFlight) rememberResult(key, res string) {
	if len(f.results) >= f.maxResults {
		f.results = map[string]string{} // V1：超过 300 条整体清空
	}
	f.results[key] = res
}

// Pending 返回当前在飞请求数，供测试与诊断使用。
func (f *InFlight) Pending() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.pending)
}
