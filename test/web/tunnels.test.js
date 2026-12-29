import { flushPromises } from '@vue/test-utils'
import { ElDropdownItem, ElForm, ElMessage, ElMessageBox, ElOption, ElSelect } from 'element-plus'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import Tunnels from '@/views/Tunnels.vue'
import { getRoutingNodes } from '@/api/node'
import { getGostRulesets } from '@/api/system'
import { getRuleList } from '@/api/rule'
import { createTunnel, deleteTunnel, getTunnelList, startTunnel, stopTunnel, testTunnel, updateTunnel } from '@/api/tunnel'
import {
  button, nextPage, choose, command, createTunnelRouter, dialog, field,
  findProtocolOption, mountInventory as mountInventoryView, result, row, select, selectField
} from './inventory-fixtures'

vi.mock('@/api/node', () => ({ getRoutingNodes: vi.fn() }))
vi.mock('@/api/system', () => ({ getGostRulesets: vi.fn() }))
vi.mock('@/api/rule', () => ({ getRuleList: vi.fn() }))
vi.mock('@/api/tunnel', () => ({
  createTunnel: vi.fn(), deleteTunnel: vi.fn(), getTunnelList: vi.fn(),
  startTunnel: vi.fn(), stopTunnel: vi.fn(), testTunnel: vi.fn(), updateTunnel: vi.fn()
}))

const ingress = { id: 4, name: '入口 A', addresses: ['192.0.2.1', '192.0.2.2', '2001:db8::1'] }
const legacyNode = { id: 5, name: '旧版节点', addresses: [], ipv4: '198.51.100.3' }
const egress = { id: 9, name: '出口 B' }
const officeExit = { id: 10, name: '办公室出口' }
const source = { id: 21, name: 'Web A', node: ingress, node_id: ingress.id, protocol: 'tcp', listen_ip: '127.0.0.1', listen_port: 443, status: 'stopped', use_clash_ruleset: true }
const destination = { id: 22, name: 'Relay B', node: egress, node_id: egress.id, protocol: 'udp', listen_ip: '', listen_port: 9553, status: 'stopped', targets: [] }
const relaySource = { ...source, id: 31, name: 'Office A', status: 'running', linked_tunnel_id: 12 }
const relayDestination = { ...destination, id: 32, node: officeExit, node_id: officeExit.id, name: 'Office B', protocol: 'tcp', listen_port: 65535, status: 'running', linked_tunnel_id: 12 }
const mediaSource = { ...source, id: 41, node: legacyNode, node_id: legacyNode.id, linked_tunnel_id: 13 }
const mediaDestination = { ...destination, id: 42, linked_tunnel_id: 13 }
const entrances = [source, destination, relaySource, relayDestination, mediaSource, mediaDestination,
  { ...destination, id: 23, node: ingress, node_id: ingress.id },
  { ...destination, id: 24, listen_ip: '127.0.0.2' },
  { ...source, id: 25, status: 'running' }, { ...source, id: 26, tunnel_id: 30 }]
const relay = {
  id: 12, name: 'Office relay', status: 'running', protocol: 'tcp', relay_port: 65535,
  entry_node: ingress, entry_node_id: ingress.id, exit_node: officeExit, exit_node_id: officeExit.id, remark: 'Private network',
  entry_rule_id: relaySource.id, entry_rule: relaySource, exit_rule_id: relayDestination.id, exit_rule: relayDestination,
  allowlist_node_ids: [ingress.id, 88]
}
const udpRelay = {
  id: 13, name: 'Media relay', status: 'stopped', protocol: 'udp', relay_port: 9553,
  entry_node_id: legacyNode.id, exit_node_id: egress.id, entry_rule_id: mediaSource.id, exit_rule_id: mediaDestination.id,
  entry_rule: mediaSource, exit_rule: mediaDestination,
  allowlist_node_ids: [egress.id]
}
const missingRelay = { id: 14, name: 'Unknown relay', entry_node_id: 31, exit_node_id: 32, relay_port: 8443 }
const tunnels = [relay, udpRelay, { ...missingRelay, id: 15, entry_node_id: 33, name: 'Broken relay', status: 'error' }, missingRelay]

async function createConnection(editor) {
  const next = editor.findAll('button').find(item => item.text().trim() === '下一步')
  if (next) {
    await next.trigger('click')
    await flushPromises()
  }
  const submit = editor.findAll('button').find(item => ['添加并启动', '添加连接'].includes(item.text().trim()))
  if (submit) {
    await submit.trigger('click')
    await flushPromises()
  }
}
let router
const mountInventory = (view) => mountInventoryView(view, [router])

beforeEach(async () => {
  getGostRulesets.mockResolvedValue({ data: [{ id: 1, name: '旧 Clash 订阅' }, { id: 2, name: '工作域名' }] })
  getRoutingNodes.mockResolvedValue([ingress, egress, legacyNode, officeExit])
  getRuleList.mockResolvedValue(result(entrances))
  getTunnelList.mockResolvedValue(result(tunnels, 32))
  for (const action of [createTunnel, updateTunnel, deleteTunnel, startTunnel, stopTunnel]) action.mockResolvedValue({})
  router = await createTunnelRouter(Tunnels)
})

