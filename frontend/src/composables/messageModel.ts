/**
 * 消息列表的纯函数核心。
 *
 * 这里不依赖 Vue 或浏览器，便于用 Node 内置测试覆盖去重、裁剪、复制和字号规则；
 * useMessages.ts 只负责把这些结果接进 Vue 的响应式状态。
 */
import type { RenderedMessage } from '../api/types'

/** V1 config.json 的 max_messages 默认值 */
export const DEFAULT_MAX_MESSAGES = 100

/** 后端没有可用 Provider 时返回的占位文案，不应被当作真实译文。 */
const PLACEHOLDER_TEXT = '〔未配置 Provider〕'

const LOCAL_BOOT_ID = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
let localSequence = 0

/** 本地记录（Sent/System）的唯一 id；同一页面生命周期内单调递增。 */
export function nextLocalMessageId(): string {
  localSequence += 1
  return `local:${LOCAL_BOOT_ID}:${localSequence.toString(36)}`
}

export function normalizeMaxMessages(value: number): number {
  if (!Number.isFinite(value) || value < 1) return DEFAULT_MAX_MESSAGES
  return Math.floor(value)
}

/** 超出上限时从头部丢弃，保留最近的消息。不做原地修改。 */
export function trimMessages(list: RenderedMessage[], maxMessages: number): RenderedMessage[] {
  const limit = normalizeMaxMessages(maxMessages)
  return list.length > limit ? list.slice(list.length - limit) : list
}

/**
 * 追加一条消息，按完整 id 集合去重，并在返回前立即裁剪。
 *
 * 返回原数组引用表示“没有变化”，调用方据此避免无意义的状态赋值。
 * 空 id 的入站消息在这里补一个唯一本地 id；已有 id 的消息保持原样。
 */
export function appendUniqueMessage(
  list: RenderedMessage[],
  msg: RenderedMessage,
  maxMessages: number,
): RenderedMessage[] {
  const incoming = msg.id ? msg : { ...msg, id: nextLocalMessageId() }
  if (list.some((m) => m.id === incoming.id)) return list
  return trimMessages([...list, incoming], maxMessages)
}

/**
 * 把快照合并进当前列表，只补缺、不覆盖已有条目。
 *
 * 快照本身也按 id 去重；没有 id 的快照条目无法跨多次 resync 稳定识别，跳过，
 * 避免每轮都重复插入。合并完成立即裁剪到上限。
 *
 * 返回原数组引用表示“没有变化”。preRequest 是请求发出前已在列表里的对象引用；
 * 它和快照位次共同决定缺失条目应插入的锚点（详见 useMessages.ts 的说明）。
 */
export function mergeMessageSnapshot(
  current: RenderedMessage[],
  snapshot: readonly RenderedMessage[],
  preRequest: ReadonlySet<RenderedMessage>,
  maxMessages: number,
): RenderedMessage[] {
  if (snapshot.length === 0) return current

  const uniqueSnapshot: RenderedMessage[] = []
  const snapshotIds = new Set<string>()
  for (const msg of snapshot) {
    if (!msg.id || snapshotIds.has(msg.id)) continue
    snapshotIds.add(msg.id)
    uniqueSnapshot.push(msg)
  }
  if (uniqueSnapshot.length === 0) return current

  if (current.length === 0) {
    return trimMessages(uniqueSnapshot.slice(), maxMessages)
  }

  const order = new Map<string, number>()
  uniqueSnapshot.forEach((msg, index) => order.set(msg.id, index))

  const seen = new Set<string>()
  for (const msg of current) if (msg.id) seen.add(msg.id)

  const merged = current.slice()
  let inserted = 0

  uniqueSnapshot.forEach((msg, k) => {
    if (seen.has(msg.id)) return

    let at = merged.length
    for (let i = 0; i < merged.length; i++) {
      const m = merged[i]
      const pos = order.get(m.id)
      // 锚点只能有两种：
      //   · 也在快照里、位次比当前条更靠后；
      //   · 不在快照里、但快照请求发出之后才进的列表（本地 Sent/System 或新 SSE）。
      // 请求前就在、却不在快照里的条目只能是比快照窗口更旧，不能当“更新”的锚点。
      if ((pos !== undefined && pos > k) || (pos === undefined && !preRequest.has(m))) {
        at = i
        break
      }
    }

    merged.splice(at, 0, msg)
    seen.add(msg.id)
    inserted += 1
  })

  if (inserted === 0) return current
  return trimMessages(merged, maxMessages)
}

function hasUsableText(text: string): boolean {
  const trimmed = text.trim()
  return trimmed !== '' && trimmed !== PLACEHOLDER_TEXT
}

/**
 * 一条消息可复制的内容：优先真实译文，其次原文。
 *
 * 排除本地 Sent/System、后端诊断消息（同样带 isSelf）、占位译文和错误文案；
 * 自动翻译跳过/空译文/错误时回退到原文。仅有空白的内容不算可复制内容。
 */
export function copyTextForMessage(msg: RenderedMessage): string {
  if (msg.isSelf || msg.isSystem) return ''
  if (msg.speaker === 'System' || msg.speaker === '(Sent)') return ''
  if (msg.cacheState === 'self_skip') return ''

  const translationIsReal =
    hasUsableText(msg.translated) &&
    msg.cacheState !== 'error' &&
    msg.errCode === '' &&
    msg.provider !== 'STUB'
  if (translationIsReal) return msg.translated

  return hasUsableText(msg.original) ? msg.original : ''
}

/** 取最新一条可真正复制的译文/原文；末尾的占位、空内容或本地记录不会挡住更早的有效消息。 */
export function lastCopyableText(messages: readonly RenderedMessage[]): string {
  for (let i = messages.length - 1; i >= 0; i--) {
    const text = copyTextForMessage(messages[i])
    if (text !== '') return text
  }
  return ''
}

function validFontSize(fontSize: number): number {
  return Number.isFinite(fontSize) && fontSize > 0 ? fontSize : 12
}

/** V1 的 font_size 是磅值；在 96dpi 下换算成 CSS px。 */
export function fontSizeToPx(fontSize: number): string {
  return `${Math.round((validFontSize(fontSize) * 4) / 3)}px`
}

export interface MessageSizes {
  player: string
  body: string
  system: string
  original: string
  timestamp: string
}

/** 以基准字号为阶梯生成各层字号；非法配置值回退到 12pt，保证 CSS 不出现 NaNpx。 */
export function messageSizes(fontSize: number): MessageSizes {
  const fs = validFontSize(fontSize)
  return {
    player: fontSizeToPx(fs),
    body: fontSizeToPx(fs),
    system: fontSizeToPx(Math.max(8, fs - 1)),
    original: fontSizeToPx(Math.max(8, fs - 2)),
    timestamp: fontSizeToPx(Math.max(8, fs - 1)),
  }
}

/** 编辑器/列表的正文显示：空译文中文化时回退原文，避免整行空白。 */
export function messageBodyText(msg: RenderedMessage): string {
  if (msg.translated.trim() !== '') return msg.translated
  return msg.original
}

/**
 * 错误判定优先用后端明确状态；只有老后端缺少 cacheState 时才保留“以 [ 开头”的启发式。
 * 正常译文即使以 [ 开头也不会被误染成红色。
 */
export function isErrorMessage(msg: RenderedMessage): boolean {
  if (msg.translated === msg.original) return false
  if (msg.errCode !== '') return true
  if (msg.cacheState !== '') return msg.cacheState === 'error'
  return msg.translated.startsWith('[')
}
