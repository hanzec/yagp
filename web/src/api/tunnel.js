import request from '@/utils/request'

export const getTunnelList = params => request.get('/tunnels', { params })
export const getTunnel = (id, signal) => request.get(`/tunnels/${id}`, { signal, silentError: true })
export const getTunnelMetrics = (id, range, signal) =>
  request.get(`/tunnels/${id}/metrics`, { params: { range }, signal, silentError: true })

export const createTunnel = data => request.post('/tunnels', data, { timeout: 0 })
export const updateTunnel = (id, data) => request.put(`/tunnels/${id}`, data)
export const deleteTunnel = id => request.delete(`/tunnels/${id}`)
export const startTunnel = id => request.post(`/tunnels/${id}/start`, undefined, { timeout: 0 })
export const stopTunnel = id => request.post(`/tunnels/${id}/stop`)
export const testTunnel = id =>
  request.post(`/tunnels/${id}/test`, undefined, { timeout: 15000, silentError: true })
