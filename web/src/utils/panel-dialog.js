import { nextTick } from 'vue'
import { ElMessageBox } from 'element-plus'
import 'element-plus/es/components/message-box/style/css'

export function confirmPanelAction(message, title, options = {}) {
  return ElMessageBox.confirm(message, title, {
    modalClass: 'panel-dialog-overlay',
    ...options,
    customClass: options.customClass ? `panel-confirm ${options.customClass}` : 'panel-confirm'
  })
}

export function confirmPanelDelete(message, title) {
  return confirmPanelAction(message, title, {
    confirmButtonText: title,
    confirmButtonClass: 'el-button--danger',
    cancelButtonText: '取消',
    type: 'warning'
  })
}

export async function focusFirstError(form) {
  await nextTick()
  form?.$el.querySelector('.el-form-item.is-error input, .el-form-item.is-error textarea')?.focus()
}

export async function validatePanelForm(form, fields) {
  const valid = await (fields ? form.validateField(fields) : form.validate()).catch(() => false)
  if (!valid) await focusFirstError(form)
  return valid
}
