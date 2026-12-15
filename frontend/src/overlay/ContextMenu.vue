<script setup lang="ts">
/**
 * 消息区的右键菜单。
 *
 * V1 overlay.py:344-349 只有两项：`Settings / 设置` 与 `Exit / 退出`（中间一条分隔线）。
 * 这里保持一致——不加 V1 没有的菜单项（首要原则 P1）。
 *
 * 用 DOM 自绘而不是 native 弹出菜单：样式统一、跟随深色主题、中文不会有问题。
 * V1 用的是 tkinter 原生 Menu，视觉上有差异，功能一致。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { clampContextMenuPosition } from './contextMenuGeometry'

const props = defineProps<{
  x: number
  y: number
}>()

const emit = defineEmits<{
  (e: 'settings'): void
  (e: 'exit'): void
  (e: 'close'): void
}>()

/** 与 .ctx-menu 的 min-width 及两项加分隔线的实际高度保持一致 */
const MENU_W = 150
// 四项内边距/两项行高/分隔线与上下边框合计约 79px，给贴底留 1px 余量。
const MENU_H = 80

const menuEl = ref<HTMLElement | null>(null)
const viewport = ref({ width: window.innerWidth, height: window.innerHeight })
let previousFocus: HTMLElement | null = null

function updateViewport(): void {
  viewport.value = { width: window.innerWidth, height: window.innerHeight }
}

/** 菜单不能超出窗口边界，也不能被负坐标推出左上角。 */
const menuStyle = computed(() => {
  const { left, top } = clampContextMenuPosition(
    props.x,
    props.y,
    viewport.value.width,
    viewport.value.height,
    MENU_W,
    MENU_H,
  )
  return {
    left: `${left}px`,
    top: `${top}px`,
  }
})

function menuItems(): HTMLElement[] {
  return Array.from(menuEl.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])
}

function focusItem(index: number): void {
  const items = menuItems()
  if (items.length === 0) return
  const wrapped = ((index % items.length) + items.length) % items.length
  items[wrapped].focus()
}

function onKey(e: KeyboardEvent): void {
  if (e.key !== 'Escape') return
  e.preventDefault()
  e.stopPropagation()
  emit('close')
}

/** 菜单内方向键漫游；Esc 由 window 监听，即使焦点意外移到外面也能关闭。 */
function onMenuKeydown(e: KeyboardEvent): void {
  const items = menuItems()
  if (items.length === 0) return
  const active = items.indexOf(document.activeElement as HTMLElement)

  switch (e.key) {
    case 'ArrowDown':
      e.preventDefault()
      focusItem(active + 1)
      break
    case 'ArrowUp':
      e.preventDefault()
      focusItem(active < 0 ? items.length - 1 : active - 1)
      break
    case 'Home':
      e.preventDefault()
      focusItem(0)
      break
    case 'End':
      e.preventDefault()
      focusItem(items.length - 1)
      break
  }
}

/** 点菜单外面关闭。用捕获阶段，避免被内部元素的 stopPropagation 挡住。 */
function onClickOutside(e: MouseEvent): void {
  const el = e.target as HTMLElement | null
  if (el && el.closest('.ctx-menu')) return
  emit('close')
}

onMounted(() => {
  previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null
  window.addEventListener('keydown', onKey)
  window.addEventListener('mousedown', onClickOutside, true)
  window.addEventListener('resize', updateViewport)
  window.visualViewport?.addEventListener('resize', updateViewport)
  void nextTick(() => focusItem(0))
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('mousedown', onClickOutside, true)
  window.removeEventListener('resize', updateViewport)
  window.visualViewport?.removeEventListener('resize', updateViewport)
  // 关闭后把键盘焦点还给打开菜单前的位置；body 本身不需要恢复。
  const target = previousFocus
  previousFocus = null
  if (target && target !== document.body && target.isConnected) {
    target.focus({ preventScroll: true })
  }
})
</script>

<template>
  <div
    ref="menuEl"
    class="ctx-menu"
    role="menu"
    aria-label="悬浮窗菜单"
    :style="menuStyle"
    @keydown="onMenuKeydown"
    @contextmenu.prevent.stop
  >
    <button type="button" class="item" role="menuitem" @click="emit('settings')">
      Settings / 设置
    </button>
    <div class="divider" role="separator" />
    <button type="button" class="item" role="menuitem" @click="emit('exit')">
      Exit / 退出
    </button>
  </div>
</template>

<style scoped>
.ctx-menu {
  position: fixed;
  z-index: 100;
  min-width: 140px;
  /* ⚠️ 原来写死 #222222：切到浅色主题之后这个菜单还是深色的，
     看起来像「没跟着换主题」。浮出层一律用 token。 */
  background: var(--layer-flyout);
  border: 1px solid var(--overlay-border);
  border-radius: var(--overlay-radius);
  padding: 4px;
  box-shadow:
    0 10px 28px var(--overlay-shadow),
    0 2px 6px rgba(0, 0, 0, 0.16);
}

.item {
  display: block;
  width: 100%;
  text-align: left;
  padding: 6px 11px;
  border-radius: 6px;
  font-weight: 500;
  /* ⚠️ 这里**故意**不做 pt→px 换算。
     菜单其余部分都按 4/3 放大过（V1 是 tkinter 的磅），但 V1 的右键菜单是
     **tk 原生 Menu**，用的是系统菜单字体（9pt ≈ 12px），本来就是 12px。
     跟着放大反而会比系统菜单大一圈，与 V1 的观感不一致。 */
  font-size: 12px;
  color: var(--text);
}

.item:hover,
.item:focus-visible {
  background: var(--accent);
  /* 强调色之上的文字色跟随主题（深色主题的强调色是亮蓝，要用黑字） */
  color: var(--accent-on);
  outline: none;
}

.divider {
  height: 1px;
  background: var(--overlay-panel-border);
  margin: 4px 5px;
}
</style>
