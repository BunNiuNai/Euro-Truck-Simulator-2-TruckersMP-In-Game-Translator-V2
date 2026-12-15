import assert from 'node:assert/strict'
import test from 'node:test'
import type { RenderedMessage } from '../src/api/types.ts'
import {
  appendUniqueMessage,
  copyTextForMessage,
  fontSizeToPx,
  isErrorMessage,
  lastCopyableText,
  mergeMessageSnapshot,
  messageBodyText,
  messageSizes,
  nextLocalMessageId,
  trimMessages,
} from '../src/composables/messageModel.ts'

function msg(id: string, overrides: Partial<RenderedMessage> = {}): RenderedMessage {
  return {
    id,
    speaker: 'Alice',
    original: `orig-${id}`,
    translated: `trans-${id}`,
    lang: 'en',
    timestamp: '12:00:00',
    isSelf: false,
    isSystem: false,
    provider: 'TestProvider',
    model: 'test-model',
    cacheState: 'llm',
    latencyMs: 10,
    errCode: '',
    ...overrides,
  }
}

const ids = (list: readonly RenderedMessage[]): string[] => list.map((m) => m.id)

test('local ids are unique across repeated Sent/System creation', () => {
  const generated = Array.from({ length: 50 }, () => nextLocalMessageId())
  assert.equal(new Set(generated).size, generated.length)
  for (const id of generated) assert.match(id, /^local:/)
})

test('append deduplicates against every existing id, not only the tail', () => {
  const a = msg('a')
  const b = msg('b')
  const c = msg('c')
  const current = [a, b, c]

  assert.equal(appendUniqueMessage(current, msg('b'), 10), current)
  assert.equal(appendUniqueMessage(current, msg('a'), 10), current)
})

test('append assigns unique ids to id-less messages instead of colliding empty ids', () => {
  const first = appendUniqueMessage([], msg('', { speaker: '(Sent)', isSelf: true }), 10)
  const second = appendUniqueMessage(first, msg('', { speaker: '(Sent)', isSelf: true }), 10)

  assert.equal(first.length, 1)
  assert.equal(second.length, 2)
  assert.ok(first[0].id)
  assert.ok(second[1].id)
  assert.notEqual(first[0].id, second[1].id)
})

test('append trims immediately at the limit and returns a new array even when length is unchanged', () => {
  const a = msg('a')
  const b = msg('b')
  const c = msg('c')
  const atLimit = [a, b]
  const next = appendUniqueMessage(atLimit, c, 2)

  assert.deepEqual(ids(next), ['b', 'c'])
  assert.deepEqual(ids(atLimit), ['a', 'b'])
  assert.notEqual(next, atLimit)
  assert.equal(next.length, atLimit.length)
})

test('trimMessages keeps the most recent messages and does not mutate its input', () => {
  const current = [msg('a'), msg('b'), msg('c'), msg('d')]
  const trimmed = trimMessages(current, 2)

  assert.deepEqual(ids(trimmed), ['c', 'd'])
  assert.deepEqual(ids(current), ['a', 'b', 'c', 'd'])
  assert.equal(trimMessages(current, 4), current)
})

test('empty snapshot and already-covered snapshot leave the current array untouched', () => {
  const current = [msg('m1'), msg('m2')]
  const preRequest = new Set(current)

  assert.equal(mergeMessageSnapshot(current, [], preRequest, 100), current)
  assert.equal(mergeMessageSnapshot(current, [msg('m1'), msg('m2')], preRequest, 100), current)
})

test('initial snapshot is deduplicated by id and id-less entries are skipped', () => {
  const snapshot = [msg('a'), msg('a'), msg('b'), msg('')]
  const merged = mergeMessageSnapshot([], snapshot, new Set(), 100)
  assert.deepEqual(ids(merged), ['a', 'b'])
})

test('gap backfill uses snapshot position, not id or arrival order', () => {
  const current = [msg('m100'), msg('m108')]
  const snapshot = [msg('m100'), msg('m101'), msg('m102'), msg('m108')]
  const merged = mergeMessageSnapshot(current, snapshot, new Set(current), 100)

  assert.deepEqual(ids(merged), ['m100', 'm101', 'm102', 'm108'])
  assert.deepEqual(ids(current), ['m100', 'm108'])
})

test('messages received after the snapshot request stay after the backfilled gap', () => {
  const early = msg('m100')
  const late = msg('m108')
  const current = [early, late]
  const snapshot = [msg('m101'), msg('m102'), msg('m108')]
  const merged = mergeMessageSnapshot(current, snapshot, new Set([early]), 100)

  assert.deepEqual(ids(merged), ['m100', 'm101', 'm102', 'm108'])
})

test('local Sent created after the request anchors snapshots older than it', () => {
  const m100 = msg('m100')
  const localSent = msg('local:test:1', { speaker: '(Sent)', isSelf: true })
  const current = [m100, localSent]
  const snapshot = [msg('m100'), msg('m101')]
  const merged = mergeMessageSnapshot(current, snapshot, new Set([m100]), 100)

  assert.deepEqual(ids(merged), ['m100', 'm101', localSent.id])
})

