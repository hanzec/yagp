import request from '@/utils/request'

const silent = { silentError: true }
const rulesetWriteOptions = { ...silent, timeout: 25000 }

export const getSystemConfig = () => request.get('/system/config', silent)
export const getPublicSystemConfig = () => request.get('/system/public-config')
export const updateSystemConfig = data => request.put('/system/config', data, silent)
export const sendTestEmail = data => request.post('/system/email/test', data, silent)
export const sendTestBark = data => request.post('/system/bark/test', data, silent)
export const backupSystem = () => request.post('/system/backup', undefined, { timeout: 0 })

export const getGostRuleset = () => request.get('/system/gost-ruleset', silent)
export const getGostRulesets = () => request.get('/system/gost-rulesets', silent)
export const updateGostRuleset = (url, nodeIds) =>
  request.put('/system/gost-ruleset', { url, node_ids: nodeIds }, rulesetWriteOptions)
export const createGostRuleset = data => request.post('/system/gost-rulesets', data, rulesetWriteOptions)
export const updateNamedGostRuleset = (id, data) =>
  request.put(`/system/gost-rulesets/${id}`, data, rulesetWriteOptions)
export const deleteGostRuleset = id => request.delete(`/system/gost-rulesets/${id}`, silent)
