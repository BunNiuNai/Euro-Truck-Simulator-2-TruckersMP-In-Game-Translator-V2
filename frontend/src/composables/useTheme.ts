/**
 * 主题：深色 / 浅色 / 跟随系统；强调色也在这里统一同步。
 *
 * **V2 新增功能**（V1 没有主题概念：悬浮窗写死深色、设置页另有一套 VS Code
 * 配色，见缺陷 D1）。取值与 Win11 的「个性化 → 颜色 → 选择模式」一致。
 *
 * 与 native 的配合：窗口的 Mica/Acrylic 材质有深浅之分，而 native 侧的
 * `DWMWA_USE_IMMERSIVE_DARK_MODE` 原本硬编码为深色。浅色主题下必须让
 * native 也切过去，否则会出现「浅色内容 + 深色材质」的错配。
 * 这条链路是：配置 → Go → IPC `display.create` 的 dark 字段 → native。
 *
 * 两个窗口是独立的 JS 环境，各自应用各自的主题；同步靠 SSE 的
 * config.reloaded（见 useConfig 的 watch）。本模块在 main.ts 中被导入，
 * 所以设置页与悬浮窗都会应用主题、透明度与强调色，不依赖设置页是否打开。
 */
import { computed, readonly, ref, watch } from 'vue'
import { useConfig } from './useConfig'
import { accentCssVars, accentScale } from './themeColor'

export type ThemeMode = 'dark' | 'light' | 'system'
export type ResolvedTheme = 'dark' | 'light'

/** 配置里的取值可能是任意字符串，收敛到合法集合 */
function normalizeMode(raw: unknown): ThemeMode {
  return raw === 'light' || raw === 'system' || raw === 'dark' ? raw : 'dark'
}

function normalizeOpacity(raw: unknown): number {
  const n = typeof raw === 'number' ? raw : Number(raw)
  return Number.isFinite(n) ? Math.min(1, Math.max(0.2, n)) : 0.85
}

const media = window.matchMedia('(prefers-color-scheme: light)')

/** localStorage 键。两个窗口同源（都由 Go 提供），因此这份缓存是共享的。 */
const STORAGE_KEY = 'ets2-theme'

/** 读缓存的主题。index.html 的内联脚本用同一份值做首屏防闪烁。 */
function readCached(): ThemeMode | null {
  try {
    const v = localStorage.getItem(STORAGE_KEY)
    return v === 'light' || v === 'dark' || v === 'system' ? v : null
  } catch {
    return null // 隐私模式下 localStorage 可能抛异常
  }
}

function writeCached(m: ThemeMode): void {
  try {
    localStorage.setItem(STORAGE_KEY, m)
  } catch {
    /* 写不进去不影响本次会话 */
  }
}

/** 已提交的（本地配置里的）主题。预览另用 previewMode，不污染这份值。 */
const mode = ref<ThemeMode>(readCached() ?? 'dark')
const systemTheme = ref<ResolvedTheme>(media.matches ? 'light' : 'dark')
/** 预览覆盖：主题与不透明度。配置变化（保存/重载/取消）时清除。 */
const previewMode = ref<ThemeMode | null>(null)
const previewOpacity = ref<number | null>(null)
/** 配置里的不透明度（已规范化） */
const committedOpacity = ref(0.85)

/** 当前实际生效的主题（把 system 解析成具体的深/浅，叠加上预览）。 */
const resolved = computed<ResolvedTheme>(() => {
  const active = previewMode.value ?? mode.value
  return active === 'system' ? systemTheme.value : active
})

const effectiveOpacity = computed(() => previewOpacity.value ?? committedOpacity.value)

/** 把结果写到 <html data-theme>，CSS 变量据此切换。 */
watch(
  resolved,
  (t) => {
    document.documentElement.dataset.theme = t
  },
  { immediate: true },
)

watch(
  effectiveOpacity,
  (v) => {
    document.documentElement.style.setProperty('--window-alpha', v.toFixed(2))
  },
  { immediate: true },
)

// 跟随系统时，系统切换要即时反映（Win11 里切模式，应用是立刻变的）
media.addEventListener('change', (e) => {
  systemTheme.value = e.matches ? 'light' : 'dark'
})

/** 强调色令牌。非法配置要移除内联值，交还给 tokens.css 的默认色阶。 */
const ACCENT_VARS = ['--accent', '--accent-hover', '--accent-pressed', '--accent-on'] as const

function applyAccent(raw: unknown): void {
  const style = document.documentElement.style
  const scale = accentScale(raw)
  if (!scale) {
    for (const name of ACCENT_VARS) style.removeProperty(name)
    return
  }
  const vars = accentCssVars(scale)
  for (const name of ACCENT_VARS) style.setProperty(name, vars[name])
}

const { config, dirtyKeys } = useConfig()

/**
 * 从配置同步主题 / 不透明度 / 强调色。
 * 放在 watch 里而不是只在挂载时调用一次：另一个窗口改了配置会通过 SSE
 * 触发 config.reloaded → useConfig 重新拉取 → 这里自动跟上。
 */
watch(
  config,
  (c) => {
    if (!c) return
    mode.value = normalizeMode(c.theme)
    committedOpacity.value = normalizeOpacity(c.window_opacity)
    // 保存成功、重载（含取消）都会换一份 config 对象：预览到此结束，
    // 显示回到配置所描述的状态。
    previewMode.value = null
    previewOpacity.value = null
    applyAccent(c.accent_color)
    if (!dirtyKeys.value.has('theme')) writeCached(mode.value)
  },
  { immediate: true },
)

/**
 * 主题缓存只记录「已提交」的值：主题字段仍是脏的（刚点了另一张主题卡，
 * 尚未保存）时不写 localStorage；取消 / 保存成功后由这里补写。
 * 这样即便用户预览后直接关闭窗口，下次启动的首屏缓存仍与磁盘配置一致。
 */
watch(
  dirtyKeys,
  () => {
    if (!dirtyKeys.value.has('theme')) writeCached(mode.value)
  },
)

export function useTheme() {
  return {
    mode: readonly(mode),
    resolved: readonly(resolved),
  }
}

/**
 * 供设置页预览用：立即应用但**不写配置、不写 localStorage**。
 * 设置页随后用 patchConfig 写入本地（脏）配置，保存后才会落盘；
 * 取消或 config.reloaded 使配置回滚时，watch(config) 会清掉预览。
 */
export function previewTheme(next: ThemeMode, opacity?: number): void {
  previewMode.value = normalizeMode(next)
  if (opacity !== undefined) previewOpacity.value = normalizeOpacity(opacity)
}
