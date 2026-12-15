import assert from 'node:assert/strict'
import test from 'node:test'
import type { Provider } from '../src/api/types.ts'
import { buildEndpoint } from '../src/settings/endpoint.ts'
import { appendLogLine, capLogs, MAX_LOG_LINES, mergeLogSnapshot } from '../src/settings/logsBuffer.ts'
import {
  createProviderKeyRegistry,
  isActiveModelRequest,
  modelRequestSignature,
  pruneStaleModelRequests,
  PROVIDER_KEY,
  type KeyedProvider,
  type ModelRequestTicket,
} from '../src/settings/providerIdentity.ts'

test('buildEndpoint keeps Anthropic on /v1/messages with or without a version segment', () => {
  assert.equal(buildEndpoint({ endpoint: 'https://api.anthropic.com', apiFormat: 'anthropic' }), 'https://api.anthropic.com/v1/messages')
  assert.equal(buildEndpoint({ endpoint: 'https://api.anthropic.com/', apiFormat: 'anthropic' }), 'https://api.anthropic.com/v1/messages')
  assert.equal(buildEndpoint({ endpoint: 'https://api.anthropic.com/v1', apiFormat: 'anthropic' }), 'https://api.anthropic.com/v1/messages')
  assert.equal(buildEndpoint({ endpoint: 'https://proxy.example.com/anthropic/v2/', apiFormat: 'anthropic' }), 'https://proxy.example.com/anthropic/v2/messages')
  // already-complete URLs are left untouched
  assert.equal(buildEndpoint({ endpoint: 'https://api.anthropic.com/v1/messages', apiFormat: 'anthropic' }), 'https://api.anthropic.com/v1/messages')
  assert.equal(buildEndpoint({ endpoint: 'https://api.anthropic.com/v1/messages/', apiFormat: 'anthropic' }), 'https://api.anthropic.com/v1/messages')
})

test('buildEndpoint fixes duplicate versions for versioned OpenAI-compatible bases', () => {
  assert.equal(buildEndpoint({ endpoint: 'https://open.bigmodel.cn/api/paas/v4', apiFormat: 'openai' }), 'https://open.bigmodel.cn/api/paas/v4/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://ark.cn-beijing.volces.com/api/v3', apiFormat: 'openai' }), 'https://ark.cn-beijing.volces.com/api/v3/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://example.com/api/v2/', apiFormat: 'openai' }), 'https://example.com/api/v2/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://example.com/v1beta', apiFormat: 'openai' }), 'https://example.com/v1beta/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://api.deepseek.com', apiFormat: 'openai' }), 'https://api.deepseek.com/v1/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://openrouter.ai/api/v1', apiFormat: 'openai' }), 'https://openrouter.ai/api/v1/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://api.example.com/v1/chat/completions', apiFormat: 'openai' }), 'https://api.example.com/v1/chat/completions')
  assert.equal(buildEndpoint({ endpoint: 'https://api.example.com/v1/chat/completions/', apiFormat: 'openai' }), 'https://api.example.com/v1/chat/completions')
  assert.equal(buildEndpoint({ endpoint: '', apiFormat: 'openai' }), '')
  assert.equal(buildEndpoint({ endpoint: '   ', apiFormat: 'anthropic' }), '')
})

test('buildEndpoint does not mistake a version-like host label for a path segment', () => {
  // "v1" appears in the hostname only; the path has no version and must get /v1/chat/completions.
  assert.equal(buildEndpoint({ endpoint: 'https://v1.example.com', apiFormat: 'openai' }), 'https://v1.example.com/v1/chat/completions')
})

function provider(id: string): Provider {
  return {
    id,
    label: id,
    endpoint: '',
    api_key: '',
    model: '',
    enabled: true,
    preset_id: '',
    icon: '',
    api_format: 'openai',
    weight: 0,
    extra_headers: {},
    extra_body: {},
    timeout: 0,
  }
}

