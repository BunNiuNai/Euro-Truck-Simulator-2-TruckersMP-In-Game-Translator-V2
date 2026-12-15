/**
 * Provider 的客户端稳定身份（无 Vue 依赖，可用 node:test 直接测）。
 *
 * ApiTab 的异步结果（模型列表、连接测试）不能按数组下标归属：删除/重排后
 * 同一个下标会换成另一张卡片。也不能靠对象引用：编辑任一字段都会
 * `{ ...p, ...patch }` 生成新对象，但仍是同一个 Provider。
 *
 * 因此给每个 Provider 对象挂一个不可序列化的 Symbol 键：
 * - `{ ...p, ...patch }` 会带上可枚举的 Symbol 键，编辑后身份不变；
 * - JSON.stringify / 请求体 / 配置落盘都忽略 Symbol，不会泄漏给 Go 或磁盘；
 * - 新添加、从预设新建、配置 reload 出来的对象没有该键，会得到新的身份，
 *   旧请求的迟到结果凭身份检查会被丢弃，不会串到新对象上。
 */
import type { Provider } from '../api/types'

export const PROVIDER_KEY = Symbol('translator.providerKey')

export type KeyedProvider = Provider & { [PROVIDER_KEY]?: number }

export interface ProviderKeyRegistry {
  /** 确保对象带有 key（已有则复用）并返回它。 */
  ensure(provider: Provider): number
  /** 只读取，不分配。 */
  peek(provider: Provider): number | undefined
}

export function createProviderKeyRegistry(): ProviderKeyRegistry {
  let next = 0
  return {
    ensure(provider: Provider): number {
      const current = (provider as KeyedProvider)[PROVIDER_KEY]
      if (typeof current === 'number') return current
      const key = ++next
      ;(provider as KeyedProvider)[PROVIDER_KEY] = key
      return key
    },
    peek(provider: Provider): number | undefined {
      return (provider as KeyedProvider)[PROVIDER_KEY]
    },
  }
}

/**
 * 一次「拉取模型列表」请求所依赖的 Provider 快照。
 *
 * 稳定 key 只能回答“还是不是同一个 Provider 卡片”，回答不了“请求发出后
 * endpoint / 密钥 / 协议是否被改过”。模型列表的后端实现按 Endpoint 推导
 * /v1/models，用 APIKey 鉴权并读取 Timeout；api_format 也一并纳入，避免以后
 * 后端按协议分支时漏掉。label / model / enabled / weight 不参与这次请求，
 * 改它们不应打断在途拉取。
 */
export function modelRequestSignature(
  p: Pick<Provider, 'id' | 'endpoint' | 'api_key' | 'api_format' | 'timeout'>,
): string {
  return JSON.stringify([p.id ?? '', p.endpoint ?? '', p.api_key ?? '', p.api_format ?? '', p.timeout ?? 0])
}

export interface ModelRequestTicket {
  requestId: number
  signature: string
}

/**
 * 请求的完成结果是否仍可写回：仍挂载、Provider 仍在列表、仍是最新请求，
 * 且当前字段快照与发请求时完全一致。任何一项不满足，旧结果都必须丢弃。
 */
export function isActiveModelRequest(args: {
  alive: boolean
  listed: boolean
  requestId: number
  signature: string
  active: ModelRequestTicket | undefined
}): boolean {
  return (
    args.alive &&
    args.listed &&
    args.active?.requestId === args.requestId &&
    args.active.signature === args.signature
  )
}

/**
 * 清理已失效的请求登记，返回被清理的 key：
 * - Provider 已不在列表中（signatureOf 返回 undefined）；
 * - Provider 仍在，但影响模型列表的字段签名已变化。
 *
 * 调用方据此同时清掉对应的 modelState（尤其 loading），避免旧请求的 loading
 * 永久的孤立残留；被清理的在途请求完成时也会因找不到登记而无法写回。
 */
export function pruneStaleModelRequests<K>(
  requests: Map<K, ModelRequestTicket>,
  signatureOf: (key: K) => string | undefined,
): K[] {
  const stale: K[] = []
  for (const [key, ticket] of [...requests.entries()]) {
    if (signatureOf(key) !== ticket.signature) {
      requests.delete(key)
      stale.push(key)
    }
  }
  return stale
}
