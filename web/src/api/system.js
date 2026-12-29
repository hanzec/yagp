import request from '@/utils/request'

export const getSystemConfig = () => request.get('/system/config')
export const getPublicSystemConfig = () => request.get('/system/public-config')
export const updateSystemConfig = data => request.put('/system/config', data)
export const sendTestEmail = data => request.post('/system/email/test', data)
export const sendTestBark = data => request.post('/system/bark/test', data, { silentError: true })
export const backupSystem = () => request.post('/system/backup', undefined, { timeout: 0 })

export const getGostRuleset = () => request.get('/system/gost-ruleset')
export const getGostRulesets = () => request.get('/system/gost-rulesets')
export const updateGostRuleset = (url, nodeIds) =>
  request.put('/system/gost-ruleset', { url, node_ids: nodeIds }, { timeout: 25000 })
export const createGostRuleset = data =>
  request.post('/system/gost-rulesets', data, { timeout: 25000, silentError: true })
export const updateNamedGostRuleset = (id, data) =>
  request.put(`/system/gost-rulesets/${id}`, data, { timeout: 25000, silentError: true })
export const deleteGostRuleset = id => request.delete(`/system/gost-rulesets/${id}`, { silentError: true })
