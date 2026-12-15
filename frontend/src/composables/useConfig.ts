/**
 * 配置状态（设置页与悬浮窗共用）。
 *
 * 唯一事实源在 Go：本地只保留一份用于渲染的副本，保存时整体回传。
 *
 * 「脏字段」为什么要按**字段粒度**记：设置窗口与悬浮窗是两个独立窗口、
 * 两个独立 JS 环境，任一窗口保存配置，Go 都广播 config.reloaded 让另一处重拉。
 * 用户在设置窗口改了一半、还没点保存时收到这个事件，若整体覆盖，改动就没了
 * 而且没有任何提示。所以重拉时只让**没被碰过**的字段跟随后端，碰过的保持
 * 用户输入。只记一个「脏/不脏」的布尔是不够的——那不知道哪些字段该保留。
 *
 * 并发规则：
 *   · saveSeq   只允许最新一次保存写回状态（旧保存的 finally 也不能动 saving）；
 *   · epoch     开始 reload / clearDirty（明确放弃）时递增，使在途保存作废；
 *   · fetchToken 只允许最新一次拉取写回状态；
 *   · dataVersion 每次成功应用一份服务器/已确认快照时递增；更早开始的拉取
 *     返回时若发现它已变化，就丢弃这份过期快照（不能覆盖刚保存的值）。
 *   · editVersions 记录每个字段最后一次被 patch 的序号，reload 返回时据此
 *     区分「请求前的旧改动（放弃）」和「请求期间的新编辑（保留）」。
 */
import { computed, readonly, ref } from 'vue'
import { api } from '../api/client'
import type { AppConfig } from '../api/types'
import {
  applySavedConfig,
  mergeAfterReloadConfig,
  mergeDirtyConfig,
} from './configMerge'

const config = ref<AppConfig | null>(null)
const loading = ref(false)
const saving = ref(false)

/**
 * 用户改过、但还没保存的**顶层字段名**。
 *
 * 记录点只有 patchConfig 一处：设置页四个 tab 的全部改动都从那里过，
 * 记在那一处就不必让每个输入控件自己上报字段名——漏一个就是一次静默丢失。
 */
const dirtyKeys = ref<Set<keyof AppConfig>>(new Set())

let saveSeq = 0
let epoch = 0
let fetchToken = 0
let dataVersion = 0
let editCounter = 0
const editVersions = new Map<keyof AppConfig, number>()
let reloadPromise: Promise<void> | null = null

/** 把若干字段标成「用户改过」。 */
function markDirty(keys: Array<keyof AppConfig>): void {
  // 每次**换一个新 Set** 而不是就地 add：就地改依赖 Vue 对集合的埋点，
  // 换引用则是任何读取路径（含 readonly 包装与 computed）都不会漏通知的写法。
  const next = new Set(dirtyKeys.value)
  for (const k of keys) next.add(k)
  dirtyKeys.value = next
}

/**
 * 清空脏标记，并让在途保存作废。
 *
 * 调用方必须在**成功拿到后端配置之后**才调（或者用户明确放弃）。
 * 在途保存若晚于放弃返回，不得再把旧快照写回来。
 */
export function clearDirty(): void {
  dirtyKeys.value = new Set()
  epoch += 1
  saveSeq += 1
  editVersions.clear()
  saving.value = false
}

export function useConfig() {
  return {
    config: readonly(config),
    loading: readonly(loading),
    saving: readonly(saving),
    /** 是否有未保存的改动。设置窗口底部据此显示提示、决定 Save/Cancel 是否可点。 */
    dirty: computed(() => dirtyKeys.value.size > 0),
    /** 脏字段集合（只读）。useTheme 用它判断主题是否已提交，以决定是否写首屏缓存。 */
    dirtyKeys: readonly(dirtyKeys),
    /** 悬浮窗需要的几个展示开关，缺配置时给出与 V1 一致的默认值 */
    display: computed(() => ({
      fontSize: config.value?.font_size ?? 12,
      showLanguage: config.value?.show_language_label ?? false,
      showOriginal: config.value?.show_original_text ?? true,
      sendHotkey: config.value?.send_hotkey ?? 'shift+y',
      maxMessages: config.value?.max_messages ?? 100,
      opacity: config.value?.window_opacity ?? 0.8,
    })),
  }
}