describe('Tunnel management by connected paths', () => {
  const link = (id, entry, exit, name = `Tunnel ${id}`) => ({
    id, name, status: 'running', protocol: 'tcp', relay_port: 8443, entry_node_id: entry, exit_node_id: exit
  })

  it('shows one set of actions for a full loop under its stable management ID', async () => {
    const merged = {
      ...link(92, 1, 3), name: 'Office to Tokyo',
      connections: [link(113, 1, 3, 'First endpoint'), link(114, 3, 2, 'Second endpoint'), link(115, 2, 1)]
    }
    const rows = [merged, link(2, 5, 6)]
    getTunnelList.mockResolvedValue(result(rows))
    getRoutingNodes.mockResolvedValue([{ id: 1, name: 'A' }, { id: 2, name: 'B' }, { id: 3, name: 'C' }])
    const wrapper = mountInventory(Tunnels)
    await flushPromises()

    const managed = row(wrapper, merged.name)
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(2)
    expect(wrapper.get('.inventory-pagination').text()).toContain('共 2 条隧道')
    expect(managed.text()).toContain('#92')
    expect(managed.text()).toContain('3 组端点')
    expect(managed.findAll('.tunnel-paths span').map(path => path.text())).toEqual(['A → C', 'C → B', 'B → A'])
    expect(wrapper.text()).not.toMatch(/First endpoint|Second endpoint/)
    expect(managed.findAll('button').map(item => item.text().trim())).toEqual(['停止', '测试', '更多'])
    await button(managed, '停止').trigger('click')
    await flushPromises()
    expect(stopTunnel).toHaveBeenCalledExactlyOnceWith(92)

    await command(managed, 'edit')
    const editor = dialog(wrapper)
    expect(editor.findAllComponents(ElSelect)).toHaveLength(0)
    await field(editor, 'name').get('input').setValue('Renamed')
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledExactlyOnceWith(92, { name: 'Renamed', remark: '' })

    await command(managed, 'delete')
    expect(deleteTunnel).toHaveBeenCalledExactlyOnceWith(92)
    await managed.get('.tunnel-route-cell').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/tunnels/92')
  })

  it('previews the matching pair even when its tunnel is on a later API page', async () => {
    const firstPage = Array.from({ length: 100 }, (_, index) => link(index + 1, 200 + index, 300 + index))
    firstPage[0] = link(1, ingress.id, 55)
    const existing = link(101, ingress.id, egress.id, 'Tokyo relay')
    getTunnelList.mockResolvedValueOnce(result(firstPage, 101)).mockResolvedValueOnce(result([existing], 101))
    const entry = { ...source, role: 'entry', use_clash_ruleset: false }
    const exit = { ...destination, role: 'exit', targets: ['app.test:443'] }
    const otherExit = { ...exit, id: 71, node_id: officeExit.id, node: officeExit }
    getRuleList.mockResolvedValue(result([entry, exit, otherExit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(getTunnelList.mock.calls).toEqual([[{ page: 1, pageSize: 100 }], [{ page: 2, pageSize: 100 }]])
    expect(wrapper.get('.inventory-pagination').text()).toContain('共 101 条隧道')

    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), otherExit.id)
    expect(editor.find('.tunnel-group-preview').exists()).toBe(false)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    expect(editor.get('.tunnel-group-preview').text()).toContain('加入 Tokyo relay · #101')
    expect(editor.find('[for="name"]').exists()).toBe(false)
    await button(editor, '下一步').trigger('click')
    await flushPromises()
    expect(createTunnel).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(editor.get('#tunnel-review-title').element)
    expect(editor.get('.tunnel-review-route').text()).toContain(ingress.name)
    expect(editor.get('.tunnel-review-route').text()).toContain(egress.name)
    await button(editor, '添加连接').trigger('click')
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({ name: 'Tokyo relay', entry_rule_id: entry.id, exit_rule_id: exit.id, remark: '' })
  })

  it('accepts an onward path and rejects endpoints that cannot join the selected tunnel', async () => {
    const existing = link(101, ingress.id, egress.id, 'Tokyo relay')
    const entry = { ...source, role: 'entry' }
    const exit = { ...destination, role: 'exit', targets: ['app.test:443'] }
    getTunnelList.mockResolvedValue(result([existing]))
    const onwardEntry = { ...entry, id: 81, node: egress, node_id: egress.id }
    const onwardExit = { ...exit, id: 82, node: officeExit, node_id: officeExit.id }
    getRuleList.mockResolvedValue(result([entry, exit, onwardEntry, onwardExit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, existing.name), 'connect')
    const editor = dialog(wrapper)
    expect(editor.attributes('aria-label')).toBe('向隧道 #101 添加连接')
    await field(editor, 'name').get('input').setValue('Alternate path')
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), onwardExit.id)
    await button(editor, '下一步').trigger('click')
    expect(editor.find('.tunnel-create-review').exists()).toBe(false)
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['exit_rule_id', false, '请选择能接入此隧道的端点'])

    await choose(selectField(editor, 'entry_rule_id'), onwardEntry.id)
    expect(editor.get('.tunnel-group-preview').text()).toContain('加入 Tokyo relay · #101')
    await createConnection(editor)
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({ name: 'Tokyo relay', entry_rule_id: onwardEntry.id, exit_rule_id: onwardExit.id, remark: '' })
  })

  it('previews a new bridge merging two managed tunnels under the oldest ID', async () => {
    const first = link(7, 1, ingress.id, 'First tunnel')
    const second = link(9, egress.id, 2, 'Second tunnel')
    const entry = { ...source, role: 'entry' }
    const exit = { ...destination, role: 'exit', targets: ['app.test:443'] }
    getTunnelList.mockResolvedValue(result([second, first]))
    getRuleList.mockResolvedValue(result([entry, exit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    expect(editor.get('.tunnel-group-preview').text()).toContain('合并至 First tunnel · #7')
    await createConnection(editor)
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({ name: 'First tunnel', entry_rule_id: entry.id, exit_rule_id: exit.id, remark: '' })
  })

  it('previews merging a stopped tunnel into the existing ID after changing its nodes', async () => {
    const entry = { ...source, role: 'entry' }
    const exit = { ...destination, id: 83, role: 'exit', node_id: officeExit.id, node: officeExit, targets: ['app.test:443'] }
    getRuleList.mockResolvedValue(result([entry, exit, mediaSource, mediaDestination]))
    updateTunnel.mockResolvedValueOnce({ data: relay })
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, udpRelay.name), 'edit')
    const editor = dialog(wrapper)
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    expect(editor.get('.tunnel-group-preview').text()).toContain('保存后并入 Office relay · #12')
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledExactlyOnceWith(udpRelay.id, {
      name: relay.name, remark: relay.remark, entry_rule_id: entry.id, exit_rule_id: exit.id
    })
    expect(ElMessage.success).toHaveBeenCalledWith('隧道已合并至 #12')
  })

  it('pages and filters the tunnels individually when they share an entry or exit node', async () => {
    const links = Array.from({ length: 11 }, (_, index) => link(index + 1, 100, index + 200))
    links.push({ ...link(30, 300, 200, 'Matching stopped tunnel'), status: 'stopped' })
    getTunnelList.mockResolvedValue(result(links))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(10)
    const requests = getTunnelList.mock.calls.length
    expect(wrapper.find('[aria-label="隧道列表分页"]').exists()).toBe(true)
    await nextPage(wrapper)
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(2)
    expect(getTunnelList).toHaveBeenCalledTimes(requests)
    const pageSize = wrapper.findAllComponents(ElSelect).find(item => item.props('ariaLabel') === '每页隧道数')
    expect(pageSize).toBeDefined()
    await choose(pageSize, 20)
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(links.length)
    expect(getTunnelList).toHaveBeenCalledTimes(requests)
    await wrapper.get('#tunnel-keyword').setValue('Matching stopped')
    await wrapper.get('form[aria-label="筛选隧道"]').trigger('submit')
    await flushPromises()
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(1)
    expect(row(wrapper, 'Matching stopped tunnel').exists()).toBe(true)
    expect(wrapper.findAll('.metric-strip-value').map(item => item.text())).toEqual(['1', '0', '1', '0'])
    expect(getTunnelList).toHaveBeenCalledTimes(requests)
  })

  it('shows the live exit snapshot while saved transport and targets wait for their final user to stop', async () => {
    const entry = { ...source, role: 'entry', use_clash_ruleset: false }
    const exit = { ...destination, role: 'exit', protocol: 'tls', listen_port: 9554, targets: ['pending.test:443'],
      applied_endpoint: { Protocol: 'tcp', ListenIP: '', ListenPort: 9553, Targets: ['live.test:80'], Strategy: 'round' } }
    const active = { ...relay, exit_rule_id: exit.id, exit_rule: exit }
    getTunnelList.mockResolvedValue(result([active]))
    getRuleList.mockResolvedValue(result([entry, exit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(row(wrapper, active.name).findAll('td')[2].text()).toContain('TCP')
    expect(row(wrapper, active.name).findAll('td')[2].text()).toContain(':9553')
    expect(row(wrapper, active.name).findAll('td')[2].text()).not.toContain('TLS')
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('Reuse live exit')
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    await button(editor, '下一步').trigger('click')
    await flushPromises()
    expect(editor.get('.tunnel-policy-summary').text()).toContain('live.test:80')
    expect(editor.get('.tunnel-policy-summary').text()).not.toContain('pending.test:443')
    expect(editor.text()).toContain('出口当前生效配置')
    expect(editor.text()).toContain('保留已有服务和链路配置')
  })

  it('retains the last complete inventory and blocks creation if a later inventory page fails', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    const firstPage = Array.from({ length: 100 }, (_, index) => link(index + 100, 1000, 2000))
    getTunnelList.mockResolvedValueOnce(result(firstPage, 101)).mockRejectedValueOnce(new Error('page two offline'))
    await vi.advanceTimersByTimeAsync(5000)
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(4)
    expect(row(wrapper, relay.name).exists()).toBe(true)
    expect(wrapper.text()).not.toContain('Tunnel 100')
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    expect(button(dialog(wrapper), '下一步').element.disabled).toBe(true)
    expect(createTunnel).not.toHaveBeenCalled()
  })
})

describe('Relay tunnel inventory', () => {
  it.each(['success', 'error'])('keeps the latest search when an earlier request finishes with %s', async outcome => {
    const earlier = Promise.withResolvers()
    getTunnelList.mockReturnValueOnce(earlier.promise).mockResolvedValueOnce(result([relay]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await wrapper.get('#tunnel-keyword').setValue(relay.name)
    await wrapper.get('form[aria-label="筛选隧道"]').trigger('submit')
    await flushPromises()
    expect(row(wrapper, relay.name).exists()).toBe(true)

    if (outcome === 'success') earlier.resolve(result([udpRelay]))
    else earlier.reject(new Error('earlier request failed'))
    await flushPromises()

    expect(wrapper.get('#tunnel-keyword').element.value).toBe(relay.name)
    expect(row(wrapper, relay.name).exists()).toBe(true)
    expect(wrapper.text()).not.toContain(udpRelay.name)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('lets a slow background refresh finish before polling again', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    const pending = Promise.withResolvers()
    getTunnelList.mockReturnValueOnce(pending.promise)
    await vi.advanceTimersByTimeAsync(11_000)
    expect(getTunnelList).toHaveBeenCalledTimes(2)

    pending.resolve(result([{ ...relay, name: 'Updated entry' }]))
    await flushPromises()
    expect(wrapper.get('tbody').text()).toContain('Updated entry')
    await vi.advanceTimersByTimeAsync(4000)
    expect(getTunnelList).toHaveBeenCalledTimes(3)
  })

  it('polls with the applied keyword while input edits remain drafts', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await wrapper.get('#tunnel-keyword').setValue('#12')
    await wrapper.get('form[aria-label="筛选隧道"]').trigger('submit')
    expect(getTunnelList).toHaveBeenCalledTimes(1)
    expect(wrapper.get('tbody').text()).toContain(relay.name)

    await wrapper.get('#tunnel-keyword').setValue(udpRelay.name)
    getTunnelList.mockResolvedValueOnce(result([{ ...relay, name: 'Updated relay' }, udpRelay]))
    await vi.advanceTimersByTimeAsync(5000)
    expect(getTunnelList).toHaveBeenCalledTimes(2)
    expect(wrapper.get('tbody').text()).toContain('Updated relay')
    expect(wrapper.get('tbody').text()).not.toContain(udpRelay.name)
  })

  it('pauses polling while the page is hidden and resumes when visible', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    mountInventory(Tunnels)
    await flushPromises()
    hidden.mockReturnValue(true)
    await vi.advanceTimersByTimeAsync(10000)
    expect(getTunnelList).toHaveBeenCalledTimes(1)
    hidden.mockReturnValue(false)
    await vi.advanceTimersByTimeAsync(5000)
    expect(getTunnelList).toHaveBeenCalledTimes(2)
  })

  it('opens the selected tunnel from a click in a non-title cell', async () => {
    const wrapper = mountInventory(Tunnels)
    await flushPromises()

    const tunnelRow = row(wrapper, relay.name)
    expect(tunnelRow.get('.inventory-row-name').element.tagName).toBe('SPAN')
    await tunnelRow.get('.tunnel-route-cell').trigger('click')
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('TunnelDetail')
    expect(router.currentRoute.value.params.id).toBe(String(relay.id))
  })

  it('opens a focused tunnel row with Enter', async () => {
    const wrapper = mountInventory(Tunnels)
    await flushPromises()

    const tunnelRow = row(wrapper, udpRelay.name)
    expect(tunnelRow.attributes('tabindex')).toBe('0')
    expect(tunnelRow.attributes('aria-label')).toBe(`查看隧道详情：${udpRelay.name}`)
    tunnelRow.element.focus()
    expect(document.activeElement).toBe(tunnelRow.element)
    await tunnelRow.trigger('keydown', { key: 'Enter' })
    await flushPromises()

    expect(router.currentRoute.value.params.id).toBe(String(udpRelay.id))
  })

  it('keeps the list open when using row actions', async () => {
    const wrapper = mountInventory(Tunnels)
    await flushPromises()

    const tunnelRow = row(wrapper, relay.name)
    const more = tunnelRow.get(`[aria-label="隧道 ${relay.name} 的更多操作"]`)
    await more.trigger('keydown', { key: 'Enter' })
    await more.trigger('click')
    await button(tunnelRow, '测试').trigger('click')
    await flushPromises()

    expect(dialog(wrapper).text()).toContain(relay.name)
    expect(router.currentRoute.value.name).toBe('Tunnels')
  })

  it('shows loading and offline states, retries both requests, and filters paginated results', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    const list = Promise.withResolvers()
    getTunnelList.mockReturnValueOnce(list.promise)
    getRoutingNodes.mockRejectedValueOnce(new Error('nodes offline'))
    getRuleList.mockRejectedValueOnce(new Error('entrances offline'))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(wrapper.get('[role="status"]').text()).toContain('正在加载隧道')
    expect(wrapper.findAll('.metric-strip-value').map(item => item.text())).toEqual(['—', '—', '—', '—'])
    await vi.advanceTimersByTimeAsync(5000)
    expect(getTunnelList).toHaveBeenCalledTimes(1)
    list.reject(new Error('tunnels offline'))
    await flushPromises()
    expect(wrapper.text()).toContain('无法加载隧道清单')
    expect(wrapper.text()).toContain('无法加载节点选项')
    await vi.advanceTimersByTimeAsync(5000)
    expect(getTunnelList).toHaveBeenCalledTimes(1)

    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    expect(dialog(wrapper).text()).toContain('无法加载端点选项')
    await button(dialog(wrapper), '重新加载端点').trigger('click')
    await flushPromises()
    expect(getRuleList).toHaveBeenLastCalledWith({ page: 1, pageSize: 100 })
    expect(dialog(wrapper).text()).not.toContain('无法加载端点选项')
    await button(dialog(wrapper), '重新加载来源节点').trigger('click')
    await flushPromises()
    expect(getRoutingNodes).toHaveBeenCalledTimes(2)
    expect(dialog(wrapper).text()).not.toContain('无法加载入口来源 IP')
    await button(dialog(wrapper), '取消').trigger('click')

    await button(wrapper, '重新加载').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.metric-strip-value').map(item => item.text())).toEqual(['4', '1', '1', '1'])
    expect(row(wrapper, 'Office relay').text()).toContain('Private network')
    expect(row(wrapper, 'Office relay').text()).toContain('办公室出口')
    expect(row(wrapper, 'Office relay').text()).toContain('Office A')
    expect(row(wrapper, 'Office relay').text()).toContain('Office B')
    expect(row(wrapper, 'Office relay').text()).toContain('TCP')
    expect(row(wrapper, 'Unknown relay').text()).toContain('节点 #31')
    expect(row(wrapper, 'Unknown relay').text()).toContain('未知')
    expect(row(wrapper, 'Unknown relay').text()).toContain('—')
    await vi.advanceTimersByTimeAsync(5000)
    expect(getTunnelList).toHaveBeenCalledTimes(3)

    await choose(select(wrapper, 'tunnel-node'), 4)
    await choose(select(wrapper, 'inventory-status'), 'running')
    await wrapper.get('#tunnel-keyword').setValue('  office  ')
    await wrapper.get('form[aria-label="筛选隧道"]').trigger('submit')
    await flushPromises()
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(1)
    expect(row(wrapper, relay.name).exists()).toBe(true)
    await wrapper.get('#tunnel-keyword').setValue('missing')
    await wrapper.get('form[aria-label="筛选隧道"]').trigger('submit')
    expect(wrapper.text()).toContain('没有匹配的隧道')
    await button(wrapper, '清除筛选').trigger('click')
    expect(wrapper.findAll('.tunnel-list-row')).toHaveLength(4)
    expect(getTunnelList).toHaveBeenCalledTimes(3)

    getTunnelList.mockResolvedValueOnce({ data: {} })
    await vi.advanceTimersByTimeAsync(5000)
    expect(getTunnelList).toHaveBeenCalledTimes(4)
    expect(wrapper.text()).toContain('尚未建立隧道')
    expect(wrapper.text()).toContain('先在端点管理创建入口与出口，再在这里连接两个端点')
  })

  it('adds from the inventory heading and links to entrance management when no endpoint pair is available', async () => {
    getRuleList.mockResolvedValueOnce({ data: {} })
    getTunnelList.mockResolvedValueOnce(result())
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    const heading = wrapper.get('section[aria-labelledby="tunnel-inventory-title"] > header')
    const actions = wrapper.findAll('button').map(item => item.text().trim())
    expect(actions.filter(label => label === '添加隧道')).toHaveLength(1)
    expect(actions).not.toContain('刷新')
    expect(heading.text()).not.toContain('RELAY')
    expect(heading.get('form[aria-label="筛选隧道"]').find('#tunnel-keyword').exists()).toBe(true)
    await button(heading, '添加隧道').trigger('click')
    await flushPromises()
    expect(dialog(wrapper).text()).toContain('源端或目的端缺少可用端点')
    await dialog(wrapper).get('.tunnel-link').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })
})

describe('Relay tunnel configuration', () => {
  it('pairs transparent entries with original-target exits and rejects both mismatched combinations', async () => {
    const transparent = { ...source, role: 'entry', protocol: 'red', use_clash_ruleset: false }
    const tcp = { ...source, id: 71, role: 'entry', use_clash_ruleset: false }
    const original = { ...destination, role: 'exit', use_original_target: true, targets: [], ruleset_ids: [2], manual_domains: ['manual.example'] }
    const fixed = { ...destination, id: 72, role: 'exit', targets: ['fixed.example:443'], use_original_target: false }
    getRuleList.mockResolvedValue(result([transparent, tcp, original, fixed]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('Transparent tunnel')
    await choose(selectField(editor, 'entry_rule_id'), tcp.id)
    await choose(selectField(editor, 'exit_rule_id'), original.id)
    await createConnection(editor)
    await flushPromises()
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['exit_rule_id', false, '按原始目标需要选择“透明转发（HTTP/HTTPS）”入口'])
    await choose(selectField(editor, 'entry_rule_id'), transparent.id)
    await choose(selectField(editor, 'exit_rule_id'), fixed.id)
    await createConnection(editor)
    await flushPromises()
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['exit_rule_id', false, '透明转发入口需要选择“按原始目标”的出口'])
    expect(createTunnel).not.toHaveBeenCalled()
    getGostRulesets.mockRejectedValueOnce(new Error('offline'))
    await choose(selectField(editor, 'exit_rule_id'), original.id)
    expect(editor.text()).toContain('无法加载订阅规则集')
    expect(editor.get('.target-routing-summary').text()).toContain('订阅 #2')
    await button(editor, '重新加载').trigger('click')
    await flushPromises()
    expect(editor.text()).not.toContain('无法加载订阅规则集')
    expect(editor.get('.tunnel-policy-summary').text()).toContain('按原始目标')
    expect(editor.get('.target-routing-summary').text()).toContain('匹配规则后走隧道')
    expect(editor.get('.target-routing-summary').text()).toContain('工作域名')
    expect(editor.get('.target-routing-summary').text()).toContain('manual.example')
    expect(editor.get('.target-routing-summary').findAll('table')).toHaveLength(1)
    expect(editor.get('.target-routing-summary').findAll('tbody tr')).toHaveLength(2)
    expect(editor.get('.target-routing-summary').find('input').exists()).toBe(false)
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({ name: 'Transparent tunnel', entry_rule_id: transparent.id, exit_rule_id: original.id, remark: '' })
  })

  it('preserves advanced options on a legacy tunnel and clears them when its transport changes', async () => {
    const legacy = { ...missingRelay, protocol: 'wss', protocol_options: { path: '/legacy', tls_server_name: 'relay.example' } }
    getTunnelList.mockResolvedValue(result([legacy]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, legacy.name), 'edit')
    let editor = dialog(wrapper)
    expect(findProtocolOption(editor, 'path').get('input').element.value).toBe('/legacy')
    expect(findProtocolOption(editor, 'tls_server_name').get('input').element.value).toBe('relay.example')
    await findProtocolOption(editor, 'path').get('input').setValue('/updated')
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenLastCalledWith(legacy.id, {
      name: legacy.name, protocol: 'wss', relay_port: legacy.relay_port, remark: '',
      protocol_options: { path: '/updated', tls_server_name: 'relay.example' }
    })
    expect(legacy.protocol_options.path).toBe('/legacy')
    await command(row(wrapper, legacy.name), 'edit')
    editor = dialog(wrapper)
    await choose(selectField(editor, 'protocol'), 'quic')
    expect(findProtocolOption(editor, 'path')).toBeUndefined()
    expect(findProtocolOption(editor, 'max_idle_timeout').get('input').element.value).toBe('')
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenLastCalledWith(legacy.id, {
      name: legacy.name, protocol: 'quic', relay_port: legacy.relay_port, remark: '', protocol_options: {}
    })
  })

  it('shows the current exit protocol even when the saved tunnel snapshot is older', async () => {
    getTunnelList.mockResolvedValue(result([
      { ...udpRelay, protocol: 'tls', exit_rule: { ...mediaDestination, role: 'exit', protocol: 'quic' } },
      { ...relay, status: 'stopped', protocol: 'tls', exit_rule: { ...relayDestination, protocol: 'quic' } }
    ]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(row(wrapper, udpRelay.name).findAll('td')[2].text()).toContain('QUIC')
    expect(row(wrapper, udpRelay.name).findAll('td')[2].text()).not.toContain('TLS')
    expect(row(wrapper, relay.name).findAll('td')[2].text()).toContain('TLS')
    expect(row(wrapper, relay.name).findAll('td')[2].text()).not.toContain('QUIC')
  })

  it('filters endpoint roles and creates a tunnel using the selected exit policy without duplicating it', async () => {
    const entry = { ...source, role: 'entry' }
    const exit = { ...destination, role: 'exit', protocol: 'tls', targets: ['exit.example:443'], strategy: 'hash', protocol_options: { tls_server_name: 'relay.example' } }
    const legacy = { ...destination, id: 72, node_id: 72 }
    getRuleList.mockResolvedValue(result([entry, exit, legacy]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    expect(selectField(editor, 'entry_rule_id').findAllComponents(ElOption).map(option => option.props('value'))).toEqual([entry.id, legacy.id])
    expect(selectField(editor, 'exit_rule_id').findAllComponents(ElOption).map(option => option.props('value'))).toEqual([exit.id, legacy.id])
    expect(editor.find('#tunnel-target-title').exists()).toBe(false)
    await field(editor, 'name').get('input').setValue('Exit policy')
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    expect(editor.get('#tunnel-exit-policy-title').text()).toBe('出口目标与策略')
    expect(editor.get('.tunnel-policy-summary').text()).toContain('TLS')
    expect(editor.get('.tunnel-policy-summary').text()).toContain('exit.example:443')
    expect(editor.get('.tunnel-policy-summary').text()).toContain('哈希')
    expect(editor.find('input[aria-label="目标地址 1"]').exists()).toBe(false)
    expect(editor.find('#tunnel-protocol').exists()).toBe(false)
    expect(editor.get('.gost-options-summary').text()).toContain('relay.example')
    expect(findProtocolOption(editor, 'tls_server_name')).toBeUndefined()
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({
      name: 'Exit policy', entry_rule_id: entry.id, exit_rule_id: exit.id, remark: ''
    })
  })

  it.each(['entry', 'exit'])('can create a tunnel using a running %s already linked to another tunnel', async sharedRole => {
    const entry = { ...source, role: 'entry' }
    const exit = { ...destination, role: 'exit', protocol: 'tcp', targets: ['app.example:443'] }
    const shared = sharedRole === 'entry' ? entry : exit
    Object.assign(shared, { status: 'running', linked_tunnels: [{ id: 12, status: 'running' }] })
    const legacy = { ...relaySource, name: 'Existing untyped endpoint' }
    const standalone = { ...source, id: 25, status: 'running' }
    getRuleList.mockResolvedValue(result([entry, exit, legacy, standalone]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()

    const editor = dialog(wrapper)
    const sourceSelect = selectField(editor, 'entry_rule_id')
    const destinationSelect = selectField(editor, 'exit_rule_id')
    expect(sourceSelect.findAllComponents(ElOption).map(option => option.props('value'))).toEqual([entry.id])
    expect(destinationSelect.findAllComponents(ElOption).map(option => option.props('value'))).toEqual([exit.id])
    await field(editor, 'name').get('input').setValue('Shared endpoint tunnel')
    await choose(sourceSelect, entry.id)
    await choose(destinationSelect, exit.id)
    await createConnection(editor)
    await flushPromises()

    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({
      name: 'Shared endpoint tunnel', entry_rule_id: entry.id, exit_rule_id: exit.id, remark: ''
    })
  })

  it('clears a selected standalone listener when the refreshed inventory reports pending cleanup', async () => {
    const exit = { ...destination, role: 'exit', targets: ['app.example:443'] }
    const blocked = { ...source, status: 'error', service_id: 'rule-21' }
    getRuleList.mockResolvedValueOnce(result([source, exit])).mockResolvedValueOnce(result([blocked, exit]))
    createTunnel.mockRejectedValueOnce(new Error('endpoint in use'))
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('New tunnel')
    await choose(selectField(editor, 'entry_rule_id'), source.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    await createConnection(editor)
    await flushPromises()

    expect(getRuleList).toHaveBeenCalledTimes(2)
    const entries = selectField(editor, 'entry_rule_id')
    expect(entries.props('modelValue')).toBe(null)
    expect(entries.findAllComponents(ElOption).map(option => option.props('value'))).not.toContain(source.id)
    expect(selectField(editor, 'exit_rule_id').props('modelValue')).toBe(exit.id)
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledTimes(1)
  })

  it('requires a different pair when both selected endpoints already belong to the same tunnel', async () => {
    const binding = { status: 'running', linked_tunnels: [{ id: 12, status: 'running' }] }
    const entry = { ...source, role: 'entry', ...binding }
    const exit = { ...destination, role: 'exit', protocol: 'tcp', targets: ['app.example:443'], ...binding }
    getRuleList.mockResolvedValue(result([entry, exit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()

    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('Duplicate endpoints')
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    await createConnection(editor)
    await flushPromises()

    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['exit_rule_id', false, '这组端点已连接'])
    expect(createTunnel).not.toHaveBeenCalled()
  })

  it('validates the entry for a Clash exit and keeps policy ownership when editing and copying', async () => {
    const entry = { ...mediaSource, role: 'entry' }
    const exit = { ...mediaDestination, role: 'exit', protocol: 'quic', use_clash_ruleset: true, targets: [], strategy: 'round' }
    const badEntry = { ...source, role: 'entry', id: 75, protocol: 'udp' }
    const freshEntry = { ...source, role: 'entry' }
    const otherExit = { ...destination, role: 'exit', protocol: 'ws', targets: ['other.example:80'], strategy: 'rand' }
    const configured = { ...udpRelay, protocol: 'quic', entry_rule: entry, exit_rule: exit }
    getRuleList.mockResolvedValue(result([entry, exit, badEntry, freshEntry, otherExit]))
    getTunnelList.mockResolvedValue(result([configured]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, configured.name), 'edit')
    let editor = dialog(wrapper)
    expect(editor.get('.tunnel-policy-summary').text()).toContain('QUIC')
    expect(editor.get('.tunnel-policy-summary').text()).toContain('按原始目标')
    expect(editor.get('.target-routing-summary').text()).toContain('旧 Clash 订阅')
    await choose(selectField(editor, 'entry_rule_id'), badEntry.id)
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['exit_rule_id', false, '按原始目标需要选择“透明转发（HTTP/HTTPS）”入口'])
    expect(updateTunnel).not.toHaveBeenCalled()
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledExactlyOnceWith(configured.id, {
      name: configured.name, entry_rule_id: entry.id, exit_rule_id: exit.id, remark: ''
    })
    await command(row(wrapper, configured.name), 'copy')
    editor = dialog(wrapper)
    expect(selectField(editor, 'entry_rule_id').props('modelValue')).toBe(null)
    expect(selectField(editor, 'exit_rule_id').props('modelValue')).toBe(null)
    expect(editor.find('#tunnel-exit-policy-title').exists()).toBe(false)
    await choose(selectField(editor, 'entry_rule_id'), freshEntry.id)
    await choose(selectField(editor, 'exit_rule_id'), otherExit.id)
    expect(editor.get('.tunnel-policy-summary').text()).toContain('other.example:80')
    expect(editor.get('.tunnel-policy-summary').text()).not.toContain('Clash 规则集')
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({
      name: configured.name + '-copy', entry_rule_id: freshEntry.id, exit_rule_id: otherExit.id, remark: ''
    })
  })

  it('assigns endpoint direction and saves an independent tunnel protocol, targets and balancing strategy', async () => {
    const neutralSource = { ...source, listen_ip: '192.0.2.1', use_clash_ruleset: false, targets: [] }
    const oldDestination = { ...destination, targets: ['old.example:80'] }
    getRuleList.mockResolvedValue(result([neutralSource, oldDestination]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await choose(selectField(editor, 'exit_rule_id'), destination.id)
    expect(editor.text()).toContain('目标与策略')
    expect(editor.text()).not.toContain('目标留空')
    const protocol = selectField(editor, 'protocol')
    expect(protocol.props('modelValue')).toBe('tcp')
    expect(protocol.findAllComponents(ElOption).map(option => option.props('value'))).toEqual([
      'tcp', 'mtcp', 'udp', 'tls', 'mtls', 'ws', 'mws', 'wss', 'mwss',
      'h2', 'h2c', 'grpc', 'pht', 'phts', 'kcp', 'quic', 'h3', 'ohttp', 'otls'
    ])
    expect(protocol.props('filterable')).toBe(true)
    expect(editor.get('label[for="tunnel-protocol"]').text()).toContain('隧道协议')
    expect(protocol.attributes('aria-describedby')).toBe('tunnel-protocol-help')
    expect(protocol.get('#tunnel-protocol').attributes('role')).toBe('combobox')
    expect(editor.get('#tunnel-protocol-help').text()).toContain('源节点到目的节点')
    expect(field(editor, 'targetList').classes()).toContain('is-required')
    expect(selectField(editor, 'strategy').findAllComponents(ElOption).map(option => option.props('label')))
      .toEqual(['轮询', '随机', '先进先出', '哈希'])
    expect(editor.get('input[aria-label="目标地址 1"]').attributes('aria-describedby')).toBe('tunnel-target-address-help')
    expect(editor.get('#tunnel-target-address-help').text()).toContain('HTTPS 会透传客户端发送的 SNI，无需额外开启')
    await choose(protocol, 'kcp')
    expect(selectField(editor, 'entry_rule_id').findAllComponents(ElOption).map(option => option.props('value'))).toEqual([source.id, destination.id])
    expect(selectField(editor, 'exit_rule_id').findAllComponents(ElOption).map(option => option.props('value'))).toEqual([source.id, destination.id])
    await field(editor, 'name').get('input').setValue('Fixed targets')
    await choose(selectField(editor, 'entry_rule_id'), source.id)
    await choose(selectField(editor, 'exit_rule_id'), destination.id)
    expect(protocol.props('modelValue')).toBe('kcp')
    await createConnection(editor)
    await flushPromises()
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['targetList', false, '请至少填写一个目标地址'])
    expect(document.activeElement).toBe(editor.get('input[aria-label="目标地址 1"]').element)
    expect(createTunnel).not.toHaveBeenCalled()
    await editor.get('input[aria-label="目标地址 1"]').setValue('  app.example:443  ')
    await button(editor, '添加目标地址').trigger('click')
    await editor.get('input[aria-label="目标地址 2"]').setValue('[2001:db8::10]:443')
    await button(editor, '添加目标地址').trigger('click')
    await editor.get('input[aria-label="目标地址 3"]').setValue('unused.example:443')
    await editor.get('button[aria-label="移除目标地址 3"]').trigger('click')
    await choose(selectField(editor, 'strategy'), 'hash')
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({
      name: 'Fixed targets', entry_rule_id: source.id, exit_rule_id: destination.id, protocol: 'kcp', remark: '',
      use_clash_ruleset: false, targets: ['app.example:443', '[2001:db8::10]:443'], strategy: 'hash'
    })
  })

  it('restores tunnel-owned protocol and targets when editing or copying and leaves endpoint choices unassigned in a copy', async () => {
    const configured = { ...udpRelay, protocol: 'h2', use_clash_ruleset: false, targets: ['saved.example:8443'], strategy: 'rand' }
    getTunnelList.mockResolvedValue(result([configured]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, configured.name), 'edit')
    const editor = dialog(wrapper)
    expect(selectField(editor, 'protocol').props('modelValue')).toBe('h2')
    expect(selectField(editor, 'use_original_target').props('modelValue')).toBe(false)
    expect(editor.get('input[aria-label="目标地址 1"]').element.value).toBe('saved.example:8443')
    expect(selectField(editor, 'strategy').props('modelValue')).toBe('rand')
    await choose(selectField(editor, 'protocol'), 'wss')
    await editor.get('input[aria-label="目标地址 1"]').setValue('changed.example:443')
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledExactlyOnceWith(configured.id, {
      name: configured.name, entry_rule_id: mediaSource.id, exit_rule_id: mediaDestination.id, protocol: 'wss', remark: '',
      use_clash_ruleset: false, targets: ['changed.example:443'], strategy: 'rand'
    })
    await command(row(wrapper, configured.name), 'copy')
    const copy = dialog(wrapper)
    expect(selectField(copy, 'entry_rule_id').props('modelValue')).toBe(null)
    expect(selectField(copy, 'exit_rule_id').props('modelValue')).toBe(null)
    await choose(selectField(copy, 'exit_rule_id'), destination.id)
    expect(selectField(copy, 'protocol').props('modelValue')).toBe('h2')
    expect(copy.get('input[aria-label="目标地址 1"]').element.value).toBe('saved.example:8443')
    expect(selectField(copy, 'strategy').props('modelValue')).toBe('rand')
    await button(copy, '取消').trigger('click')
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    await choose(selectField(dialog(wrapper), 'exit_rule_id'), destination.id)
    expect(selectField(dialog(wrapper), 'protocol').props('modelValue')).toBe('tcp')
  })

  it('requires a transparent entry for original targets and keeps fixed addresses when switching modes', async () => {
    const incompatible = { ...source, id: 70, protocol: 'udp', use_clash_ruleset: false, targets: [] }
    const transparent = { ...source, protocol: 'red', use_clash_ruleset: false }
    getRuleList.mockResolvedValue(result([transparent, incompatible, destination]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('Clash tunnel')
    await choose(selectField(editor, 'entry_rule_id'), source.id)
    await choose(selectField(editor, 'exit_rule_id'), destination.id)
    await editor.get('input[aria-label="目标地址 1"]').setValue('saved.example:443')
    await choose(selectField(editor, 'use_original_target'), true)
    expect(editor.find('input[aria-label="目标地址 1"]').exists()).toBe(false)
    await choose(selectField(editor, 'entry_rule_id'), incompatible.id)
    await createConnection(editor)
    await flushPromises()
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['use_original_target', false, '按原始目标需要选择“透明转发（HTTP/HTTPS）”入口'])
    expect(createTunnel).not.toHaveBeenCalled()
    await choose(selectField(editor, 'use_original_target'), false)
    expect(editor.get('input[aria-label="目标地址 1"]').element.value).toBe('saved.example:443')
    await editor.get('button[aria-label="移除目标地址 1"]').trigger('click')
    expect(editor.get('input[aria-label="目标地址 1"]').element.value).toBe('')
    await choose(selectField(editor, 'entry_rule_id'), source.id)
    await choose(selectField(editor, 'use_original_target'), true)
    await choose(selectField(editor, 'match_rules'), true)
    await button(editor, '添加订阅规则集').trigger('click')
    await choose(editor.get('.target-rule-table').getComponent(ElSelect), 2)
    await button(editor, '添加手动域名').trigger('click')
    await editor.get('input[aria-label="手动域名 2"]').setValue('*.manual.example:443')
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({
      name: 'Clash tunnel', entry_rule_id: source.id, exit_rule_id: destination.id, protocol: 'tcp', remark: '',
      use_original_target: true, use_clash_ruleset: false, targets: [], strategy: 'round', ruleset_ids: [2], manual_domains: ['*.manual.example:443']
    })
  })

  it('shows the selected destination bind and the mapped source connection address', async () => {
    const mappedNode = { ...egress, address_mappings: [
      { listen_ip: '10.10.0.7', connect_ip: '198.51.100.77' },
      { listen_ip: '10.10.0.8', connect_ip: '2001:db8::80' }
    ] }
    const mappedDestination = { ...destination, node: mappedNode, listen_ip: '10.10.0.8' }
    const unmappedDestination = { ...mappedDestination, id: 70, listen_ip: '10.10.0.9' }
    getRuleList.mockResolvedValueOnce(result([source, mappedDestination, unmappedDestination]))
    getTunnelList.mockResolvedValueOnce(result([{
      ...relay, exit_node: mappedNode, exit_rule: { ...relayDestination, listen_ip: mappedDestination.listen_ip }
    }, udpRelay]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    const relayRow = row(wrapper, relay.name)
    expect(relayRow.text()).toContain('本机监听 10.10.0.8:65535')
    expect(relayRow.text()).toContain('源端连接 [2001:db8::80]:65535')
    expect(row(wrapper, udpRelay.name).text()).not.toContain('源端连接')

    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    const destinationSelect = selectField(editor, 'exit_rule_id')
    expect(destinationSelect.findAllComponents(ElOption)
      .find(option => option.props('value') === mappedDestination.id).props('label')).toContain('10.10.0.8:9553')
    await choose(destinationSelect, mappedDestination.id)
    expect(editor.get('#destination-entry-help').text()).toContain('源端连接 [2001:db8::80]:9553')
    await choose(destinationSelect, unmappedDestination.id)
    expect(editor.get('#destination-entry-help').text()).not.toContain('源端连接')
  })

  it('loads later entrance pages and preserves a tunnel pair found after the first hundred', async () => {
    const firstPage = Array.from({ length: 100 }, (_, index) => ({ ...source, id: index + 1000 }))
    const secondPage = [destination, mediaSource, mediaDestination]
    getRuleList.mockResolvedValueOnce(result(firstPage, 103)).mockResolvedValueOnce(result(secondPage, 103))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    expect(getRuleList.mock.calls).toEqual([[{ page: 1, pageSize: 100 }], [{ page: 2, pageSize: 100 }]])
    expect(selectField(dialog(wrapper), 'exit_rule_id').findAllComponents(ElOption).map(option => option.props('value'))).toContain(destination.id)
    await button(dialog(wrapper), '取消').trigger('click')

    getRuleList.mockResolvedValueOnce(result(firstPage, 103)).mockResolvedValueOnce(result(secondPage, 103))
    await command(row(wrapper, 'Media relay'), 'edit')
    const editor = dialog(wrapper)
    expect(selectField(editor, 'entry_rule_id').props('modelValue')).toBe(mediaSource.id)
    expect(selectField(editor, 'exit_rule_id').props('modelValue')).toBe(mediaDestination.id)
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledWith(udpRelay.id, expect.objectContaining({
      entry_rule_id: mediaSource.id, exit_rule_id: mediaDestination.id
    }))
  })

  it('retains the loaded endpoint pair and blocks saving when a later refresh page fails', async () => {
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, 'Media relay'), 'edit')
    await button(dialog(wrapper), '取消').trigger('click')

    const firstPage = Array.from({ length: 100 }, (_, index) => ({ ...source, id: index + 1000 }))
    const secondPage = Promise.withResolvers()
    getRuleList.mockResolvedValueOnce(result(firstPage, 102)).mockReturnValueOnce(secondPage.promise)
    await command(row(wrapper, 'Media relay'), 'edit')
    const editor = dialog(wrapper)
    const entry = selectField(editor, 'entry_rule_id')
    const exit = selectField(editor, 'exit_rule_id')
    expect(entry.props('modelValue')).toBe(mediaSource.id)
    expect(exit.props('modelValue')).toBe(mediaDestination.id)
    expect(entry.findAllComponents(ElOption).map(option => option.props('value'))).not.toContain(firstPage[0].id)
    expect(button(editor, '保存更改').element.disabled).toBe(true)

    secondPage.reject(new Error('second page unavailable'))
    await flushPromises()
    expect(editor.get('[role="alert"]').text()).toContain('无法加载端点选项')
    expect(entry.props('modelValue')).toBe(mediaSource.id)
    expect(exit.props('modelValue')).toBe(mediaDestination.id)
    expect(entry.findAllComponents(ElOption).map(option => option.props('value'))).toContain(mediaSource.id)
    expect(entry.findAllComponents(ElOption).map(option => option.props('value'))).not.toContain(firstPage[0].id)
    await editor.get('form').trigger('submit')
    await flushPromises()
    expect(updateTunnel).not.toHaveBeenCalled()

    getRuleList.mockResolvedValueOnce(result(firstPage, 102)).mockResolvedValueOnce(result([mediaSource, mediaDestination], 102))
    await button(editor, '重新加载端点').trigger('click')
    await flushPromises()
    expect(getRuleList.mock.calls.slice(-2)).toEqual([[{ page: 1, pageSize: 100 }], [{ page: 2, pageSize: 100 }]])
    expect(editor.find('[role="alert"]').exists()).toBe(false)
    expect(entry.props('modelValue')).toBe(mediaSource.id)
    expect(exit.props('modelValue')).toBe(mediaDestination.id)
    expect(entry.findAllComponents(ElOption).map(option => option.props('value'))).toContain(firstPage[0].id)
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledExactlyOnceWith(udpRelay.id, {
      name: udpRelay.name, entry_rule_id: mediaSource.id, exit_rule_id: mediaDestination.id, protocol: 'udp', remark: '',
      use_clash_ruleset: true, targets: [], strategy: 'round'
    })
  })

  it('validates endpoint roles and preserves the selected pair after a failed create', async () => {
    const error = new Error('relay already listening')
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('New UDP relay')
    await createConnection(editor)
    await flushPromises()
    expect(wrapper.getComponent(ElForm).emitted('validate')).toContainEqual(['entry_rule_id', false, '请选择源端点'])
    expect(document.activeElement).toBe(selectField(editor, 'entry_rule_id').get('input').element)
    expect(createTunnel).not.toHaveBeenCalled()

    const sourceSelect = selectField(editor, 'entry_rule_id')
    const destinationSelect = selectField(editor, 'exit_rule_id')
    expect(sourceSelect.props('fitInputWidth')).toBe(true)
    expect(destinationSelect.props('fitInputWidth')).toBe(true)
    expect(sourceSelect.findAllComponents(ElOption).map(option => option.props('value'))).toEqual([source.id, destination.id, 23, 24])
    expect(sourceSelect.getComponent(ElOption).props('label')).toContain('TCP 127.0.0.1:443')
    await choose(sourceSelect, source.id)
    expect(destinationSelect.findAllComponents(ElOption).map(option => [option.props('value'), option.props('disabled')])).toEqual([
      [destination.id, false], [23, true]
    ])
    await choose(destinationSelect, destination.id)
    await choose(selectField(editor, 'protocol'), 'udp')
    await editor.get('input[aria-label="目标地址 1"]').setValue('app.example:443')
    await field(editor, 'remark').get('textarea').setValue('new service')
    createTunnel.mockRejectedValueOnce(error)
    await createConnection(editor)
    await flushPromises()
    expect(log).toHaveBeenCalledWith('保存隧道失败:', error)
    expect(getRuleList).toHaveBeenCalledTimes(2)
    expect(field(dialog(wrapper), 'name').get('input').element.value).toBe('New UDP relay')
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenLastCalledWith({
      name: 'New UDP relay', entry_rule_id: source.id, exit_rule_id: destination.id, protocol: 'udp', remark: 'new service',
      use_clash_ruleset: false, targets: ['app.example:443'], strategy: 'round'
    })
    expect(ElMessage.success).toHaveBeenCalledWith('隧道已添加并启动')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
  })

  it('keeps the last Unicode character intact before the tunnel copy suffix', async () => {
    const prefix = 'a'.repeat(94) + '🌐'
    getTunnelList.mockResolvedValueOnce(result([{ ...relay, name: prefix + 'relay' }]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, prefix + 'relay'), 'copy')
    expect(field(dialog(wrapper), 'name').get('input').element.value).toBe(prefix + '-copy')
  })

  it('protects running tunnels, reassigns stopped endpoints, and keeps legacy transport editing', async () => {
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, 'Office relay'), 'edit')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    expect(updateTunnel).not.toHaveBeenCalled()

    await command(row(wrapper, 'Office relay'), 'copy')
    expect(field(dialog(wrapper), 'name').get('input').element.value).toBe('Office relay-copy')
    expect(selectField(dialog(wrapper), 'entry_rule_id').props('modelValue')).toBe(null)
    expect(selectField(dialog(wrapper), 'exit_rule_id').props('modelValue')).toBe(null)
    expect(dialog(wrapper).text()).toContain('选择源端点后预览来源 IP')
    await button(dialog(wrapper), '取消').trigger('click')
    await command(row(wrapper, 'Media relay'), 'edit')
    expect(selectField(dialog(wrapper), 'entry_rule_id').props('modelValue')).toBe(mediaSource.id)
    expect(dialog(wrapper).text()).toContain('沿用此隧道已保存的来源 IP 限制')
    await choose(selectField(dialog(wrapper), 'entry_rule_id'), source.id)
    await choose(selectField(dialog(wrapper), 'exit_rule_id'), destination.id)
    await choose(selectField(dialog(wrapper), 'use_original_target'), false)
    await dialog(wrapper).get('input[aria-label="目标地址 1"]').setValue('app.example:443')
    await button(dialog(wrapper), '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenLastCalledWith(13, {
      name: 'Media relay', entry_rule_id: source.id, exit_rule_id: destination.id, protocol: 'udp', remark: '',
      use_original_target: false, use_clash_ruleset: false, targets: ['app.example:443'], strategy: 'round', ruleset_ids: [], manual_domains: []
    })
    expect(ElMessage.success).toHaveBeenCalledWith('隧道已更新')
    await command(row(wrapper, 'Unknown relay'), 'edit')
    expect(selectField(dialog(wrapper), 'protocol').props('modelValue')).toBe('tcp')
    expect(field(dialog(wrapper), 'relay_port').get('input').element.value).toBe('8443')
    expect(selectField(dialog(wrapper), 'protocol').props('filterable')).toBe(true)
    expect(selectField(dialog(wrapper), 'protocol').findAllComponents(ElOption).map(option => option.props('value'))).toEqual(expect.arrayContaining(['h2', 'wss', 'kcp']))
    await choose(selectField(dialog(wrapper), 'protocol'), 'h2')
    await button(dialog(wrapper), '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenLastCalledWith(14, {
      name: 'Unknown relay', protocol: 'h2', relay_port: 8443, remark: ''
    })
  })

  it('previews the automatic entry allowlist without manual controls and follows a changed entry', async () => {
    getRoutingNodes.mockResolvedValue([
      { ...ingress, manual_addresses: ['192.0.2.1', '198.51.100.40'], local_addresses: ['192.0.2.1', '10.0.0.5'] },
      { ...egress, manual_addresses: ['198.51.100.90', '2001:db8:1::9'] },
      { ...legacyNode, manual_addresses: ['198.51.100.3', '198.51.100.50'] }
    ])
    const alternative = { ...source, id: 73, node_id: legacyNode.id, node: legacyNode, role: 'entry' }
    const exit = { ...destination, role: 'exit', targets: ['app.example:443'] }
    getRuleList.mockResolvedValue(result([source, alternative, exit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(wrapper.findAllComponents(ElDropdownItem).map(item => item.props('command'))).not.toContain('allowlist')
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    const allowlist = editor.get('section[aria-labelledby="tunnel-allowlist-title"]')
    expect(allowlist.text()).toContain('根据入口节点 IP 自动生成')
    expect(allowlist.find('input').exists()).toBe(false)
    expect(editor.find('#tunnel-allowlist-nodes').exists()).toBe(false)
    await field(editor, 'name').get('input').setValue('Automatic source')
    await choose(selectField(editor, 'entry_rule_id'), source.id)
    expect(allowlist.findAll('code').map(item => item.text())).toEqual(['192.0.2.1', '192.0.2.2', '2001:db8::1', '198.51.100.40', '10.0.0.5'])
    await choose(selectField(editor, 'entry_rule_id'), alternative.id)
    expect(allowlist.findAll('code').map(item => item.text())).toEqual(['198.51.100.3', '198.51.100.50'])
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({ name: udpRelay.name, entry_rule_id: alternative.id, exit_rule_id: exit.id, remark: '' })
  })

  it('allows creating an automatic allowlist before the entry has reported a source IP', async () => {
    const waitingNode = { id: 75, name: '待上报入口' }
    const entry = { ...source, node_id: waitingNode.id, node: waitingNode, role: 'entry' }
    const exit = { ...destination, role: 'exit', targets: ['app.example:443'] }
    getRoutingNodes.mockResolvedValue([waitingNode, egress])
    getRuleList.mockResolvedValue(result([entry, exit]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(wrapper, '添加隧道').trigger('click')
    await flushPromises()
    const editor = dialog(wrapper)
    await field(editor, 'name').get('input').setValue('Waiting entry')
    await choose(selectField(editor, 'entry_rule_id'), entry.id)
    await choose(selectField(editor, 'exit_rule_id'), exit.id)
    const preview = editor.get('.tunnel-allowlist-preview')
    expect(preview.text()).toContain('入口节点暂无来源 IP，等待入口上报后白名单自动生效')
    expect(preview.find('code').exists()).toBe(false)
    await createConnection(editor)
    await flushPromises()
    expect(createTunnel).toHaveBeenCalledExactlyOnceWith({ name: 'Waiting entry', entry_rule_id: entry.id, exit_rule_id: exit.id, remark: '' })
  })

  it('previews automatic allowlists while editing and lets the backend follow a changed entry', async () => {
    const automatic = { ...udpRelay, auto_allowlist: true }
    const alternative = { ...source, id: 73 }
    getRuleList.mockResolvedValue(result([...entrances, alternative]))
    getTunnelList.mockResolvedValue(result([automatic]))
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, automatic.name), 'edit')
    const editor = dialog(wrapper)
    expect(editor.get('.tunnel-allowlist-preview').findAll('code').map(item => item.text())).toEqual([legacyNode.ipv4])
    await choose(selectField(editor, 'entry_rule_id'), alternative.id)
    expect(editor.get('.tunnel-allowlist-preview').findAll('code').map(item => item.text())).toEqual(ingress.addresses)
    await choose(selectField(editor, 'use_original_target'), false)
    await editor.get('input[aria-label="目标地址 1"]').setValue('app.example:443')
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledWith(automatic.id, expect.objectContaining({ entry_rule_id: alternative.id }))
    expect(updateTunnel.mock.calls[0][1]).not.toHaveProperty('allowlist_node_ids')
    expect(updateTunnel.mock.calls[0][1]).not.toHaveProperty('auto_allowlist')
  })

  it('shows legacy saved source IPs read-only without overwriting their allowlist', async () => {
    getRoutingNodes.mockResolvedValue([ingress, { ...egress, manual_addresses: ['198.51.100.90', '2001:db8:1::9'], local_addresses: ['10.0.0.9'] }, legacyNode])
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await command(row(wrapper, udpRelay.name), 'edit')
    const editor = dialog(wrapper)
    const allowlist = editor.get('section[aria-labelledby="tunnel-allowlist-title"]')
    expect(allowlist.text()).toContain('沿用此隧道已保存的来源 IP 限制')
    expect(allowlist.findAll('code').map(item => item.text())).toEqual(['198.51.100.90', '2001:db8:1::9'])
    expect(allowlist.find('input').exists()).toBe(false)
    await button(editor, '保存更改').trigger('click')
    await flushPromises()
    expect(updateTunnel).toHaveBeenCalledWith(udpRelay.id, expect.any(Object))
    expect(updateTunnel.mock.calls[0][1]).not.toHaveProperty('allowlist_node_ids')
  })

  it('tests the selected running tunnel and shows the result inside the dialog', async () => {
    const pending = Promise.withResolvers()
    testTunnel.mockReturnValueOnce(pending.promise)
    const wrapper = mountInventory(Tunnels)
    await flushPromises()

    await button(row(wrapper, relay.name), '测试').trigger('click')
    const popup = dialog(wrapper)
    expect(popup.text()).toContain(relay.name)
    expect(popup.text()).toContain(ingress.name)
    expect(popup.text()).toContain(officeExit.name)
    expect(testTunnel).not.toHaveBeenCalled()
    const start = button(popup, '开始测试')
    await start.trigger('click')
    await start.trigger('click')
    expect(testTunnel).toHaveBeenCalledExactlyOnceWith(relay.id)
    expect(popup.get('[role="status"]').text()).toContain('正在测试隧道转发')
    expect(start.classes()).toContain('is-loading')
    expect(button(popup, '测试中…').element.disabled).toBe(true)

    pending.resolve({ data: { success: true, latency_ms: 42 } })
    await flushPromises()
    expect(popup.get('[role="status"]').text()).toContain('隧道转发正常')
    expect(popup.text()).toContain('往返耗时 42 ms')
    expect(start.classes()).not.toContain('is-loading')

    testTunnel.mockRejectedValueOnce({ response: { data: { message: '出口节点离线' } } })
    await button(popup, '重新测试').trigger('click')
    await flushPromises()
    expect(popup.get('[role="status"]').text()).toContain('测试失败')
    expect(popup.text()).toContain('出口节点离线')
    expect(popup.text()).not.toContain('往返耗时')
    await button(popup, '关闭').trigger('click')

    await button(row(wrapper, udpRelay.name), '测试').trigger('click')
    expect(dialog(wrapper).text()).toContain('请先启动隧道')
    expect(dialog(wrapper).text()).not.toContain('出口节点离线')
    expect(button(dialog(wrapper), '开始测试').element.disabled).toBe(true)
    expect(testTunnel).toHaveBeenCalledTimes(2)
  })

  it('shows Relay handshake success when the target policy prevents the round-trip test', async () => {
    const policyMessage = '出口目标策略拒绝了临时回环测试目标（127.0.0.1）。'
    const roundTripMessage = '临时测试目标未获放行，未执行测试数据往返。'
    const recommendation = '请通过入口使用出口目标策略允许的业务地址验证转发。'
    testTunnel.mockResolvedValueOnce({ data: {
      success: false,
      partial: true,
      latency_ms: 0,
      failure_stage: 'exit_target_policy',
      recommendation,
      diagnostics: [
        { stage: 'relay_handshake', status: 'passed', message: '入口已通过出口 Relay 握手。' },
        { stage: 'exit_target_policy', status: 'failed', message: policyMessage },
        { stage: 'relay_round_trip', status: 'skipped', message: roundTripMessage }
      ]
    } })
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(row(wrapper, relay.name), '测试').trigger('click')
    const popup = dialog(wrapper)
    await button(popup, '开始测试').trigger('click')
    await flushPromises()

    const status = popup.get('[role="status"]')
    expect(status.get('.tunnel-test-result-card').classes()).toContain('is-partial')
    expect(status.get('.tunnel-test-result h3').text()).toBe('Relay 握手通过')
    expect(status.get('.tunnel-test-stage').text()).toBe('失败环节 · 出口 Relay 目标策略')
    expect(status.text()).toContain(policyMessage)
    expect(status.text()).toContain('Relay 数据往返未验证。')
    expect(status.text()).toContain(recommendation)
    expect(status.text()).not.toContain('往返耗时')
    const checks = popup.get('[aria-labelledby="tunnel-test-checks-title"]')
    expect(checks.findAll('li').map(item => item.get('.ops-status').text())).toEqual(['通过', '失败', '未验证'])
    expect(checks.get('li.is-danger strong').text()).toBe('出口 Relay 目标策略')
    expect(checks.get('li.is-danger p').text()).toBe(policyMessage)
    expect(checks.text()).toContain(roundTripMessage)
  })

  it('shows the failed stage, next check and diagnostic evidence, then replaces them on retry', async () => {
    testTunnel.mockRejectedValueOnce({
      response: {
        data: {
          message: '测试数据往返失败',
          data: {
            success: false,
            failure_stage: 'relay_handshake',
            recommendation: '请通过入口使用出口目标策略允许的业务地址验证转发。',
            diagnostics: [
              { stage: 'entry_chain', status: 'passed', message: '已找到入口转发链。' },
              { stage: 'relay_round_trip', status: 'failed', message: '未收到出口回包。' },
              { stage: 'relay_handshake', status: 'failed', message: '出口 Relay 的目标策略拒绝了临时回环测试目标（127.0.0.1）。' },
              {
                stage: 'relay_policy',
                status: 'passed',
                message: '本次探测已通过出口 Relay 的来源白名单检查。当前配置的白名单条目：192.0.2.10、2001:db8::/32。'
              },
              { stage: 'relay_connection', status: 'skipped', message: '当前协议不支持单独检查。' }
            ]
          }
        }
      }
    })
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    await button(row(wrapper, relay.name), '测试').trigger('click')
    const popup = dialog(wrapper)
    const start = button(popup, '开始测试')
    await start.trigger('click')
    await flushPromises()

    const status = popup.get('[role="status"]')
    expect(status.text()).toContain('失败环节 · Relay 握手或转发')
    expect(status.text()).toContain('出口 Relay 的目标策略拒绝了临时回环测试目标（127.0.0.1）。')
    expect(popup.get('[aria-labelledby="tunnel-test-recommendation-title"]').text()).toContain('请通过入口使用出口目标策略允许的业务地址验证转发。')
    const checks = popup.get('[aria-labelledby="tunnel-test-checks-title"]')
    expect(checks.element.open).toBe(false)
    expect(checks.get('summary').findAll('.ops-status').map(item => item.text())).toEqual(['2 项失败', '2 项通过', '1 项未验证'])
    checks.get('summary').element.click()
    expect(checks.element.open).toBe(true)
    expect(checks.findAll('li').map(item => item.get('.ops-status').text())).toEqual(['通过', '失败', '失败', '通过', '未验证'])
    expect(checks.text()).toContain('未收到出口回包。')
    const relayPolicy = checks.findAll('li').find(item => item.get('strong').text() === '出口 Relay 访问策略')
    expect(relayPolicy.get('p').text()).toBe('本次探测已通过出口 Relay 的来源白名单检查。当前配置的白名单条目：192.0.2.10、2001:db8::/32。')

    testTunnel.mockResolvedValueOnce({ data: {
      success: true,
      latency_ms: 36,
      diagnostics: [{ stage: 'relay_round_trip', status: 'passed', message: '已收到出口回包。' }]
    } })
    await button(popup, '重新测试').trigger('click')
    await flushPromises()
    expect(status.text()).toContain('往返耗时 36 ms')
    const retryChecks = popup.get('[aria-labelledby="tunnel-test-checks-title"]')
    expect(retryChecks.element.open).toBe(false)
    expect(retryChecks.findAll('li')).toHaveLength(1)
    expect(retryChecks.text()).toContain('已收到出口回包。')
    expect(popup.text()).not.toContain('检查出口安全组')
  })

  it('disables competing toggles during a pending start and confirms deletions', async () => {
    const log = vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    const pending = Promise.withResolvers()
    startTunnel.mockReturnValueOnce(pending.promise)
    const start = button(row(wrapper, 'Media relay'), '启动')
    await start.trigger('click')
    expect(start.classes()).toContain('is-loading')
    expect(button(row(wrapper, 'Office relay'), '停止').element.disabled).toBe(true)
    const failure = new Error('relay unreachable')
    pending.reject(failure)
    await flushPromises()
    expect(log).toHaveBeenCalledWith('更新隧道状态失败:', failure)
    expect(start.classes()).not.toContain('is-loading')
    await start.trigger('click')
    await flushPromises()
    expect(startTunnel).toHaveBeenLastCalledWith(13)
    expect(ElMessage.success).toHaveBeenCalledWith('隧道已启动')
    await button(row(wrapper, 'Office relay'), '停止').trigger('click')
    await flushPromises()
    expect(stopTunnel).toHaveBeenCalledWith(12)
    expect(ElMessage.success).toHaveBeenCalledWith('隧道已停止')

    ElMessageBox.confirm.mockRejectedValueOnce('cancel').mockRejectedValueOnce('close')
    await command(row(wrapper, 'Media relay'), 'delete')
    expect(ElMessageBox.confirm).toHaveBeenCalledWith('确定要删除隧道「Media relay」吗？这会停止该隧道的全部连接。', '删除隧道',
      expect.objectContaining({
        confirmButtonText: '删除隧道', confirmButtonClass: 'el-button--danger', cancelButtonText: '取消', type: 'warning'
      }))
    await command(row(wrapper, 'Media relay'), 'delete')
    expect(deleteTunnel).not.toHaveBeenCalled()
    deleteTunnel.mockRejectedValueOnce(failure)
    await command(row(wrapper, 'Media relay'), 'delete')
    expect(log).toHaveBeenCalledWith('删除隧道失败:', failure)
    await command(row(wrapper, 'Media relay'), 'delete')
    expect(deleteTunnel).toHaveBeenLastCalledWith(13)
    expect(ElMessage.success).toHaveBeenCalledWith('隧道已删除')
    expect(router.currentRoute.value.name).toBe('Tunnels')
  })

  it('refreshes affected tunnels after a start fails', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const wrapper = mountInventory(Tunnels)
    await flushPromises()
    expect(row(wrapper, relay.name).text()).toContain('运行中')
    startTunnel.mockRejectedValueOnce(new Error('shared tunnel restart failed'))
    getTunnelList.mockResolvedValueOnce(result([{ ...relay, status: 'stopped' }, udpRelay]))

    await button(row(wrapper, udpRelay.name), '启动').trigger('click')
    await flushPromises()

    expect(row(wrapper, relay.name).text()).toContain('已停止')
  })
})
