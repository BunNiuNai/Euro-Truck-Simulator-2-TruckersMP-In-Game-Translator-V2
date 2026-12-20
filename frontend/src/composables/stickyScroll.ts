/**
 * 消息列表“跟随底部”的状态判断。
 *
 * 不能把“离底超过阈值”直接当成用户上滚：拖拽改变窗口高度或内容重排时，
 * 浏览器的滚动锚定会微调 scrollTop 并派发 scroll 事件，但这不是用户意图。
 * 如果因此关闭跟随，后续新消息到达时列表就再也不会自动滚动。
 */

export const NEAR_BOTTOM_PX = 24

export interface ScrollGeometry {
  scrollTop: number
  scrollHeight: number
  clientHeight: number
}

export function distanceFromBottom(g: ScrollGeometry): number {
  return g.scrollHeight - g.scrollTop - g.clientHeight
}

/**
 * 根据本次 scroll 事件和上一次的 scrollTop，更新“是否继续跟随底部”。
 *
 * - 离底不超过阈值：恢复跟随（包含用户自己滚回底部、滚到底部）。
 * - 离底超过阈值且 scrollTop 比上一次小：这是真正向上滚，停止跟随。
 * - 离底超过阈值但 scrollTop 没减小：布局/内容变化把底部推远了，保持原状态。
 *   仍处于跟随状态时，由 ResizeObserver / watch 负责重新吸底。
 */
export function nextFollowState(
  prevFollowing: boolean,
  prevScrollTop: number,
  next: ScrollGeometry,
  nearBottomPx = NEAR_BOTTOM_PX,
): boolean {
  if (distanceFromBottom(next) <= nearBottomPx) return true
  if (next.scrollTop < prevScrollTop) return false
  return prevFollowing
}
