import request from '@/utils/request'

// 获取告警规则列表
export function getAlertRules(params) {
  return request({
    url: '/alerts/rules',
    method: 'get',
    params
  })
}

// 获取告警规则详情
export function getAlertRule(id) {
  return request({
    url: `/alerts/rules/${id}`,
    method: 'get'
  })
}

// 创建告警规则
export function createAlertRule(data) {
  return request({
    url: '/alerts/rules',
    method: 'post',
    data
  })
}

// 更新告警规则
export function updateAlertRule(id, data) {
  return request({
    url: `/alerts/rules/${id}`,
    method: 'put',
    data
  })
}

// 删除告警规则
export function deleteAlertRule(id) {
  return request({
    url: `/alerts/rules/${id}`,
    method: 'delete'
  })
}

// 启用告警规则
export function enableAlertRule(id) {
  return request({
    url: `/alerts/rules/${id}/enable`,
    method: 'post'
  })
}

// 禁用告警规则
export function disableAlertRule(id) {
  return request({
    url: `/alerts/rules/${id}/disable`,
    method: 'post'
  })
}

// 获取告警历史
export function getAlertHistory(params) {
  return request({
    url: '/alerts/history',
    method: 'get',
    params
  })
}

// 解决告警
export function resolveAlert(id) {
  return request({
    url: `/alerts/history/${id}/resolve`,
    method: 'post'
  })
}

// 手动检查告警
export function checkAlerts() {
  return request({
    url: '/alerts/check',
    method: 'post'
  })
}

// 获取 Prometheus 告警
export function getPrometheusAlerts() {
  return request({
    url: '/alerts/prometheus',
    method: 'get'
  })
}

// 获取 Prometheus Targets
export function getPrometheusTargets() {
  return request({
    url: '/alerts/targets',
    method: 'get'
  })
}
