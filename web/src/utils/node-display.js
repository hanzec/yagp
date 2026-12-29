import { CircleCheck, CircleClose, Warning } from '@element-plus/icons-vue'

export const nodeStates = {
  online: { label: '在线', icon: CircleCheck, tone: 'success' },
  upgrade_required: { label: '需要升级', icon: Warning, tone: 'warning' },
  offline: { label: '离线', icon: CircleClose },
  error: { label: '异常', icon: Warning, tone: 'danger' }
}

export const nodeHealthStatus = (node) => node.health_status ?? node.status

export const trafficResetPeriods = { none: '不重置', daily: '每日重置', weekly: '每周重置', monthly: '每月重置' }

const dateFormatter = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'short' })
export const formatTime = (value) => dateFormatter.format(new Date(value))

const reportedNodeAddresses = (node) => node.addresses?.length ? node.addresses : [node.ipv4, node.ipv6].filter(Boolean)

export const nodeAddresses = (node) => [...new Set([...reportedNodeAddresses(node), ...(node.manual_addresses || [])])]

export const nodeListenAddresses = (node) => node?.local_addresses ?? (node ? [...new Set(reportedNodeAddresses(node))] : [])

export const nodeIPs = (node, family) => [...new Set([...reportedNodeAddresses(node), ...(node.local_addresses || [])])]
  .filter(address => address.includes(':') === (family === 6))

export const formatNodeTrafficUsage = (node) => {
  const used = formatGigabytes(node.traffic_current_period_used_bytes)
  const limit = node.traffic_limit_bytes > 0 ? formatGigabytes(node.traffic_limit_bytes) : 'Unlimited'
  return `${used} / ${limit}`
}

function formatGigabytes(bytes) {
  if (bytes == null) return '未统计'
  const gigabytes = bytes / 1e9
  if (gigabytes > 0 && gigabytes < 0.01) return '<0.01 GB'
  return gigabytes.toFixed(2) + ' GB'
}

const trafficUnits = ['B', 'KB', 'MB', 'GB', 'TB', 'PB', 'EB']
const trafficFormat = new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2 })

export function formatBytes(bytes = 0) {
  const index = Math.min(Math.floor(Math.log10(Math.max(1, bytes)) / 3), trafficUnits.length - 1)
  return `${trafficFormat.format(bytes / 1000 ** index)} ${trafficUnits[index]}`
}
