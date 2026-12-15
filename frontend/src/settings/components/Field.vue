<script setup lang="ts">
/**
 * 表单行：左标签 + 右控件。
 *
 * 对应 V1 main.py:429 的 `_row(card, r, label_text, widget, extra)`。
 * V1 的标签是右对齐的固定宽度列；Win11 的设置项改为**左对齐**，
 * 因为右对齐在浅色主题下会显得参差。这里跟随 Win11。
 *
 * 可访问性：自动把 <label> 与行内第一个可标注控件关联（或关联 forId 指定的
 * 控件），并把 hint/error 挂到 aria-describedby；有错误时设置 aria-invalid。
 * 这样各 tab 不必为每个输入框手写一遍 id 配对，T​oggleSwitch 这类组件根节点
 * 是 <button> 也能被 <label for> 正常标注。控件仍可显式写自己的 id，
 * 有 id 时不会被覆盖。
 */
import { computed, onMounted, onUpdated, ref, useId } from 'vue'

const props = defineProps<{
  label: string
  hint?: string
  /** 校验错误；只要传入了就在控件下方可见。 */
  error?: string
  /** 自动 id 的前缀：`setting-${fieldId}`。 */
  fieldId?: string
  /** 显式指定标签应关联的控件 id（用于行内有多个控件、标签应指向非第一个的情况）。 */
  forId?: string
}>()

const uid = useId().replace(/[^a-zA-Z0-9_-]/g, '')
const autoId = computed(() => `setting-${props.fieldId ?? `auto-${uid}`}`)
const hintId = computed(() => `${autoId.value}-hint`)
const errorId = computed(() => `${autoId.value}-error`)
/** 有错误时只显示错误（hint 暂时被替换），避免同一行堆两段说明。 */
const labelFor = computed(() => props.forId ?? (props.fieldId ? autoId.value : undefined))

const labelEl = ref<HTMLLabelElement | null>(null)
const controlEl = ref<HTMLDivElement | null>(null)

const CONTROL_SELECTOR =
  'input:not([type="hidden"]):not([type="button"]):not([type="submit"]), select, textarea, button, [role="switch"]'

function syncAssociation(): void {
  const label = labelEl.value
  const root = controlEl.value
  if (!label || !root) return

  let control: HTMLElement | null = null
  if (props.forId) {
    const byId = document.getElementById(props.forId)
    control = byId && root.contains(byId) ? byId : null
  }
  if (!control) control = root.querySelector<HTMLElement>(CONTROL_SELECTOR)
  if (!control) {
    label.htmlFor = ''
    return
  }
  if (!control.id) control.id = autoId.value
  label.htmlFor = control.id

  // 只增删我们自己管理的 id，保留控件原有的 aria-describedby。
  const ids = new Set((control.getAttribute('aria-describedby') ?? '').split(/\s+/).filter(Boolean))
  ids.delete(errorId.value)
  ids.delete(hintId.value)
  if (props.error) ids.add(errorId.value)
  else if (props.hint) ids.add(hintId.value)
  if (ids.size > 0) control.setAttribute('aria-describedby', [...ids].join(' '))
  else control.removeAttribute('aria-describedby')

  if (props.error) control.setAttribute('aria-invalid', 'true')
  else if (control.getAttribute('aria-invalid') === 'true') control.removeAttribute('aria-invalid')
}

onMounted(syncAssociation)
onUpdated(syncAssociation)
</script>

<template>
  <div class="row">
    <label ref="labelEl" class="label" :for="labelFor">{{ label }}</label>
    <div class="field">
      <div ref="controlEl" class="control">
        <slot />
      </div>
      <span v-if="error" :id="errorId" class="hint error" role="alert">{{ error }}</span>
      <span v-else-if="hint" :id="hintId" class="hint">{{ hint }}</span>
    </div>
  </div>
</template>

<style scoped>
.row {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 6px 0;
}

.label {
  flex: none;
  width: 116px;
  font-size: 12px;
  line-height: 28px;
  color: var(--text);
}

.field {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}

.control {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  min-height: 28px;
  flex-wrap: wrap;
}

.hint {
  font-size: 11px;
  color: var(--text-tertiary);
}

.error {
  color: var(--msg-error);
}
</style>
