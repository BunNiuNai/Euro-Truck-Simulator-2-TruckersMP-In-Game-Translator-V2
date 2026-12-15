export interface MenuPosition {
  left: number
  top: number
}

/** 把右键菜单夹在视口内；非法坐标回退到 0，菜单大于视口时贴左上角。 */
export function clampContextMenuPosition(
  x: number,
  y: number,
  viewportWidth: number,
  viewportHeight: number,
  menuWidth: number,
  menuHeight: number,
  margin = 2,
): MenuPosition {
  const safeX = Number.isFinite(x) ? x : 0
  const safeY = Number.isFinite(y) ? y : 0
  const maxX = Math.max(0, viewportWidth - menuWidth - margin)
  const maxY = Math.max(0, viewportHeight - menuHeight - margin)
  return {
    left: Math.max(0, Math.min(safeX, maxX)),
    top: Math.max(0, Math.min(safeY, maxY)),
  }
}
