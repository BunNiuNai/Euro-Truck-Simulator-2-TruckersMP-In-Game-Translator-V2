/**
 * 配置合并的纯函数。
 *
 * 从 useConfig 抽出来，原因有二：这些规则决定了「在途编辑会不会丢」，
 * 值得用 Node 内置测试直接覆盖；而且它们不依赖 Vue / fetch，出问题时
 * 可以单独验证合并语义。所有函数都**不修改入参**。
 */

/** 结构相等（JSON 形状）。数组与对象不可混同；NaN 视为相等。 */
export function deepEqual(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (typeof a === 'number' && typeof b === 'number') return Number.isNaN(a) && Number.isNaN(b)
  if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null) return false
  if (Array.isArray(a) !== Array.isArray(b)) return false
  if (Array.isArray(a) && Array.isArray(b)) {
    if (a.length !== b.length) return false
    return a.every((v, i) => deepEqual(v, b[i]))
  }
  const ra = a as Record<string, unknown>
  const rb = b as Record<string, unknown>
  const ka = Object.keys(ra)
  const kb = Object.keys(rb)
  if (ka.length !== kb.length) return false
  return ka.every((k) => Object.prototype.hasOwnProperty.call(rb, k) && deepEqual(ra[k], rb[k]))
}

/** 把 key 提成泛型参数，避免联合键类型在赋值时退化成 never。 */
function takeField<T extends object, K extends keyof T>(target: T, source: T, key: K): void {
  target[key] = source[key]
}

/**
 * 拉取（保留脏字段）后合并：没碰过的字段跟随后端；碰过的保留本地；
 * 碰过又改回与后端相等的值则交还给后端，不再算脏。
 */
export function mergeDirtyConfig<T extends object>(
  fresh: T,
  local: T | null,
  dirty: ReadonlySet<keyof T>,
): { config: T; dirty: Set<keyof T> } {
  if (!local || dirty.size === 0) return { config: fresh, dirty: new Set() }
  const kept = new Set<keyof T>()
  const merged = { ...fresh } as T
  for (const key of dirty) {
    if (deepEqual(local[key], fresh[key])) continue
    kept.add(key)
    takeField(merged, local, key)
  }
  return { config: merged, dirty: kept }
}

/**
 * 保存成功后的合并。
 *
 * 保存请求只带走了 next 这份快照；请求在途时用户可能继续改字段。因此：
 *   · 只有「脏，且当前本地值仍等于已发送值」的字段可以清掉脏标记；
 *   · 其余脏字段用**当前本地值**覆盖服务器返回的快照，并继续保持脏；
 *   · 未脏字段用服务器快照的值。
 */
export function applySavedConfig<T extends object>(
  snapshot: T,
  local: T | null,
  dirty: ReadonlySet<keyof T>,
): { config: T; dirty: Set<keyof T> } {
  const merged = { ...snapshot } as T
  if (!local) return { config: merged, dirty: new Set() }
  const kept = new Set<keyof T>()
  for (const key of dirty) {
    if (deepEqual(local[key], snapshot[key])) continue
    kept.add(key)
    takeField(merged, local, key)
  }
  return { config: merged, dirty: kept }
}

/**
 * 明确放弃改动（reload）后的合并。
 *
 * 只有「请求发出之后又被编辑」的字段才保留本地值并继续标脏；
 * 请求之前的脏字段一律丢弃。没有这类编辑时就是一份干净的后端快照。
 */
export function mergeAfterReloadConfig<T extends object>(
  fresh: T,
  local: T | null,
  editedDuringFetch: ReadonlySet<keyof T>,
): { config: T; dirty: Set<keyof T> } {
  const merged = { ...fresh } as T
  if (!local || editedDuringFetch.size === 0) return { config: merged, dirty: new Set() }
  const kept = new Set<keyof T>()
  for (const key of editedDuringFetch) {
    if (deepEqual(local[key], fresh[key])) continue
    kept.add(key)
    takeField(merged, local, key)
  }
  return { config: merged, dirty: kept }
}
