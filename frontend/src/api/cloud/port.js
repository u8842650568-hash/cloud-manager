import request from '@/utils/request'

// 获取端口转发列表
export function getPortList(params) {
  return request({
    url: '/ports',
    method: 'get',
    params
  })
}

// 获取端口转发详情
export function getPortDetail(id) {
  return request({
    url: `/ports/${id}`,
    method: 'get'
  })
}

// 创建端口转发
export function createPort(data) {
  return request({
    url: '/ports',
    method: 'post',
    data
  })
}

// 更新端口转发
export function updatePort(id, data) {
  return request({
    url: `/ports/${id}`,
    method: 'put',
    data
  })
}

// 删除端口转发
export function deletePort(id) {
  return request({
    url: `/ports/${id}`,
    method: 'delete'
  })
}

// 检查端口可用性
export function checkPort(port) {
  return request({
    url: '/ports/check',
    method: 'get',
    params: { port }
  })
}

// 获取可用端口
export function getAvailablePort() {
  return request({
    url: '/ports/available',
    method: 'get'
  })
}

// --- Batch operations ---
export function batchDeletePorts(ids) {
  return request({ url: '/ports/batch/delete', method: 'post', data: { ids } })
}
export function batchUpdatePortStatus(ids, status) {
  return request({ url: '/ports/batch/status', method: 'post', data: { ids, status } })
}

// 同步所有端口转发规则
export function syncAllPorts() {
  return request({
    url: '/ports/sync',
    method: 'post'
  })
}
