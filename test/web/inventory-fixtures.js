import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { ElDropdown, ElFormItem, ElMessage, ElMessageBox, ElPagination, ElSelect } from 'element-plus'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { afterEach, beforeEach, expect, vi } from 'vitest'

// Dialog visibility and its slots are all the inventory pages require from the popup.
// The form, validation rules and inputs inside it remain real Element Plus components.
const Dialog = defineComponent({
  props: ['modelValue', 'title'],
  setup(props, { slots }) {
    return () => props.modelValue
      ? h('section', { role: 'dialog', 'aria-label': props.title }, [slots.default?.(), slots.footer?.()])
      : null
  }
})

enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.resetAllMocks()
  vi.spyOn(ElMessage, 'success').mockImplementation(() => {})
  vi.spyOn(ElMessage, 'warning').mockImplementation(() => {})
  vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm')
})

afterEach(() => {
  vi.useRealTimers()
  vi.restoreAllMocks()
})

export const result = (list = [], total = list.length) => ({ data: { list, total } })
export const dialog = wrapper => wrapper.get('[role="dialog"]')
export const selectField = (wrapper, prop) => field(wrapper, prop).getComponent(ElSelect)

export async function createTunnelRouter(view) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/tunnels', name: 'Tunnels', component: view },
      { path: '/tunnels/:id', name: 'TunnelDetail', component: { render: () => null } }
    ]
  })
  await router.push('/tunnels')
  return router
}

export function mountInventory(view, plugins = []) {
  return mount(view, {
    attachTo: document.body,
    global: { plugins, stubs: { ElDialog: Dialog, RouterLink: RouterLinkStub } }
  })
}

export function button(wrapper, label) {
  const match = wrapper.findAll('button').find(item => item.text().trim() === label)
  expect(match, `Expected button "${label}"`).toBeDefined()
  return match
}

export function row(wrapper, name) {
  const match = wrapper.findAll('tbody tr').find(item => item.get('strong').text() === name)
  expect(match, `Expected row "${name}"`).toBeDefined()
  return match
}

export function select(wrapper, id) {
  const match = wrapper.findAllComponents(ElSelect).find(item => item.props('id') === id)
  expect(match, `Expected select "${id}"`).toBeDefined()
  return match
}

export function field(wrapper, prop) {
  const match = wrapper.findAllComponents(ElFormItem).find(item => item.props('prop') === prop)
  expect(match, `Expected form field "${prop}"`).toBeDefined()
  return match
}

export function findProtocolOption(wrapper, id) {
  return wrapper.findAllComponents(ElFormItem).find(item => {
    const prop = item.props('prop')
    return Array.isArray(prop) && prop[0] === 'protocol_options' && prop[1] === id
  })
}

export async function choose(wrapper, value) {
  wrapper.vm.$emit('update:modelValue', value)
  wrapper.vm.$emit('change', value)
  await flushPromises()
}

export async function nextPage(wrapper) {
  await wrapper.getComponent(ElPagination).get('button.btn-next').trigger('click')
  await flushPromises()
}

export async function changePageSize(wrapper, value, label) {
  const pagination = wrapper.getComponent(ElPagination)
  expect(pagination.attributes('aria-label')).toBe(label)
  await choose(pagination.getComponent(ElSelect), value)
}

export async function command(wrapper, value) {
  wrapper.getComponent(ElDropdown).vm.$emit('command', value)
  await flushPromises()
}
