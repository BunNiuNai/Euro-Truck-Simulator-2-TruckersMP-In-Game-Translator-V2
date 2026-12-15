<script setup lang="ts">
/**
 * 消息列表。
 *
 * 滚动是 WebView 原生能力（ADR-011），不需要自己实现。
 * 新消息到达时自动滚到底部——除非用户已经往上翻了，那时不该把视线拽走。
 */
import { nextTick, ref, watch } from 'vue'
import type { RenderedMessage } from '../api/types'
import MessageItem from './MessageItem.vue'

const props = defineProps<{
  messages: readonly RenderedMessage[]
  showLanguage: boolean
  showOriginal: boolean
  fontSize: number
}>()

const scroller = ref<HTMLElement | null>(null)

/** 用户是否贴着底部。往上翻了就置 false，不再自动滚动。 */
const atBottom = ref(true)

const NEAR_BOTTOM_PX = 24

function onScroll(): void {
  const el = scroller.value
  if (!el) return
  atBottom.value = el.scrollHeight - el.scrollTop - el.clientHeight <= NEAR_BOTTOM_PX
}

// 不能只看 length：列表达到 max_messages 后，每次追加都会同时丢掉最旧一条，
// 长度始终不变；快照替换、裁剪和等长换尾也同样看不见。观察具体 id 序列既能
// 覆盖这些情况，又不会因为译文对象被重新赋值而误触发滚动。
watch(
  () => props.messages.map((m) => m.id).join('\u0000'),
  async () => {
    if (!atBottom.value) return
    await nextTick()
    // DOM 更新前用户可能刚往上翻了，不能在异步回调里重新抢走视线。
    if (!atBottom.value) return
    const el = scroller.value
    if (el) el.scrollTop = el.scrollHeight
  },
)

/** 供右键菜单使用：滚到底部。 */
function scrollToBottom(): void {
  const el = scroller.value
  if (el) el.scrollTop = el.scrollHeight
  atBottom.value = true
}

defineExpose({ scrollToBottom })
</script>

<template>
  <div ref="scroller" class="list" @scroll="onScroll">
    <div v-if="messages.length === 0" class="empty">等待聊天消息…</div>
    <MessageItem
      v-for="m in messages"
      :key="m.id"
      :msg="m"
      :show-language="showLanguage"
      :show-original="showOriginal"
      :font-size="fontSize"
    />
  </div>
</template>

<style scoped>
.list {
  flex: 1 1 auto;
  min-height: 0; /* 没有它，flex 子项不会收缩，滚动条永远不出现 */
  overflow-y: auto;
  overflow-x: hidden;
  padding: 5px 10px 8px;
}

.empty {
  color: var(--text-tertiary);
  text-align: center;
  padding-top: 30px;
  font-size: 11.5px;
  letter-spacing: 0.06em;
  text-shadow: var(--overlay-text-shadow);
}
</style>
