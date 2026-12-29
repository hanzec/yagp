import request from '@/utils/request'

export const getRuleList = params => request.get('/rules', { params })
export const createRule = data => request.post('/rules', data)
export const checkRuleListener = id =>
  request.post(`/rules/${id}/listener-check`, undefined, { silentError: true })
export const updateRule = (id, data) => request.put(`/rules/${id}`, data)
export const deleteRule = id => request.delete(`/rules/${id}`)
export const startRule = id => request.post(`/rules/${id}/start`)
export const stopRule = id => request.post(`/rules/${id}/stop`)
