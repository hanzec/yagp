import { VideoPause, VideoPlay, Warning } from '@element-plus/icons-vue'

export const forwardingStates = {
  running: { label: '运行中', icon: VideoPlay, tone: 'success' },
  stopped: { label: '已停止', icon: VideoPause },
  error: { label: '异常', icon: Warning, tone: 'danger' }
}

export const auditActions = {
  create: { label: '创建', tone: 'success' },
  update: { label: '更新', tone: 'warning' },
  delete: { label: '删除', tone: 'danger' },
  start: { label: '启动', tone: 'success' },
  stop: { label: '停止' },
  auto_upgrade: { label: '自动升级' }
}