/**
 * 从 Go 重新拉一份配置，**保留**本窗口未保存的改动。
 *
 * ⚠️ 拉回来的不是「后端那份」，而是与用户未保存改动合并后的结果。
 * 请求期间用户继续编辑也没关系：合并用的是返回时的最新本地值，不是发请求时的快照。
 */
export function loadConfig(): Promise<void> {
  // reload 正在进行时，再拉一次只会得到同一个状态；共用它的结果，
  // 同时也能避免普通 load 的 token 把 reload 的丢弃语义挤掉。
  if (reloadPromise) return reloadPromise

  const token = ++fetchToken
  const startVersion = dataVersion
  loading.value = true
  return (async () => {
    try {
      const fresh = await api.getConfig()
      if (token !== fetchToken || startVersion !== dataVersion) return
      const result = mergeDirtyConfig(fresh, config.value, dirtyKeys.value)
      config.value = result.config
      dirtyKeys.value = result.dirty
      dataVersion += 1
    } finally {
      if (token === fetchToken) loading.value = false
    }
  })()
}

/**
 * 从 Go 重新拉一份配置，并**丢弃**本窗口未保存的改动。
 *
 * 只有用户明确说「我不要这些改动了」才走这里：设置窗口的 Cancel / 重新加载。
 * 请求发出**之后**又被编辑的字段仍会保留并继续标脏，不会被这次响应吃掉。
 */
export function reloadConfig(): Promise<void> {
  const token = ++fetchToken
  const startVersion = dataVersion
  const myEpoch = ++epoch
  // 旧的在途保存立即作废：它的成功/失败都不能再写回，也不能重新点亮 saving。
  saveSeq += 1
  saving.value = false
  const startEdit = editCounter
  loading.value = true

  // promise 不能直接自引用（TS2454）；用 ticket 让 finally 能识别「我还是当前 reload」。
  const ticket: { promise: Promise<void> | null } = { promise: null }
  const run: Promise<void> = (async () => {
    try {
      const fresh = await api.getConfig()
      if (token !== fetchToken || startVersion !== dataVersion || myEpoch !== epoch) return
      const edited = new Set<keyof AppConfig>()
      for (const [key, version] of editVersions) {
        if (version > startEdit) edited.add(key)
      }
      const result = mergeAfterReloadConfig(fresh, config.value, edited)
      config.value = result.config
      dirtyKeys.value = result.dirty
      dataVersion += 1
    } finally {
      if (token === fetchToken) loading.value = false
      if (reloadPromise === ticket.promise) reloadPromise = null
    }
  })()
  ticket.promise = run
  reloadPromise = run
  return run
}

export async function saveConfig(next: AppConfig): Promise<void> {
  const token = ++saveSeq
  const myEpoch = epoch
  saving.value = true
  try {
    await api.putConfig(next)
    // 期间发生了 reload / clearDirty / 更新的一次保存：这份结果已经过期。
    if (token !== saveSeq || myEpoch !== epoch) return
    const result = applySavedConfig(next, config.value, dirtyKeys.value)
    config.value = result.config
    dirtyKeys.value = result.dirty
    // 让在更早之前发出的拉取（可能还是旧配置）返回时被丢弃。
    dataVersion += 1
  } finally {
    if (token === saveSeq) saving.value = false
  }
}

/** 就地更新若干字段（设置页表单双向绑定用）。 */
export function patchConfig(patch: Partial<AppConfig>): void {
  if (!config.value) return
  config.value = { ...config.value, ...patch }
  const keys = Object.keys(patch) as Array<keyof AppConfig>
  editCounter += 1
  for (const key of keys) editVersions.set(key, editCounter)
  // 顺手记下被改过的字段名——这就是「脏字段」的唯一登记点。
  markDirty(keys)
}

/** 配置对象本体（保存时用）。 */
export function currentConfig(): AppConfig | null {
  return config.value
}
