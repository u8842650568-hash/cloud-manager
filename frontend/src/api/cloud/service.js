import request from '@/utils/request'

// 获取服务列表
export function getServices(params) {
  return request({
    url: '/services',
    method: 'get',
    params
  })
}

// 获取服务详情
export function getService(serviceName) {
  return request({
    url: `/services/${serviceName}`,
    method: 'get'
  })
}

// 获取服务健康状态
export function getServiceHealth(serviceName) {
  return request({
    url: `/services/${serviceName}/health`,
    method: 'get'
  })
}

// 获取 Agent 信息
export function getAgentInfo() {
  return request({
    url: '/services/agent/info',
    method: 'get'
  })
}

// KV 列表
export function getKVList(params) {
  return request({
    url: '/kv',
    method: 'get',
    params
  })
}

// 获取 KV 值
export function getKV(key) {
  return request({
    url: `/kv/${encodeURIComponent(key)}`,
    method: 'get'
  })
}

// 写入 KV
export function putKV(data) {
  return request({
    url: '/kv',
    method: 'post',
    data
  })
}

// 删除 KV
export function deleteKV(key) {
  return request({
    url: `/kv/${encodeURIComponent(key)}`,
    method: 'delete'
  })
}
