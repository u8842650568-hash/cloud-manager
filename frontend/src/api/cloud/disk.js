import request from '@/utils/request'

// Disk API (vm-disk category images)
export function getDisks(params) {
  return request({
    url: '/disks',
    method: 'get',
    params
  })
}

export function getDisk(id) {
  return request({
    url: `/disks/${id}`,
    method: 'get'
  })
}

export function deleteDisk(id) {
  return request({
    url: `/disks/${id}`,
    method: 'delete'
  })
}

export function getDiskUsage(id) {
  return request({
    url: `/disks/${id}/usage`,
    method: 'get'
  })
}