test('provider identity survives edits ({...p}) but not deletion/reload-created clones', () => {
  const keys = createProviderKeyRegistry()
  const a = provider('a')
  const b = provider('b')
  const ka = keys.ensure(a)
  const kb = keys.ensure(b)
  assert.notEqual(ka, kb)
  assert.equal(keys.peek(a), ka)
  assert.equal(keys.ensure(a), ka)

  // Editing a provider replaces the object via spread; the identity must follow it.
  const edited: Provider = { ...a, endpoint: 'https://new.example.com', model: 'm' }
  assert.equal(keys.ensure(edited), ka)
  assert.equal(keys.peek(edited), ka)

  // Switching order does not change identity of the objects themselves.
  const reordered = [b, edited]
  assert.deepEqual(reordered.map((p) => keys.peek(p)), [kb, ka])

  // A brand-new object at the same position (config.reloaded / re-add) gets a new identity.
  const replacement = provider('a')
  assert.equal(keys.ensure(replacement), kb + 1)
  assert.notEqual(keys.peek(replacement), ka)

  // JSON round-trip drops the Symbol, exactly like loading a fresh config.
  const roundTripped = JSON.parse(JSON.stringify(edited)) as Provider
  assert.equal((roundTripped as KeyedProvider)[PROVIDER_KEY], undefined)
  assert.notEqual(keys.ensure(roundTripped), ka)
})

test('provider identity is a non-enumerable-in-JSON Symbol and does not leak into the payload', () => {
  const keys = createProviderKeyRegistry()
  const a = provider('a')
  keys.ensure(a)
  const text = JSON.stringify(a)
  assert.ok(!text.includes('translator.providerKey'))
  assert.deepEqual(Object.keys(JSON.parse(text) as object).sort(), [
    'api_format',
    'api_key',
    'enabled',
    'endpoint',
    'extra_body',
    'extra_headers',
    'icon',
    'id',
    'label',
    'model',
    'preset_id',
    'timeout',
    'weight',
  ])
  // spread copies enumerable Symbol keys (that is how identity survives edits)
  assert.equal(({ ...a } as KeyedProvider)[PROVIDER_KEY], keys.peek(a))
})

test('modelRequestSignature tracks endpoint/api key/format while ignoring presentation edits', () => {
  const base: Provider = {
    ...provider('a'),
    endpoint: 'https://old.example.com/v1',
    api_key: 'secret-1',
    api_format: 'openai',
    timeout: 15,
  }
  const original = modelRequestSignature(base)
  // Fields that do not affect a model-list request must not invalidate it.
  assert.equal(
    modelRequestSignature({ ...base, label: '改个名字', model: 'other-model', enabled: false, weight: 9 }),
    original,
  )
  // Every request-relevant field change must produce a different signature.
  const changes: Array<Partial<Provider>> = [
    { id: 'b' },
    { endpoint: 'https://new.example.com/v1' },
    { api_key: 'secret-2' },
    { api_format: 'anthropic' },
    { timeout: 30 },
  ]
  for (const patch of changes) {
    assert.notEqual(modelRequestSignature({ ...base, ...patch }), original, JSON.stringify(patch))
  }
})

test('isActiveModelRequest rejects a response after the provider fields change', () => {
  const base: Provider = { ...provider('a'), endpoint: 'https://old.example.com/v1', api_key: 'k' }
  const signature = modelRequestSignature(base)
  const active: ModelRequestTicket = { requestId: 7, signature }
  const current = { alive: true, listed: true, requestId: 7, signature, active }
  assert.equal(isActiveModelRequest(current), true)
  // Same key and same requestId, but the endpoint was edited in the meantime.
  const editedSignature = modelRequestSignature({ ...base, endpoint: 'https://new.example.com/v1' })
  assert.equal(isActiveModelRequest({ ...current, signature: editedSignature }), false)
  assert.equal(isActiveModelRequest({ ...current, signature: editedSignature, active: undefined }), false)
  // Unrelated invalidations still apply.
  assert.equal(isActiveModelRequest({ ...current, alive: false }), false)
  assert.equal(isActiveModelRequest({ ...current, listed: false }), false)
  assert.equal(isActiveModelRequest({ ...current, requestId: 8 }), false)
  assert.equal(isActiveModelRequest({ ...current, active: { requestId: 8, signature } }), false)
})

