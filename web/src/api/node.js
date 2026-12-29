import request from '@/utils/request'

const silent = { silentError: true }
const operationOptions = { ...silent, timeout: 25000 }

export const getNodeList = params => request.get('/nodes', { params })
export const getNode = id => request.get(`/nodes/${id}`, silent)
export const createNode = data => request.post('/nodes', data)
export const updateNode = (id, data) => request.put(`/nodes/${id}`, data)
export const issueNodeRegistrationToken = id =>
  request.post(`/nodes/${id}/registration-token`, undefined, silent)
export const deleteNode = id => request.delete(`/nodes/${id}`)
export const getNodeConfig = id => request.get(`/nodes/${id}/config`)

export const calibrateNodeTraffic = (id, calibration) =>
  request.put(`/nodes/${id}/traffic`, calibration, operationOptions)
export const getGostService = id => request.get(`/nodes/${id}/gost/service`, silent)
export const restartGostService = id => request.post(`/nodes/${id}/gost/restart`, null, operationOptions)
export const getGostLogs = id => request.get(`/nodes/${id}/gost/logs`, silent)
export const getNodeNftConfig = id => request.get(`/nodes/${id}/nft`, silent)
export const getNodeFirewallStatus = id => request.get(`/nodes/${id}/firewall`, silent)
export const getNodeUpgradeStatus = id => request.get(`/nodes/${id}/upgrade`, silent)
export const upgradeNodeComponent = (id, component) =>
  request.post(`/nodes/${id}/upgrade/${component}`, null, operationOptions)

export async function getRoutingNodes() {
  const nodes = []
  let before
  do {
    const { data } = await request.get('/nodes/options', { params: { before } })
    nodes.push(...data.list)
    before = data.next
  } while (before)
  return nodes
}
