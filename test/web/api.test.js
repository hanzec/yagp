import { AxiosError } from 'axios'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ElMessage } from 'element-plus'
import request from '@/utils/request'
import * as node from '@/api/node'
import * as rule from '@/api/rule'
import * as tunnel from '@/api/tunnel'
import * as system from '@/api/system'
import { getUserInfo } from '@/api/auth'
import { getLogList } from '@/api/log'
import { getDashboardStats } from '@/api/stats'

vi.mock('element-plus', () => ({ ElMessage: { error: vi.fn() } }))

const response = (config, data) => ({
  status: 200, statusText: 'OK', headers: {}, config, data
})

const adapter = vi.fn()
beforeEach(() => {
  adapter.mockReset().mockImplementation(config => Promise.resolve(response(config, { code: 0, data: { ok: true } })))
  request.defaults.adapter = adapter
  ElMessage.error.mockClear()
})

describe('panel API contracts', () => {
  const filters = { page: 2, pageSize: 10, status: 'online' }
  const body = { name: 'edge' }
  const calibration = { input_bytes: 60, output_bytes: 80 }
  const subscription = { name: 'Office', url: 'https://example.test/rules.yaml' }
  const signal = new AbortController().signal
  const timeout = { timeout: 25000 }
  const silent = { silentError: true }

  it.each([
    ['identity', getUserInfo, 'get', '/auth/info'],
    ['dashboard', getDashboardStats, 'get', '/dashboard/stats', silent],
    ['audit log', () => getLogList(filters), 'get', '/logs', { params: filters }],
    ['recent logs', () => getLogList({ page: 1, pageSize: 5 }, silent), 'get', '/logs',
      { params: { page: 1, pageSize: 5 }, ...silent }],
    ['node list', () => node.getNodeList(filters), 'get', '/nodes', { params: filters }],
    ['node details', () => node.getNode(42), 'get', '/nodes/42', silent],
    ['create node', () => node.createNode(body), 'post', '/nodes', { data: body }],
    ['update node', () => node.updateNode(42, body), 'put', '/nodes/42', { data: body }],
    ['delete node', () => node.deleteNode(42), 'delete', '/nodes/42'],
    ['node config', () => node.getNodeConfig(42), 'get', '/nodes/42/config'],
    ['calibrate traffic', () => node.calibrateNodeTraffic(42, calibration), 'put', '/nodes/42/traffic',
      { ...timeout, ...silent, data: calibration }],
    ['registration token', () => node.issueNodeRegistrationToken(42), 'post', '/nodes/42/registration-token', silent],
    ['Gost status', () => node.getGostService(42), 'get', '/nodes/42/gost/service', silent],
    ['restart Gost', () => node.restartGostService(42), 'post', '/nodes/42/gost/restart', { ...timeout, ...silent, data: null }],
    ['Gost logs', () => node.getGostLogs(42), 'get', '/nodes/42/gost/logs', silent],
    ['nft config preview', () => node.getNodeNftConfig(42), 'get', '/nodes/42/nft', silent],
    ['node firewall status', () => node.getNodeFirewallStatus(42), 'get', '/nodes/42/firewall', silent],
    ['node upgrade status', () => node.getNodeUpgradeStatus(42), 'get', '/nodes/42/upgrade', silent],
    ['start upgrade', () => node.upgradeNodeComponent(42, 'daemon'), 'post', '/nodes/42/upgrade/daemon', { ...timeout, ...silent, data: null }],
    ['rule list', () => rule.getRuleList(filters), 'get', '/rules', { params: filters }],
    ['create rule', () => rule.createRule(body), 'post', '/rules', { data: body }],
    ['check rule listener', () => rule.checkRuleListener(5), 'post', '/rules/5/listener-check', { silentError: true }],
    ['update rule', () => rule.updateRule(42, body), 'put', '/rules/42', { data: body }],
    ['delete rule', () => rule.deleteRule(42), 'delete', '/rules/42'],
    ['start rule', () => rule.startRule(42), 'post', '/rules/42/start'],
    ['stop rule', () => rule.stopRule(42), 'post', '/rules/42/stop'],
    ['tunnel list', () => tunnel.getTunnelList(filters), 'get', '/tunnels', { params: filters }],
    ['tunnel details', () => tunnel.getTunnel(42, signal), 'get', '/tunnels/42', { ...silent, signal }],
    ['tunnel metrics', () => tunnel.getTunnelMetrics(42, '6h', signal), 'get', '/tunnels/42/metrics',
      { ...silent, signal, params: { range: '6h' } }],
    ['create tunnel', () => tunnel.createTunnel(body), 'post', '/tunnels', { timeout: 0, data: body }],
    ['update tunnel', () => tunnel.updateTunnel(42, body), 'put', '/tunnels/42', { data: body }],
    ['delete tunnel', () => tunnel.deleteTunnel(42), 'delete', '/tunnels/42'],
    ['start tunnel', () => tunnel.startTunnel(42), 'post', '/tunnels/42/start', { timeout: 0 }],
    ['stop tunnel', () => tunnel.stopTunnel(42), 'post', '/tunnels/42/stop'],
    ['test tunnel', () => tunnel.testTunnel(42), 'post', '/tunnels/42/test', { timeout: 15000, ...silent }],
    ['settings', system.getSystemConfig, 'get', '/system/config', silent],
    ['public settings', system.getPublicSystemConfig, 'get', '/system/public-config'],
    ['update settings', () => system.updateSystemConfig(body), 'put', '/system/config', { ...silent, data: body }],
    ['test email', () => system.sendTestEmail(body), 'post', '/system/email/test', { ...silent, data: body }],
    ['test Bark', () => system.sendTestBark(body), 'post', '/system/bark/test', { ...silent, data: body }],
    ['backup', system.backupSystem, 'post', '/system/backup', { timeout: 0 }],
    ['ruleset', system.getGostRuleset, 'get', '/system/gost-ruleset', silent],
    ['update ruleset', () => system.updateGostRuleset(subscription.url, [42]), 'put', '/system/gost-ruleset',
      { ...timeout, ...silent, data: { url: subscription.url, node_ids: [42] } }],
    ['list rulesets', system.getGostRulesets, 'get', '/system/gost-rulesets', silent],
    ['create ruleset', () => system.createGostRuleset(subscription), 'post', '/system/gost-rulesets',
      { ...timeout, ...silent, data: subscription }],
    ['update named ruleset', () => system.updateNamedGostRuleset(42, subscription), 'put', '/system/gost-rulesets/42',
      { ...timeout, ...silent, data: subscription }],
    ['delete ruleset', () => system.deleteGostRuleset(42), 'delete', '/system/gost-rulesets/42', silent]
  ])('%s uses the expected method, path and request options', async (_name, call, method, url, expected = {}) => {
    await expect(call()).resolves.toEqual({ code: 0, data: { ok: true } })
    expect(adapter).toHaveBeenCalledTimes(1)
    const [config] = adapter.mock.calls[0]
    const { data, signal: expectedSignal, ...options } = expected
    expect(config).toEqual(expect.objectContaining({ baseURL: '/api/v1', method, url, ...options }))
    if (data === undefined) expect(config.data).toBeUndefined()
    else expect(JSON.parse(config.data)).toEqual(data)
    if (expectedSignal) expect(config.signal).toBe(expectedSignal)
  })

  it('follows the lightweight node options cursor until the final page', async () => {
    adapter.mockImplementation(config => Promise.resolve(response(config, {
      code: 0,
      data: config.params.before ? { list: [{ id: 1 }], next: 0 } : { list: [{ id: 5 }, { id: 2 }], next: 2 }
    })))
    await expect(node.getRoutingNodes()).resolves.toEqual([{ id: 5 }, { id: 2 }, { id: 1 }])
    expect(adapter.mock.calls.map(([config]) => [config.url, config.params.before])).toEqual([
      ['/nodes/options', undefined], ['/nodes/options', 2]
    ])
  })

  it('handles an empty inventory response', async () => {
    adapter.mockImplementation(config => Promise.resolve(response(config, { code: 0, data: { list: [], next: 0 } })))
    await expect(node.getRoutingNodes()).resolves.toEqual([])
    expect(adapter).toHaveBeenCalledTimes(1)
  })
})

