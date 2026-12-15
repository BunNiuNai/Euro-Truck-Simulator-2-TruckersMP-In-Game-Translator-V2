package task

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// contextAwareSender 和真实 Sender 一样有超时并会监听 ctx，但 native 的
// input.send 没有取消请求。Stop 必须等已发出的序列真正返回，不能靠取消
// Go 侧的 IPC 等待提前放行下一次 Start。
type contextAwareSender struct {
	started chan context.Context
	release chan struct{}
	active  atomic.Int32
}

func (s *contextAwareSender) SendChatMessage(ctx context.Context, text string, _, _ uint32, _ int) error {
	s.active.Add(1)
	defer s.active.Add(-1)
	select {
	case s.started <- ctx:
	default:
	}
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestStopWaitsForInFlightSendInsteadOfCancelingIPC(t *testing.T) {
	sender := &contextAwareSender{started: make(chan context.Context, 1), release: make(chan struct{})}
	released := false
	defer func() {
		if !released {
			close(sender.release)
		}
	}()
	a, _ := fastSender(t, sender, []string{"旧消息"}, 1)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	var sendCtx context.Context
	select {
	case sendCtx = <-sender.started:
	case <-time.After(3 * time.Second):
		t.Fatal("等待在途发送超时")
	}
	if deadline, ok := sendCtx.Deadline(); !ok || time.Until(deadline) > time.Second+100*time.Millisecond {
		t.Fatalf("在途发送应保留 SendTimeout 截止时间，deadline=%v ok=%v", deadline, ok)
	}

	stopDone := make(chan struct{})
	go func() {
		a.Stop()
		close(stopDone)
	}()
	select {
	case <-stopDone:
		t.Fatal("旧广告的发送序列尚未返回，Stop 不能提前放行新会话")
	case <-time.After(30 * time.Millisecond):
	}
	if err := sendCtx.Err(); err != nil {
		t.Fatalf("Stop 取消调度时截断了在途 IPC 等待: %v", err)
	}
	close(sender.release)
	released = true
	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("在途发送真正返回后 Stop 仍未结束")
	}
	if active := sender.active.Load(); active != 0 {
		t.Fatalf("Stop 返回时发送 goroutine 仍活跃: %d", active)
	}
	if st := a.Status(); st.Failed != 0 || st.Sent != 0 {
		t.Fatalf("Stop 后迟到的旧结果不应写入统计: %+v", st)
	}
}

// gatedSender 故意不监听 ctx，验证 Stop 不能在旧发送仍运行时提前返回。
type gatedSender struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *gatedSender) SendChatMessage(context.Context, string, uint32, uint32, int) error {
	s.once.Do(func() { close(s.started) })
	<-s.release
	return nil
}

func TestStopWaitsUntilUncooperativeSendReturns(t *testing.T) {
	sender := &gatedSender{started: make(chan struct{}), release: make(chan struct{})}
	a, _ := fastSender(t, sender, []string{"旧消息"}, 1)
	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-sender.started:
	case <-time.After(3 * time.Second):
		t.Fatal("等待在途发送超时")
	}

	stopDone := make(chan struct{})
	go func() {
		a.Stop()
		close(stopDone)
	}()
	select {
	case <-stopDone:
		close(sender.release)
		t.Fatal("发送尚未返回时 Stop 提前返回")
	case <-time.After(30 * time.Millisecond):
	}
	close(sender.release)
	select {
	case <-stopDone:
	case <-time.After(time.Second):
		t.Fatal("在途发送返回后 Stop 仍不结束")
	}
	if st := a.Status(); st.Sent != 0 || st.Running {
		t.Fatalf("停止期间完成的旧发送不应写入统计，状态 = %+v", st)
	}
}

func TestStopFromStatusCallbackDoesNotSelfDeadlock(t *testing.T) {
	var a *AdSender
	var once sync.Once
	callbackReturned := make(chan struct{})
	a = New(Options{
		Sender: &fakeSender{}, Resolver: fakeResolver{vk: 89}, Hotkey: "y",
		Tick: 5 * time.Millisecond, SendTimeout: time.Second,
		OnStatus: func(Status) {
			once.Do(func() {
				a.Stop()
				close(callbackReturned)
			})
		},
	})
	a.mu.Lock()
	a.messages = []string{"x"}
	a.interval = time.Minute
	a.mu.Unlock()

	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-callbackReturned:
	case <-time.After(time.Second):
		t.Fatal("在 OnStatus 中调用 Stop 自等待死锁")
	}
	waitFor(t, time.Second, "回调内 Stop 生效", func() bool { return !a.Status().Running })
}

