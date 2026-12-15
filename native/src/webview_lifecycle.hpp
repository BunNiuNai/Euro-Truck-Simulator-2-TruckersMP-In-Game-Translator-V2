// WebView2 异步续作与可见性协调的纯逻辑。
//
// 这里刻意不依赖 COM / windows.h：真正的回调仍在 webview.cpp 的 STA 主线程上执行，
// 但“这个完成通知还属不属于当前这次尝试”必须是可单测的。
#ifndef TN_WEBVIEW_LIFECYCLE_HPP
#define TN_WEBVIEW_LIFECYCLE_HPP

#include <cstdint>

namespace tn {

// 一次异步创建只能完成一次。begin() 开启新一代并让此前未完成的 token 失效；
// cancel() 主动作废旧 token；finish() 只接受当前代并且只成功一次。
// 调用方必须始终在拥有 Impl 的同一个 UI 线程使用它（不加锁）。
class WebViewAsyncToken {
public:
    std::uint64_t begin() {
        pending_ = true;
        return ++generation_;
    }

    void cancel() {
        pending_ = false;
        ++generation_;
    }

    bool current(std::uint64_t token) const {
        return pending_ && token == generation_;
    }

    bool finish(std::uint64_t token) {
        if (!current(token)) return false;
        pending_ = false;
        return true;
    }

    bool pending() const { return pending_; }
    std::uint64_t generation() const { return generation_; }

private:
    std::uint64_t generation_ = 0;
    bool pending_ = false;
};

// WebView2 的可见性 = 上层希望它显示，且父窗口确实可见。
// 页面不能因为显示请求比窗口显示早到（或控制器异步完成得晚）而永久藏在后台。
inline bool webViewShouldBeVisible(bool requested, bool windowVisible) {
    return requested && windowVisible;
}

}  // namespace tn

#endif  // TN_WEBVIEW_LIFECYCLE_HPP