test('pruneStaleModelRequests invalidates edits/deletions and the old completion cannot overwrite a newer fetch', () => {
  const oldA: Provider = { ...provider('a'), endpoint: 'https://old.example.com/v1', api_key: 'k1' }
  const oldB: Provider = { ...provider('b'), endpoint: 'https://b.example.com/v1', api_key: 'k2' }
  const requests = new Map<number, ModelRequestTicket>([
    [1, { requestId: 1, signature: modelRequestSignature(oldA) }],
    [2, { requestId: 2, signature: modelRequestSignature(oldB) }],
  ])
  const editedA: Provider = { ...oldA, endpoint: 'https://new.example.com/v1' }
  const current = new Map<number, Provider>([
    [1, editedA],
    [2, oldB],
  ])
  const signatureOf = (key: number): string | undefined => {
    const p = current.get(key)
    return p ? modelRequestSignature(p) : undefined
  }
  // Editing A's endpoint drops its old request ticket; B is untouched.
  let stale = pruneStaleModelRequests(requests, signatureOf)
  assert.deepEqual(stale, [1])
  assert.equal(requests.has(1), false)
  assert.equal(requests.has(2), true)
  // The old in-flight completion for A arrives now: no active ticket -> rejected.
  assert.equal(
    isActiveModelRequest({
      alive: true,
      listed: true,
      requestId: 1,
      signature: modelRequestSignature(oldA),
      active: requests.get(1),
    }),
    false,
  )
  // A new fetch starts for the edited endpoint with a newer requestId/signature.
  const newSig = modelRequestSignature(editedA)
  requests.set(1, { requestId: 3, signature: newSig })
  assert.equal(
    isActiveModelRequest({
      alive: true,
      listed: true,
      requestId: 1,
      signature: modelRequestSignature(oldA),
      active: requests.get(1),
    }),
    false,
  )
  assert.equal(
    isActiveModelRequest({ alive: true, listed: true, requestId: 3, signature: newSig, active: requests.get(1) }),
    true,
  )
  // Editing the field again while request 3 is in flight invalidates it as well.
  current.set(1, { ...editedA, api_key: 'k1-rotated' })
  stale = pruneStaleModelRequests(requests, signatureOf)
  assert.deepEqual(stale, [1])
  assert.equal(requests.has(1), false)
  assert.equal(
    isActiveModelRequest({ alive: true, listed: true, requestId: 3, signature: newSig, active: requests.get(1) }),
    false,
  )
  // Deleting a provider invalidates its ticket; nothing left to prune afterwards.
  current.delete(2)
  stale = pruneStaleModelRequests(requests, signatureOf)
  assert.deepEqual(stale, [2])
  assert.equal(requests.size, 0)
  assert.deepEqual(pruneStaleModelRequests(requests, signatureOf), [])
})

test('capLogs keeps only the newest lines and never mutates its input', () => {
  const input = ['1', '2', '3', '4']
  assert.deepEqual(capLogs(input, 2), ['3', '4'])
  assert.deepEqual(input, ['1', '2', '3', '4'])
  assert.deepEqual(capLogs(['1'], 5), ['1'])
  assert.deepEqual(capLogs(['1'], 0), [])
  const huge = Array.from({ length: MAX_LOG_LINES + 25 }, (_, i) => String(i))
  const capped = capLogs(huge)
  assert.equal(capped.length, MAX_LOG_LINES)
  assert.equal(capped[0], '25')
  assert.equal(capped[capped.length - 1], String(MAX_LOG_LINES + 24))
})

test('mergeLogSnapshot appends SSE lines received while the request was in flight', () => {
  // The HTTP response is an older snapshot; lines that arrived during the request must come after it.
  assert.deepEqual(mergeLogSnapshot(['old-1', 'old-2'], ['live-1', 'live-2']), ['old-1', 'old-2', 'live-1', 'live-2'])
  assert.deepEqual(mergeLogSnapshot([], ['live-1']), ['live-1'])
  assert.deepEqual(mergeLogSnapshot(['old'], []), ['old'])
  // Same text: conservative, keep both rather than lose a live line.
  assert.deepEqual(mergeLogSnapshot(['same'], ['same']), ['same', 'same'])
  // Cap applies after live lines are appended, so live lines are the ones kept.
  assert.deepEqual(mergeLogSnapshot(['a', 'b'], ['c', 'd'], 3), ['b', 'c', 'd'])
})

test('appendLogLine appends and caps the SSE buffer', () => {
  const current = ['a', 'b']
  assert.deepEqual(appendLogLine(current, 'c', 2), ['b', 'c'])
  assert.deepEqual(current, ['a', 'b'])
  let lines: string[] = []
  for (let i = 0; i < MAX_LOG_LINES + 10; i++) lines = appendLogLine(lines, String(i))
  assert.equal(lines.length, MAX_LOG_LINES)
  assert.equal(lines[0], '10')
  assert.equal(lines[lines.length - 1], String(MAX_LOG_LINES + 9))
})
