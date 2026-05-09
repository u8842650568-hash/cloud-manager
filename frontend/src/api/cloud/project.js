import request from '@/utils/request'

// Project API
export function getProjectList(params) {
  return getProjects(params)
}

export function getProjects(params) {
  return request({
    url: '/projects',
    method: 'get',
    params
  })
}

export function getProject(id) {
  return request({
    url: `/projects/${id}`,
    method: 'get'
  })
}

export function createProject(data) {
  return request({
    url: '/projects',
    method: 'post',
    data
  })
}

export function updateProject(id, data) {
  return request({
    url: `/projects/${id}`,
    method: 'put',
    data
  })
}

export function deleteProject(id) {
  return request({
    url: `/projects/${id}`,
    method: 'delete'
  })
}

export function getProjectStats(id) {
  return request({
    url: `/projects/${id}/stats`,
    method: 'get'
  })
}
