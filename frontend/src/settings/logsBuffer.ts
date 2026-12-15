/** 日志标签页内存缓冲上限：SSE 每来一行就追加，不设上限会一直涨。 */
export const MAX_LOG_LINES = 5000

/** 只保留最新的 max 行（大于上限时丢弃最旧的）。 */
export function capLogs(lines: readonly string[], max: number = MAX_LOG_LINES): string[] {
  if (max <= 0) return []
  if (lines.length <= max) return [...lines]
  return lines.slice(lines.length - max)
}

/**
 * 重载完成后合并：服务器快照在前，请求在途期间到达的 SSE 行原样接在后面。
 * 以“在途行”为准保留，绝不让较早的 HTTP 响应把新行覆盖掉；两者重复时宁可多显示
 * 一行也不能丢，下一次重载自然会对齐。
 */
export function mergeLogSnapshot(
  snapshot: readonly string[],
  liveDuringRequest: readonly string[],
  max: number = MAX_LOG_LINES,
): string[] {
  return capLogs([...snapshot, ...liveDuringRequest], max)
}

/** 追加 SSE 行并裁剪到上限。 */
export function appendLogLine(
  current: readonly string[],
  line: string,
  max: number = MAX_LOG_LINES,
): string[] {
  return capLogs([...current, line], max)
}