test('backfill and limit trimming happen together, retaining the newest window', () => {
  const m100 = msg('m100')
  const m108 = msg('m108')
  const current = [m100, m108]
  const snapshot = ['m101', 'm102', 'm103', 'm104', 'm108'].map((id) => msg(id))
  const merged = mergeMessageSnapshot(current, snapshot, new Set(current), 3)

  assert.deepEqual(ids(merged), ['m103', 'm104', 'm108'])
})

test('duplicate snapshot ids are skipped even when they differ from current', () => {
  const current = [msg('m1')]
  const snapshot = [msg('m2', { translated: 'first' }), msg('m2', { translated: 'second' })]
  const merged = mergeMessageSnapshot(current, snapshot, new Set(current), 100)

  assert.deepEqual(ids(merged), ['m1', 'm2'])
  assert.equal(merged[1].translated, 'first')
})

test('copy skips local Sent/System and backend diagnostic self messages', () => {
  const sent = msg('local:sent', { speaker: '(Sent)', isSelf: true, translated: '发送的中文' })
  const localSystem = msg('local:sys', { isSelf: true, isSystem: true, translated: '失败原因' })
  const backendDiagnostic = msg('sys-1', {
    speaker: 'System',
    isSelf: true,
    original: 'API 连通性测试',
    translated: '全部通过',
  })
  const ownChat = msg('own', { isSelf: true, translated: '自己的聊天', cacheState: 'self_skip' })

  for (const candidate of [sent, localSystem, backendDiagnostic, ownChat]) {
    assert.equal(copyTextForMessage(candidate), '')
  }
  assert.equal(lastCopyableText([sent, localSystem, backendDiagnostic, ownChat]), '')
})

test('copy picks the newest real translation, even if Sent/System arrive after it', () => {
  const first = msg('1', { translated: '第一条译文' })
  const second = msg('2', { translated: '最新真实译文' })
  const sent = msg('local:3', { speaker: '(Sent)', isSelf: true, translated: '刚发的' })
  const system = msg('local:4', { isSelf: true, isSystem: true, translated: '发送翻译失败' })

  assert.equal(lastCopyableText([first, second, sent, system]), '最新真实译文')
})

test('copy falls back to original for empty, placeholder and error translations', () => {
  assert.equal(copyTextForMessage(msg('1', { translated: '', original: 'hello' })), 'hello')
  assert.equal(copyTextForMessage(msg('1', { translated: '   ', original: 'hello' })), 'hello')
  assert.equal(
    copyTextForMessage(
      msg('1', { translated: '〔未配置 Provider〕', original: 'hello', provider: 'STUB' }),
    ),
    'hello',
  )
  assert.equal(
    copyTextForMessage(
      msg('1', { translated: '[网络错误] timeout', original: 'hello', cacheState: 'error' }),
    ),
    'hello',
  )
})

test('copy ignores trailing blank/skip messages and never returns whitespace', () => {
  const valid = msg('1', { translated: '可复制' })
  const blank = msg('2', {
    translated: '',
    original: '   ',
    cacheState: 'skip_empty',
  })
  assert.equal(lastCopyableText([valid, blank]), '可复制')
  assert.equal(lastCopyableText([blank]), '')
  assert.equal(lastCopyableText([]), '')
})

test('body text falls back only when the translation is blank', () => {
  assert.equal(messageBodyText(msg('1', { translated: '', original: 'original' })), 'original')
  assert.equal(messageBodyText(msg('1', { translated: '  \n', original: 'original' })), 'original')
  assert.equal(messageBodyText(msg('1', { translated: '译文', original: 'original' })), '译文')
})

test('error detection prefers backend state and avoids flagging bracketed real translations', () => {
  assert.equal(isErrorMessage(msg('1', { cacheState: 'error', translated: '[网络错误] x' })), true)
  assert.equal(isErrorMessage(msg('1', { cacheState: 'llm', translated: '[笑声] haha' })), false)
  assert.equal(isErrorMessage(msg('1', { cacheState: '', translated: '[网络错误] x' })), true)
  assert.equal(isErrorMessage(msg('1', { cacheState: 'error', translated: 'same', original: 'same' })), false)
  assert.equal(isErrorMessage(msg('1', { errCode: 'E_FAIL', translated: '错误', original: 'x' })), true)
})

test('font sizes convert pt to px and invalid config falls back to 12pt', () => {
  assert.equal(fontSizeToPx(12), '16px')
  assert.equal(fontSizeToPx(Number.NaN), '16px')
  assert.equal(fontSizeToPx(0), '16px')
  assert.deepEqual(messageSizes(12), {
    player: '16px',
    body: '16px',
    system: '15px',
    original: '13px',
    timestamp: '15px',
  })
  assert.deepEqual(messageSizes(Number.POSITIVE_INFINITY), messageSizes(12))
})