func TestOldGenerationStatusCannotOverrideRestartedSender(t *testing.T) {
	var a *AdSender
	entered := make(chan struct{})
	release := make(chan struct{})
	var blockOnce sync.Once
	var restarted atomic.Bool
	var badOldStatus atomic.Bool
	var mu sync.Mutex
	var seen []Status

	a = New(Options{
		Sender: &fakeSender{}, Resolver: fakeResolver{vk: 89}, Hotkey: "y",
		Tick: 5 * time.Millisecond, SendTimeout: time.Second,
		OnStatus: func(st Status) {
			blockOnce.Do(func() {
				close(entered)
				<-release
			})
			mu.Lock()
			seen = append(seen, st)
			mu.Unlock()
			if restarted.Load() && !st.Running {
				badOldStatus.Store(true)
			}
		},
	})
	a.mu.Lock()
	a.messages = []string{"x"}
	a.interval = time.Minute
	a.mu.Unlock()

	if err := a.Start(); err != nil {
		t.Fatalf("第一次 Start: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("旧代次状态回调未进入")
	}
	// notifier 被旧回调卡住；Stop 仍应立即完成并让新会话启动。
	a.Stop()
	restarted.Store(true)
	if err := a.Start(); err != nil {
		t.Fatalf("重启 Start: %v", err)
	}
	defer a.Stop()
	close(release)

	waitFor(t, time.Second, "新代次运行状态送达", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(seen) >= 2 && seen[len(seen)-1].Running
	})
	time.Sleep(20 * time.Millisecond)
	if badOldStatus.Load() {
		t.Fatal("重启后仍收到旧代次的暂停回调，旧状态污染了新会话")
	}
	mu.Lock()
	last := seen[len(seen)-1]
	mu.Unlock()
	if !last.Running {
		t.Fatalf("最终状态应为新代次运行中，实际 %+v", last)
	}
}

func TestStopInvalidatesQueuedRunningStatusesAndStillDeliversStopped(t *testing.T) {
	var a *AdSender
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseNotifier := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNotifier()

	var mu sync.Mutex
	var seen []Status
	a = New(Options{
		Sender: &fakeSender{}, Resolver: fakeResolver{vk: 89}, Hotkey: "y",
		Tick: 5 * time.Millisecond, SendTimeout: time.Second,
		OnStatus: func(st Status) {
			mu.Lock()
			seen = append(seen, st)
			first := len(seen) == 1
			mu.Unlock()
			if first {
				// 模拟 HTTP stop 先响应、而 SSE/OnStatus 的回调线程仍阻塞。
				close(entered)
				<-release
			}
		},
	})
	a.mu.Lock()
	a.messages = []string{"x"}
	a.interval = time.Minute
	a.mu.Unlock()

	if err := a.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("首个运行状态回调未进入")
	}
	a.mu.Lock()
	runGen := a.gen
	a.mu.Unlock()

	// 不只是初始 Start 状态正在回调：还要确保同一运行代次已有 running:true
	// 通知排在阻塞的 notifier 后面，Pre-fix 下它会在 Stop 返回后被发出。
	waitFor(t, time.Second, "同代 running:true 通知进入队列", func() bool {
		a.notifyMu.Lock()
		defer a.notifyMu.Unlock()
		for _, n := range a.notifyQueue {
			if n.gen == runGen && n.status != nil && n.status.Running {
				return true
			}
		}
		return false
	})

	a.Stop()
	if a.Status().Running {
		t.Fatal("Stop 已返回但仍报告 running")
	}
	a.mu.Lock()
	stoppedGen := a.gen
	a.mu.Unlock()
	if stoppedGen == runGen {
		t.Fatalf("Stop 未使旧通知失效: gen=%d", stoppedGen)
	}
	a.notifyMu.Lock()
	queued := append([]adNotification(nil), a.notifyQueue...)
	a.notifyMu.Unlock()
	stoppedQueued := false
	for _, n := range queued {
		if n.gen == stoppedGen && n.status != nil && !n.status.Running {
			stoppedQueued = true
			break
		}
	}
	if !stoppedQueued {
		t.Fatal("最终 stopped 状态没有以新代次排入通知队列")
	}

	releaseNotifier()
	waitFor(t, time.Second, "旧通知处理完且最终 stopped 送达", func() bool {
		a.notifyMu.Lock()
		drained := len(a.notifyQueue) == 0 && !a.notifyRun
		a.notifyMu.Unlock()
		if !drained {
			return false
		}
		mu.Lock()
		defer mu.Unlock()
		return len(seen) >= 2 && !seen[len(seen)-1].Running
	})

	mu.Lock()
	got := append([]Status(nil), seen...)
	mu.Unlock()
	// 只有两件事应该到达 OnStatus：Stop 前已进入回调的初始 running:true，
	// 以及新代次的最终 stopped。故障版本会把中间若干旧 running:true 也送达。
	if len(got) != 2 || !got[0].Running || got[1].Running {
		t.Fatalf("停止后旧 running 通知未失效，OnStatus 收到 %+v", got)
	}
}