describe('panel request errors', () => {
  it.each([
    [403, '此操作需要管理员权限', '此操作需要管理员权限'],
    [403, undefined, '拒绝访问'],
    [404, undefined, '请求地址不存在'],
    [503, '维护中', '维护中'],
    [500, undefined, '请求失败'],
    [undefined, undefined, '网络错误']
  ])('reports HTTP %s errors using the panel message when appropriate', async (status, serverMessage, message) => {
    adapter.mockImplementation(config => Promise.reject(new AxiosError('transport failure', undefined, config, undefined,
      status ? { status, data: serverMessage ? { message: serverMessage } : undefined } : undefined)))
    await expect(getUserInfo()).rejects.toThrow('transport failure')
    expect(ElMessage.error).toHaveBeenCalledExactlyOnceWith(message)
  })

  it('passes SMTP authentication errors to the form without redirecting or duplicating the alert', async () => {
    adapter.mockImplementation(config => Promise.reject(new AxiosError('SMTP failure', undefined, config, undefined, {
      status: 401, data: { code: 10405, message: 'SMTP认证失败' }
    })))
    await expect(system.sendTestEmail({})).rejects.toMatchObject({ response: { data: { message: 'SMTP认证失败' } } })
    expect(ElMessage.error).not.toHaveBeenCalled()
  })

  it('rejects business errors, preserving the message and handling an absent message', async () => {
    adapter.mockImplementationOnce(config => Promise.resolve(response(config, { code: 100, message: '端口已占用' })))
      .mockImplementationOnce(config => Promise.resolve(response(config, { code: 100 })))
    await expect(node.createNode({ name: 'duplicate' })).rejects.toThrow('端口已占用')
    await expect(node.createNode({ name: 'duplicate' })).rejects.toThrow('请求失败')
    expect(ElMessage.error.mock.calls).toEqual([['端口已占用'], ['请求失败']])
  })

  it('passes ruleset errors to the inline alert without a duplicate notification', async () => {
    const message = '选择目标节点前请填写规则集链接'
    adapter.mockImplementationOnce(config => Promise.reject(new AxiosError('bad request', undefined, config, undefined, {
      status: 400, data: { message }
    })))
    await expect(system.updateGostRuleset('', [42])).rejects.toMatchObject({ response: { data: { message } } })
    expect(ElMessage.error).not.toHaveBeenCalled()
  })

  it('lets silent dialogs handle transport and business failures inline', async () => {
    adapter.mockImplementationOnce(config => Promise.reject(new AxiosError('unreachable', undefined, config)))
      .mockImplementationOnce(config => Promise.resolve(response(config, { code: 403, message: '令牌已失效' })))
      .mockRejectedValueOnce(new Error('no request config'))
    await expect(node.getNodeUpgradeStatus(42)).rejects.toThrow('unreachable')
    await expect(node.issueNodeRegistrationToken(42)).rejects.toThrow('令牌已失效')
    expect(ElMessage.error).not.toHaveBeenCalled()
    await expect(getUserInfo()).rejects.toThrow('no request config')
    expect(ElMessage.error).toHaveBeenCalledExactlyOnceWith('网络错误')
  })
})
