/**
 * 设置表单校验（纯函数，无 Vue/DOM 依赖）。
 *
 * 保存按钮在 SettingsApp；校验规则集中放这里，tab 与保存按钮共用同一份，
 * 避免「输入框旁边报红但保存仍然通过」或反过来的两套规则。
 * 这些规则只拦明显无效的值；没有列出的字段保持原有语义，不擅自加必填。
 */
import type { AppConfig } from '../api/types'

export type SettingsTabKey = 'api' | 'hotkeys' | 'appearance' | 'logs' | 'ad'

export interface ConfigIssue {
  field: keyof AppConfig
  /** 应当接收焦点的控件 id（与 Field 的 for-id / 输入控件的显式 id 一致） */
  focusId: string
  message: string
  /** 出错字段属于哪个标签页，保存时用来切过去再把焦点放上去 */
  tab: SettingsTabKey
}

export interface FormValidator {
  validate(): ConfigIssue[]
}

export interface ValidatorRegistry {
  /** 返回注销函数 */
  register(validator: FormValidator): () => void
}

const HEX_COLOR = /^#?(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/

/** 与 themeColor.normalizeHex 接受的范围一致（#RGB / #RRGGBB，可省略 #）。 */
export function isHexColor(raw: unknown): boolean {
  return typeof raw === 'string' && HEX_COLOR.test(raw.trim())
}

/** 只读取这几个原始字段，因此 Vue 的 DeepReadonly 配置也能直接传入。 */
export type ValidatableConfig = Readonly<
  Pick<AppConfig, 'accent_color' | 'max_messages' | 'window_opacity' | 'font_size'>
>

export function validateConfig(cfg: ValidatableConfig): ConfigIssue[] {
  const issues: ConfigIssue[] = []

  if (!isHexColor(cfg.accent_color)) {
    issues.push({
      field: 'accent_color',
      focusId: 'setting-accent-color',
      tab: 'appearance',
      message: '强调色格式无效：请输入 #RGB 或 #RRGGBB，例如 #3b82f6',
    })
  }

  const mm = cfg.max_messages
  if (!Number.isInteger(mm) || mm < 10 || mm > 2000) {
    issues.push({
      field: 'max_messages',
      focusId: 'setting-max-messages',
      tab: 'appearance',
      message: '最大消息数必须是 10 到 2000 之间的整数',
    })
  }

  const opacity = cfg.window_opacity
  if (typeof opacity !== 'number' || !Number.isFinite(opacity) || opacity < 0.2 || opacity > 1) {
    issues.push({
      field: 'window_opacity',
      focusId: 'setting-window-opacity',
      tab: 'appearance',
      message: '不透明度必须在 0.2 到 1 之间',
    })
  }

  const fontSize = cfg.font_size
  if (!Number.isInteger(fontSize) || fontSize < 9 || fontSize > 24) {
    issues.push({
      field: 'font_size',
      focusId: 'setting-font-size',
      tab: 'appearance',
      message: '字号必须是 9 到 24 之间的整数',
    })
  }

  return issues
}
