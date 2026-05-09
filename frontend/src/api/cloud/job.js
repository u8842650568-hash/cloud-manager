import request from '@/utils/request'

// Job API
export function getJobList(params) {
  return getJobs(params)
}

export function getJobs(params) {
  return request({
    url: '/jobs',
    method: 'get',
    params
  })
}

export function getJob(id) {
  return request({
    url: `/jobs/${id}`,
    method: 'get'
  })
}

export function createJob(data) {
  return request({
    url: '/jobs',
    method: 'post',
    data
  })
}

export function deployJob(id) {
  return request({
    url: `/jobs/${id}/deploy`,
    method: 'post'
  })
}

export function updateJob(id, data) {
  return request({
    url: `/jobs/${id}`,
    method: 'put',
    data
  })
}

export function deleteJob(id) {
  return request({
    url: `/jobs/${id}`,
    method: 'delete'
  })
}

export function startJob(id) {
  return request({
    url: `/jobs/${id}/start`,
    method: 'post'
  })
}

export function stopJob(id) {
  return request({
    url: `/jobs/${id}/stop`,
    method: 'post'
  })
}

export function restartJob(id) {
  return request({
    url: `/jobs/${id}/restart`,
    method: 'post'
  })
}

export function getJobAllocations(jobId) {
  return request({
    url: `/jobs/${jobId}/allocations`,
    method: 'get'
  })
}

export function getJobLogs(jobId, params) {
  return request({
    url: `/jobs/${jobId}/logs`,
    method: 'get',
    params
  })
}

export function syncJobStatus(jobId) {
  return request({
    url: `/jobs/${jobId}/sync`,
    method: 'post'
  })
}

export function syncNomadJobs() {
  return request({
    url: '/jobs/sync/nomad',
    method: 'post'
  })
}

// Nomad Cluster Jobs API (direct Nomad API access)
export function getNomadJobs(params) {
  return request({
    url: '/nomad-jobs',
    method: 'get',
    params
  })
}

export function getNomadJob(id) {
  return request({
    url: `/nomad-jobs/${encodeURIComponent(id)}`,
    method: 'get'
  })
}

export function getNomadJobAllocations(id) {
  return request({
    url: `/nomad-jobs/${encodeURIComponent(id)}/allocations`,
    method: 'get'
  })
}

export function syncNomadJobsToDB() {
  return request({
    url: '/nomad-jobs/sync',
    method: 'post'
  })
}

export function stopNomadJob(id) {
  return request({
    url: `/nomad-jobs/${encodeURIComponent(id)}/stop`,
    method: 'post'
  })
}

export function purgeNomadJob(id) {
  return request({
    url: `/nomad-jobs/${encodeURIComponent(id)}/purge`,
    method: 'post'
  })
}

export function updateNomadJobDescription(id, description) {
  return request({
    url: `/nomad-jobs/${encodeURIComponent(id)}/description`,
    method: 'put',
    data: { description }
  })
}
