/**
 * 预设 base URL → Provider 完整端点的纯函数（无 Vue/DOM 依赖，可用 node:test 直接测）。
 *
 * 预设里存的是 base URL（如 `https://api.deepseek.com`、智谱 `/api/paas/v4`、
 * 火山 `/api/v3`），而 Provider 配置要的是完整端点。直接无条件拼 `/v1/chat/completions`
 * 会把智谱变成 `/api/paas/v4/v1/chat/completions`、把火山变成 `/api/v3/v1/chat/completions`
 * ——路径里出现两个版本段，请求 404。
 *
 * 规则：
 * - 已经是完整端点（以 `/chat/completions` 或 `/messages` 结尾）→ 原样返回；
 * - 路径任意位置已带版本段（`v1` / `v2` / `v3` / `v4` / `v1beta` 等）→
 *   只补方法路径：Anthropic 补 `/messages`，其它补 `/chat/completions`；
 * - 没有版本段 → 保持原行为：Anthropic 补 `/v1/messages`，其它补 `/v1/chat/completions`。
 */

export interface EndpointPresetLike {
  endpoint?: string | null
  apiFormat?: string | null
}

const FULL_ENDPOINT = /\/chat\/completions$/i
const FULL_MESSAGES_ENDPOINT = /\/messages$/i

/** 去掉协议+host 后检查路径里是否已经出现版本段，例如 `/api/paas/v4`、`/v1beta`。 */
function hasVersionSegment(url: string): boolean {
  const path = url.replace(/^[a-z][a-z0-9+.-]*:\/\/[^/]+/i, '')
  return /(?:^|\/)v\d+[a-z0-9]*(?:\/|$)/i.test(path)
}

export function buildEndpoint(p: EndpointPresetLike): string {
  const base = (p.endpoint ?? '').trim().replace(/\/+$/, '')
  if (!base) return ''
  // 已经手动填了完整路径：不再重复追加。
  if (FULL_ENDPOINT.test(base) || FULL_MESSAGES_ENDPOINT.test(base)) return base

  const anthropic = p.apiFormat === 'anthropic'
  if (hasVersionSegment(base)) {
    return anthropic ? `${base}/messages` : `${base}/chat/completions`
  }
  return anthropic ? `${base}/v1/messages` : `${base}/v1/chat/completions`
}
