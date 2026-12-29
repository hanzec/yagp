import request from '@/utils/request'

export const getLogList = (params, { silentError } = {}) => request.get('/logs', { params, silentError })
