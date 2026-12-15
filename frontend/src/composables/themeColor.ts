/**
 * 强调色工具（纯函数，无 DOM 依赖）。
 *
 * 主题的 CSS 令牌见 styles/tokens.css：深色默认 #60cdff、浅色默认 #005fb8。
 * 用户配置了 accent_color 后，两个窗口的 useTheme 都用这里的算法重算整套
 * 色阶，保证设置页预览与悬浮窗实际效果一致。
 */

export interface AccentScale {
  /** 主色 */
  accent: string
  /** 悬停：向白色混合 */
  hover: string
  /** 按下：向黑色混合 */
  pressed: string
  /** 主色底上的文字色：取对比度更高的一侧 */
  on: string
}

/**
 * 规范化十六进制颜色。接受 #RGB 与 #RRGGBB（可省略 # 的写法也容忍），
 * 统一返回小写 #rrggbb；其余一律返回 null（不能把 "red"、#12345 之类写进配置）。
 */
export function normalizeHex(raw: unknown): string | null {
  if (typeof raw !== 'string') return null
  let s = raw.trim()
  if (!s.startsWith('#')) s = `#${s}`
  if (/^#[0-9a-fA-F]{3}$/.test(s)) {
    return `#${s[1]}${s[1]}${s[2]}${s[2]}${s[3]}${s[3]}`.toLowerCase()
  }
  if (/^#[0-9a-fA-F]{6}$/.test(s)) return s.toLowerCase()
  return null
}

/** 十六进制是否合法（可省略 #）。 */
export function isValidHex(raw: unknown): boolean {
  return normalizeHex(raw) !== null
}

function parse(hex: string): [number, number, number] {
  return [
    parseInt(hex.slice(1, 3), 16),
    parseInt(hex.slice(3, 5), 16),
    parseInt(hex.slice(5, 7), 16),
  ]
}

function toHex(r: number, g: number, b: number): string {
  const part = (n: number): string =>
    Math.max(0, Math.min(255, Math.round(n))).toString(16).padStart(2, '0')
  return `#${part(r)}${part(g)}${part(b)}`
}

/** 把颜色向 target 混合 amount（0..1）。 */
function mix(rgb: [number, number, number], target: [number, number, number], amount: number): string {
  return toHex(
    rgb[0] + (target[0] - rgb[0]) * amount,
    rgb[1] + (target[1] - rgb[1]) * amount,
    rgb[2] + (target[2] - rgb[2]) * amount,
  )
}

/** WCAG 相对亮度（0..1）。 */
export function relativeLuminance(hex: string): number {
  const normalized = normalizeHex(hex)
  if (!normalized) return 0
  const [r, g, b] = parse(normalized)
  const channel = (v: number): number => {
    const s = v / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

/** 前景/背景的对比度（1..21）。 */
export function contrastRatio(foreground: string, background: string): number {
  const a = relativeLuminance(foreground)
  const b = relativeLuminance(background)
  const light = Math.max(a, b)
  const dark = Math.min(a, b)
  return (light + 0.05) / (dark + 0.05)
}

/** 在主色上应当用黑字还是白字：选对比度更高的一侧。 */
export function accentOnColor(accent: string): '#000000' | '#ffffff' {
  return contrastRatio('#000000', accent) >= contrastRatio('#ffffff', accent) ? '#000000' : '#ffffff'
}

/**
 * 从强调色生成整套色阶。非法颜色返回 null，由调用方回退到 CSS 默认令牌。
 * 悬停/按下与 Win11 默认色阶同向：悬停略亮（向白），按下略暗（向黑）。
 */
export function accentScale(raw: unknown): AccentScale | null {
  const accent = normalizeHex(raw)
  if (!accent) return null
  const rgb = parse(accent)
  return {
    accent,
    hover: mix(rgb, [255, 255, 255], 0.12),
    pressed: mix(rgb, [0, 0, 0], 0.14),
    on: accentOnColor(accent),
  }
}

/** useTheme 写入 <html> 内联样式的 CSS 变量名与取值。 */
export function accentCssVars(scale: AccentScale): Record<string, string> {
  return {
    '--accent': scale.accent,
    '--accent-hover': scale.hover,
    '--accent-pressed': scale.pressed,
    '--accent-on': scale.on,
  }
}
