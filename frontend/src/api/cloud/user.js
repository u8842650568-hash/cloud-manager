import request from '@/utils/request'

// 获取用户列表
export function getUserList(params) {
  return request({
    url: '/users',
    method: 'get',
    params
  })
}

// 获取用户详情
export function getUserDetail(id) {
  return request({
    url: `/users/${id}`,
    method: 'get'
  })
}

// 创建用户
export function createUser(data) {
  return request({
    url: '/users',
    method: 'post',
    data
  })
}

// 更新用户
export function updateUser(id, data) {
  return request({
    url: `/users/${id}`,
    method: 'put',
    data
  })
}

// 删除用户
export function deleteUser(id) {
  return request({
    url: `/users/${id}`,
    method: 'delete'
  })
}

// 重置用户密码
export function resetUserPassword(id, data) {
  return request({
    url: `/users/${id}/password`,
    method: 'post',
    data
  })
}

// 获取角色列表
export function getRoleList(params) {
  return request({
    url: '/roles',
    method: 'get',
    params
  })
}

// 获取角色详情
export function getRoleDetail(id) {
  return request({
    url: `/roles/${id}`,
    method: 'get'
  })
}

// 获取所有权限
export function getPermissions() {
  return request({
    url: '/roles/permissions',
    method: 'get'
  })
}

// 创建角色
export function createRole(data) {
  return request({
    url: '/roles',
    method: 'post',
    data
  })
}

// 更新角色
export function updateRole(id, data) {
  return request({
    url: `/roles/${id}`,
    method: 'put',
    data
  })
}

// 删除角色
export function deleteRole(id) {
  return request({
    url: `/roles/${id}`,
    method: 'delete'
  })
}

// 分配角色权限
export function assignRolePermissions(id, data) {
  return request({
    url: `/roles/${id}/permissions`,
    method: 'put',
    data
  })
}

// 获取审计日志
export function getAuditLogs(params) {
  return request({
    url: '/audit/logs',
    method: 'get',
    params
  })
}

// 导出审计日志
export function exportAuditLogs(params) {
  return request({
    url: '/audit/logs/export',
    method: 'get',
    params,
    responseType: 'blob'
  })
}
